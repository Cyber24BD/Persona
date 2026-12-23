package main

import (
	"os"
	"path/filepath"

	"persona/internal/app"
	"persona/internal/modules/schedule"
)

// ScheduleService exposes calendar books, events, reminders and ICS
// subscriptions to the Wails frontend.
type ScheduleService struct {
	rt *app.Runtime
}

// ICSExportResult reports the .ics file written to the exports folder.
type ICSExportResult struct {
	Path     string `json:"path"`
	FileName string `json:"fileName"`
	Count    int    `json:"count"`
}

func NewScheduleService(rt *app.Runtime) *ScheduleService {
	return &ScheduleService{rt: rt}
}

func emitScheduleChanged(action string, id int64) {
	emitChanged("schedule", action, id)
}

// --- Calendar books ---

// ListCalendarBooks returns local books and read-only ICS books.
func (s *ScheduleService) ListCalendarBooks() ([]schedule.CalendarBook, error) {
	return s.rt.Schedule.ListCalendarBooks()
}

// CreateCalendarBook creates a local calendar book.
func (s *ScheduleService) CreateCalendarBook(in schedule.BookInput) (schedule.CalendarBook, error) {
	b, err := s.rt.Schedule.CreateCalendarBook(in)
	if err != nil {
		return schedule.CalendarBook{}, err
	}
	emitScheduleChanged("book_created", b.ID)
	return b, nil
}

// UpdateCalendarBook edits a book's name, color and visibility.
func (s *ScheduleService) UpdateCalendarBook(in schedule.BookInput) (schedule.CalendarBook, error) {
	b, err := s.rt.Schedule.UpdateCalendarBook(in)
	if err != nil {
		return schedule.CalendarBook{}, err
	}
	emitScheduleChanged("book_updated", b.ID)
	return b, nil
}

// DeleteCalendarBook removes a book with its events and ICS subscription.
func (s *ScheduleService) DeleteCalendarBook(id int64) error {
	if err := s.rt.Schedule.DeleteCalendarBook(id); err != nil {
		return err
	}
	emitScheduleChanged("book_deleted", id)
	return nil
}

// --- Events ---

// ListEvents returns expanded occurrences in a date range.
func (s *ScheduleService) ListEvents(filter schedule.EventFilter) ([]schedule.EventOccurrence, error) {
	return s.rt.Schedule.ListEvents(filter)
}

// GetEvent returns one stored event with links.
func (s *ScheduleService) GetEvent(id int64) (schedule.Event, error) {
	return s.rt.Schedule.GetEvent(id)
}

// CreateEvent creates a local event.
func (s *ScheduleService) CreateEvent(in schedule.EventInput) (schedule.Event, error) {
	ev, err := s.rt.Schedule.CreateEvent(in)
	if err != nil {
		return schedule.Event{}, err
	}
	emitScheduleChanged("event_created", ev.ID)
	s.rt.Schedule.QueueAccountSyncForBook(ev.BookID)
	return ev, nil
}

// UpdateEvent edits a local event.
func (s *ScheduleService) UpdateEvent(in schedule.EventInput) (schedule.Event, error) {
	oldBookID := int64(0)
	if old, err := s.rt.Schedule.GetEvent(in.ID); err == nil {
		oldBookID = old.BookID
	}
	ev, err := s.rt.Schedule.UpdateEvent(in)
	if err != nil {
		return schedule.Event{}, err
	}
	emitScheduleChanged("event_updated", ev.ID)
	s.rt.Schedule.QueueAccountSyncForBook(oldBookID)
	if ev.BookID != oldBookID {
		s.rt.Schedule.QueueAccountSyncForBook(ev.BookID)
	}
	return ev, nil
}

// DeleteEvent removes a local event.
func (s *ScheduleService) DeleteEvent(id int64) error {
	oldBookID := int64(0)
	if old, err := s.rt.Schedule.GetEvent(id); err == nil {
		oldBookID = old.BookID
	}
	if err := s.rt.Schedule.DeleteEvent(id); err != nil {
		return err
	}
	emitScheduleChanged("event_deleted", id)
	s.rt.Schedule.QueueAccountSyncForBook(oldBookID)
	return nil
}

