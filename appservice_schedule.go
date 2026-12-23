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
	return ev, nil
}

// UpdateEvent edits a local event.
func (s *ScheduleService) UpdateEvent(in schedule.EventInput) (schedule.Event, error) {
	ev, err := s.rt.Schedule.UpdateEvent(in)
	if err != nil {
		return schedule.Event{}, err
	}
	emitScheduleChanged("event_updated", ev.ID)
	return ev, nil
}

// DeleteEvent removes a local event.
func (s *ScheduleService) DeleteEvent(id int64) error {
	if err := s.rt.Schedule.DeleteEvent(id); err != nil {
		return err
	}
	emitScheduleChanged("event_deleted", id)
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
