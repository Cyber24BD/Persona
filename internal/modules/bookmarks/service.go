package bookmarks

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"persona/internal/store"
)

const (
	dateLayout          = "2006-01-02"
	moduleName          = "bookmarks"
	defaultColor        = "#4f46e5"
	defaultHighlight    = "#fbf0dc"
	maxURLChars         = 2048
	maxTitleChars       = 300
	maxDescriptionChars = 5000
	maxNotesChars       = 200000
	maxContentChars     = 100000
	maxHighlightChars   = 5000
	maxCollectionName   = 120
	maxTags             = 30
)

// ErrDuplicate is returned when a link (after canonical URL normalization)
// is already bookmarked.
var ErrDuplicate = errors.New("this link is already bookmarked")

// Service owns bookmark collections, bookmarks, highlights, metadata fetching,
// link-health checks, FTS search and import/export.
type Service struct {
	db         *store.Store
	dataDir    string
	exportsDir string

	ftsOnce sync.Once
	ftsOn   bool

	client          *http.Client
	allowPrivateNet bool
}

// NewService creates a bookmarks service over the shared store.
func NewService(st *store.Store, dataDir string) *Service {
	return &Service{
		db:         st,
		dataDir:    dataDir,
		exportsDir: filepath.Join(dataDir, "exports"),
	}
}

// SetAllowPrivateHosts controls whether metadata/link fetches may reach
// loopback, LAN or link-local addresses. It defaults to false to prevent SSRF
// from AI/MCP tools; tests can enable it for local httptest servers.
func (s *Service) SetAllowPrivateHosts(allow bool) {
	s.allowPrivateNet = allow
	s.client = nil
}

func nowRFC() string { return time.Now().UTC().Format(time.RFC3339) }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func validHexColor(c string) bool {
	if !strings.HasPrefix(c, "#") || (len(c) != 4 && len(c) != 7) {
		return false
	}
	for _, r := range c[1:] {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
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

func normalizeTags(raw []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(item), "#"))
		if t == "" {
			continue
		}
		if utf8.RuneCountInString(t) > 60 {
			return nil, errors.New("tag name is too long")
		}
		key := strings.ToLower(t)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, t)
		if len(out) > maxTags {
			return nil, errors.New("too many tags")
		}
	}
	return out, nil
}

func validStatus(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "unread", "reading", "read", "archived":
		return true
	}
	return false
}

func validContentType(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "article", "video", "image", "document", "code", "social", "product", "audio", "other":
		return true
	}
	return false
}

func validSource(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "manual", "import", "ai", "mcp":
		return true
	}
	return false
}

// --- FTS search ---

var ftsDDL = []string{
	`CREATE VIRTUAL TABLE IF NOT EXISTS bookmarks_fts USING fts5(title, url, description, site_name, notes_md, content_text, content='bookmarks', content_rowid='id', tokenize='unicode61 remove_diacritics 2')`,
	`CREATE TRIGGER IF NOT EXISTS bookmarks_fts_ai AFTER INSERT ON bookmarks BEGIN
		INSERT INTO bookmarks_fts(rowid, title, url, description, site_name, notes_md, content_text)
		VALUES (new.id, new.title, new.url, new.description, new.site_name, new.notes_md, new.content_text);
	END`,
	`CREATE TRIGGER IF NOT EXISTS bookmarks_fts_ad AFTER DELETE ON bookmarks BEGIN
		INSERT INTO bookmarks_fts(bookmarks_fts, rowid, title, url, description, site_name, notes_md, content_text)
		VALUES ('delete', old.id, old.title, old.url, old.description, old.site_name, old.notes_md, old.content_text);
	END`,
	`CREATE TRIGGER IF NOT EXISTS bookmarks_fts_au AFTER UPDATE ON bookmarks BEGIN
		INSERT INTO bookmarks_fts(bookmarks_fts, rowid, title, url, description, site_name, notes_md, content_text)
		VALUES ('delete', old.id, old.title, old.url, old.description, old.site_name, old.notes_md, old.content_text);
		INSERT INTO bookmarks_fts(rowid, title, url, description, site_name, notes_md, content_text)
		VALUES (new.id, new.title, new.url, new.description, new.site_name, new.notes_md, new.content_text);
	END`,
}

// ensureFTS creates the FTS5 index and triggers when the SQLite build supports
// FTS5; otherwise search transparently falls back to LIKE.
func (s *Service) ensureFTS() {
	s.ftsOnce.Do(func() {
		for _, stmt := range ftsDDL {
			if _, err := s.db.DB().Exec(stmt); err != nil {
				s.ftsOn = false
				return
			}
		}
		var indexed, total int
		if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM bookmarks_fts`).Scan(&indexed); err != nil {
			s.ftsOn = false
			return
		}
		if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM bookmarks`).Scan(&total); err != nil {
			s.ftsOn = false
			return
		}
		if indexed != total {
			if _, err := s.db.DB().Exec(`INSERT INTO bookmarks_fts(bookmarks_fts) VALUES('rebuild')`); err != nil {
				s.ftsOn = false
				return
			}
		}
		s.ftsOn = true
	})
}

// ftsQuery turns free text into a safe FTS5 prefix query.
func ftsQuery(raw string) string {
	fields := strings.Fields(raw)
	parts := make([]string, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(strings.Trim(f, `"`))
		if f == "" {
			continue
		}
		parts = append(parts, `"`+strings.ReplaceAll(f, `"`, `""`)+`"*`)
	}
	return strings.Join(parts, " ")
}

// --- Collections ---

const collectionSelect = `SELECT c.id, c.name, c.description, c.color, c.icon, c.position,
	COALESCE(c.parent_id, 0), c.created_at, c.updated_at,
	(SELECT COUNT(*) FROM bookmarks b WHERE b.collection_id = c.id AND b.status != 'archived')
	FROM bookmark_collections c`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCollection(sc rowScanner) (Collection, error) {
	var c Collection
	err := sc.Scan(&c.ID, &c.Name, &c.Description, &c.Color, &c.Icon, &c.Position, &c.ParentID, &c.CreatedAt, &c.UpdatedAt, &c.BookmarkCount)
	if err == nil {
		c.TotalBookmarkCount = c.BookmarkCount
	}
	return c, err
}

