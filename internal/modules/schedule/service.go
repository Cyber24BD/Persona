package schedule

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"persona/internal/secrets"
	"persona/internal/store"
)

const (
	dateLayout        = "2006-01-02"
	defaultBookColor  = "#0f7a7a"
	defaultRefreshMin = 60
	minRefreshMin     = 5
	maxRefreshMin     = 10080
	maxEventTitle     = 300
	maxEventDesc      = 20000
	maxEventLocation  = 300
	maxEventCategory  = 60
	maxReminderMin    = 43200 // 30 days
	defaultCategory   = "General"
)

var allowedLinkModules = map[string]bool{
	"projects": true,
	"todos":    true,
	"notes":    true,
	"skills":   true,
	"business": true,
}

// Service owns calendar books, events, recurrence, reminders and ICS feeds.
type Service struct {
	db    *store.Store
	links LinkDirectory

	secretMu sync.RWMutex
	secrets  *secrets.Store

	mu       sync.Mutex
	cancel   context.CancelFunc
	reminder func(Reminder)

	syncMu sync.Mutex

	oauthMu      sync.Mutex
	oauthServer  *http.Server
	oauthPending bool
	oauthError   string
}

// NewService builds the schedule service.
func NewService(st *store.Store) *Service {
	return &Service{db: st}
}

// SetSecretStore wires the shared secure store for OAuth tokens and CalDAV
// passwords. Secrets are never written to the database.
func (s *Service) SetSecretStore(sec *secrets.Store) {
	s.secretMu.Lock()
	s.secrets = sec
	s.secretMu.Unlock()
}

func (s *Service) secretStore() *secrets.Store {
	s.secretMu.RLock()
	defer s.secretMu.RUnlock()
	return s.secrets
}

// SetLinkDirectory wires optional label lookup for event links.
func (s *Service) SetLinkDirectory(d LinkDirectory) {
	s.mu.Lock()
	s.links = d
	s.mu.Unlock()
}

// SetReminderHook sets the function called when an event reminder is due.
func (s *Service) SetReminderHook(fn func(Reminder)) {
	s.mu.Lock()
	s.reminder = fn
	s.mu.Unlock()
}

func (s *Service) reminderHook() func(Reminder) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reminder
}

func (s *Service) linkDirectory() LinkDirectory {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.links
}

func nowRFC() string { return time.Now().UTC().Format(time.RFC3339) }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func validHexColor(c string) bool {
	if !strings.HasPrefix(c, "#") {
		return false
	}
	rest := c[1:]
	if len(rest) != 3 && len(rest) != 6 {
		return false
	}
	for _, r := range rest {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func normalizeBookFields(name, color string) (string, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", errors.New("calendar name is required")
	}
	if utf8.RuneCountInString(name) > 200 {
		return "", "", errors.New("calendar name is too long")
	}
	color = strings.TrimSpace(color)
	if color == "" {
		color = defaultBookColor
	}
	if !validHexColor(color) {
		return "", "", errors.New("color must be a hex color")
	}
	return name, color, nil
}

func normalizeRefreshMinutes(n int) (int, error) {
	if n == 0 {
		return defaultRefreshMin, nil
	}
	if n < minRefreshMin || n > maxRefreshMin {
		return 0, fmt.Errorf("refresh interval must be between %d and %d minutes", minRefreshMin, maxRefreshMin)
	}
	return n, nil
}

// --- Date helpers ---

// parseLocalDateTime parses RFC 3339 or a local date-time without zone.
func parseLocalDateTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, errors.New("date and time are required")
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.UTC(), nil
	}
	for _, layout := range []string{
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
	} {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, errors.New("date and time must be valid")
}

func extractLocalDay(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, errors.New("date is required")
	}
	if len(raw) == 10 {
		if t, err := time.ParseInLocation(dateLayout, raw, time.Local); err == nil {
			return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local), nil
		}
	}
	t, err := parseLocalDateTime(raw)
	if err != nil {
		return time.Time{}, err
	}
	l := t.In(time.Local)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.Local), nil
}

func normalizeEventTimes(allDay bool, startRaw, endRaw string) (time.Time, time.Time, error) {
	startRaw = strings.TrimSpace(startRaw)
	endRaw = strings.TrimSpace(endRaw)
	if startRaw == "" {
		return time.Time{}, time.Time{}, errors.New("start date and time are required")
	}
	if allDay {
		startDay, err := extractLocalDay(startRaw)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("start date: %w", err)
		}
		endDay := startDay
		if endRaw != "" {
			endDay, err = extractLocalDay(endRaw)
			if err != nil {
				return time.Time{}, time.Time{}, fmt.Errorf("end date: %w", err)
			}
		}
		if endDay.Before(startDay) {
			return time.Time{}, time.Time{}, errors.New("end date cannot be before start date")
		}
		startLocal := time.Date(startDay.Year(), startDay.Month(), startDay.Day(), 0, 0, 0, 0, time.Local)
		endLocal := time.Date(endDay.Year(), endDay.Month(), endDay.Day()+1, 0, 0, 0, 0, time.Local)
		return startLocal.UTC(), endLocal.UTC(), nil
	}
	start, err := parseLocalDateTime(startRaw)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("start: %w", err)
	}
	end := start.Add(time.Hour)
	if endRaw != "" {
		end, err = parseLocalDateTime(endRaw)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("end: %w", err)
		}
	}
	if !end.After(start) {
		return time.Time{}, time.Time{}, errors.New("end must be after start")
	}
	return start.UTC(), end.UTC(), nil
}

