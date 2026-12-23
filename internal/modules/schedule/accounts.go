package schedule

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	providerGoogle = "google"
	providerCalDAV = "caldav"

	defaultAccountRefreshMin = 15
	maxAccountNameLen        = 120
	maxCalendarIDLen         = 1000
	maxServerURLLen          = 2000
)

func calendarPasswordSecret(accountID int64) string {
	return fmt.Sprintf("calendar_password_%d", accountID)
}

func normalizeAccountRefresh(n int) (int, error) {
	if n == 0 {
		return defaultAccountRefreshMin, nil
	}
	if n < minRefreshMin || n > maxRefreshMin {
		return 0, fmt.Errorf("refresh interval must be between %d and %d minutes", minRefreshMin, maxRefreshMin)
	}
	return n, nil
}

func validAccountProvider(p string) bool {
	return p == providerGoogle || p == providerCalDAV
}

func validHTTPURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("URL is required")
	}
	if len(raw) > maxServerURLLen {
		return errors.New("URL is too long")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("URL must start with http:// or https:// and include a host")
	}
	if u.User != nil {
		return errors.New("URL must not include a username or password")
	}
	return nil
}

const accountSelect = `SELECT a.id, a.provider, a.name, a.book_id, a.calendar_id, a.server_url, a.username,
	a.sync_enabled, a.refresh_minutes, a.color, a.last_synced_at, a.last_error, a.sync_token, a.delta_token,
	a.created_at, a.updated_at,
	(SELECT COUNT(*) FROM events e WHERE e.book_id = a.book_id)
	FROM calendar_accounts a`

func scanAccount(scanner interface{ Scan(dest ...any) error }) (CalendarAccount, error) {
	var a CalendarAccount
	var enabled int
	err := scanner.Scan(
		&a.ID, &a.Provider, &a.Name, &a.BookID, &a.CalendarID, &a.ServerURL, &a.Username,
		&enabled, &a.RefreshMinutes, &a.Color, &a.LastSyncedAt, &a.LastError, &a.SyncToken, &a.DeltaToken,
		&a.CreatedAt, &a.UpdatedAt, &a.EventCount,
	)
	if err != nil {
		return CalendarAccount{}, err
	}
	a.SyncEnabled = enabled != 0
	return a, nil
}

func (s *Service) enrichAccount(a *CalendarAccount) {
	sec := s.secretStore()
	if sec == nil || a == nil {
		return
	}
	switch a.Provider {
	case providerGoogle:
		raw, _ := sec.Get(secretGoogleOAuth)
		if strings.TrimSpace(raw) != "" {
			a.Connected = true
		}
	case providerCalDAV:
		raw, _ := sec.Get(calendarPasswordSecret(a.ID))
		a.PasswordConfigured = strings.TrimSpace(raw) != ""
		a.Connected = a.PasswordConfigured
	}
}

func (s *Service) getAccount(id int64) (CalendarAccount, error) {
	if id <= 0 {
		return CalendarAccount{}, errors.New("calendar account not found")
	}
	a, err := scanAccount(s.db.DB().QueryRow(accountSelect+` WHERE a.id = ?`, id))
	if err == sql.ErrNoRows {
		return CalendarAccount{}, errors.New("calendar account not found")
	}
	if err != nil {
		return CalendarAccount{}, err
	}
	s.enrichAccount(&a)
	return a, nil
}

func (s *Service) getAccountByBook(bookID int64) (CalendarAccount, error) {
	if bookID <= 0 {
		return CalendarAccount{}, errors.New("calendar account not found")
	}
	a, err := scanAccount(s.db.DB().QueryRow(accountSelect+` WHERE a.book_id = ?`, bookID))
	if err == sql.ErrNoRows {
		return CalendarAccount{}, errors.New("calendar account not found")
	}
	if err != nil {
		return CalendarAccount{}, err
	}
	s.enrichAccount(&a)
	return a, nil
}

