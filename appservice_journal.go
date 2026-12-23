package main

import (
	"os"
	"path/filepath"
	"time"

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

// --- Audio memos ---

// AddAttachment stores an audio memo attached to a journal entry.
// contentBase64 is plain base64 or a data URL.
func (s *JournalService) AddAttachment(entryID int64, fileName, mime, contentBase64 string) (journal.Attachment, error) {
	a, err := s.rt.Journal.AddAttachment(entryID, fileName, mime, contentBase64)
	if err != nil {
		return journal.Attachment{}, err
	}
	emitJournalChanged("attachment_added", entryID)
	return a, nil
}

// ListAttachments returns the audio memos attached to one entry.
func (s *JournalService) ListAttachments(entryID int64) ([]journal.Attachment, error) {
	return s.rt.Journal.ListAttachments(entryID)
}

// GetAttachmentData returns an audio memo's bytes as base64 for playback.
func (s *JournalService) GetAttachmentData(id int64) (journal.AttachmentData, error) {
	return s.rt.Journal.GetAttachmentData(id)
}

// DeleteAttachment removes an audio memo row and its stored file.
func (s *JournalService) DeleteAttachment(id int64) error {
	if err := s.rt.Journal.DeleteAttachment(id); err != nil {
		return err
	}
	emitJournalChanged("attachment_deleted", id)
	return nil
}

// Summary returns journal streaks, averages and mood counts.
func (s *JournalService) Summary(date string) (journal.Summary, error) {
	return s.rt.Journal.Summary(date)
}

// GetSettings returns per-device journal customization.
func (s *JournalService) GetSettings() (journal.Settings, error) {
	return s.rt.Journal.GetSettings()
}

// SaveSettings validates and stores journal customization.
func (s *JournalService) SaveSettings(in journal.Settings) (journal.Settings, error) {
	out, err := s.rt.Journal.SaveSettings(in)
	if err != nil {
		return journal.Settings{}, err
	}
	emitChanged("journal", "settings", 0)
	return out, nil
}

// JournalExportResult reports the Markdown journal export file written.
type JournalExportResult struct {
	Path     string `json:"path"`
	FileName string `json:"fileName"`
	Count    int    `json:"count"`
}

// ExportMarkdown writes all journal entries to a Markdown file in exports.
func (s *JournalService) ExportMarkdown() (JournalExportResult, error) {
	content, count, err := s.rt.Journal.ExportMarkdown()
	if err != nil {
		return JournalExportResult{}, err
	}
	dir := filepath.Join(s.rt.Paths.DataDir, "exports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return JournalExportResult{}, err
	}
	fileName := "journal-" + time.Now().Format("20060102-150405") + ".md"
	path := filepath.Join(dir, fileName)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return JournalExportResult{}, err
	}
	return JournalExportResult{Path: path, FileName: fileName, Count: count}, nil
}