// --- ICS subscriptions ---

// AddICSSubscription creates a read-only ICS calendar and syncs it once.
func (s *ScheduleService) AddICSSubscription(in schedule.ICSSubscriptionInput) (schedule.CalendarBook, error) {
	b, err := s.rt.Schedule.AddICSSubscription(in)
	if err != nil {
		return schedule.CalendarBook{}, err
	}
	emitScheduleChanged("ics_added", b.ID)
	return b, nil
}

// UpdateICSSubscription edits an ICS subscription.
func (s *ScheduleService) UpdateICSSubscription(in schedule.ICSSubscriptionUpdateInput) (schedule.CalendarBook, error) {
	b, err := s.rt.Schedule.UpdateICSSubscription(in)
	if err != nil {
		return schedule.CalendarBook{}, err
	}
	emitScheduleChanged("ics_updated", b.ID)
	return b, nil
}

// ImportICS imports a local .ics file into a new or existing local calendar.
// bookID 0 creates a new calendar named after bookName.
func (s *ScheduleService) ImportICS(content string, bookID int64, bookName, color string) (schedule.ImportICSResult, error) {
	res, err := s.rt.Schedule.ImportICS(content, bookID, bookName, color)
	if err != nil {
		return schedule.ImportICSResult{}, err
	}
	emitScheduleChanged("imported", res.BookID)
	return res, nil
}

// ExportICS writes an .ics calendar to the exports folder. bookID 0 exports
// all local events; a book id exports that calendar.
func (s *ScheduleService) ExportICS(bookID int64) (ICSExportResult, error) {
	exp, err := s.rt.Schedule.ExportICS(bookID)
	if err != nil {
		return ICSExportResult{}, err
	}
	dir := filepath.Join(s.rt.Paths.DataDir, "exports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ICSExportResult{}, err
	}
	path := filepath.Join(dir, exp.FileName)
	if err := os.WriteFile(path, []byte(exp.Content), 0o644); err != nil {
		return ICSExportResult{}, err
	}
	return ICSExportResult{Path: path, FileName: exp.FileName, Count: exp.Count}, nil
}

// SyncICSSubscription fetches a feed now and replaces its events.
func (s *ScheduleService) SyncICSSubscription(bookID int64) (schedule.CalendarBook, error) {
	b, err := s.rt.Schedule.SyncICSSubscription(bookID)
	if err != nil {
		// The last_error column changed even on failure; refresh listeners.
		emitScheduleChanged("ics_error", bookID)
		return schedule.CalendarBook{}, err
	}
	emitScheduleChanged("ics_synced", bookID)
	return b, nil
}

// --- Google Calendar / CalDAV two-way sync ---

// ListCalendarAccounts returns configured sync connections.
func (s *ScheduleService) ListCalendarAccounts() ([]schedule.CalendarAccount, error) {
	return s.rt.Schedule.ListCalendarAccounts()
}

// GoogleOAuthStatus reports whether Google client credentials are saved and
// whether the account is connected.
func (s *ScheduleService) GoogleOAuthStatus() schedule.GoogleOAuthStatus {
	return s.rt.Schedule.GoogleOAuthStatus()
}

// SaveGoogleOAuthClient stores the user's own Google OAuth client credentials
// in the OS keychain / secure storage.
func (s *ScheduleService) SaveGoogleOAuthClient(clientID, clientSecret string) error {
	return s.rt.Schedule.SaveGoogleOAuthClient(clientID, clientSecret)
}

// BeginGoogleOAuth starts the loopback OAuth flow and opens the consent page
// in the system browser.
func (s *ScheduleService) BeginGoogleOAuth() (schedule.GoogleOAuthStart, error) {
	start, err := s.rt.Schedule.BeginGoogleOAuth()
	if err != nil {
		return schedule.GoogleOAuthStart{}, err
	}
	if err := platformOpenURL(start.AuthURL); err != nil {
		s.rt.Schedule.CancelGoogleOAuth()
		return schedule.GoogleOAuthStart{}, err
	}
	return start, nil
}

