package journal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"persona/internal/store"
)

const (
	dateLayout  = "2006-01-02"
	maxTitleLen = 200
	maxFieldLen = 4000
	maxBodyLen  = 100000
	maxTags     = 30
	maxTagLen   = 60
	moduleName  = "journal"
)

// ErrNotFound is returned when a journal entry does not exist.
var ErrNotFound = errors.New("journal entry not found")

// Service owns journal entries, validation, search, stats and tags.
type Service struct {
	db *store.Store

	dataDir         string
	fetchAttachment func(int64) error

	mu       sync.Mutex
	cancel   context.CancelFunc
	reminder func(Reminder)
}

// NewService creates a journal service over the shared store.
func NewService(st *store.Store) *Service {
	return &Service{db: st}
}

const entrySelect = `SELECT id, entry_date, title, mood, energy, gratitude, highlights, challenges, reflection_md, created_at, updated_at
	FROM journal_entries`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEntry(sc rowScanner) (Entry, error) {
	var e Entry
	if err := sc.Scan(
		&e.ID, &e.Date, &e.Title, &e.Mood, &e.Energy,
		&e.Gratitude, &e.Highlights, &e.Challenges, &e.ReflectionMD,
		&e.CreatedAt, &e.UpdatedAt,
	); err != nil {
		return Entry{}, err
	}
	e.Tags = []string{}
	e.Attachments = []Attachment{}
	e.Excerpt = excerpt(e)
	e.WordCount = wordCount(e)
	return e, nil
}

func (s *Service) fillTags(e *Entry) error {
	if e.ID <= 0 {
		e.Tags = []string{}
		return nil
	}
	tags, err := store.EntityTags(s.db.DB(), moduleName, e.ID)
	if err != nil {
		return err
	}
	if tags == nil {
		tags = []string{}
	}
	e.Tags = tags
	return nil
}

