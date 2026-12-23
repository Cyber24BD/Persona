package main

import (
	"errors"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"persona/internal/app"
	"persona/internal/modules/notes"
)

// NotesService exposes notebooks, notes, links, attachments, brainstorm cards
// and Markdown import/export to the Wails frontend.
type NotesService struct {
	rt *app.Runtime
}

func NewNotesService(rt *app.Runtime) *NotesService {
	return &NotesService{rt: rt}
}

func emitNoteChanged(action string, id int64) {
	emitChanged("notes", action, id)
}

// --- Notebooks ---

func (s *NotesService) ListNotebooks() ([]notes.Notebook, error) {
	return s.rt.Notes.ListNotebooks()
}

func (s *NotesService) CreateNotebook(in notes.NotebookInput) (notes.Notebook, error) {
	nb, err := s.rt.Notes.CreateNotebook(in)
	if err != nil {
		return notes.Notebook{}, err
	}
	emitNoteChanged("notebook_created", nb.ID)
	return nb, nil
}

func (s *NotesService) UpdateNotebook(in notes.NotebookInput) (notes.Notebook, error) {
	nb, err := s.rt.Notes.UpdateNotebook(in)
	if err != nil {
		return notes.Notebook{}, err
	}
	emitNoteChanged("notebook_updated", nb.ID)
	return nb, nil
}

func (s *NotesService) DeleteNotebook(id int64) error {
	if err := s.rt.Notes.DeleteNotebook(id); err != nil {
		return err
	}
	emitNoteChanged("notebook_deleted", id)
	return nil
}

// --- Notes ---

// ListNotes returns notes for the list pane and search.
func (s *NotesService) ListNotes(filter notes.NoteFilter) ([]notes.Note, error) {
	return s.rt.Notes.ListNotes(filter)
}

// SearchNotes returns notes matching a full-text query.
func (s *NotesService) SearchNotes(query string, limit int) ([]notes.Note, error) {
	return s.rt.Notes.SearchNotes(query, limit)
}

// GetNote returns the full note detail.
func (s *NotesService) GetNote(id int64) (notes.NoteDetail, error) {
	return s.rt.Notes.GetNote(id)
}

// Graph returns active notes and resolved wiki links for the graph view.
func (s *NotesService) Graph() (notes.NoteGraph, error) {
	return s.rt.Notes.Graph()
}

// GetNoteByTitle finds an active note by title (for following wiki links).
func (s *NotesService) GetNoteByTitle(title string) (notes.Note, error) {
	return s.rt.Notes.GetNoteByTitle(title)
}

// CreateNote creates a note or brainstorm board.
func (s *NotesService) CreateNote(in notes.NoteInput) (notes.Note, error) {
	n, err := s.rt.Notes.CreateNote(in)
	if err != nil {
		return notes.Note{}, err
	}
	emitNoteChanged("created", n.ID)
	return n, nil
}

// UpdateNote updates a note.
func (s *NotesService) UpdateNote(in notes.NoteInput) (notes.Note, error) {
	n, err := s.rt.Notes.UpdateNote(in)
	if err != nil {
		return notes.Note{}, err
	}
	emitNoteChanged("updated", n.ID)
	return n, nil
}

// SetNotePinned pins or unpins a note.
func (s *NotesService) SetNotePinned(id int64, pinned bool) (notes.Note, error) {
	n, err := s.rt.Notes.SetNotePinned(id, pinned)
	if err != nil {
		return notes.Note{}, err
	}
	emitNoteChanged("pinned", n.ID)
	return n, nil
}

// DeleteNote deletes a note with its cards, links and attachments.
func (s *NotesService) DeleteNote(id int64) error {
	if err := s.rt.Notes.DeleteNote(id); err != nil {
		return err
	}
	emitNoteChanged("deleted", id)
	return nil
}