func (s *Service) getCollection(id int64) (Collection, error) {
	if id <= 0 {
		return Collection{}, errors.New("collection not found")
	}
	c, err := scanCollection(s.db.DB().QueryRow(collectionSelect+` WHERE c.id = ?`, id))
	if err == sql.ErrNoRows {
		return Collection{}, errors.New("collection not found")
	}
	if err != nil {
		return Collection{}, err
	}
	c.TotalBookmarkCount = s.collectionSubtreeBookmarkCount(id)
	return c, nil
}

func (s *Service) collectionSubtreeBookmarkCount(id int64) int {
	n := 0
	_ = s.db.DB().QueryRow(`
		WITH RECURSIVE sub(id) AS (
			SELECT id FROM bookmark_collections WHERE id = ?
			UNION ALL
			SELECT c.id FROM bookmark_collections c JOIN sub s ON c.parent_id = s.id
		)
		SELECT COUNT(*) FROM bookmarks WHERE status != 'archived' AND collection_id IN (SELECT id FROM sub)`, id).Scan(&n)
	return n
}

// ListCollections returns collections with direct and recursive bookmark counts.
func (s *Service) ListCollections() ([]Collection, error) {
	rows, err := s.db.DB().Query(collectionSelect + ` ORDER BY c.position, c.id`)
	if err != nil {
		return nil, err
	}
	out := []Collection{}
	for rows.Next() {
		c, err := scanCollection(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, c)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	// Roll direct bookmark counts up through each ancestor. A cycle guard keeps
	// externally tampered data from looping forever.
	byID := make(map[int64]int, len(out))
	for i := range out {
		byID[out[i].ID] = i
	}
	for i := range out {
		cur := out[i]
		seen := map[int64]bool{cur.ID: true}
		for depth := 0; cur.ParentID > 0 && depth < 128; depth++ {
			idx, ok := byID[cur.ParentID]
			if !ok || seen[out[idx].ID] {
				break
			}
			seen[out[idx].ID] = true
			out[idx].TotalBookmarkCount += out[i].BookmarkCount
			cur = out[idx]
		}
	}
	return out, nil
}

// GetCollection returns one collection.
func (s *Service) GetCollection(id int64) (Collection, error) { return s.getCollection(id) }

func normalizeCollectionInput(in CollectionInput) (CollectionInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return in, errors.New("collection name is required")
	}
	if utf8.RuneCountInString(in.Name) > maxCollectionName {
		return in, errors.New("collection name is too long")
	}
	var err error
	if in.Description, err = cleanText(in.Description, maxDescriptionChars); err != nil {
		return in, fmt.Errorf("description: %w", err)
	}
	in.Color = strings.TrimSpace(in.Color)
	if in.Color == "" {
		in.Color = defaultColor
	}
	if !validHexColor(in.Color) {
		return in, errors.New("collection color must be a hex color")
	}
	in.Icon = strings.TrimSpace(in.Icon)
	if in.Icon == "" {
		in.Icon = "folder"
	}
	if utf8.RuneCountInString(in.Icon) > 40 {
		return in, errors.New("collection icon name is too long")
	}
	if in.Position < 0 {
		in.Position = 0
	}
	if in.ParentID < 0 {
		in.ParentID = 0
	}
	return in, nil
}

func (s *Service) checkCollectionName(name string, parentID, excludeID int64) error {
	var existing int64
	err := s.db.DB().QueryRow(
		`SELECT id FROM bookmark_collections WHERE name = ? COLLATE NOCASE AND COALESCE(parent_id, 0) = ?`,
		name, parentID,
	).Scan(&existing)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if existing != excludeID {
		return errors.New("a collection with that name already exists in this folder")
	}
	return nil
}

func (s *Service) validateCollectionParent(collectionID, parentID int64) error {
	if parentID <= 0 {
		return nil
	}
	if collectionID > 0 && parentID == collectionID {
		return errors.New("a collection cannot be its own parent")
	}
	if _, err := s.getCollection(parentID); err != nil {
		return errors.New("parent collection not found")
	}
	// Walk up from the requested parent to make sure collectionID is not one of
	// its ancestors (which would create a cycle).
	cur := parentID
	seen := map[int64]bool{}
	for depth := 0; cur > 0 && depth < 128; depth++ {
		if cur == collectionID {
			return errors.New("cannot move a collection into one of its own subcollections")
		}
		if seen[cur] {
			return errors.New("collection hierarchy contains a cycle")
		}
		seen[cur] = true
		var next int64
		err := s.db.DB().QueryRow(`SELECT COALESCE(parent_id, 0) FROM bookmark_collections WHERE id = ?`, cur).Scan(&next)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		cur = next
	}
	if cur > 0 {
		return errors.New("collection nesting is too deep")
	}
	return nil
}