// --- Reminder helpers ---

func normalizeReminderMinutes(in []int) ([]int, error) {
	seen := map[int]bool{}
	out := []int{}
	for _, m := range in {
		if m < 0 || m > maxReminderMin {
			return nil, errors.New("reminder minutes must be between 0 and 43200")
		}
		if seen[m] {
			continue
		}
		seen[m] = true
		out = append(out, m)
	}
	sort.Ints(out)
	return out, nil
}

func encodeReminders(list []int) string {
	if len(list) == 0 {
		return "[]"
	}
	b, err := json.Marshal(list)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func decodeReminders(raw string) []int {
	out := []int{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []int{}
	}
	if out == nil {
		out = []int{}
	}
	sort.Ints(out)
	return out
}

// --- Book queries ---

const bookSelect = `SELECT b.id, b.name, b.color, b.visible, b.kind, b.created_at, b.updated_at,
	(SELECT COUNT(*) FROM events e WHERE e.book_id = b.id),
	s.id, s.book_id, s.url, s.refresh_minutes, s.etag, s.last_synced_at, s.last_error, s.created_at, s.updated_at,
	(SELECT COALESCE(a.id, 0) FROM calendar_accounts a WHERE a.book_id = b.id)
	FROM calendar_books b LEFT JOIN ics_subscriptions s ON s.book_id = b.id`

func scanBook(scanner interface{ Scan(dest ...any) error }) (CalendarBook, error) {
	var b CalendarBook
	var visible int
	var subID, subBookID, subRefresh sql.NullInt64
	var subURL, subETag, subLastSynced, subLastError, subCreated, subUpdated sql.NullString
	var accountID sql.NullInt64
	if err := scanner.Scan(
		&b.ID, &b.Name, &b.Color, &visible, &b.Kind, &b.CreatedAt, &b.UpdatedAt, &b.EventCount,
		&subID, &subBookID, &subURL, &subRefresh, &subETag, &subLastSynced, &subLastError, &subCreated, &subUpdated,
		&accountID,
	); err != nil {
		return CalendarBook{}, err
	}
	b.Visible = visible != 0
	if accountID.Valid {
		b.AccountID = accountID.Int64
	}
	if subID.Valid {
		b.Subscription = &ICSSubscription{
			ID:             subID.Int64,
			BookID:         subBookID.Int64,
			URL:            subURL.String,
			RefreshMinutes: int(subRefresh.Int64),
			ETag:           subETag.String,
			LastSyncedAt:   subLastSynced.String,
			LastError:      subLastError.String,
			CreatedAt:      subCreated.String,
			UpdatedAt:      subUpdated.String,
		}
	}
	return b, nil
}

func (s *Service) getBook(id int64) (CalendarBook, error) {
	b, err := scanBook(s.db.DB().QueryRow(bookSelect+` WHERE b.id = ?`, id))
	if err == sql.ErrNoRows {
		return CalendarBook{}, errors.New("calendar book not found")
	}
	if err != nil {
		return CalendarBook{}, err
	}
	return b, nil
}

func (s *Service) bookKind(id int64) (string, error) {
	var kind string
	err := s.db.DB().QueryRow(`SELECT kind FROM calendar_books WHERE id = ?`, id).Scan(&kind)
	if err == sql.ErrNoRows {
		return "", errors.New("calendar book not found")
	}
	if err != nil {
		return "", err
	}
	return kind, nil
}

// ListCalendarBooks returns local books and ICS subscriptions.
func (s *Service) ListCalendarBooks() ([]CalendarBook, error) {
	rows, err := s.db.DB().Query(bookSelect + ` ORDER BY b.id`)
	if err != nil {
		return nil, err
	}
	out := []CalendarBook{}
	for rows.Next() {
		b, err := scanBook(rows)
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
	return out, nil
}

// CreateCalendarBook creates a local calendar book.
func (s *Service) CreateCalendarBook(in BookInput) (CalendarBook, error) {
	name, color, err := normalizeBookFields(in.Name, in.Color)
	if err != nil {
		return CalendarBook{}, err
	}
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO calendar_books(name, color, visible, kind, created_at, updated_at) VALUES(?, ?, ?, 'local', ?, ?)`,
		name, color, boolInt(in.Visible), now, now,
	)
	if err != nil {
		return CalendarBook{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return CalendarBook{}, err
	}
	return s.getBook(id)
}

// UpdateCalendarBook edits a book's name, color and visibility. Kind is fixed.
func (s *Service) UpdateCalendarBook(in BookInput) (CalendarBook, error) {
	if in.ID <= 0 {
		return CalendarBook{}, errors.New("calendar book id is required")
	}
	if _, err := s.bookKind(in.ID); err != nil {
		return CalendarBook{}, err
	}
	name, color, err := normalizeBookFields(in.Name, in.Color)
	if err != nil {
		return CalendarBook{}, err
	}
	if _, err := s.db.DB().Exec(
		`UPDATE calendar_books SET name = ?, color = ?, visible = ?, updated_at = ? WHERE id = ?`,
		name, color, boolInt(in.Visible), nowRFC(), in.ID,
	); err != nil {
		return CalendarBook{}, err
	}
	return s.getBook(in.ID)
}

// DeleteCalendarBook removes a book with its events and ICS subscription.
func (s *Service) DeleteCalendarBook(id int64) error {
	if id <= 0 {
		return errors.New("calendar book id is required")
	}
	if _, err := s.bookKind(id); err != nil {
		return err
	}
	// Remove any per-account CalDAV password before the account row cascades.
	var accountID int64
	if err := s.db.DB().QueryRow(`SELECT id FROM calendar_accounts WHERE book_id = ?`, id).Scan(&accountID); err == nil && accountID > 0 {
		if sec := s.secretStore(); sec != nil {
			_ = sec.Delete(calendarPasswordSecret(accountID))
		}
	}
	_, err := s.db.DB().Exec(`DELETE FROM calendar_books WHERE id = ?`, id)
	return err
}

// --- ICS subscription management ---

// AddICSSubscription creates a read-only ICS calendar and syncs it once.
func (s *Service) AddICSSubscription(in ICSSubscriptionInput) (CalendarBook, error) {
	name, color, err := normalizeBookFields(in.Name, in.Color)
	if err != nil {
		return CalendarBook{}, err
	}
	if err := validICSURL(in.URL); err != nil {
		return CalendarBook{}, err
	}
	refresh, err := normalizeRefreshMinutes(in.RefreshMinutes)
	if err != nil {
		return CalendarBook{}, err
	}
	feedURL := strings.TrimSpace(in.URL)
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return CalendarBook{}, err
	}
	res, err := tx.Exec(
		`INSERT INTO calendar_books(name, color, visible, kind, created_at, updated_at) VALUES(?, ?, 1, 'ics', ?, ?)`,
		name, color, now, now,
	)
	if err != nil {
		_ = tx.Rollback()
		return CalendarBook{}, err
	}
	bookID, err := res.LastInsertId()
	if err != nil {
		_ = tx.Rollback()
		return CalendarBook{}, err
	}
	if _, err := tx.Exec(
		`INSERT INTO ics_subscriptions(book_id, url, refresh_minutes, etag, last_synced_at, last_error, created_at, updated_at)
		 VALUES(?, ?, ?, '', '', '', ?, ?)`,
		bookID, feedURL, refresh, now, now,
	); err != nil {
		_ = tx.Rollback()
		return CalendarBook{}, err
	}
	if err := tx.Commit(); err != nil {
		return CalendarBook{}, err
	}
	// A feed that fails on first sync stays saved with last_error filled in;
	// the UI surfaces the error and the user can retry from Sync now.
	_, _ = s.SyncICSSubscription(bookID)
	return s.getBook(bookID)
}

// UpdateICSSubscription edits an ICS calendar. Changing the URL clears the
// ETag and syncs again.
func (s *Service) UpdateICSSubscription(in ICSSubscriptionUpdateInput) (CalendarBook, error) {
	if in.BookID <= 0 {
		return CalendarBook{}, errors.New("ICS subscription id is required")
	}
	name, color, err := normalizeBookFields(in.Name, in.Color)
	if err != nil {
		return CalendarBook{}, err
	}
	if err := validICSURL(in.URL); err != nil {
		return CalendarBook{}, err
	}
	refresh, err := normalizeRefreshMinutes(in.RefreshMinutes)
	if err != nil {
		return CalendarBook{}, err
	}
	var currentURL, kind string
	err = s.db.DB().QueryRow(
		`SELECT b.kind, s.url FROM ics_subscriptions s JOIN calendar_books b ON b.id = s.book_id WHERE s.book_id = ?`,
		in.BookID,
	).Scan(&kind, &currentURL)
	if err == sql.ErrNoRows {
		return CalendarBook{}, errors.New("ICS subscription not found")
	}
	if err != nil {
		return CalendarBook{}, err
	}
	feedURL := strings.TrimSpace(in.URL)
	urlChanged := feedURL != currentURL
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return CalendarBook{}, err
	}
	if _, err := tx.Exec(
		`UPDATE calendar_books SET name = ?, color = ?, visible = ?, updated_at = ? WHERE id = ?`,
		name, color, boolInt(in.Visible), now, in.BookID,
	); err != nil {
		_ = tx.Rollback()
		return CalendarBook{}, err
	}
	if urlChanged {
		if _, err := tx.Exec(
			`UPDATE ics_subscriptions SET url = ?, refresh_minutes = ?, etag = '', last_synced_at = '', last_error = '', updated_at = ? WHERE book_id = ?`,
			feedURL, refresh, now, in.BookID,
		); err != nil {
			_ = tx.Rollback()
			return CalendarBook{}, err
		}
	} else {
		if _, err := tx.Exec(
			`UPDATE ics_subscriptions SET url = ?, refresh_minutes = ?, updated_at = ? WHERE book_id = ?`,
			feedURL, refresh, now, in.BookID,
		); err != nil {
			_ = tx.Rollback()
			return CalendarBook{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return CalendarBook{}, err
	}
	if urlChanged {
		_, _ = s.SyncICSSubscription(in.BookID)
	}
	return s.getBook(in.BookID)
}

// --- Event helpers ---

const eventSelect = `SELECT e.id, e.book_id, e.uid, e.source, e.title, e.description, e.location, e.category,
	e.start_at, e.end_at, e.all_day, e.color, e.rrule, e.rrule_until, e.reminder_minutes_json,
	e.created_at, e.updated_at, b.name, b.color, b.kind, b.visible
	FROM events e JOIN calendar_books b ON b.id = e.book_id`

type eventRow struct {
	ID           int64
	BookID       int64
	UID          string
	Source       string
	Title        string
	Description  string
	Location     string
	Category     string
	StartAt      string
	EndAt        string
	AllDay       bool
	Color        string
	RRule        string
	RRuleUntil   string
	ReminderJSON string
	CreatedAt    string
	UpdatedAt    string
	BookName     string
	BookColor    string
	BookKind     string
	BookVisible  bool
}

func scanEventRow(scanner interface{ Scan(dest ...any) error }) (eventRow, error) {
	var row eventRow
	var allDay, visible int
	err := scanner.Scan(
		&row.ID, &row.BookID, &row.UID, &row.Source, &row.Title, &row.Description, &row.Location, &row.Category,
		&row.StartAt, &row.EndAt, &allDay, &row.Color, &row.RRule, &row.RRuleUntil, &row.ReminderJSON,
		&row.CreatedAt, &row.UpdatedAt, &row.BookName, &row.BookColor, &row.BookKind, &visible,
	)
	if err != nil {
		return eventRow{}, err
	}
	row.AllDay = allDay != 0
	row.BookVisible = visible != 0
	return row, nil
}

func (s *Service) getEventRow(id int64) (eventRow, error) {
	row, err := scanEventRow(s.db.DB().QueryRow(eventSelect+` WHERE e.id = ?`, id))
	if err == sql.ErrNoRows {
		return eventRow{}, errors.New("event not found")
	}
	if err != nil {
		return eventRow{}, err
	}
	return row, nil
}

func randomUID() string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("local-%d", time.Now().UnixNano())
	}
	return "local-" + hex.EncodeToString(buf)
}

func normalizeLinkInputs(in []EventLinkInput) ([]EventLinkInput, error) {
	seen := map[string]bool{}
	out := []EventLinkInput{}
	for _, l := range in {
		mod := strings.ToLower(strings.TrimSpace(l.Module))
		if !allowedLinkModules[mod] {
			return nil, fmt.Errorf("unsupported link module %q", l.Module)
		}
		if l.EntityID <= 0 {
			return nil, errors.New("linked item id must be positive")
		}
		key := fmt.Sprintf("%s:%d", mod, l.EntityID)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, EventLinkInput{Module: mod, EntityID: l.EntityID})
		if len(out) > 30 {
			return nil, errors.New("an event can link to at most 30 items")
		}
	}
	return out, nil
}

func normalizeEventInput(in EventInput) (EventInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return in, errors.New("event title is required")
	}
	if utf8.RuneCountInString(in.Title) > maxEventTitle {
		return in, errors.New("event title is too long")
	}
	if in.BookID <= 0 {
		return in, errors.New("calendar book is required")
	}
	in.Description = strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(in.Description) > maxEventDesc {
		return in, errors.New("description is too long")
	}
	in.Location = strings.TrimSpace(in.Location)
	if utf8.RuneCountInString(in.Location) > maxEventLocation {
		return in, errors.New("location is too long")
	}
	in.Category = strings.Join(strings.Fields(in.Category), " ")
	if in.Category == "" {
		in.Category = defaultCategory
	}
	if utf8.RuneCountInString(in.Category) > maxEventCategory {
		return in, errors.New("category is too long")
	}
	in.Color = strings.TrimSpace(in.Color)
	if in.Color != "" && !validHexColor(in.Color) {
		return in, errors.New("event color must be a hex color")
	}
	start, end, err := normalizeEventTimes(in.AllDay, in.StartAt, in.EndAt)
	if err != nil {
		return in, err
	}
	in.StartAt = start.UTC().Format(time.RFC3339)
	in.EndAt = end.UTC().Format(time.RFC3339)
	reminders, err := normalizeReminderMinutes(in.ReminderMinutes)
	if err != nil {
		return in, err
	}
	in.ReminderMinutes = reminders
	rrule, until, err := normalizeRRule(in.RRule, in.RRuleUntil, start.In(time.Local))
	if err != nil {
		return in, err
	}
	in.RRule = rrule
	in.RRuleUntil = until
	links, err := normalizeLinkInputs(in.Links)
	if err != nil {
		return in, err
	}
	in.Links = links
	return in, nil
}

func remindersEqual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func insertEventLinks(tx *sql.Tx, eventID int64, links []EventLinkInput) error {
	for _, l := range links {
		if _, err := tx.Exec(
			`INSERT INTO event_links(event_id, module, entity_id) VALUES(?, ?, ?)`,
			eventID, l.Module, l.EntityID,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) enrichLinks(links []EventLink, cache map[string]struct {
	label string
	found bool
}) []EventLink {
	dir := s.linkDirectory()
	for i := range links {
		if links[i].Label != "" {
			continue
		}
		key := fmt.Sprintf("%s:%d", links[i].Module, links[i].EntityID)
		if cached, ok := cache[key]; ok {
			links[i].Label = cached.label
			links[i].Found = cached.found
			continue
		}
		label := ""
		found := false
		if dir != nil {
			label, found = dir.DescribeLink(links[i].Module, links[i].EntityID)
		}
		if label == "" {
			label = fmt.Sprintf("#%d", links[i].EntityID)
		}
		cache[key] = struct {
			label string
			found bool
		}{label, found}
		links[i].Label = label
		links[i].Found = found
	}
	return links
}

func (s *Service) loadEventLinks(eventID int64) ([]EventLink, error) {
	rows, err := s.db.DB().Query(`SELECT id, event_id, module, entity_id FROM event_links WHERE event_id = ? ORDER BY id`, eventID)
	if err != nil {
		return nil, err
	}
	out := []EventLink{}
	for rows.Next() {
		var l EventLink
		if err := rows.Scan(&l.ID, &l.EventID, &l.Module, &l.EntityID); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	if len(out) == 0 {
		return out, nil
	}
	return s.enrichLinks(out, map[string]struct {
		label string
		found bool
	}{}), nil
}

func (s *Service) loadAllEventLinks() (map[int64][]EventLink, error) {
	rows, err := s.db.DB().Query(`SELECT id, event_id, module, entity_id FROM event_links ORDER BY id`)
	if err != nil {
		return nil, err
	}
	out := map[int64][]EventLink{}
	for rows.Next() {
		var l EventLink
		if err := rows.Scan(&l.ID, &l.EventID, &l.Module, &l.EntityID); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out[l.EventID] = append(out[l.EventID], l)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	if len(out) == 0 {
		return out, nil
	}
	cache := map[string]struct {
		label string
		found bool
	}{}
	for id, list := range out {
		out[id] = s.enrichLinks(list, cache)
	}
	return out, nil
}

func rowToEvent(row eventRow, links []EventLink) Event {
	if links == nil {
		links = []EventLink{}
	}
	return Event{
		ID:              row.ID,
		BookID:          row.BookID,
		UID:             row.UID,
		Source:          row.Source,
		Title:           row.Title,
		Description:     row.Description,
		Location:        row.Location,
		Category:        row.Category,
		StartAt:         row.StartAt,
		EndAt:           row.EndAt,
		AllDay:          row.AllDay,
		Color:           row.Color,
		RRule:           row.RRule,
		RRuleUntil:      row.RRuleUntil,
		ReminderMinutes: decodeReminders(row.ReminderJSON),
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
		BookName:        row.BookName,
		BookColor:       row.BookColor,
		BookKind:        row.BookKind,
		Links:           links,
	}
}

// GetEvent returns one stored event with links.
func (s *Service) GetEvent(id int64) (Event, error) {
	row, err := s.getEventRow(id)
	if err != nil {
		return Event{}, err
	}
	links, err := s.loadEventLinks(id)
	if err != nil {
		return Event{}, err
	}
	return rowToEvent(row, links), nil
}

func writableBookKind(kind string) bool {
	return kind == "local" || kind == "google" || kind == "caldav"
}

// CreateEvent creates a local event or an event in a synced calendar.
func (s *Service) CreateEvent(in EventInput) (Event, error) {
	kind, err := s.bookKind(in.BookID)
	if err != nil {
		return Event{}, err
	}
	if !writableBookKind(kind) {
		return Event{}, errors.New("events in ICS calendars are read-only")
	}
	in.ID = 0
	in, err = normalizeEventInput(in)
	if err != nil {
		return Event{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Event{}, err
	}
	res, err := tx.Exec(
		`INSERT INTO events(book_id, uid, source, title, description, location, category, start_at, end_at, all_day, color, rrule, rrule_until, reminder_minutes_json, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.BookID, randomUID(), kind, in.Title, in.Description, in.Location, in.Category, in.StartAt, in.EndAt,
		boolInt(in.AllDay), in.Color, in.RRule, in.RRuleUntil, encodeReminders(in.ReminderMinutes), now, now,
	)
	if err != nil {
		_ = tx.Rollback()
		return Event{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		_ = tx.Rollback()
		return Event{}, err
	}
	if err := insertEventLinks(tx, id, in.Links); err != nil {
		_ = tx.Rollback()
		return Event{}, err
	}
	if err := store.LogActivity(tx, "schedule", id, "created", fmt.Sprintf("Event created: %s", in.Title), "user"); err != nil {
		_ = tx.Rollback()
		return Event{}, err
	}
	if err := tx.Commit(); err != nil {
		return Event{}, err
	}
	return s.GetEvent(id)
}

// UpdateEvent edits a local event. Repeating events keep one master row.
func (s *Service) UpdateEvent(in EventInput) (Event, error) {
	if in.ID <= 0 {
		return Event{}, errors.New("event id is required")
	}
	old, err := s.getEventRow(in.ID)
	if err != nil {
		return Event{}, err
	}
	if old.Source != "local" && old.Source != "google" && old.Source != "caldav" {
		return Event{}, errors.New("ICS events are read-only")
	}
	kind, err := s.bookKind(in.BookID)
	if err != nil {
		return Event{}, err
	}
	if !writableBookKind(kind) {
		return Event{}, errors.New("events in ICS calendars are read-only")
	}
	if old.BookID != in.BookID && (old.Source == "google" || old.Source == "caldav") {
		return Event{}, errors.New("events in synced calendars cannot be moved to another calendar")
	}
	newSource := old.Source
	if old.BookID != in.BookID && old.Source == "local" {
		newSource = kind
	}
	in, err = normalizeEventInput(in)
	if err != nil {
		return Event{}, err
	}
	now := nowRFC()
	oldReminders := decodeReminders(old.ReminderJSON)
	scheduleChanged := old.StartAt != in.StartAt || old.EndAt != in.EndAt || old.AllDay != in.AllDay ||
		old.RRule != in.RRule || old.RRuleUntil != in.RRuleUntil || !remindersEqual(oldReminders, in.ReminderMinutes)

	tx, err := s.db.DB().Begin()
	if err != nil {
		return Event{}, err
	}
	if _, err := tx.Exec(
		`UPDATE events SET book_id = ?, source = ?, title = ?, description = ?, location = ?, category = ?, start_at = ?, end_at = ?,
		 all_day = ?, color = ?, rrule = ?, rrule_until = ?, reminder_minutes_json = ?, updated_at = ?
		 WHERE id = ?`,
		in.BookID, newSource, in.Title, in.Description, in.Location, in.Category, in.StartAt, in.EndAt, boolInt(in.AllDay),
		in.Color, in.RRule, in.RRuleUntil, encodeReminders(in.ReminderMinutes), now, in.ID,
	); err != nil {
		_ = tx.Rollback()
		return Event{}, err
	}
	if _, err := tx.Exec(`DELETE FROM event_links WHERE event_id = ?`, in.ID); err != nil {
		_ = tx.Rollback()
		return Event{}, err
	}
	if err := insertEventLinks(tx, in.ID, in.Links); err != nil {
		_ = tx.Rollback()
		return Event{}, err
	}
	if scheduleChanged {
		if _, err := tx.Exec(`DELETE FROM event_reminder_fires WHERE event_id = ?`, in.ID); err != nil {
			_ = tx.Rollback()
			return Event{}, err
		}
	}
	if err := store.LogActivity(tx, "schedule", in.ID, "updated", "Event updated", "user"); err != nil {
		_ = tx.Rollback()
		return Event{}, err
	}
	if err := tx.Commit(); err != nil {
		return Event{}, err
	}
	return s.GetEvent(in.ID)
}

// DeleteEvent removes a local event and its links/fired reminders.
func (s *Service) DeleteEvent(id int64) error {
	if id <= 0 {
		return errors.New("event id is required")
	}
	row, err := s.getEventRow(id)
	if err != nil {
		return err
	}
	if row.Source == "ics" {
		return errors.New("ICS events are read-only")
	}
	if _, err := s.db.DB().Exec(`DELETE FROM events WHERE id = ?`, id); err != nil {
		return err
	}
	_ = store.LogActivity(s.db.DB(), "schedule", id, "deleted", fmt.Sprintf("Event deleted: %s", row.Title), "user")
	return nil
}

func parseFilterTime(raw string, fallback time.Time) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback, nil
	}
	if len(raw) == 10 {
		if t, err := time.ParseInLocation(dateLayout, raw, time.Local); err == nil {
			return t, nil
		}
	}
	t, err := parseLocalDateTime(raw)
	if err != nil {
		return time.Time{}, err
	}
	return t, nil
}

// ListEvents expands repeating events and returns occurrences overlapping the
// requested range.
func (s *Service) ListEvents(filter EventFilter) ([]EventOccurrence, error) {
	nowLocal := time.Now().In(time.Local)
	todayStart := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, time.Local)
	start, err := parseFilterTime(filter.Start, todayStart)
	if err != nil {
		return nil, fmt.Errorf("start: %w", err)
	}
	end, err := parseFilterTime(filter.End, start.AddDate(0, 0, 30))
	if err != nil {
		return nil, fmt.Errorf("end: %w", err)
	}
	if !end.After(start) {
		return nil, errors.New("end must be after start")
	}

	rows, err := s.db.DB().Query(eventSelect + ` ORDER BY e.start_at, e.id`)
	if err != nil {
		return nil, err
	}
	rawRows := []eventRow{}
	for rows.Next() {
		row, err := scanEventRow(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		rawRows = append(rawRows, row)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	if len(rawRows) == 0 {
		return []EventOccurrence{}, nil
	}

	bookSet := map[int64]bool{}
	for _, id := range filter.BookIDs {
		bookSet[id] = true
	}
	search := strings.ToLower(strings.TrimSpace(filter.Search))
	category := strings.ToLower(strings.TrimSpace(filter.Category))
	linksByEvent, err := s.loadAllEventLinks()
	if err != nil {
		return nil, err
	}

	type timedOcc struct {
		occ EventOccurrence
		t   time.Time
	}
	collected := []timedOcc{}
	for _, row := range rawRows {
		if !filter.IncludeHidden && !row.BookVisible {
			continue
		}
		if len(bookSet) > 0 && !bookSet[row.BookID] {
			continue
		}
		if category != "" && strings.ToLower(row.Category) != category {
			continue
		}
		if search != "" {
			hay := strings.ToLower(row.Title + " " + row.Description + " " + row.Location + " " + row.Category + " " + row.BookName)
			if !strings.Contains(hay, search) {
				continue
			}
		}
		baseStart, err1 := time.Parse(time.RFC3339, row.StartAt)
		baseEnd, err2 := time.Parse(time.RFC3339, row.EndAt)
		if err1 != nil || err2 != nil {
			continue
		}
		occs := expandEvent(baseStart, baseEnd, row.AllDay, row.RRule, start, end)
		links := linksByEvent[row.ID]
		if links == nil {
			links = []EventLink{}
		}
		reminders := decodeReminders(row.ReminderJSON)
		for _, occ := range occs {
			evOcc := EventOccurrence{
				EventID:         row.ID,
				BookID:          row.BookID,
				UID:             row.UID,
				Source:          row.Source,
				Title:           row.Title,
				Description:     row.Description,
				Location:        row.Location,
				Category:        row.Category,
				StartAt:         occ.Start.UTC().Format(time.RFC3339),
				EndAt:           occ.End.UTC().Format(time.RFC3339),
				AllDay:          row.AllDay,
				Color:           row.Color,
				RRule:           row.RRule,
				RRuleUntil:      row.RRuleUntil,
				ReminderMinutes: reminders,
				BookName:        row.BookName,
				BookColor:       row.BookColor,
				BookKind:        row.BookKind,
				Links:           links,
				Key:             fmt.Sprintf("%d:%s", row.ID, occ.Start.UTC().Format(time.RFC3339)),
			}
			collected = append(collected, timedOcc{occ: evOcc, t: occ.Start})
		}
	}
	sort.SliceStable(collected, func(i, j int) bool {
		if !collected[i].t.Equal(collected[j].t) {
			return collected[i].t.Before(collected[j].t)
		}
		if collected[i].occ.AllDay != collected[j].occ.AllDay {
			return collected[i].occ.AllDay
		}
		if collected[i].occ.Title != collected[j].occ.Title {
			return collected[i].occ.Title < collected[j].occ.Title
		}
		return collected[i].occ.EventID < collected[j].occ.EventID
	})
	out := make([]EventOccurrence, 0, len(collected))
	for _, c := range collected {
		out = append(out, c.occ)
	}
	return out, nil
}

// --- Background jobs: reminders and ICS refresh ---

func (s *Service) startBackground(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	s.cancel = cancel
	s.mu.Unlock()

	go s.reminderLoop(ctx)
	go s.icsLoop(ctx)
	go s.accountSyncLoop(ctx)
}

func (s *Service) stopBackground() {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.mu.Unlock()
}

func (s *Service) reminderLoop(ctx context.Context) {
	s.checkReminders()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.checkReminders()
		}
	}
}