// ListCalendarAccounts returns all configured Google and CalDAV connections.
func (s *Service) ListCalendarAccounts() ([]CalendarAccount, error) {
	rows, err := s.db.DB().Query(accountSelect + ` ORDER BY a.id`)
	if err != nil {
		return nil, err
	}
	out := []CalendarAccount{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	for i := range out {
		s.enrichAccount(&out[i])
	}
	return out, nil
}

// CreateCalendarAccount creates a local calendar book and connects it to a
// remote calendar. Google requires an existing OAuth connection; CalDAV stores
// the password only in internal/secrets.
func (s *Service) CreateCalendarAccount(in CalendarAccountInput) (CalendarAccount, error) {
	provider := strings.ToLower(strings.TrimSpace(in.Provider))
	if !validAccountProvider(provider) {
		return CalendarAccount{}, errors.New("provider must be google or caldav")
	}
	name := strings.TrimSpace(in.Name)
	if utf8.RuneCountInString(name) > maxAccountNameLen {
		return CalendarAccount{}, errors.New("calendar name is too long")
	}
	color := strings.TrimSpace(in.Color)
	if color == "" {
		if provider == providerGoogle {
			color = "#2856b8"
		} else {
			color = defaultBookColor
		}
	}
	refresh, err := normalizeAccountRefresh(in.RefreshMinutes)
	if err != nil {
		return CalendarAccount{}, err
	}
	calendarID := strings.TrimSpace(in.CalendarID)
	serverURL := strings.TrimSpace(in.ServerURL)
	username := strings.TrimSpace(in.Username)
	switch provider {
	case providerGoogle:
		if calendarID == "" {
			return CalendarAccount{}, errors.New("choose a Google calendar")
		}
		if len(calendarID) > maxCalendarIDLen {
			return CalendarAccount{}, errors.New("Google calendar id is too long")
		}
		if _, _, err := s.googleAuthConfig(); err != nil {
			return CalendarAccount{}, err
		}
		if a, err := s.getGoogleToken(false); err != nil || !a.connected() {
			return CalendarAccount{}, errors.New("Google Calendar is not connected yet")
		}
		if name == "" {
			name = "Google Calendar"
		}
		serverURL, username = "", ""
	case providerCalDAV:
		if err := validHTTPURL(serverURL); err != nil {
			return CalendarAccount{}, fmt.Errorf("CalDAV calendar URL: %w", err)
		}
		if username == "" {
			return CalendarAccount{}, errors.New("CalDAV username is required")
		}
		if utf8.RuneCountInString(username) > 200 {
			return CalendarAccount{}, errors.New("CalDAV username is too long")
		}
		password := in.Password
		if strings.TrimSpace(password) == "" {
			return CalendarAccount{}, errors.New("CalDAV password or app password is required")
		}
		if len(password) > 1024 {
			return CalendarAccount{}, errors.New("CalDAV password is too long")
		}
		if name == "" {
			name = caldavDefaultName(serverURL)
		}
	}
	name, color, err = normalizeBookFields(name, color)
	if err != nil {
		return CalendarAccount{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return CalendarAccount{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO calendar_books(name, color, visible, kind, created_at, updated_at) VALUES(?, ?, 1, ?, ?, ?)`,
		name, color, provider, now, now,
	)
	if err != nil {
		return CalendarAccount{}, err
	}
	bookID, err := res.LastInsertId()
	if err != nil {
		return CalendarAccount{}, err
	}
	res, err = tx.Exec(
		`INSERT INTO calendar_accounts(provider, name, book_id, calendar_id, server_url, username, sync_enabled,
		 refresh_minutes, color, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		provider, name, bookID, calendarID, serverURL, username, boolInt(in.SyncEnabled), refresh, color, now, now,
	)
	if err != nil {
		return CalendarAccount{}, err
	}
	accountID, err := res.LastInsertId()
	if err != nil {
		return CalendarAccount{}, err
	}
	if provider == providerCalDAV {
		sec := s.secretStore()
		if sec == nil {
			return CalendarAccount{}, errors.New("secure storage is not available")
		}
		if err := sec.Set(calendarPasswordSecret(accountID), in.Password); err != nil {
			return CalendarAccount{}, errors.New("could not store the CalDAV password securely")
		}
	}
	if err := tx.Commit(); err != nil {
		if provider == providerCalDAV {
			if sec := s.secretStore(); sec != nil {
				_ = sec.Delete(calendarPasswordSecret(accountID))
			}
		}
		return CalendarAccount{}, err
	}
	// A failed first sync keeps the connection saved with last_error shown in
	// the calendar manager, matching ICS behavior.
	_, _ = s.SyncCalendarAccount(accountID)
	return s.getAccount(accountID)
}

// UpdateCalendarAccount edits an account's display details, credentials
// (CalDAV username/password optional) and sync settings. Provider and remote
// calendar cannot be changed; delete and re-add to switch calendars.
func (s *Service) UpdateCalendarAccount(in CalendarAccountUpdateInput) (CalendarAccount, error) {
	cur, err := s.getAccount(in.ID)
	if err != nil {
		return CalendarAccount{}, err
	}
	if strings.TrimSpace(in.Color) == "" {
		in.Color = cur.Color
	}
	name, color, err := normalizeBookFields(in.Name, in.Color)
	if err != nil {
		return CalendarAccount{}, err
	}
	refresh, err := normalizeAccountRefresh(in.RefreshMinutes)
	if err != nil {
		return CalendarAccount{}, err
	}
	username := strings.TrimSpace(in.Username)
	if cur.Provider == providerCalDAV {
		if username == "" {
			return CalendarAccount{}, errors.New("CalDAV username is required")
		}
		if utf8.RuneCountInString(username) > 200 {
			return CalendarAccount{}, errors.New("CalDAV username is too long")
		}
		if password := in.Password; password != "" {
			if len(password) > 1024 {
				return CalendarAccount{}, errors.New("CalDAV password is too long")
			}
			sec := s.secretStore()
			if sec == nil {
				return CalendarAccount{}, errors.New("secure storage is not available")
			}
			if err := sec.Set(calendarPasswordSecret(cur.ID), password); err != nil {
				return CalendarAccount{}, errors.New("could not store the CalDAV password securely")
			}
		}
	} else {
		username = ""
	}
	now := nowRFC()
	_, err = s.db.DB().Exec(
		`UPDATE calendar_accounts SET name = ?, color = ?, username = ?, sync_enabled = ?, refresh_minutes = ?, updated_at = ? WHERE id = ?`,
		name, color, username, boolInt(in.SyncEnabled), refresh, now, cur.ID,
	)
	if err != nil {
		return CalendarAccount{}, err
	}
	_, _ = s.db.DB().Exec(`UPDATE calendar_books SET name = ?, color = ?, updated_at = ? WHERE id = ?`, name, color, now, cur.BookID)
	return s.getAccount(cur.ID)
}

// DeleteCalendarAccount removes a sync connection. When deleteBook is true
// the local book and its events are deleted too; otherwise the events are
// kept as a regular local calendar.
func (s *Service) DeleteCalendarAccount(id int64, deleteBook bool) error {
	acc, err := s.getAccount(id)
	if err != nil {
		return err
	}
	if acc.Provider == providerCalDAV {
		if sec := s.secretStore(); sec != nil {
			_ = sec.Delete(calendarPasswordSecret(acc.ID))
		}
	}
	if deleteBook {
		return s.DeleteCalendarBook(acc.BookID)
	}
	_, err = s.db.DB().Exec(`UPDATE calendar_books SET kind = 'local', updated_at = ? WHERE id = ?`, nowRFC(), acc.BookID)
	if err != nil {
		return err
	}
	_, _ = s.db.DB().Exec(`UPDATE events SET source = 'local' WHERE book_id = ? AND source != 'ics'`, acc.BookID)
	_, err = s.db.DB().Exec(`DELETE FROM calendar_accounts WHERE id = ?`, id)
	return err
}

// QueueAccountSyncForBook triggers a best-effort background sync when the book
// belongs to a connected account. Local edits call this after saving so the
// remote calendar catches up without waiting for the next scheduled poll.
func (s *Service) QueueAccountSyncForBook(bookID int64) {
	if bookID <= 0 {
		return
	}
	var accountID int64
	if err := s.db.DB().QueryRow(`SELECT id FROM calendar_accounts WHERE book_id = ? AND sync_enabled = 1`, bookID).Scan(&accountID); err != nil || accountID <= 0 {
		return
	}
	go func() {
		_, _ = s.SyncCalendarAccount(accountID)
	}()
}

// SyncCalendarBook triggers a sync for the account owning a book (if any).
func (s *Service) SyncCalendarBook(bookID int64) (CalendarSyncSummary, error) {
	acc, err := s.getAccountByBook(bookID)
	if err != nil {
		return CalendarSyncSummary{}, err
	}
	return s.SyncCalendarAccount(acc.ID)
}

// SyncAllCalendarAccounts syncs every enabled account and returns individual
// summaries. Errors are recorded per account and returned in the summary.
func (s *Service) SyncAllCalendarAccounts() ([]CalendarSyncSummary, error) {
	accounts, err := s.ListCalendarAccounts()
	if err != nil {
		return nil, err
	}
	out := []CalendarSyncSummary{}
	for _, a := range accounts {
		if !a.SyncEnabled {
			continue
		}
		sum, err := s.SyncCalendarAccount(a.ID)
		if err != nil && sum.Error == "" {
			sum.Error = err.Error()
			sum.AccountID = a.ID
			sum.BookID = a.BookID
			sum.Provider = a.Provider
		}
		out = append(out, sum)
	}
	return out, nil
}

func (s *Service) recordAccountError(accountID int64, err error) {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	if utf8.RuneCountInString(msg) > 500 {
		msg = string([]rune(msg)[:500])
	}
	_, _ = s.db.DB().Exec(
		`UPDATE calendar_accounts SET last_error = ?, updated_at = ? WHERE id = ?`,
		msg, nowRFC(), accountID,
	)
}

func caldavDefaultName(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
		return "CalDAV · " + u.Hostname()
	}
	return "CalDAV calendar"
}

func accountDue(a CalendarAccount, now time.Time) bool {
	if !a.SyncEnabled {
		return false
	}
	last := a.LastSyncedAt
	if last == "" {
		last = a.UpdatedAt
	}
	if last == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, last)
	if err != nil {
		return true
	}
	refresh := a.RefreshMinutes
	if refresh < minRefreshMin {
		refresh = defaultAccountRefreshMin
	}
	return now.Sub(t) >= time.Duration(refresh)*time.Minute
}

func (s *Service) accountSyncLoop(ctx context.Context) {
	// Give the Wails shell a moment to wire events before the first network
	// sync, then check once a minute.
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return
	case <-timer.C:
		s.syncDueAccounts(time.Now())
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.syncDueAccounts(now)
		}
	}
}

func (s *Service) syncDueAccounts(now time.Time) {
	accounts, err := s.ListCalendarAccounts()
	if err != nil {
		return
	}
	for _, a := range accounts {
		if !accountDue(a, now) {
			continue
		}
		_, _ = s.SyncCalendarAccount(a.ID)
	}
}