// AddNoteLink links a note to another record.
func (s *NotesService) AddNoteLink(noteID int64, toModule string, toID int64, label string) (notes.NoteLink, error) {
	l, err := s.rt.Notes.AddNoteLink(noteID, toModule, toID, label)
	if err != nil {
		return notes.NoteLink{}, err
	}
	emitNoteChanged("linked", noteID)
	return l, nil
}

// DeleteNoteLink removes an outgoing link.
func (s *NotesService) DeleteNoteLink(linkID int64) error {
	if err := s.rt.Notes.DeleteNoteLink(linkID); err != nil {
		return err
	}
	emitNoteChanged("unlinked", linkID)
	return nil
}

// --- Attachments ---

// AddAttachment stores a file attached to a note. contentBase64 is plain
// base64 or a data URL.
func (s *NotesService) AddAttachment(noteID int64, fileName, mime, contentBase64 string) (notes.Attachment, error) {
	a, err := s.rt.Notes.AddAttachment(noteID, fileName, mime, contentBase64)
	if err != nil {
		return notes.Attachment{}, err
	}
	emitNoteChanged("attachment_added", noteID)
	return a, nil
}

// GetAttachmentData returns attachment bytes for preview.
func (s *NotesService) GetAttachmentData(id int64) (notes.AttachmentData, error) {
	return s.rt.Notes.GetAttachmentData(id)
}

// DeleteAttachment removes an attachment.
func (s *NotesService) DeleteAttachment(id int64) error {
	if err := s.rt.Notes.DeleteAttachment(id); err != nil {
		return err
	}
	emitNoteChanged("attachment_deleted", id)
	return nil
}

// --- Import / export ---

// ImportMarkdown creates notes from Markdown files picked in the UI.
func (s *NotesService) ImportMarkdown(files []notes.ImportFile, notebookID int64) (notes.ImportResult, error) {
	res, err := s.rt.Notes.ImportMarkdown(files, notebookID)
	if err != nil {
		return notes.ImportResult{}, err
	}
	emitNoteChanged("imported", notebookID)
	return res, nil
}

// ExportAllMarkdown writes all notes to a .md zip in the exports folder.
func (s *NotesService) ExportAllMarkdown() (notes.ExportResult, error) {
	return s.rt.Notes.ExportAllMarkdown()
}

// ExportNoteMarkdown writes one note as a .md file in the exports folder.
func (s *NotesService) ExportNoteMarkdown(id int64) (notes.ExportResult, error) {
	return s.rt.Notes.ExportNoteMarkdown(id)
}

// --- Templates ---

// ListNoteTemplates returns built-in and custom note templates.
func (s *NotesService) ListNoteTemplates() ([]notes.NoteTemplate, error) {
	return s.rt.Notes.ListNoteTemplates()
}

// SaveNoteTemplate creates or updates a note template.
func (s *NotesService) SaveNoteTemplate(in notes.NoteTemplateInput) (notes.NoteTemplate, error) {
	t, err := s.rt.Notes.SaveNoteTemplate(in)
	if err != nil {
		return notes.NoteTemplate{}, err
	}
	emitNoteChanged("template_saved", t.ID)
	return t, nil
}

// DeleteNoteTemplate removes a note template.
func (s *NotesService) DeleteNoteTemplate(id int64) error {
	if err := s.rt.Notes.DeleteNoteTemplate(id); err != nil {
		return err
	}
	emitNoteChanged("template_deleted", id)
	return nil
}

// CreateNoteFromTemplate creates a note from a template.
func (s *NotesService) CreateNoteFromTemplate(in notes.ApplyNoteTemplateInput) (notes.Note, error) {
	n, err := s.rt.Notes.CreateNoteFromTemplate(in)
	if err != nil {
		return notes.Note{}, err
	}
	emitNoteChanged("created", n.ID)
	return n, nil
}

// --- Obsidian vault sync ---

// ListObsidianVaults returns configured Obsidian vault folders.
func (s *NotesService) ListObsidianVaults() ([]notes.ObsidianVault, error) {
	return s.rt.Notes.ListObsidianVaults()
}