func (s *Service) icsLoop(ctx context.Context) {
	s.syncDueICS()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.syncDueICS()
		}
	}
}

func (s *Service) syncDueICS() {
	type subDue struct {
		bookID     int64
		refresh    int
		lastSynced string
		updatedAt  string
	}
	rows, err := s.db.DB().Query(
		`SELECT s.book_id, s.refresh_minutes, s.last_synced_at, s.updated_at
		 FROM ics_subscriptions s JOIN calendar_books b ON b.id = s.book_id WHERE b.kind = 'ics'`,
	)
	if err != nil {
		return
	}
	due := []subDue{}
	for rows.Next() {
		var d subDue
		if err := rows.Scan(&d.bookID, &d.refresh, &d.lastSynced, &d.updatedAt); err != nil {
			_ = rows.Close()
			return
		}
		due = append(due, d)
	}
	_ = rows.Close()
	for _, d := range due {
		if d.refresh < minRefreshMin {
			d.refresh = defaultRefreshMin
		}
		lastAttempt := d.lastSynced
		if lastAttempt == "" {
			lastAttempt = d.updatedAt
		}
		if lastAttempt != "" {
			if t, err := time.Parse(time.RFC3339, lastAttempt); err == nil {
				if time.Since(t) < time.Duration(d.refresh)*time.Minute {
					continue
				}
			}
		}
		_, _ = s.SyncICSSubscription(d.bookID)
	}
}