func (s *Service) getRow(id int64) (Entry, error) {
	if id <= 0 {
		return Entry{}, ErrNotFound
	}
	e, err := scanEntry(s.db.DB().QueryRow(entrySelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return Entry{}, ErrNotFound
	}
	if err != nil {
		return Entry{}, err
	}
	if err := s.fillTags(&e); err != nil {
		return Entry{}, err
	}
	if err := s.fillAttachments(&e); err != nil {
		return Entry{}, err
	}
	return e, nil
}

// GetEntry returns one entry by id.
func (s *Service) GetEntry(id int64) (Entry, error) {
	return s.getRow(id)
}

// GetEntryByDate returns the entry for one YYYY-MM-DD date or an error when
// the day has not been written yet.
func (s *Service) GetEntryByDate(date string) (Entry, error) {
	date = strings.TrimSpace(date)
	if date == "" {
		date = time.Now().Format(dateLayout)
	}
	if err := validateDate(date); err != nil {
		return Entry{}, err
	}
	var id int64
	err := s.db.DB().QueryRow(`SELECT id FROM journal_entries WHERE entry_date = ?`, date).Scan(&id)
	if err == sql.ErrNoRows {
		return Entry{}, ErrNotFound
	}
	if err != nil {
		return Entry{}, err
	}
	return s.getRow(id)
}

// ListEntries returns entries newest first with optional range, search, tag
// and mood filters.
func (s *Service) ListEntries(filter EntryFilter) ([]Entry, error) {
	where := []string{"1 = 1"}
	args := []any{}
	if from := strings.TrimSpace(filter.From); from != "" {
		if err := validateDate(from); err != nil {
			return nil, fmt.Errorf("from: %w", err)
		}
		where = append(where, "entry_date >= ?")
		args = append(args, from)
	}
	if to := strings.TrimSpace(filter.To); to != "" {
		if err := validateDate(to); err != nil {
			return nil, fmt.Errorf("to: %w", err)
		}
		where = append(where, "entry_date <= ?")
		args = append(args, to)
	}
	if filter.Mood > 0 {
		if filter.Mood > 5 {
			return nil, errors.New("mood must be between 1 and 5")
		}
		where = append(where, "mood = ?")
		args = append(args, filter.Mood)
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		like := "%" + escapeLike(search) + "%"
		where = append(where, `(title LIKE ? ESCAPE '\' OR gratitude LIKE ? ESCAPE '\' OR highlights LIKE ? ESCAPE '\'
			OR challenges LIKE ? ESCAPE '\' OR reflection_md LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like, like, like)
	}
	if tag := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(filter.Tag), "#")); tag != "" {
		where = append(where, `EXISTS (SELECT 1 FROM tag_links tl JOIN tags t ON t.id = tl.tag_id
			WHERE tl.entity_module = 'journal' AND tl.entity_id = journal_entries.id AND t.name = ? COLLATE NOCASE)`)
		args = append(args, tag)
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	query := entrySelect + ` WHERE ` + strings.Join(where, " AND ") + ` ORDER BY entry_date DESC, id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	out := []Entry{}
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
	// Single-connection store: hydrate only the tags and audio memo metadata
	// of the returned entries, after closing the result set.
	ids := make([]int64, 0, len(out))
	for i := range out {
		ids = append(ids, out[i].ID)
	}
	tagMap, err := store.EntityTagsForIDs(s.db.DB(), moduleName, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if tags := tagMap[out[i].ID]; len(tags) > 0 {
			out[i].Tags = tags
		}
	}
	attMap, err := s.attachmentsForEntries(s.optionalAttachmentDir(), ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if atts := attMap[out[i].ID]; len(atts) > 0 {
			out[i].Attachments = atts
		}
	}
	return out, nil
}

// SaveEntry creates or updates the entry for its date. With ID zero an existing
// entry on the same date is updated instead of returning a duplicate error.
func (s *Service) SaveEntry(in EntryInput) (Entry, error) {
	in, err := normalizeInput(in)
	if err != nil {
		return Entry{}, err
	}
	if strings.TrimSpace(in.Date) == "" {
		in.Date = time.Now().Format(dateLayout)
	}
	if err := validateDate(in.Date); err != nil {
		return Entry{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Entry{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var id int64
	var existingDate string
	if in.ID > 0 {
		err = tx.QueryRow(`SELECT entry_date FROM journal_entries WHERE id = ?`, in.ID).Scan(&existingDate)
		if err == sql.ErrNoRows {
			return Entry{}, ErrNotFound
		}
		if err != nil {
			return Entry{}, err
		}
		if existingDate != in.Date {
			var other int64
			err = tx.QueryRow(`SELECT id FROM journal_entries WHERE entry_date = ? AND id != ?`, in.Date, in.ID).Scan(&other)
			if err == nil {
				return Entry{}, errors.New("a journal entry already exists for that date")
			}
			if err != sql.ErrNoRows {
				return Entry{}, err
			}
		}
		id = in.ID
		if _, err := tx.Exec(
			`UPDATE journal_entries SET entry_date = ?, title = ?, mood = ?, energy = ?, gratitude = ?, highlights = ?,
			 challenges = ?, reflection_md = ?, updated_at = ? WHERE id = ?`,
			in.Date, in.Title, in.Mood, in.Energy, in.Gratitude, in.Highlights, in.Challenges, in.ReflectionMD, now, id,
		); err != nil {
			return Entry{}, err
		}
	} else {
		// Upsert by date to keep one entry per day.
		err = tx.QueryRow(`SELECT id FROM journal_entries WHERE entry_date = ?`, in.Date).Scan(&id)
		if err == sql.ErrNoRows {
			res, execErr := tx.Exec(
				`INSERT INTO journal_entries(entry_date, title, mood, energy, gratitude, highlights, challenges, reflection_md, created_at, updated_at)
				 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				in.Date, in.Title, in.Mood, in.Energy, in.Gratitude, in.Highlights, in.Challenges, in.ReflectionMD, now, now,
			)
			if execErr != nil {
				return Entry{}, execErr
			}
			id, execErr = res.LastInsertId()
			if execErr != nil {
				return Entry{}, execErr
			}
		} else if err != nil {
			return Entry{}, err
		} else {
			if _, err := tx.Exec(
				`UPDATE journal_entries SET title = ?, mood = ?, energy = ?, gratitude = ?, highlights = ?,
				 challenges = ?, reflection_md = ?, updated_at = ? WHERE id = ?`,
				in.Title, in.Mood, in.Energy, in.Gratitude, in.Highlights, in.Challenges, in.ReflectionMD, now, id,
			); err != nil {
				return Entry{}, err
			}
		}
	}
	if err := store.SetEntityTags(tx, moduleName, id, in.Tags); err != nil {
		return Entry{}, err
	}
	if err := store.LogActivity(tx, moduleName, id, "saved", fmt.Sprintf("Journal entry saved for %s", in.Date), "user"); err != nil {
		return Entry{}, err
	}
	if err := tx.Commit(); err != nil {
		return Entry{}, err
	}
	return s.getRow(id)
}

// DeleteEntry removes an entry and its tags and activity rows.
func (s *Service) DeleteEntry(id int64) error {
	if err := s.entryExists(id); err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM tag_links WHERE entity_module = 'journal' AND entity_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM activity_log WHERE entity_module = 'journal' AND entity_id = ?`, id); err != nil {
		return err
	}
	files, err := s.attachmentFilesForEntryTx(tx, id)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM attachments WHERE owner_module = ? AND owner_id = ?`, attachmentOwner, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM journal_entries WHERE id = ?`, id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for _, f := range files {
		_ = os.Remove(f)
	}
	return nil
}

// Summary computes streak, averages and mood counts. day is the local date
// used as "today"; empty means the machine's local date.
func (s *Service) Summary(day string) (Summary, error) {
	day = strings.TrimSpace(day)
	if day == "" {
		day = time.Now().Format(dateLayout)
	}
	if err := validateDate(day); err != nil {
		return Summary{}, err
	}
	base, err := time.ParseInLocation(dateLayout, day, time.Local)
	if err != nil {
		return Summary{}, err
	}
	rows, err := s.db.DB().Query(`SELECT entry_date FROM journal_entries ORDER BY entry_date`)
	if err != nil {
		return Summary{}, err
	}
	dates := []string{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			_ = rows.Close()
			return Summary{}, err
		}
		dates = append(dates, d)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return Summary{}, err
	}
	_ = rows.Close()

	out := Summary{Total: len(dates), MoodCounts: make([]MoodCount, 0, 5)}
	if len(dates) == 0 {
		return out, nil
	}
	byDate := map[string]bool{}
	for _, d := range dates {
		byDate[d] = true
	}

	// Current streak: count back from today, or from yesterday when today is
	// still unwritten (an open day should not break a streak).
	start := base
	if !byDate[start.Format(dateLayout)] {
		start = base.AddDate(0, 0, -1)
	}
	for d := start; byDate[d.Format(dateLayout)]; d = d.AddDate(0, 0, -1) {
		out.CurrentStreak++
	}

	// Best streak across all dates.
	best := 0
	run := 0
	var prev time.Time
	for _, raw := range dates {
		d, err := time.ParseInLocation(dateLayout, raw, time.Local)
		if err != nil {
			continue
		}
		if !prev.IsZero() && sameDay(prev.AddDate(0, 0, 1), d) {
			run++
		} else {
			run = 1
		}
		if run > best {
			best = run
		}
		prev = d
	}
	out.BestStreak = best

	monthPrefix := base.Format("2006-01")
	for _, d := range dates {
		if strings.HasPrefix(d, monthPrefix) {
			out.WrittenThisMonth++
		}
		if d == day {
			out.TodayWritten = true
		}
	}
	// Days in the current month up to today.
	out.DaysThisMonth = base.Day()

	var avgMood, avgEnergy sql.NullFloat64
	if err := s.db.DB().QueryRow(`SELECT AVG(mood) FROM journal_entries WHERE mood > 0`).Scan(&avgMood); err != nil {
		return Summary{}, err
	}
	if err := s.db.DB().QueryRow(`SELECT AVG(energy) FROM journal_entries WHERE energy > 0`).Scan(&avgEnergy); err != nil {
		return Summary{}, err
	}
	out.AverageMood = round1(avgMood.Float64)
	out.AverageEnergy = round1(avgEnergy.Float64)

	rows, err = s.db.DB().Query(`SELECT mood, COUNT(*) FROM journal_entries WHERE mood > 0 GROUP BY mood ORDER BY mood`)
	if err != nil {
		return Summary{}, err
	}
	for rows.Next() {
		var mc MoodCount
		if err := rows.Scan(&mc.Mood, &mc.Count); err != nil {
			_ = rows.Close()
			return Summary{}, err
		}
		out.MoodCounts = append(out.MoodCounts, mc)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return Summary{}, err
	}
	_ = rows.Close()
	return out, nil
}

func normalizeInput(in EntryInput) (EntryInput, error) {
	in.Date = strings.TrimSpace(in.Date)
	in.Title = strings.TrimSpace(in.Title)
	in.Gratitude = strings.TrimSpace(in.Gratitude)
	in.Highlights = strings.TrimSpace(in.Highlights)
	in.Challenges = strings.TrimSpace(in.Challenges)
	in.ReflectionMD = strings.TrimSpace(in.ReflectionMD)
	if utf8.RuneCountInString(in.Title) > maxTitleLen {
		return in, errors.New("title is too long")
	}
	for _, pair := range []struct {
		name string
		val  string
		max  int
	}{
		{"gratitude", in.Gratitude, maxFieldLen},
		{"highlights", in.Highlights, maxFieldLen},
		{"challenges", in.Challenges, maxFieldLen},
		{"reflection", in.ReflectionMD, maxBodyLen},
	} {
		if utf8.RuneCountInString(pair.val) > pair.max {
			return in, fmt.Errorf("%s is too long", pair.name)
		}
	}
	if in.Mood < 0 || in.Mood > 5 {
		return in, errors.New("mood must be between 1 and 5")
	}
	if in.Energy < 0 || in.Energy > 5 {
		return in, errors.New("energy must be between 1 and 5")
	}
	if in.ID < 0 {
		in.ID = 0
	}
	seen := map[string]bool{}
	tags := make([]string, 0, len(in.Tags))
	for _, raw := range in.Tags {
		t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "#"))
		if t == "" {
			continue
		}
		if utf8.RuneCountInString(t) > maxTagLen {
			return in, errors.New("tag name is too long")
		}
		key := strings.ToLower(t)
		if seen[key] {
			continue
		}
		seen[key] = true
		tags = append(tags, t)
		if len(tags) > maxTags {
			return in, errors.New("too many tags")
		}
	}
	in.Tags = tags
	if in.Title == "" && in.Gratitude == "" && in.Highlights == "" && in.Challenges == "" && in.ReflectionMD == "" && in.Mood == 0 && in.Energy == 0 {
		return in, errors.New("write a reflection, highlight or mood before saving")
	}
	return in, nil
}

func validateDate(date string) error {
	if _, err := time.Parse(dateLayout, date); err != nil {
		return errors.New("date must use YYYY-MM-DD")
	}
	return nil
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}

func wordCount(e Entry) int {
	text := strings.Join([]string{e.Title, e.Gratitude, e.Highlights, e.Challenges, e.ReflectionMD}, " ")
	return len(strings.Fields(text))
}

func excerpt(e Entry) string {
	for _, s := range []string{e.Highlights, e.Gratitude, e.Challenges, e.ReflectionMD} {
		line := strings.Join(strings.Fields(s), " ")
		if line == "" {
			continue
		}
		runes := []rune(line)
		if len(runes) > 150 {
			return string(runes[:150]) + "…"
		}
		return line
	}
	return ""
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
