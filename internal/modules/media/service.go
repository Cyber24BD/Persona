package media

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"persona/internal/store"
)

const (
	moduleName          = "media"
	maxTitleChars       = 300
	maxCreatorChars     = 200
	maxDescriptionChars = 10000
	maxNotesChars       = 200000
	maxURLChars         = 2048
	maxGenres           = 20
	maxTags             = 30
)

// ErrDuplicateEntry is returned when the same online source item is already
// saved in the library.
var ErrDuplicateEntry = errors.New("this title is already in your library")

// Service owns books, movies, series, anime, documentaries and learning items,
// their progress, history, online search and metadata refresh.
type Service struct {
	db        *store.Store
	client    *http.Client
	endpoints ProviderEndpoints
}

// NewService creates a media library service over the shared store.
func NewService(st *store.Store) *Service {
	return &Service{
		db:        st,
		client:    &http.Client{Timeout: 12 * time.Second},
		endpoints: defaultProviderEndpoints(),
	}
}

func nowRFC() string { return time.Now().UTC().Format(time.RFC3339) }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	if max <= 1 {
		return ""
	}
	return string(r[:max-1]) + "…"
}

func validMediaType(t string) bool {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case TypeBook, TypeMovie, TypeSeries, TypeAnime, TypeDocumentary, TypeLearning:
		return true
	}
	return false
}

func validStatus(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case StatusWishlist, StatusStarted, StatusCompleted, StatusDropped:
		return true
	}
	return false
}

// SectionForType maps a media type to its main library section.
func SectionForType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case TypeBook:
		return SectionRead
	case TypeMovie, TypeSeries, TypeAnime:
		return SectionWatch
	case TypeDocumentary, TypeLearning:
		return SectionLearn
	}
	return ""
}

func validSection(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "all", SectionRead, SectionWatch, SectionLearn:
		return true
	}
	return false
}

func normalizeStringList(raw []string, limit int, maxLen int) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(item), "#"))
		if v == "" {
			continue
		}
		if utf8.RuneCountInString(v) > maxLen {
			return nil, fmt.Errorf("value is too long (max %d characters)", maxLen)
		}
		key := strings.ToLower(v)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, v)
		if len(out) > limit {
			return nil, fmt.Errorf("too many items (max %d)", limit)
		}
	}
	return out, nil
}

func cleanText(raw string, max int) (string, error) {
	v := strings.TrimSpace(raw)
	v = strings.ReplaceAll(v, "\r\n", "\n")
	v = strings.ReplaceAll(v, "\r", "\n")
	if max > 0 && utf8.RuneCountInString(v) > max {
		return "", fmt.Errorf("value is too long (max %d characters)", max)
	}
	return v, nil
}

// --- Persistence / scanning ---

const entrySelect = `SELECT e.id, e.title, e.media_type, e.status, e.creator, e.year, e.description, e.cover_url, e.genres,
	e.rating, e.favorite, e.notes_md, e.pages_total, e.pages_current, e.seasons_total, e.episodes_total,
	e.current_season, e.current_episode, e.duration_minutes, e.drop_reason, e.source, e.source_id, e.source_url,
	e.started_at, e.completed_at, e.dropped_at, e.created_at, e.updated_at
	FROM media_entries e`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEntry(sc rowScanner) (MediaEntry, error) {
	var e MediaEntry
	var genresJSON string
	var favorite int
	if err := sc.Scan(
		&e.ID, &e.Title, &e.MediaType, &e.Status, &e.Creator, &e.Year, &e.Description, &e.CoverURL, &genresJSON,
		&e.Rating, &favorite, &e.NotesMD, &e.PagesTotal, &e.PagesCurrent, &e.SeasonsTotal, &e.EpisodesTotal,
		&e.CurrentSeason, &e.CurrentEpisode, &e.DurationMinutes, &e.DropReason, &e.Source, &e.SourceID, &e.SourceURL,
		&e.StartedAt, &e.CompletedAt, &e.DroppedAt, &e.CreatedAt, &e.UpdatedAt,
	); err != nil {
		return MediaEntry{}, err
	}
	e.Favorite = favorite != 0
	e.Genres = []string{}
	if strings.TrimSpace(genresJSON) != "" {
		_ = json.Unmarshal([]byte(genresJSON), &e.Genres)
		if e.Genres == nil {
			e.Genres = []string{}
		}
	}
	e.Tags = []string{}
	e.ProgressPercent = deriveProgress(&e)
	return e, nil
}