// checkReminders fires due event reminders once per occurrence and reminder.
func (s *Service) checkReminders() {
	now := time.Now()
	nowUTC := now.UTC().Format(time.RFC3339)
	_, _ = s.db.DB().Exec(`DELETE FROM event_reminder_fires WHERE fired_at < ?`, now.AddDate(0, 0, -90).UTC().Format(time.RFC3339))

	rows, err := s.db.DB().Query(eventSelect + ` WHERE e.reminder_minutes_json != '' AND e.reminder_minutes_json != '[]'`)
	if err != nil {
		return
	}
	events := []eventRow{}
	for rows.Next() {
		row, err := scanEventRow(rows)
		if err != nil {
			_ = rows.Close()
			return
		}
		events = append(events, row)
	}
	_ = rows.Close()
	hooks := s.reminderHook()
	for _, row := range events {
		reminders := decodeReminders(row.ReminderJSON)
		if len(reminders) == 0 {
			continue
		}
		baseStart, err1 := time.Parse(time.RFC3339, row.StartAt)
		baseEnd, err2 := time.Parse(time.RFC3339, row.EndAt)
		if err1 != nil || err2 != nil {
			continue
		}
		maxRem := reminders[len(reminders)-1]
		from := now.Add(-25 * time.Hour)
		to := now.Add(time.Duration(maxRem)*time.Minute + 2*time.Hour)
		occs := expandEvent(baseStart, baseEnd, row.AllDay, row.RRule, from, to)
		for _, occ := range occs {
			// Do not explode a backlog of reminders for events that ended long
			// ago (or for meetings that already finished before the app opened).
			if occ.End.Before(now.Add(-time.Hour)) {
				continue
			}
			for _, mins := range reminders {
				dueAt := occ.Start.Add(-time.Duration(mins) * time.Minute)
				if dueAt.After(now) {
					continue
				}
				if now.Sub(dueAt) > 24*time.Hour {
					continue
				}
				key := occ.Start.UTC().Format(time.RFC3339)
				res, err := s.db.DB().Exec(
					`INSERT OR IGNORE INTO event_reminder_fires(event_id, occurrence_start, minutes, fired_at) VALUES(?, ?, ?, ?)`,
					row.ID, key, mins, nowUTC,
				)
				if err != nil {
					continue
				}
				if n, _ := res.RowsAffected(); n == 0 {
					continue
				}
				if hooks != nil {
					hooks(Reminder{
						EventID:       row.ID,
						BookID:        row.BookID,
						Title:         row.Title,
						StartAt:       occ.Start.UTC().Format(time.RFC3339),
						MinutesBefore: mins,
						Source:        row.Source,
					})
				}
			}
		}
	}
}