// SaveObsidianVault creates or updates a vault folder configuration.
func (s *NotesService) SaveObsidianVault(in notes.ObsidianVaultInput) (notes.ObsidianVault, error) {
	v, err := s.rt.Notes.SaveObsidianVault(in)
	if err != nil {
		return notes.ObsidianVault{}, err
	}
	emitNoteChanged("obsidian_vault", v.ID)
	return v, nil
}

// DeleteObsidianVault removes a vault configuration; notes and vault files stay.
func (s *NotesService) DeleteObsidianVault(id int64) error {
	if err := s.rt.Notes.DeleteObsidianVault(id); err != nil {
		return err
	}
	emitNoteChanged("obsidian_vault_deleted", id)
	return nil
}

// PickObsidianVaultFolder opens a native folder picker for an Obsidian vault.
func (s *NotesService) PickObsidianVaultFolder() (string, error) {
	if runtime.GOOS == "android" {
		return "", errors.New("folder sync is only available on desktop; use Import folder to copy Markdown files instead")
	}
	a := application.Get()
	if a == nil || a.Dialog == nil {
		return "", errors.New("the folder picker is only available in the desktop app")
	}
	dir, err := a.Dialog.OpenFile().
		CanChooseFiles(false).
		CanChooseDirectories(true).
		CanCreateDirectories(false).
		SetTitle("Choose an Obsidian vault folder").
		PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	return dir, nil
}

// SyncObsidianVault syncs Persona notes with an Obsidian vault folder.
func (s *NotesService) SyncObsidianVault(id int64) (notes.ObsidianSyncResult, error) {
	res, err := s.rt.Notes.SyncObsidianVault(id)
	if err != nil {
		return notes.ObsidianSyncResult{}, err
	}
	emitNoteChanged("obsidian_synced", res.Vault.ID)
	return res, nil
}

// --- Brainstorm ---

// ListCards returns the idea cards of a brainstorm note.
func (s *NotesService) ListCards(noteID int64) ([]notes.BrainstormCard, error) {
	return s.rt.Notes.ListCards(noteID)
}

// CreateCard adds an idea card.
func (s *NotesService) CreateCard(noteID int64, text, color string, x, y float64) (notes.BrainstormCard, error) {
	c, err := s.rt.Notes.CreateCard(noteID, text, color, x, y)
	if err != nil {
		return notes.BrainstormCard{}, err
	}
	emitNoteChanged("card_created", noteID)
	return c, nil
}

// UpdateCard updates an idea card's text, color and position.
func (s *NotesService) UpdateCard(in notes.CardInput) (notes.BrainstormCard, error) {
	c, err := s.rt.Notes.UpdateCard(in)
	if err != nil {
		return notes.BrainstormCard{}, err
	}
	emitNoteChanged("card_updated", c.NoteID)
	return c, nil
}

// MoveCard moves an idea card.
func (s *NotesService) MoveCard(id int64, x, y float64) (notes.BrainstormCard, error) {
	c, err := s.rt.Notes.MoveCard(id, x, y)
	if err != nil {
		return notes.BrainstormCard{}, err
	}
	emitNoteChanged("card_moved", c.NoteID)
	return c, nil
}

// DeleteCard removes an idea card.
func (s *NotesService) DeleteCard(id int64) error {
	if err := s.rt.Notes.DeleteCard(id); err != nil {
		return err
	}
	emitNoteChanged("card_deleted", id)
	return nil
}

// ConvertCard turns an idea card into a note, task, project or skill.
func (s *NotesService) ConvertCard(cardID int64, target string) (notes.ConvertResult, error) {
	res, err := s.rt.Notes.ConvertCard(cardID, target)
	if err != nil {
		return notes.ConvertResult{}, err
	}
	emitNoteChanged("idea_converted", cardID)
	switch res.ToModule {
	case "todos":
		emitChanged("todos", "created", res.ToID)
	case "projects":
		emitChanged("projects", "created", res.ToID)
	case "skills":
		emitChanged("skills", "created", res.ToID)
	}
	return res, nil
}