// CreateCollection creates a bookmark collection or subcollection.
func (s *Service) CreateCollection(in CollectionInput) (Collection, error) {
	in.ID = 0
	in, err := normalizeCollectionInput(in)
	if err != nil {
		return Collection{}, err
	}
	if err := s.validateCollectionParent(0, in.ParentID); err != nil {
		return Collection{}, err
	}
	if err := s.checkCollectionName(in.Name, in.ParentID, 0); err != nil {
		return Collection{}, err
	}
	now := nowRFC()
	pos := in.Position
	if pos == 0 {
		_ = s.db.DB().QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM bookmark_collections WHERE COALESCE(parent_id, 0) = ?`, in.ParentID).Scan(&pos)
	}
	res, err := s.db.DB().Exec(
		`INSERT INTO bookmark_collections(name, description, color, icon, position, parent_id, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Name, in.Description, in.Color, in.Icon, pos, nullableID(in.ParentID), now, now,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return Collection{}, errors.New("a collection with that name already exists in this folder")
		}
		return Collection{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Collection{}, err
	}
	return s.getCollection(id)
}

// UpdateCollection edits a bookmark collection, including moving it under a
// different parent collection.
func (s *Service) UpdateCollection(in CollectionInput) (Collection, error) {
	if in.ID <= 0 {
		return Collection{}, errors.New("collection is required")
	}
	cur, err := s.getCollection(in.ID)
	if err != nil {
		return Collection{}, err
	}
	in, err = normalizeCollectionInput(in)
	if err != nil {
		return Collection{}, err
	}
	if err := s.validateCollectionParent(in.ID, in.ParentID); err != nil {
		return Collection{}, err
	}
	if err := s.checkCollectionName(in.Name, in.ParentID, in.ID); err != nil {
		return Collection{}, err
	}
	pos := in.Position
	if pos == 0 {
		if cur.ParentID != in.ParentID {
			_ = s.db.DB().QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM bookmark_collections WHERE COALESCE(parent_id, 0) = ?`, in.ParentID).Scan(&pos)
		} else {
			pos = cur.Position
		}
	}
	if _, err := s.db.DB().Exec(
		`UPDATE bookmark_collections SET name = ?, description = ?, color = ?, icon = ?, position = ?, parent_id = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.Description, in.Color, in.Icon, pos, nullableID(in.ParentID), nowRFC(), in.ID,
	); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return Collection{}, errors.New("a collection with that name already exists in this folder")
		}
		return Collection{}, err
	}
	return s.getCollection(in.ID)
}