// CancelGoogleOAuth stops a pending Google sign-in listener.
func (s *ScheduleService) CancelGoogleOAuth() {
	s.rt.Schedule.CancelGoogleOAuth()
}

// DisconnectGoogle revokes and removes the saved Google token.
func (s *ScheduleService) DisconnectGoogle() error {
	if err := s.rt.Schedule.DisconnectGoogle(); err != nil {
		return err
	}
	emitScheduleChanged("google_disconnected", 0)
	return nil
}

// ClearGoogleOAuthClient removes the saved Google client credentials and token.
func (s *ScheduleService) ClearGoogleOAuthClient() error {
	if err := s.rt.Schedule.ClearGoogleOAuthClient(); err != nil {
		return err
	}
	emitScheduleChanged("google_cleared", 0)
	return nil
}

// GoogleCalendarList lists calendars available to the connected Google account.
func (s *ScheduleService) GoogleCalendarList() ([]schedule.GoogleCalendarChoice, error) {
	return s.rt.Schedule.GoogleCalendarList()
}

// DiscoverCalDAV finds calendar collections reachable from a CalDAV URL.
func (s *ScheduleService) DiscoverCalDAV(serverURL, username, password string) ([]schedule.CalDAVCalendarChoice, error) {
	return s.rt.Schedule.DiscoverCalDAV(serverURL, username, password)
}

// CreateCalendarAccount creates a synced calendar book and runs a first sync.
func (s *ScheduleService) CreateCalendarAccount(in schedule.CalendarAccountInput) (schedule.CalendarAccount, error) {
	acc, err := s.rt.Schedule.CreateCalendarAccount(in)
	if err != nil {
		return schedule.CalendarAccount{}, err
	}
	emitScheduleChanged("account_created", acc.BookID)
	return acc, nil
}

// UpdateCalendarAccount edits an account's name, color, credentials and sync
// settings.
func (s *ScheduleService) UpdateCalendarAccount(in schedule.CalendarAccountUpdateInput) (schedule.CalendarAccount, error) {
	acc, err := s.rt.Schedule.UpdateCalendarAccount(in)
	if err != nil {
		return schedule.CalendarAccount{}, err
	}
	emitScheduleChanged("account_updated", acc.BookID)
	s.rt.Schedule.QueueAccountSyncForBook(acc.BookID)
	return acc, nil
}

// DeleteCalendarAccount removes a sync connection. When deleteBook is true its
// local calendar and events are removed too.
func (s *ScheduleService) DeleteCalendarAccount(id int64, deleteBook bool) error {
	if err := s.rt.Schedule.DeleteCalendarAccount(id, deleteBook); err != nil {
		return err
	}
	emitScheduleChanged("account_deleted", id)
	return nil
}

// SyncCalendarAccount runs a two-way sync for one connected calendar.
func (s *ScheduleService) SyncCalendarAccount(id int64) (schedule.CalendarSyncSummary, error) {
	sum, err := s.rt.Schedule.SyncCalendarAccount(id)
	if err != nil {
		emitScheduleChanged("account_error", sum.BookID)
		return sum, err
	}
	emitScheduleChanged("account_synced", sum.BookID)
	return sum, nil
}

// SyncCalendarBook runs a two-way sync for the account that owns a book.
func (s *ScheduleService) SyncCalendarBook(bookID int64) (schedule.CalendarSyncSummary, error) {
	sum, err := s.rt.Schedule.SyncCalendarBook(bookID)
	if err != nil {
		emitScheduleChanged("account_error", bookID)
		return sum, err
	}
	emitScheduleChanged("account_synced", bookID)
	return sum, nil
}

// SyncAllCalendarAccounts syncs every enabled connected calendar.
func (s *ScheduleService) SyncAllCalendarAccounts() ([]schedule.CalendarSyncSummary, error) {
	out, err := s.rt.Schedule.SyncAllCalendarAccounts()
	if err != nil {
		return nil, err
	}
	emitScheduleChanged("accounts_synced", 0)
	return out, nil
}