func deriveProgress(e *MediaEntry) int {
	if e.Status == StatusCompleted {
		return 100
	}
	pct := 0.0
	switch e.MediaType {
	case TypeBook, TypeLearning:
		if e.PagesTotal > 0 && e.PagesCurrent > 0 {
			pct = float64(e.PagesCurrent) * 100 / float64(e.PagesTotal)
		}
	case TypeSeries, TypeAnime:
		if e.EpisodesTotal > 0 && e.SeasonsTotal > 0 && e.CurrentSeason > 0 {
			avg := float64(e.EpisodesTotal) / float64(e.SeasonsTotal)
			watched := float64(e.CurrentSeason-1)*avg + float64(e.CurrentEpisode)
			pct = watched * 100 / float64(e.EpisodesTotal)
		} else if e.EpisodesTotal > 0 && e.CurrentEpisode > 0 {
			pct = float64(e.CurrentEpisode) * 100 / float64(e.EpisodesTotal)
		}
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return int(math.Round(pct))
}

func (s *Service) hydrateTags(out []MediaEntry) error {
	if len(out) == 0 {
		return nil
	}
	tagMap, err := store.EntityTagsForModule(s.db.DB(), moduleName)
	if err != nil {
		return err
	}
	for i := range out {
		if tags := tagMap[out[i].ID]; len(tags) > 0 {
			out[i].Tags = tags
		}
	}
	return nil
}

func (s *Service) getEntry(id int64) (MediaEntry, error) {
	if id <= 0 {
		return MediaEntry{}, errors.New("library entry not found")
	}
	e, err := scanEntry(s.db.DB().QueryRow(entrySelect+` WHERE e.id = ?`, id))
	if err == sql.ErrNoRows {
		return MediaEntry{}, errors.New("library entry not found")
	}
	if err != nil {
		return MediaEntry{}, err
	}
	tags, err := store.EntityTags(s.db.DB(), moduleName, e.ID)
	if err != nil {
		return MediaEntry{}, err
	}
	if tags != nil {
		e.Tags = tags
	}
	return e, nil
}

// GetEntry returns an entry with its history timeline.
func (s *Service) GetEntry(id int64) (MediaEntryDetail, error) {
	e, err := s.getEntry(id)
	if err != nil {
		return MediaEntryDetail{}, err
	}
	history, err := s.listEvents(id)
	if err != nil {
		return MediaEntryDetail{}, err
	}
	return MediaEntryDetail{MediaEntry: e, History: history}, nil
}

func (s *Service) listEvents(entryID int64) ([]MediaEvent, error) {
	rows, err := s.db.DB().Query(
		`SELECT id, entry_id, kind, from_status, to_status, message, created_at
		 FROM media_events WHERE entry_id = ? ORDER BY id DESC LIMIT 100`, entryID)
	if err != nil {
		return nil, err
	}
	out := []MediaEvent{}
	for rows.Next() {
		var ev MediaEvent
		if err := rows.Scan(&ev.ID, &ev.EntryID, &ev.Kind, &ev.FromStatus, &ev.ToStatus, &ev.Message, &ev.CreatedAt); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, ev)
	}
	err = rows.Err()
	_ = rows.Close()
	return out, err
}