// DeleteCollection removes a collection and its nested subcollections. Any
// bookmarks inside the deleted subtree stay saved and become unfiled.
func (s *Service) DeleteCollection(id int64) error {
	if _, err := s.getCollection(id); err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.Query(`
		WITH RECURSIVE sub(id, depth) AS (
			SELECT id, 0 FROM bookmark_collections WHERE id = ?
			UNION ALL
			SELECT c.id, s.depth + 1 FROM bookmark_collections c JOIN sub s ON c.parent_id = s.id
		)
		SELECT id FROM sub ORDER BY depth DESC`, id)
	if err != nil {
		return err
	}
	subtree := []int64{}
	for rows.Next() {
		var cid int64
		if err := rows.Scan(&cid); err != nil {
			_ = rows.Close()
			return err
		}
		subtree = append(subtree, cid)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	if len(subtree) == 0 {
		return tx.Commit()
	}
	args := make([]any, 0, len(subtree))
	for _, cid := range subtree {
		args = append(args, cid)
	}
	if _, err := tx.Exec(`UPDATE bookmarks SET collection_id = NULL WHERE collection_id IN (`+placeholders(len(subtree))+`)`, args...); err != nil {
		return err
	}
	// Delete deepest children first so foreign keys stay satisfied even without
	// relying on cascade behavior.
	for _, cid := range subtree {
		if _, err := tx.Exec(`DELETE FROM bookmark_collections WHERE id = ?`, cid); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// --- Bookmarks ---

const bookmarkSelect = `SELECT b.id, b.url, b.canonical_url, b.title, b.description, b.notes_md,
	b.site_name, b.author, b.favicon_url, b.image_url, b.domain, b.content_type,
	b.reading_time_min, b.word_count, COALESCE(b.collection_id, 0), COALESCE(c.name, ''), COALESCE(c.color, ''),
	b.favorite, b.status, b.source, b.metadata_status, b.metadata_error, b.fetched_at,
	b.link_status, b.link_status_code, b.link_final_url, b.link_checked_at,
	b.opened_count, b.last_opened_at, b.created_at, b.updated_at,
	(SELECT COUNT(*) FROM bookmark_highlights h WHERE h.bookmark_id = b.id)
	FROM bookmarks b LEFT JOIN bookmark_collections c ON c.id = b.collection_id`

func scanBookmark(sc rowScanner) (Bookmark, error) {
	var b Bookmark
	var favorite int
	if err := sc.Scan(
		&b.ID, &b.URL, &b.CanonicalURL, &b.Title, &b.Description, &b.NotesMD,
		&b.SiteName, &b.Author, &b.FaviconURL, &b.ImageURL, &b.Domain, &b.ContentType,
		&b.ReadingTimeMin, &b.WordCount, &b.CollectionID, &b.CollectionName, &b.CollectionColor,
		&favorite, &b.Status, &b.Source, &b.MetadataStatus, &b.MetadataError, &b.FetchedAt,
		&b.LinkStatus, &b.LinkStatusCode, &b.LinkFinalURL, &b.LinkCheckedAt,
		&b.OpenedCount, &b.LastOpenedAt, &b.CreatedAt, &b.UpdatedAt, &b.HighlightCount,
	); err != nil {
		return Bookmark{}, err
	}
	b.Favorite = favorite != 0
	b.Tags = []string{}
	return b, nil
}

func (s *Service) hydrateBookmarkTags(out []Bookmark) error {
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

func (s *Service) getBookmark(id int64) (Bookmark, error) {
	if id <= 0 {
		return Bookmark{}, errors.New("bookmark not found")
	}
	b, err := scanBookmark(s.db.DB().QueryRow(bookmarkSelect+` WHERE b.id = ?`, id))
	if err == sql.ErrNoRows {
		return Bookmark{}, errors.New("bookmark not found")
	}
	if err != nil {
		return Bookmark{}, err
	}
	tags, err := store.EntityTags(s.db.DB(), moduleName, b.ID)
	if err != nil {
		return Bookmark{}, err
	}
	if tags != nil {
		b.Tags = tags
	}
	return b, nil
}

// GetBookmark returns a bookmark with its saved readable text, tags and highlights.
func (s *Service) GetBookmark(id int64) (BookmarkDetail, error) {
	b, err := s.getBookmark(id)
	if err != nil {
		return BookmarkDetail{}, err
	}
	var content string
	if err := s.db.DB().QueryRow(`SELECT content_text FROM bookmarks WHERE id = ?`, id).Scan(&content); err != nil {
		return BookmarkDetail{}, err
	}
	highlights, err := s.ListHighlights(id)
	if err != nil {
		return BookmarkDetail{}, err
	}
	return BookmarkDetail{Bookmark: b, ContentText: content, Highlights: highlights}, nil
}

// ListBookmarks returns bookmarks matching the filter, hydrated with tags.
func (s *Service) ListBookmarks(filter BookmarkFilter) ([]Bookmark, error) {
	q := strings.TrimSpace(filter.Search)
	if q != "" && s.ftsOn {
		out, err := s.listBookmarks(filter, true)
		if err == nil {
			return out, nil
		}
		// Fall back to LIKE if FTS5 is unavailable or a query fails.
	}
	return s.listBookmarks(filter, false)
}

func (s *Service) listBookmarks(filter BookmarkFilter, useFTS bool) ([]Bookmark, error) {
	where := []string{"1=1"}
	args := []any{}
	view := strings.ToLower(strings.TrimSpace(filter.View))
	switch view {
	case "", "all":
		where = append(where, "b.status != 'archived'")
	case "unread", "reading", "read":
		where = append(where, "b.status = ?")
		args = append(args, view)
	case "archived":
		where = append(where, "b.status = 'archived'")
	case "favorites":
		where = append(where, "b.favorite = 1 AND b.status != 'archived'")
	case "highlights":
		where = append(where, `b.status != 'archived' AND EXISTS (SELECT 1 FROM bookmark_highlights h WHERE h.bookmark_id = b.id)`)
	case "broken":
		where = append(where, `b.status != 'archived' AND b.link_status IN ('broken', 'blocked')`)
	case "pending":
		where = append(where, `b.status != 'archived' AND b.metadata_status IN ('pending', 'error')`)
	default:
		return nil, errors.New("view must be all, unread, reading, read, favorites, highlights, broken, pending or archived")
	}
	if filter.Unfiled {
		where = append(where, "b.collection_id IS NULL")
	} else if filter.CollectionID > 0 {
		if filter.IncludeSubcollections {
			where = append(where, `b.collection_id IN (
				WITH RECURSIVE sub(id) AS (
					SELECT id FROM bookmark_collections WHERE id = ?
					UNION ALL
					SELECT c.id FROM bookmark_collections c JOIN sub s ON c.parent_id = s.id
				) SELECT id FROM sub)`)
			args = append(args, filter.CollectionID)
		} else {
			where = append(where, "b.collection_id = ?")
			args = append(args, filter.CollectionID)
		}
	}
	if tag := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(filter.Tag), "#")); tag != "" {
		where = append(where, `EXISTS (SELECT 1 FROM tag_links tl JOIN tags t ON t.id = tl.tag_id
			WHERE tl.entity_module = 'bookmarks' AND tl.entity_id = b.id AND t.name = ? COLLATE NOCASE)`)
		args = append(args, tag)
	}
	if domain := strings.ToLower(strings.TrimSpace(filter.Domain)); domain != "" {
		where = append(where, "b.domain = ? COLLATE NOCASE")
		args = append(args, domain)
	}
	if ct := strings.ToLower(strings.TrimSpace(filter.ContentType)); ct != "" {
		where = append(where, "b.content_type = ?")
		args = append(args, ct)
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		if useFTS {
			fq := ftsQuery(q)
			if fq != "" {
				where = append(where, "b.id IN (SELECT rowid FROM bookmarks_fts WHERE bookmarks_fts MATCH ?)")
				args = append(args, fq)
			}
		} else {
			like := "%" + escapeLike(q) + "%"
			where = append(where, `(b.title LIKE ? ESCAPE '\' OR b.url LIKE ? ESCAPE '\' OR b.domain LIKE ? ESCAPE '\'
				OR b.description LIKE ? ESCAPE '\' OR b.site_name LIKE ? ESCAPE '\' OR b.notes_md LIKE ? ESCAPE '\'
				OR b.content_text LIKE ? ESCAPE '\')`)
			args = append(args, like, like, like, like, like, like, like)
		}
	}
	order := "b.created_at DESC, b.id DESC"
	switch strings.ToLower(strings.TrimSpace(filter.Sort)) {
	case "", "recent":
	case "oldest":
		order = "b.created_at ASC, b.id ASC"
	case "title":
		order = "b.title COLLATE NOCASE ASC, b.id DESC"
	case "domain":
		order = "b.domain COLLATE NOCASE ASC, b.title COLLATE NOCASE ASC, b.id DESC"
	case "reading_time":
		order = "b.reading_time_min DESC, b.title COLLATE NOCASE ASC, b.id DESC"
	case "last_opened":
		order = "CASE WHEN b.last_opened_at = '' THEN 1 ELSE 0 END, b.last_opened_at DESC, b.created_at DESC"
	case "most_opened":
		order = "b.opened_count DESC, b.last_opened_at DESC, b.id DESC"
	default:
		return nil, errors.New("sort must be recent, oldest, title, domain, reading_time, last_opened or most_opened")
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 500
	}
	if limit > 1000 {
		limit = 1000
	}
	query := bookmarkSelect + ` WHERE ` + strings.Join(where, " AND ") + ` ORDER BY ` + order + ` LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	out := []Bookmark{}
	for rows.Next() {
		b, err := scanBookmark(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	if err := s.hydrateBookmarkTags(out); err != nil {
		return nil, err
	}
	return out, nil
}

type normalizedBookmark struct {
	URL          string
	CanonicalURL string
	Domain       string
	Title        string
	Description  string
	NotesMD      string
	SiteName     string
	Author       string
	FaviconURL   string
	ImageURL     string
	ContentType  string
	CollectionID int64
	Favorite     bool
	Status       string
	Source       string
	Tags         []string
}

func (s *Service) normalizeBookmarkInput(in BookmarkInput, current *Bookmark) (normalizedBookmark, error) {
	cleanURL, canonical, domain, err := normalizeBookmarkURL(in.URL)
	if err != nil {
		return normalizedBookmark{}, err
	}
	var out normalizedBookmark
	out.URL = cleanURL
	out.CanonicalURL = canonical
	out.Domain = domain
	if out.Title, err = cleanText(in.Title, maxTitleChars); err != nil {
		return out, fmt.Errorf("title: %w", err)
	}
	if out.Description, err = cleanText(in.Description, maxDescriptionChars); err != nil {
		return out, fmt.Errorf("description: %w", err)
	}
	if out.NotesMD, err = cleanText(in.NotesMD, maxNotesChars); err != nil {
		return out, fmt.Errorf("notes: %w", err)
	}
	if out.SiteName, err = cleanText(in.SiteName, 200); err != nil {
		return out, fmt.Errorf("site name: %w", err)
	}
	if out.Author, err = cleanText(in.Author, 200); err != nil {
		return out, fmt.Errorf("author: %w", err)
	}
	out.FaviconURL = strings.TrimSpace(in.FaviconURL)
	out.ImageURL = strings.TrimSpace(in.ImageURL)
	if utf8.RuneCountInString(out.FaviconURL) > maxURLChars || utf8.RuneCountInString(out.ImageURL) > maxURLChars {
		return out, errors.New("image or favicon URL is too long")
	}
	out.ContentType = strings.ToLower(strings.TrimSpace(in.ContentType))
	if current != nil && (out.URL != current.URL || out.CanonicalURL != current.CanonicalURL) {
		if out.ContentType == "" || out.ContentType == current.ContentType {
			out.ContentType = deriveContentType(cleanURL, domain, "")
		}
	}
	if out.ContentType == "" {
		out.ContentType = deriveContentType(cleanURL, domain, "")
	}
	if !validContentType(out.ContentType) {
		return out, errors.New("content type must be article, video, image, document, code, social, product, audio or other")
	}
	if in.CollectionID > 0 {
		if _, err := s.getCollection(in.CollectionID); err != nil {
			return out, errors.New("collection not found")
		}
	}
	out.CollectionID = in.CollectionID
	out.Favorite = in.Favorite
	out.Status = strings.ToLower(strings.TrimSpace(in.Status))
	if out.Status == "" {
		out.Status = "unread"
	}
	if !validStatus(out.Status) {
		return out, errors.New("status must be unread, reading, read or archived")
	}
	out.Source = strings.ToLower(strings.TrimSpace(in.Source))
	if out.Source == "" {
		out.Source = "manual"
	}
	if !validSource(out.Source) {
		out.Source = "manual"
	}
	if out.Tags, err = normalizeTags(in.Tags); err != nil {
		return out, err
	}
	return out, nil
}

func (s *Service) duplicateCheck(canonical string, excludeID int64) error {
	if canonical == "" {
		return nil
	}
	var id int64
	err := s.db.DB().QueryRow(`SELECT id FROM bookmarks WHERE canonical_url = ?`, canonical).Scan(&id)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if id != excludeID {
		return ErrDuplicate
	}
	return nil
}

// CreateBookmark saves a new link bookmark.
func (s *Service) CreateBookmark(in BookmarkInput) (Bookmark, error) {
	in.ID = 0
	norm, err := s.normalizeBookmarkInput(in, nil)
	if err != nil {
		return Bookmark{}, err
	}
	if err := s.duplicateCheck(norm.CanonicalURL, 0); err != nil {
		return Bookmark{}, err
	}
	now := nowRFC()
	metaStatus := "pending"
	if norm.Title != "" && norm.Description != "" {
		metaStatus = "ok"
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Bookmark{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO bookmarks(url, canonical_url, title, description, notes_md, site_name, author,
		 favicon_url, image_url, domain, content_type, collection_id, favorite, status, source,
		 metadata_status, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		norm.URL, norm.CanonicalURL, norm.Title, norm.Description, norm.NotesMD, norm.SiteName, norm.Author,
		norm.FaviconURL, norm.ImageURL, norm.Domain, norm.ContentType, nullableID(norm.CollectionID), boolInt(norm.Favorite),
		norm.Status, norm.Source, metaStatus, now, now,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return Bookmark{}, ErrDuplicate
		}
		return Bookmark{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Bookmark{}, err
	}
	if err := store.SetEntityTags(tx, moduleName, id, norm.Tags); err != nil {
		return Bookmark{}, err
	}
	msg := "Bookmark saved"
	if norm.Title != "" {
		msg = "Bookmark saved: " + norm.Title
	}
	if err := store.LogActivity(tx, moduleName, id, "created", truncateRunes(msg, 180), "user"); err != nil {
		return Bookmark{}, err
	}
	if err := tx.Commit(); err != nil {
		return Bookmark{}, err
	}
	return s.getBookmark(id)
}

func nullableID(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

// UpdateBookmark edits the user-managed fields of a bookmark.
func (s *Service) UpdateBookmark(in BookmarkInput) (Bookmark, error) {
	if in.ID <= 0 {
		return Bookmark{}, errors.New("bookmark is required")
	}
	cur, err := s.getBookmark(in.ID)
	if err != nil {
		return Bookmark{}, err
	}
	norm, err := s.normalizeBookmarkInput(in, &cur)
	if err != nil {
		return Bookmark{}, err
	}
	if err := s.duplicateCheck(norm.CanonicalURL, in.ID); err != nil {
		return Bookmark{}, err
	}
	urlChanged := norm.URL != cur.URL || norm.CanonicalURL != cur.CanonicalURL
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Bookmark{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if urlChanged {
		if _, err := tx.Exec(
			`UPDATE bookmarks SET url = ?, canonical_url = ?, domain = ?, title = ?, description = ?, notes_md = ?,
			 site_name = ?, author = ?, favicon_url = ?, image_url = ?, content_type = ?, collection_id = ?,
			 favorite = ?, status = ?, metadata_status = 'pending', metadata_error = '', fetched_at = '',
			 content_text = '', word_count = 0, reading_time_min = 0, link_status = 'unknown', link_status_code = 0,
			 link_final_url = '', link_checked_at = '', updated_at = ? WHERE id = ?`,
			norm.URL, norm.CanonicalURL, norm.Domain, norm.Title, norm.Description, norm.NotesMD,
			norm.SiteName, norm.Author, norm.FaviconURL, norm.ImageURL, norm.ContentType, nullableID(norm.CollectionID),
			boolInt(norm.Favorite), norm.Status, now, in.ID,
		); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				return Bookmark{}, ErrDuplicate
			}
			return Bookmark{}, err
		}
	} else {
		if _, err := tx.Exec(
			`UPDATE bookmarks SET title = ?, description = ?, notes_md = ?, site_name = ?, author = ?,
			 favicon_url = ?, image_url = ?, content_type = ?, collection_id = ?, favorite = ?, status = ?,
			 updated_at = ? WHERE id = ?`,
			norm.Title, norm.Description, norm.NotesMD, norm.SiteName, norm.Author,
			norm.FaviconURL, norm.ImageURL, norm.ContentType, nullableID(norm.CollectionID), boolInt(norm.Favorite),
			norm.Status, now, in.ID,
		); err != nil {
			return Bookmark{}, err
		}
	}
	if err := store.SetEntityTags(tx, moduleName, in.ID, norm.Tags); err != nil {
		return Bookmark{}, err
	}
	if err := store.LogActivity(tx, moduleName, in.ID, "updated", "Bookmark updated", "user"); err != nil {
		return Bookmark{}, err
	}
	if err := tx.Commit(); err != nil {
		return Bookmark{}, err
	}
	return s.getBookmark(in.ID)
}

// DeleteBookmark removes a bookmark and its highlights, tags and activity.
func (s *Service) DeleteBookmark(id int64) error {
	if _, err := s.getBookmark(id); err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM bookmark_highlights WHERE bookmark_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM tag_links WHERE entity_module = 'bookmarks' AND entity_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM activity_log WHERE entity_module = 'bookmarks' AND entity_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM bookmarks WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// SetFavorite marks or unmarks a bookmark as favorite.
func (s *Service) SetFavorite(id int64, favorite bool) (Bookmark, error) {
	if _, err := s.getBookmark(id); err != nil {
		return Bookmark{}, err
	}
	if _, err := s.db.DB().Exec(`UPDATE bookmarks SET favorite = ?, updated_at = ? WHERE id = ?`, boolInt(favorite), nowRFC(), id); err != nil {
		return Bookmark{}, err
	}
	return s.getBookmark(id)
}

// SetStatus updates the reading status of a bookmark.
func (s *Service) SetStatus(id int64, status string) (Bookmark, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	if !validStatus(status) {
		return Bookmark{}, errors.New("status must be unread, reading, read or archived")
	}
	if _, err := s.getBookmark(id); err != nil {
		return Bookmark{}, err
	}
	if _, err := s.db.DB().Exec(`UPDATE bookmarks SET status = ?, updated_at = ? WHERE id = ?`, status, nowRFC(), id); err != nil {
		return Bookmark{}, err
	}
	return s.getBookmark(id)
}

// RecordOpen increments the open counter and last-opened timestamp. Opening an
// unread bookmark automatically moves it to reading.
func (s *Service) RecordOpen(id int64) (Bookmark, error) {
	cur, err := s.getBookmark(id)
	if err != nil {
		return Bookmark{}, err
	}
	status := cur.Status
	if status == "unread" {
		status = "reading"
	}
	now := nowRFC()
	if _, err := s.db.DB().Exec(
		`UPDATE bookmarks SET status = ?, opened_count = opened_count + 1, last_opened_at = ?, updated_at = ? WHERE id = ?`,
		status, now, now, id,
	); err != nil {
		return Bookmark{}, err
	}
	return s.getBookmark(id)
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func (s *Service) existingIDsTx(tx *sql.Tx, ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return []int64{}, nil
	}
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := tx.Query(`SELECT id FROM bookmarks WHERE id IN (`+placeholders(len(ids))+`)`, args...)
	if err != nil {
		return nil, err
	}
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return out, nil
}

// BulkUpdateBookmarks applies one action to several bookmarks in a transaction.
func (s *Service) BulkUpdateBookmarks(in BulkInput) (BulkResult, error) {
	res := BulkResult{}
	if len(in.IDs) == 0 {
		return res, errors.New("choose at least one bookmark")
	}
	if len(in.IDs) > 1000 {
		return res, errors.New("too many bookmarks selected (max 1000)")
	}
	action := strings.ToLower(strings.TrimSpace(in.Action))
	switch action {
	case "delete", "archive", "unarchive", "favorite", "unfavorite", "mark_read", "mark_unread", "mark_reading", "collection", "add_tag", "remove_tag":
	default:
		return res, errors.New("action must be delete, archive, unarchive, favorite, unfavorite, mark_read, mark_unread, mark_reading, collection, add_tag or remove_tag")
	}
	if action == "collection" && in.CollectionID > 0 {
		if _, err := s.getCollection(in.CollectionID); err != nil {
			return res, errors.New("collection not found")
		}
	}
	tag := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(in.Tag), "#"))
	if (action == "add_tag" || action == "remove_tag") && tag == "" {
		return res, errors.New("tag is required")
	}
	if utf8.RuneCountInString(tag) > 60 {
		return res, errors.New("tag name is too long")
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback() }()
	existing, err := s.existingIDsTx(tx, in.IDs)
	if err != nil {
		return res, err
	}
	if len(existing) == 0 {
		return res, nil
	}
	args := make([]any, 0, len(existing)+2)
	for _, id := range existing {
		args = append(args, id)
	}
	inClause := placeholders(len(existing))
	now := nowRFC()
	if action == "delete" {
		if _, err := tx.Exec(`DELETE FROM bookmark_highlights WHERE bookmark_id IN (`+inClause+`)`, args...); err != nil {
			return res, err
		}
		if _, err := tx.Exec(`DELETE FROM tag_links WHERE entity_module = 'bookmarks' AND entity_id IN (`+inClause+`)`, args...); err != nil {
			return res, err
		}
		if _, err := tx.Exec(`DELETE FROM activity_log WHERE entity_module = 'bookmarks' AND entity_id IN (`+inClause+`)`, args...); err != nil {
			return res, err
		}
		r, err := tx.Exec(`DELETE FROM bookmarks WHERE id IN (`+inClause+`)`, args...)
		if err != nil {
			return res, err
		}
		n, _ := r.RowsAffected()
		res.Deleted = int(n)
		if err := tx.Commit(); err != nil {
			return res, err
		}
		return res, nil
	}
	switch action {
	case "archive":
		_, err = tx.Exec(`UPDATE bookmarks SET status = 'archived', updated_at = ? WHERE id IN (`+inClause+`)`, append([]any{now}, args...)...)
	case "unarchive", "mark_unread":
		_, err = tx.Exec(`UPDATE bookmarks SET status = 'unread', updated_at = ? WHERE id IN (`+inClause+`)`, append([]any{now}, args...)...)
	case "mark_read":
		_, err = tx.Exec(`UPDATE bookmarks SET status = 'read', updated_at = ? WHERE id IN (`+inClause+`)`, append([]any{now}, args...)...)
	case "mark_reading":
		_, err = tx.Exec(`UPDATE bookmarks SET status = 'reading', updated_at = ? WHERE id IN (`+inClause+`)`, append([]any{now}, args...)...)
	case "favorite":
		_, err = tx.Exec(`UPDATE bookmarks SET favorite = 1, updated_at = ? WHERE id IN (`+inClause+`)`, append([]any{now}, args...)...)
	case "unfavorite":
		_, err = tx.Exec(`UPDATE bookmarks SET favorite = 0, updated_at = ? WHERE id IN (`+inClause+`)`, append([]any{now}, args...)...)
	case "collection":
		var cid any = nil
		if in.CollectionID > 0 {
			cid = in.CollectionID
		}
		_, err = tx.Exec(`UPDATE bookmarks SET collection_id = ?, updated_at = ? WHERE id IN (`+inClause+`)`, append([]any{cid, now}, args...)...)
	case "add_tag", "remove_tag":
		for _, id := range existing {
			current, err := store.EntityTags(tx, moduleName, id)
			if err != nil {
				return res, err
			}
			next := make([]string, 0, len(current)+1)
			found := false
			for _, t := range current {
				if strings.EqualFold(t, tag) {
					found = true
					if action == "remove_tag" {
						continue
					}
				}
				next = append(next, t)
			}
			if action == "add_tag" && !found {
				next = append(next, tag)
			}
			if err := store.SetEntityTags(tx, moduleName, id, next); err != nil {
				return res, err
			}
		}
		if _, err := tx.Exec(`UPDATE bookmarks SET updated_at = ? WHERE id IN (`+inClause+`)`, append([]any{now}, args...)...); err != nil {
			return res, err
		}
	}
	if err != nil {
		return res, err
	}
	res.Updated = len(existing)
	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}

// --- Highlights ---

// ListHighlights returns highlights for a bookmark.
func (s *Service) ListHighlights(bookmarkID int64) ([]Highlight, error) {
	rows, err := s.db.DB().Query(
		`SELECT id, bookmark_id, quote, note, color, position, created_at, updated_at
		 FROM bookmark_highlights WHERE bookmark_id = ? ORDER BY position, id`, bookmarkID)
	if err != nil {
		return nil, err
	}
	out := []Highlight{}
	for rows.Next() {
		var h Highlight
		if err := rows.Scan(&h.ID, &h.BookmarkID, &h.Quote, &h.Note, &h.Color, &h.Position, &h.CreatedAt, &h.UpdatedAt); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, h)
	}
	err = rows.Err()
	_ = rows.Close()
	return out, err
}

func (s *Service) getHighlight(id int64) (Highlight, error) {
	var h Highlight
	err := s.db.DB().QueryRow(
		`SELECT id, bookmark_id, quote, note, color, position, created_at, updated_at
		 FROM bookmark_highlights WHERE id = ?`, id).
		Scan(&h.ID, &h.BookmarkID, &h.Quote, &h.Note, &h.Color, &h.Position, &h.CreatedAt, &h.UpdatedAt)
	if err == sql.ErrNoRows {
		return Highlight{}, errors.New("highlight not found")
	}
	return h, err
}

// GetHighlight returns one highlight.
func (s *Service) GetHighlight(id int64) (Highlight, error) { return s.getHighlight(id) }

func normalizeHighlightInput(in HighlightInput) (HighlightInput, error) {
	in.Quote = strings.TrimSpace(in.Quote)
	if in.Quote == "" {
		return in, errors.New("highlight quote is required")
	}
	var err error
	if in.Quote, err = cleanText(in.Quote, maxHighlightChars); err != nil {
		return in, fmt.Errorf("quote: %w", err)
	}
	if in.Note, err = cleanText(in.Note, maxHighlightChars); err != nil {
		return in, fmt.Errorf("highlight note: %w", err)
	}
	in.Color = strings.TrimSpace(in.Color)
	if in.Color == "" {
		in.Color = defaultHighlight
	}
	if !validHexColor(in.Color) {
		return in, errors.New("highlight color must be a hex color")
	}
	if in.Position < 0 {
		in.Position = 0
	}
	return in, nil
}

// AddHighlight saves a quote/annotation on a bookmark.
func (s *Service) AddHighlight(in HighlightInput) (Highlight, error) {
	if in.BookmarkID <= 0 {
		return Highlight{}, errors.New("bookmark is required")
	}
	if _, err := s.getBookmark(in.BookmarkID); err != nil {
		return Highlight{}, err
	}
	in.ID = 0
	in, err := normalizeHighlightInput(in)
	if err != nil {
		return Highlight{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Highlight{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if in.Position == 0 {
		_ = tx.QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM bookmark_highlights WHERE bookmark_id = ?`, in.BookmarkID).Scan(&in.Position)
	}
	res, err := tx.Exec(
		`INSERT INTO bookmark_highlights(bookmark_id, quote, note, color, position, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?)`,
		in.BookmarkID, in.Quote, in.Note, in.Color, in.Position, now, now,
	)
	if err != nil {
		return Highlight{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Highlight{}, err
	}
	if err := store.LogActivity(tx, moduleName, in.BookmarkID, "highlight_added", "Highlight added", "user"); err != nil {
		return Highlight{}, err
	}
	if err := tx.Commit(); err != nil {
		return Highlight{}, err
	}
	return s.getHighlight(id)
}

// UpdateHighlight edits a highlight's quote, note, color or position.
func (s *Service) UpdateHighlight(in HighlightInput) (Highlight, error) {
	if in.ID <= 0 {
		return Highlight{}, errors.New("highlight is required")
	}
	cur, err := s.getHighlight(in.ID)
	if err != nil {
		return Highlight{}, err
	}
	if in.BookmarkID <= 0 {
		in.BookmarkID = cur.BookmarkID
	}
	if in.BookmarkID != cur.BookmarkID {
		return Highlight{}, errors.New("a highlight cannot move to another bookmark")
	}
	in, err = normalizeHighlightInput(in)
	if err != nil {
		return Highlight{}, err
	}
	if in.Position <= 0 {
		in.Position = cur.Position
	}
	if _, err := s.db.DB().Exec(
		`UPDATE bookmark_highlights SET quote = ?, note = ?, color = ?, position = ?, updated_at = ? WHERE id = ?`,
		in.Quote, in.Note, in.Color, in.Position, nowRFC(), in.ID,
	); err != nil {
		return Highlight{}, err
	}
	return s.getHighlight(in.ID)
}

// DeleteHighlight removes a highlight.
func (s *Service) DeleteHighlight(id int64) error {
	if _, err := s.getHighlight(id); err != nil {
		return err
	}
	_, err := s.db.DB().Exec(`DELETE FROM bookmark_highlights WHERE id = ?`, id)
	return err
}

// --- Summary / facets ---

// Summary computes dashboard counts and sidebar facets.
func (s *Service) Summary() (Summary, error) {
	out := Summary{
		Domains:      []DomainCount{},
		Tags:         []TagCount{},
		ContentTypes: []TypeCount{},
	}
	err := s.db.DB().QueryRow(`
		SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN status = 'unread' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'reading' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'read' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'archived' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN favorite = 1 AND status != 'archived' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN link_status = 'broken' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN link_status = 'redirect' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN link_status = 'blocked' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN metadata_status IN ('pending', 'error') AND status != 'archived' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status != 'archived' THEN reading_time_min ELSE 0 END), 0)
		FROM bookmarks`).
		Scan(&out.Total, &out.Unread, &out.Reading, &out.Read, &out.Archived, &out.Favorites,
			&out.Broken, &out.Redirects, &out.Blocked, &out.MetadataPending, &out.TotalReadingMin)
	if err != nil {
		return Summary{}, err
	}
	if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM bookmark_collections`).Scan(&out.Collections); err != nil {
		return Summary{}, err
	}
	if err := s.db.DB().QueryRow(
		`SELECT COUNT(*) FROM bookmark_highlights h JOIN bookmarks b ON b.id = h.bookmark_id WHERE b.status != 'archived'`,
	).Scan(&out.Highlights); err != nil {
		return Summary{}, err
	}
	now := time.Now()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	weekday := (int(dayStart.Weekday()) + 6) % 7 // Monday start
	weekStart := dayStart.AddDate(0, 0, -weekday)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	for _, pair := range []struct {
		threshold string
		dst       *int
	}{
		{dayStart.UTC().Format(time.RFC3339), &out.AddedToday},
		{weekStart.UTC().Format(time.RFC3339), &out.AddedWeek},
		{monthStart.UTC().Format(time.RFC3339), &out.AddedMonth},
	} {
		if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM bookmarks WHERE created_at >= ?`, pair.threshold).Scan(pair.dst); err != nil {
			return Summary{}, err
		}
	}

	rows, err := s.db.DB().Query(`SELECT CASE WHEN domain = '' THEN 'unknown' ELSE domain END AS d, COUNT(*)
		FROM bookmarks WHERE status != 'archived' GROUP BY d ORDER BY COUNT(*) DESC, d LIMIT 100`)
	if err != nil {
		return Summary{}, err
	}
	for rows.Next() {
		var d DomainCount
		if err := rows.Scan(&d.Domain, &d.Count); err != nil {
			_ = rows.Close()
			return Summary{}, err
		}
		out.Domains = append(out.Domains, d)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return Summary{}, err
	}
	_ = rows.Close()

	rows, err = s.db.DB().Query(`SELECT t.name, COUNT(DISTINCT tl.entity_id)
		FROM tags t JOIN tag_links tl ON tl.tag_id = t.id
		JOIN bookmarks b ON b.id = tl.entity_id AND b.status != 'archived'
		WHERE tl.entity_module = 'bookmarks'
		GROUP BY t.id ORDER BY t.name COLLATE NOCASE LIMIT 200`)
	if err != nil {
		return Summary{}, err
	}
	for rows.Next() {
		var t TagCount
		if err := rows.Scan(&t.Name, &t.Count); err != nil {
			_ = rows.Close()
			return Summary{}, err
		}
		out.Tags = append(out.Tags, t)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return Summary{}, err
	}
	_ = rows.Close()

	rows, err = s.db.DB().Query(`SELECT content_type, COUNT(*) FROM bookmarks WHERE status != 'archived'
		GROUP BY content_type ORDER BY COUNT(*) DESC, content_type`)
	if err != nil {
		return Summary{}, err
	}
	for rows.Next() {
		var tc TypeCount
		if err := rows.Scan(&tc.Type, &tc.Count); err != nil {
			_ = rows.Close()
			return Summary{}, err
		}
		out.ContentTypes = append(out.ContentTypes, tc)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return Summary{}, err
	}
	_ = rows.Close()
	sort.SliceStable(out.Tags, func(i, j int) bool { return strings.ToLower(out.Tags[i].Name) < strings.ToLower(out.Tags[j].Name) })
	return out, nil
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
