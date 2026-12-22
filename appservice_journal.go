package main

import (
	"persona/internal/app"
	"persona/internal/modules/journal"
)

// JournalService exposes daily journal entries, search, stats and tags.
type JournalService struct {
	rt *app.Runtime
}

func NewJournalService(rt *app.Runtime) *JournalService {
	return &JournalService{rt: rt}
}

func emitJournalChanged(action string, id int64) {
	emitChanged("journal", action, id)
}

// ListEntries returns entries newest first with optional filters.
func (s *JournalService) ListEntries(filter journal.EntryFilter) ([]journal.Entry, error) {
	return s.rt.Journal.ListEntries(filter)
}

// GetEntry returns one journal entry by id.
func (s *JournalService) GetEntry(id int64) (journal.Entry, error) {
	return s.rt.Journal.GetEntry(id)
}

// GetEntryByDate returns the entry for a YYYY-MM-DD date.
func (s *JournalService) GetEntryByDate(date string) (journal.Entry, error) {
	return s.rt.Journal.GetEntryByDate(date)
}

// SaveEntry creates or updates the daily entry for a date.
func (s *JournalService) SaveEntry(in journal.EntryInput) (journal.Entry, error) {
	e, err := s.rt.Journal.SaveEntry(in)
	if err != nil {
		return journal.Entry{}, err
	}
	emitJournalChanged("saved", e.ID)
	return e, nil
}

// DeleteEntry removes a journal entry.
func (s *JournalService) DeleteEntry(id int64) error {
	if err := s.rt.Journal.DeleteEntry(id); err != nil {
		return err
	}
	emitJournalChanged("deleted", id)
	return nil
}

// Summary returns journal streaks, averages and mood counts.
func (s *JournalService) Summary(date string) (journal.Summary, error) {
	return s.rt.Journal.Summary(date)
}