// ListEntries returns library entries matching the filter.
func (s *Service) ListEntries(filter MediaFilter) ([]MediaEntry, error) {
	where := []string{"1=1"}
	args := []any{}
	section := strings.ToLower(strings.TrimSpace(filter.Section))
	if section == "all" {
		section = ""
	}
	if !validSection(section) {
		return nil, errors.New("section must be read, watch, learn or all")
	}
	switch section {
	case SectionRead:
		where = append(where, "e.media_type = 'book'")
	case SectionWatch:
		where = append(where, "e.media_type IN ('movie', 'series', 'anime')")
	case SectionLearn:
		where = append(where, "e.media_type IN ('documentary', 'learning')")
	}
	if mt := strings.ToLower(strings.TrimSpace(filter.MediaType)); mt != "" {
		if !validMediaType(mt) {
			return nil, errors.New("media type must be book, movie, series, anime, documentary or learning")
		}
		where = append(where, "e.media_type = ?")
		args = append(args, mt)
	}
	if st := strings.ToLower(strings.TrimSpace(filter.Status)); st != "" {
		if !validStatus(st) {
			return nil, errors.New("status must be wishlist, started, completed or dropped")
		}
		where = append(where, "e.status = ?")
		args = append(args, st)
	}
	if filter.FavoriteOnly {
		where = append(where, "e.favorite = 1")
	}
	if tag := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(filter.Tag), "#")); tag != "" {
		where = append(where, `EXISTS (SELECT 1 FROM tag_links tl JOIN tags t ON t.id = tl.tag_id
			WHERE tl.entity_module = 'media' AND tl.entity_id = e.id AND t.name = ? COLLATE NOCASE)`)
		args = append(args, tag)
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		like := "%" + escapeLike(q) + "%"
		where = append(where, `(e.title LIKE ? ESCAPE '\' OR e.creator LIKE ? ESCAPE '\' OR e.description LIKE ? ESCAPE '\'
			OR e.notes_md LIKE ? ESCAPE '\' OR e.genres LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like, like, like)
	}
	order := "e.created_at DESC, e.id DESC"
	switch strings.ToLower(strings.TrimSpace(filter.Sort)) {
	case "", "recent":
	case "updated":
		order = "e.updated_at DESC, e.id DESC"
	case "title":
		order = "e.title COLLATE NOCASE ASC, e.id DESC"
	case "year":
		order = "CASE WHEN e.year = 0 THEN 1 ELSE 0 END, e.year DESC, e.title COLLATE NOCASE ASC"
	case "rating":
		order = "e.rating DESC, e.title COLLATE NOCASE ASC, e.id DESC"
	case "completed":
		order = "CASE WHEN e.completed_at = '' THEN 1 ELSE 0 END, e.completed_at DESC, e.id DESC"
	default:
		return nil, errors.New("sort must be recent, updated, title, year, rating or completed")
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 500
	}
	if limit > 1000 {
		limit = 1000
	}
	query := entrySelect + ` WHERE ` + strings.Join(where, " AND ") + ` ORDER BY ` + order + ` LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	out := []MediaEntry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	if err := s.hydrateTags(out); err != nil {
		return nil, err
	}
	return out, nil
}

// --- Input validation & lifecycle ---

func normalizeEntryInput(in MediaEntryInput) (MediaEntryInput, error) {
	in.Title, _ = cleanText(in.Title, 0)
	if in.Title == "" {
		return in, errors.New("title is required")
	}
	if utf8.RuneCountInString(in.Title) > maxTitleChars {
		return in, errors.New("title is too long")
	}
	in.MediaType = strings.ToLower(strings.TrimSpace(in.MediaType))
	if in.MediaType == "" {
		in.MediaType = TypeBook
	}
	if !validMediaType(in.MediaType) {
		return in, errors.New("media type must be book, movie, series, anime, documentary or learning")
	}
	in.Status = strings.ToLower(strings.TrimSpace(in.Status))
	if in.Status == "" {
		in.Status = StatusWishlist
	}
	if !validStatus(in.Status) {
		return in, errors.New("status must be wishlist, started, completed or dropped")
	}
	var err error
	if in.Creator, err = cleanText(in.Creator, maxCreatorChars); err != nil {
		return in, fmt.Errorf("creator: %w", err)
	}
	if in.Description, err = cleanText(in.Description, maxDescriptionChars); err != nil {
		return in, fmt.Errorf("description: %w", err)
	}
	if in.NotesMD, err = cleanText(in.NotesMD, maxNotesChars); err != nil {
		return in, fmt.Errorf("notes: %w", err)
	}
	if in.CoverURL, err = cleanText(in.CoverURL, maxURLChars); err != nil {
		return in, fmt.Errorf("cover URL: %w", err)
	}
	if in.SourceURL, err = cleanText(in.SourceURL, maxURLChars); err != nil {
		return in, fmt.Errorf("source URL: %w", err)
	}
	in.Source = strings.TrimSpace(in.Source)
	in.SourceID = strings.TrimSpace(in.SourceID)
	if len(in.Source) > 40 || len(in.SourceID) > 200 {
		return in, errors.New("source metadata is too long")
	}
	if in.Genres, err = normalizeStringList(in.Genres, maxGenres, 60); err != nil {
		return in, err
	}
	if in.Tags, err = normalizeStringList(in.Tags, maxTags, 60); err != nil {
		return in, err
	}
	if in.Year != 0 && (in.Year < 1000 || in.Year > 2100) {
		return in, errors.New("year must be between 1000 and 2100")
	}
	if in.Rating < 0 || in.Rating > 5 {
		return in, errors.New("rating must be between 0 and 5")
	}
	nums := []struct {
		name string
		v    *int
	}{
		{"pages total", &in.PagesTotal}, {"pages current", &in.PagesCurrent},
		{"seasons total", &in.SeasonsTotal}, {"episodes total", &in.EpisodesTotal},
		{"current season", &in.CurrentSeason}, {"current episode", &in.CurrentEpisode},
		{"duration", &in.DurationMinutes},
	}
	for _, n := range nums {
		if *n.v < 0 {
			return in, fmt.Errorf("%s cannot be negative", n.name)
		}
	}
	if in.DurationMinutes > 100000 {
		return in, errors.New("duration is too large")
	}
	if in.PagesTotal > 0 && in.PagesCurrent > in.PagesTotal {
		return in, errors.New("current page cannot exceed total pages")
	}
	if in.SeasonsTotal > 0 && in.CurrentSeason > in.SeasonsTotal {
		return in, errors.New("current season cannot exceed total seasons")
	}
	if in.EpisodesTotal > 0 && in.CurrentEpisode > in.EpisodesTotal {
		return in, errors.New("current episode cannot exceed total episodes")
	}
	in.DropReason, err = cleanText(in.DropReason, 1000)
	if err != nil {
		return in, fmt.Errorf("drop reason: %w", err)
	}
	if in.Status != StatusDropped {
		in.DropReason = ""
	}
	return in, nil
}

func (s *Service) checkDuplicateSource(source, sourceID string, excludeID int64) error {
	if strings.TrimSpace(source) == "" || strings.TrimSpace(sourceID) == "" {
		return nil
	}
	var existing int64
	err := s.db.DB().QueryRow(`SELECT id FROM media_entries WHERE source = ? AND source_id = ?`, source, sourceID).Scan(&existing)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if existing != excludeID {
		return ErrDuplicateEntry
	}
	return nil
}

func genresJSON(genres []string) string {
	if genres == nil {
		genres = []string{}
	}
	b, _ := json.Marshal(genres)
	return string(b)
}

func statusLabel(status string) string {
	switch status {
	case StatusStarted:
		return "Started"
	case StatusCompleted:
		return "Completed"
	case StatusDropped:
		return "Dropped"
	default:
		return "Wishlist"
	}
}

func progressSummary(e *MediaEntry) string {
	switch e.MediaType {
	case TypeBook, TypeLearning:
		if e.PagesTotal > 0 {
			return fmt.Sprintf("page %d of %d", e.PagesCurrent, e.PagesTotal)
		}
		if e.PagesCurrent > 0 {
			return fmt.Sprintf("page %d", e.PagesCurrent)
		}
	case TypeSeries, TypeAnime:
		if e.CurrentSeason > 0 || e.CurrentEpisode > 0 {
			s := fmt.Sprintf("S%d", maxInt(e.CurrentSeason, 1))
			if e.CurrentEpisode > 0 {
				s += fmt.Sprintf(" E%d", e.CurrentEpisode)
			}
			return s
		}
	}
	return ""
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func statusEventMessage(e *MediaEntry, from, to string) string {
	if to == StatusDropped {
		msg := "Dropped"
		if point := progressSummary(e); point != "" {
			msg += " after " + point
		}
		if e.DropReason != "" {
			msg += " · " + e.DropReason
		}
		return truncateRunes(msg, 400)
	}
	if to == StatusCompleted {
		if point := progressSummary(e); point != "" {
			return truncateRunes("Completed · "+point, 400)
		}
		return "Completed"
	}
	if to == StatusStarted {
		if point := progressSummary(e); point != "" {
			return truncateRunes("Started · "+point, 400)
		}
		return "Started"
	}
	if from != "" {
		return fmt.Sprintf("Moved from %s to %s", statusLabel(from), statusLabel(to))
	}
	return statusLabel(to)
}

func (s *Service) addEventTx(tx *sql.Tx, entryID int64, kind, from, to, message string) error {
	_, err := tx.Exec(
		`INSERT INTO media_events(entry_id, kind, from_status, to_status, message, created_at) VALUES(?, ?, ?, ?, ?, ?)`,
		entryID, kind, from, to, truncateRunes(message, 500), nowRFC(),
	)
	return err
}

// CreateEntry saves a new book/movie/series/anime/documentary/learning item.
func (s *Service) CreateEntry(in MediaEntryInput) (MediaEntry, error) {
	in.ID = 0
	in, err := normalizeEntryInput(in)
	if err != nil {
		return MediaEntry{}, err
	}
	if err := s.checkDuplicateSource(in.Source, in.SourceID, 0); err != nil {
		return MediaEntry{}, err
	}
	now := nowRFC()
	startedAt, completedAt, droppedAt := "", "", ""
	switch in.Status {
	case StatusStarted:
		startedAt = now
	case StatusCompleted:
		completedAt = now
		if in.PagesTotal > 0 {
			in.PagesCurrent = in.PagesTotal
		}
		if (in.MediaType == TypeSeries || in.MediaType == TypeAnime) && in.SeasonsTotal > 0 && in.CurrentSeason == 0 {
			in.CurrentSeason = in.SeasonsTotal
		}
	case StatusDropped:
		startedAt = now
		droppedAt = now
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return MediaEntry{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO media_entries(title, media_type, status, creator, year, description, cover_url, genres,
		 rating, favorite, notes_md, pages_total, pages_current, seasons_total, episodes_total,
		 current_season, current_episode, duration_minutes, drop_reason, source, source_id, source_url,
		 started_at, completed_at, dropped_at, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Title, in.MediaType, in.Status, in.Creator, in.Year, in.Description, in.CoverURL, genresJSON(in.Genres),
		in.Rating, boolInt(in.Favorite), in.NotesMD, in.PagesTotal, in.PagesCurrent, in.SeasonsTotal, in.EpisodesTotal,
		in.CurrentSeason, in.CurrentEpisode, in.DurationMinutes, in.DropReason, in.Source, in.SourceID, in.SourceURL,
		startedAt, completedAt, droppedAt, now, now,
	)
	if err != nil {
		return MediaEntry{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return MediaEntry{}, err
	}
	if err := store.SetEntityTags(tx, moduleName, id, in.Tags); err != nil {
		return MediaEntry{}, err
	}
	msg := "Added to wishlist"
	switch in.Status {
	case StatusStarted:
		msg = "Started"
	case StatusCompleted:
		msg = "Completed"
	case StatusDropped:
		msg = "Dropped"
	}
	if err := s.addEventTx(tx, id, "created", "", in.Status, msg+" · "+in.Title); err != nil {
		return MediaEntry{}, err
	}
	if err := store.LogActivity(tx, moduleName, id, "created", "Library item added: "+truncateRunes(in.Title, 160), "user"); err != nil {
		return MediaEntry{}, err
	}
	if err := tx.Commit(); err != nil {
		return MediaEntry{}, err
	}
	return s.getEntry(id)
}

// UpdateEntry edits an entry, handles status transition timestamps/auto
// completion and records status/progress history events.
func (s *Service) UpdateEntry(in MediaEntryInput) (MediaEntry, error) {
	if in.ID <= 0 {
		return MediaEntry{}, errors.New("entry is required")
	}
	cur, err := s.getEntry(in.ID)
	if err != nil {
		return MediaEntry{}, err
	}
	in, err = normalizeEntryInput(in)
	if err != nil {
		return MediaEntry{}, err
	}
	if err := s.checkDuplicateSource(in.Source, in.SourceID, in.ID); err != nil {
		return MediaEntry{}, err
	}
	now := nowRFC()
	startedAt, completedAt, droppedAt := cur.StartedAt, cur.CompletedAt, cur.DroppedAt
	if in.Status != cur.Status {
		switch in.Status {
		case StatusWishlist:
			startedAt, completedAt, droppedAt = "", "", ""
		case StatusStarted:
			if startedAt == "" {
				startedAt = now
			}
			completedAt, droppedAt = "", ""
		case StatusCompleted:
			completedAt = now
			droppedAt = ""
			if in.PagesTotal > 0 {
				in.PagesCurrent = in.PagesTotal
			}
			if (in.MediaType == TypeSeries || in.MediaType == TypeAnime) && in.SeasonsTotal > 0 && in.CurrentSeason == 0 {
				in.CurrentSeason = in.SeasonsTotal
			}
		case StatusDropped:
			if startedAt == "" {
				startedAt = now
			}
			droppedAt = now
			completedAt = ""
		}
	}
	progressChanged := cur.PagesCurrent != in.PagesCurrent || cur.PagesTotal != in.PagesTotal ||
		cur.CurrentSeason != in.CurrentSeason || cur.CurrentEpisode != in.CurrentEpisode ||
		cur.SeasonsTotal != in.SeasonsTotal || cur.EpisodesTotal != in.EpisodesTotal ||
		cur.DropReason != in.DropReason
	tx, err := s.db.DB().Begin()
	if err != nil {
		return MediaEntry{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE media_entries SET title = ?, media_type = ?, status = ?, creator = ?, year = ?, description = ?,
		 cover_url = ?, genres = ?, rating = ?, favorite = ?, notes_md = ?, pages_total = ?, pages_current = ?,
		 seasons_total = ?, episodes_total = ?, current_season = ?, current_episode = ?, duration_minutes = ?,
		 drop_reason = ?, source = ?, source_id = ?, source_url = ?, started_at = ?, completed_at = ?,
		 dropped_at = ?, updated_at = ? WHERE id = ?`,
		in.Title, in.MediaType, in.Status, in.Creator, in.Year, in.Description, in.CoverURL, genresJSON(in.Genres),
		in.Rating, boolInt(in.Favorite), in.NotesMD, in.PagesTotal, in.PagesCurrent, in.SeasonsTotal, in.EpisodesTotal,
		in.CurrentSeason, in.CurrentEpisode, in.DurationMinutes, in.DropReason, in.Source, in.SourceID, in.SourceURL,
		startedAt, completedAt, droppedAt, now, in.ID,
	); err != nil {
		return MediaEntry{}, err
	}
	if err := store.SetEntityTags(tx, moduleName, in.ID, in.Tags); err != nil {
		return MediaEntry{}, err
	}
	updated := cur
	updated.MediaType = in.MediaType
	updated.Status = in.Status
	updated.PagesCurrent = in.PagesCurrent
	updated.PagesTotal = in.PagesTotal
	updated.SeasonsTotal = in.SeasonsTotal
	updated.EpisodesTotal = in.EpisodesTotal
	updated.CurrentSeason = in.CurrentSeason
	updated.CurrentEpisode = in.CurrentEpisode
	updated.DropReason = in.DropReason
	if in.Status != cur.Status {
		if err := s.addEventTx(tx, in.ID, "status", cur.Status, in.Status, statusEventMessage(&updated, cur.Status, in.Status)); err != nil {
			return MediaEntry{}, err
		}
	} else if progressChanged {
		msg := "Progress updated"
		if point := progressSummary(&updated); point != "" {
			msg = "Progress: " + point
		}
		if updated.DropReason != "" && in.Status == StatusDropped {
			msg = truncateRunes(msg+" · "+updated.DropReason, 400)
		}
		if err := s.addEventTx(tx, in.ID, "progress", cur.Status, in.Status, msg); err != nil {
			return MediaEntry{}, err
		}
	}
	if err := store.LogActivity(tx, moduleName, in.ID, "updated", "Library item updated: "+truncateRunes(in.Title, 160), "user"); err != nil {
		return MediaEntry{}, err
	}
	if err := tx.Commit(); err != nil {
		return MediaEntry{}, err
	}
	return s.getEntry(in.ID)
}

// SetStatus changes an entry's reading/watching status, optionally setting a
// drop reason, using the current progress values.
func (s *Service) SetStatus(id int64, status, dropReason string) (MediaEntry, error) {
	cur, err := s.getEntry(id)
	if err != nil {
		return MediaEntry{}, err
	}
	if status == StatusDropped && dropReason == "" {
		dropReason = cur.DropReason
	}
	return s.UpdateEntry(entryToInput(cur, status, dropReason))
}

// SetFavorite marks/unmarks an entry as favorite.
func (s *Service) SetFavorite(id int64, favorite bool) (MediaEntry, error) {
	cur, err := s.getEntry(id)
	if err != nil {
		return MediaEntry{}, err
	}
	in := entryToInput(cur, cur.Status, cur.DropReason)
	in.Favorite = favorite
	return s.UpdateEntry(in)
}

// SetRating sets the personal rating 0-5.
func (s *Service) SetRating(id int64, rating int) (MediaEntry, error) {
	if rating < 0 || rating > 5 {
		return MediaEntry{}, errors.New("rating must be between 0 and 5")
	}
	cur, err := s.getEntry(id)
	if err != nil {
		return MediaEntry{}, err
	}
	in := entryToInput(cur, cur.Status, cur.DropReason)
	in.Rating = rating
	return s.UpdateEntry(in)
}

func entryToInput(e MediaEntry, status, dropReason string) MediaEntryInput {
	if status == "" {
		status = e.Status
	}
	return MediaEntryInput{
		ID: e.ID, Title: e.Title, MediaType: e.MediaType, Status: status, Creator: e.Creator, Year: e.Year,
		Description: e.Description, CoverURL: e.CoverURL, Genres: append([]string(nil), e.Genres...),
		Rating: e.Rating, Favorite: e.Favorite, Tags: append([]string(nil), e.Tags...), NotesMD: e.NotesMD,
		PagesTotal: e.PagesTotal, PagesCurrent: e.PagesCurrent, SeasonsTotal: e.SeasonsTotal,
		EpisodesTotal: e.EpisodesTotal, CurrentSeason: e.CurrentSeason, CurrentEpisode: e.CurrentEpisode,
		DurationMinutes: e.DurationMinutes, DropReason: dropReason, Source: e.Source, SourceID: e.SourceID, SourceURL: e.SourceURL,
	}
}

// DeleteEntry removes an entry, its history, tags and activity.
func (s *Service) DeleteEntry(id int64) error {
	if _, err := s.getEntry(id); err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM media_events WHERE entry_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM tag_links WHERE entity_module = 'media' AND entity_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM activity_log WHERE entity_module = 'media' AND entity_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM media_entries WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// Summary computes library dashboard stats.
func (s *Service) Summary() (MediaSummary, error) {
	out := MediaSummary{ByType: []MediaTypeCount{}}
	err := s.db.DB().QueryRow(`
		SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN status = 'wishlist' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'started' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'completed' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'dropped' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN favorite = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'completed' THEN pages_total ELSE pages_current END), 0)
		FROM media_entries`).Scan(&out.Total, &out.Wishlist, &out.Started, &out.Completed, &out.Dropped, &out.Favorites, &out.PagesRead)
	if err != nil {
		return MediaSummary{}, err
	}
	year := time.Now().Year()
	if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM media_entries WHERE status = 'completed' AND completed_at >= ?`,
		fmt.Sprintf("%04d-01-01T00:00:00Z", year)).Scan(&out.CompletedThisYear); err != nil {
		return MediaSummary{}, err
	}
	rows, err := s.db.DB().Query(`SELECT media_type, COUNT(*) FROM media_entries GROUP BY media_type ORDER BY COUNT(*) DESC, media_type`)
	if err != nil {
		return MediaSummary{}, err
	}
	for rows.Next() {
		var c MediaTypeCount
		if err := rows.Scan(&c.Type, &c.Count); err != nil {
			_ = rows.Close()
			return MediaSummary{}, err
		}
		out.ByType = append(out.ByType, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return MediaSummary{}, err
	}
	_ = rows.Close()
	sort.SliceStable(out.ByType, func(i, j int) bool { return out.ByType[i].Type < out.ByType[j].Type })
	return out, nil
}
