package notes_test

import (
	"archive/zip"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"persona/internal/modules"
	"persona/internal/modules/notes"
	"persona/internal/store"
)

type env struct {
	svc *notes.Service
	dir string
}

func newEnv(t *testing.T) env {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	svc := notes.NewService(st, dir)
	reg := modules.NewRegistry(notes.NewModule(svc))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	return env{svc: svc, dir: dir}
}

func TestNotebooksAndNotesCRUD(t *testing.T) {
	e := newEnv(t)
	svc := e.svc

	if _, err := svc.CreateNotebook(notes.NotebookInput{Name: "  "}); err == nil {
		t.Fatal("expected empty notebook name to fail")
	}
	if _, err := svc.CreateNotebook(notes.NotebookInput{Name: "Bad", Color: "pink"}); err == nil {
		t.Fatal("expected bad notebook color to fail")
	}
	nb, err := svc.CreateNotebook(notes.NotebookInput{Name: "Work", Color: "#4f46e5"})
	if err != nil {
		t.Fatal(err)
	}
	if nb.NoteCount != 0 || nb.Position != 0 {
		t.Fatalf("unexpected notebook: %+v", nb)
	}

	if _, err := svc.CreateNote(notes.NoteInput{Type: "weird"}); err == nil {
		t.Fatal("expected bad note type to fail")
	}
	if _, err := svc.CreateNote(notes.NoteInput{NotebookID: 999}); err == nil {
		t.Fatal("expected missing notebook to fail")
	}
	if _, err := svc.CreateNote(notes.NoteInput{Color: "nope"}); err == nil {
		t.Fatal("expected bad note color to fail")
	}

	n, err := svc.CreateNote(notes.NoteInput{
		Title:      "  Meeting notes  ",
		BodyMD:     "# Agenda\n\n- item one\n- item two",
		NotebookID: nb.ID,
		Tags:       []string{"work", " Work ", "", "ideas"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if n.Title != "Meeting notes" || n.NotebookName != "Work" || n.NotebookColor != "#4f46e5" {
		t.Fatalf("unexpected note: %+v", n)
	}
	if len(n.Tags) != 2 || n.Tags[0] != "ideas" || n.Tags[1] != "work" {
		t.Fatalf("expected deduped tags, got %v", n.Tags)
	}
	if n.WordCount == 0 || n.Excerpt == "" {
		t.Fatalf("expected derived word count and excerpt: %+v", n)
	}

	nbs, err := svc.ListNotebooks()
	if err != nil || len(nbs) != 1 || nbs[0].NoteCount != 1 {
		t.Fatalf("expected notebook note count 1, got %+v (%v)", nbs, err)
	}

	// Update + pin.
	updated, err := svc.UpdateNote(notes.NoteInput{
		ID: n.ID, Title: "Meeting notes v2", BodyMD: "Body changed", NotebookID: 0, Tags: []string{"work"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "Meeting notes v2" || updated.BodyMD != "Body changed" || updated.NotebookID != 0 || len(updated.Tags) != 1 {
		t.Fatalf("update failed: %+v", updated)
	}
	pinned, err := svc.SetNotePinned(n.ID, true)
	if err != nil || !pinned.Pinned {
		t.Fatalf("pin failed: %+v (%v)", pinned, err)
	}

	// Filter by tag, pinned and no-notebook.
	byTag, err := svc.ListNotes(notes.NoteFilter{Tag: "work"})
	if err != nil || len(byTag) != 1 {
		t.Fatalf("tag filter failed: %d (%v)", len(byTag), err)
	}
	if list, _ := svc.ListNotes(notes.NoteFilter{Tag: "missing"}); len(list) != 0 {
		t.Fatalf("expected no notes for missing tag, got %d", len(list))
	}
	if list, _ := svc.ListNotes(notes.NoteFilter{View: "pinned"}); len(list) != 1 {
		t.Fatalf("expected pinned note, got %d", len(list))
	}
	if list, _ := svc.ListNotes(notes.NoteFilter{NoNotebook: true}); len(list) != 1 {
		t.Fatalf("expected unfiled note, got %d", len(list))
	}
	if list, _ := svc.ListNotes(notes.NoteFilter{NotebookID: nb.ID}); len(list) != 0 {
		t.Fatalf("expected no notes in notebook after unfiling, got %d", len(list))
	}

	// Put it back and delete notebook: note survives and becomes unfiled.
	if _, err := svc.UpdateNote(notes.NoteInput{ID: n.ID, Title: "Meeting notes v2", BodyMD: "Body changed", NotebookID: nb.ID}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteNotebook(nb.ID); err != nil {
		t.Fatal(err)
	}
	after, err := svc.GetNote(n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Note.NotebookID != 0 || after.Note.NotebookName != "" {
		t.Fatalf("note should be unfiled after notebook delete: %+v", after.Note)
	}

	// Empty title is allowed; display fallback is handled in the UI.
	untitled, err := svc.CreateNote(notes.NoteInput{})
	if err != nil {
		t.Fatal(err)
	}
	if untitled.Title != "" || untitled.BodyMD != "" {
		t.Fatalf("unexpected untitled note: %+v", untitled)
	}

	if err := svc.DeleteNote(n.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetNote(n.ID); err == nil {
		t.Fatal("expected deleted note to be gone")
	}
	if err := svc.DeleteNote(n.ID); err == nil {
		t.Fatal("expected deleting missing note to fail")
	}
}

func TestWikiLinksAndBacklinks(t *testing.T) {
	e := newEnv(t)
	svc := e.svc

	a, err := svc.CreateNote(notes.NoteInput{
		Title:  "Project Alpha notes",
		BodyMD: "See [[Beta Plan]] for details and also [[Missing Note]].",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Links are captured even when the target does not exist yet.
	detailA, err := svc.GetNote(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detailA.Links) != 2 {
		t.Fatalf("expected 2 wiki links, got %d: %+v", len(detailA.Links), detailA.Links)
	}
	for _, l := range detailA.Links {
		if l.Kind != "wiki" || l.ToNoteID != 0 {
			t.Fatalf("expected unresolved wiki link: %+v", l)
		}
	}

	// Creating the target note resolves the pending wiki link.
	b, err := svc.CreateNote(notes.NoteInput{Title: "Beta Plan", BodyMD: "Beta body. Back to [[Project Alpha notes]]."})
	if err != nil {
		t.Fatal(err)
	}
	detailA, _ = svc.GetNote(a.ID)
	resolved := false
	for _, l := range detailA.Links {
		if l.Kind == "wiki" && l.ToNoteID == b.ID && l.Label == "Beta Plan" {
			resolved = true
		}
	}
	if !resolved {
		t.Fatalf("expected link to Beta Plan to resolve, got %+v", detailA.Links)
	}
	detailB, err := svc.GetNote(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detailB.Backlinks) != 1 || detailB.Backlinks[0].NoteID != a.ID {
		t.Fatalf("expected backlink from A on B, got %+v", detailB.Backlinks)
	}
	if detailB.Note.BacklinkCount < 0 || detailA.Note.BacklinkCount != 1 {
		t.Fatalf("expected backlink count 1 on A, got %d", detailA.Note.BacklinkCount)
	}

	// Explicit links to another note create a backlink too.
	if _, err := svc.AddNoteLink(b.ID, "notes", a.ID, "ignored label"); err != nil {
		t.Fatal(err)
	}
	detailA, _ = svc.GetNote(a.ID)
	if len(detailA.Backlinks) != 1 || detailA.Backlinks[0].NoteID != b.ID {
		t.Fatalf("expected deduped backlink from B, got %+v", detailA.Backlinks)
	}
	if _, err := svc.AddNoteLink(a.ID, "notes", a.ID, "self"); err == nil {
		t.Fatal("expected self link to fail")
	}
	if _, err := svc.AddNoteLink(a.ID, "badmodule", 1, "x"); err == nil {
		t.Fatal("expected unsupported link module to fail")
	}

	// Removing the wiki mention updates the backlink.
	if _, err := svc.UpdateNote(notes.NoteInput{ID: b.ID, Title: "Beta Plan", BodyMD: "No links now."}); err != nil {
		t.Fatal(err)
	}
	detailA, _ = svc.GetNote(a.ID)
	if len(detailA.Backlinks) != 1 {
		t.Fatalf("expected explicit backlink to remain after wiki removal, got %+v", detailA.Backlinks)
	}

	// Deleting the target turns incoming links unresolved but keeps them.
	if err := svc.DeleteNote(b.ID); err != nil {
		t.Fatal(err)
	}
	detailA, _ = svc.GetNote(a.ID)
	for _, l := range detailA.Links {
		if l.Kind == "wiki" && l.ToNoteID != 0 {
			t.Fatalf("expected link to deleted note to become unresolved: %+v", l)
		}
	}

	// Following wiki links by title.
	if _, err := svc.GetNoteByTitle("Project Alpha notes"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetNoteByTitle("Beta Plan"); err == nil {
		t.Fatal("expected deleted title lookup to fail")
	}
}

func TestSearchNotes(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	if _, err := svc.CreateNote(notes.NoteInput{Title: "Garden ideas", BodyMD: "Plant tomatoes and basil in spring."}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateNote(notes.NoteInput{Title: "Reading list", BodyMD: "Books about gardening and design."}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateNote(notes.NoteInput{Title: "Recipes", BodyMD: "Tomato soup with basil."}); err != nil {
		t.Fatal(err)
	}

	// Word in body, prefix and title matches.
	res, err := svc.SearchNotes("tomato", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 {
		t.Fatalf("expected 2 matches for tomato, got %d", len(res))
	}
	res, err = svc.SearchNotes("garden", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 {
		t.Fatalf("expected 2 matches for garden prefix, got %d", len(res))
	}
	res, err = svc.SearchNotes(`"tomato"`+" basil", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 {
		t.Fatalf("expected 2 matches for tomato+basil, got %d", len(res))
	}
	res, err = svc.SearchNotes("zzzznothing", 10)
	if err != nil || len(res) != 0 {
		t.Fatalf("expected no matches, got %d (%v)", len(res), err)
	}
	// Updating a note refreshes the index.
	n, _ := svc.CreateNote(notes.NoteInput{Title: "Temp", BodyMD: "oldword"})
	if _, err := svc.UpdateNote(notes.NoteInput{ID: n.ID, Title: "Temp", BodyMD: "newword"}); err != nil {
		t.Fatal(err)
	}
	if res, _ := svc.SearchNotes("oldword", 10); len(res) != 0 {
		t.Fatalf("expected oldword to be gone from index, got %d", len(res))
	}
	if res, _ := svc.SearchNotes("newword", 10); len(res) != 1 {
		t.Fatalf("expected newword match, got %d", len(res))
	}
}

func TestAttachments(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	n, err := svc.CreateNote(notes.NoteInput{Title: "With files", BodyMD: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddAttachment(n.ID, "empty.txt", "text/plain", ""); err == nil {
		t.Fatal("expected empty attachment to fail")
	}
	if _, err := svc.AddAttachment(n.ID, "bad.txt", "text/plain", "!!!not base64!!!"); err == nil {
		t.Fatal("expected invalid base64 to fail")
	}
	if _, err := svc.AddAttachment(999, "x.txt", "text/plain", base64.StdEncoding.EncodeToString([]byte("x"))); err == nil {
		t.Fatal("expected missing note to fail")
	}
	content := []byte("hello attachment")
	att, err := svc.AddAttachment(n.ID, "notes.txt", "", base64.StdEncoding.EncodeToString(content))
	if err != nil {
		t.Fatal(err)
	}
	if att.FileName != "notes.txt" || att.SizeBytes != int64(len(content)) || !strings.HasPrefix(att.Mime, "text/plain") {
		t.Fatalf("unexpected attachment: %+v", att)
	}
	detail, err := svc.GetNote(n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Attachments) != 1 || detail.Note.AttachmentCount != 1 {
		t.Fatalf("expected 1 attachment, got %+v", detail.Attachments)
	}
	data, err := svc.GetAttachmentData(att.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := base64.StdEncoding.DecodeString(data.Base64)
	if string(raw) != string(content) {
		t.Fatalf("attachment content mismatch: %q", string(raw))
	}
	if _, err := svc.AddAttachment(n.ID, "img.png", "image/png", "data:image/png;base64,"+base64.StdEncoding.EncodeToString([]byte("pngdata"))); err != nil {
		t.Fatalf("data URL upload failed: %v", err)
	}

	// Deleting the note removes attachment files.
	dir := filepath.Join(e.dir, "attachments", "notes")
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Fatalf("expected 2 stored files, got %d", len(entries))
	}
	if err := svc.DeleteNote(n.ID); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("expected stored files to be removed with the note, got %d", len(entries))
	}
	if err := svc.DeleteAttachment(att.ID); err == nil {
		t.Fatal("expected deleting missing attachment to fail")
	}
}

func TestImportExportMarkdown(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	nb, err := svc.CreateNotebook(notes.NotebookInput{Name: "Imported"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.ImportMarkdown([]notes.ImportFile{
		{FileName: "meeting-notes.md", Content: "# Weekly Sync\n\nDiscussed roadmap.\n\n- ship M4"},
		{FileName: "shopping_list.md", Content: "Milk\nEggs"},
	}, nb.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 2 || len(res.Notes) != 2 {
		t.Fatalf("expected 2 imported notes, got %+v", res)
	}
	if res.Notes[0].Title != "Weekly Sync" || !strings.HasPrefix(res.Notes[0].BodyMD, "Discussed roadmap.") {
		t.Fatalf("expected H1 title stripped from body: %+v", res.Notes[0])
	}
	if res.Notes[1].Title != "shopping list" || res.Notes[1].BodyMD != "Milk\nEggs" {
		t.Fatalf("expected filename title: %+v", res.Notes[1])
	}
	if _, err := svc.ImportMarkdown(nil, 0); err == nil {
		t.Fatal("expected empty import to fail")
	}
	if _, err := svc.ImportMarkdown([]notes.ImportFile{{FileName: "a.md", Content: "x"}}, 999); err == nil {
		t.Fatal("expected missing notebook to fail")
	}

	// Single note export.
	one, err := svc.ExportNoteMarkdown(res.Notes[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(one.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "# Weekly Sync\n") || !strings.Contains(string(data), "Discussed roadmap.") {
		t.Fatalf("unexpected single export: %q", string(data))
	}

	// All notes export zip.
	// Add a brainstorm board with cards to check idea export.
	brain, err := svc.CreateNote(notes.NoteInput{Title: "Launch ideas", Type: "brainstorm"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateCard(brain.ID, "Launch on Product Hunt", "#fbe7ef", 10, 20); err != nil {
		t.Fatal(err)
	}
	all, err := svc.ExportAllMarkdown()
	if err != nil {
		t.Fatal(err)
	}
	if all.Count != 3 || !strings.HasSuffix(all.FileName, ".zip") {
		t.Fatalf("unexpected export result: %+v", all)
	}
	zr, err := zip.OpenReader(all.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	names := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 4096)
		n, _ := rc.Read(buf)
		_ = rc.Close()
		names[f.Name] = string(buf[:n])
	}
	if len(names) != 3 {
		t.Fatalf("expected 3 md files in zip, got %d: %v", len(names), names)
	}
	if _, ok := names["Weekly Sync.md"]; !ok {
		t.Fatalf("expected Weekly Sync.md in zip, got %v", names)
	}
	if content, ok := names["Launch ideas.md"]; !ok || !strings.Contains(content, "- Launch on Product Hunt") {
		t.Fatalf("expected brainstorm ideas in zip, got %v", names)
	}
}

func TestBrainstormCardsAndConvert(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	board, err := svc.CreateNote(notes.NoteInput{Title: "Ideas", Type: "brainstorm"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateCard(999, "x", "", 0, 0); err == nil {
		t.Fatal("expected missing note to fail")
	}
	if _, err := svc.CreateCard(board.ID, "x", "bad", 0, 0); err == nil {
		t.Fatal("expected bad card color to fail")
	}
	c1, err := svc.CreateCard(board.ID, "- Build a landing page", "", 12, 34)
	if err != nil {
		t.Fatal(err)
	}
	if c1.Color != "#fbe7ef" || c1.X != 12 || c1.Y != 34 {
		t.Fatalf("unexpected card defaults: %+v", c1)
	}
	moved, err := svc.MoveCard(c1.ID, -5, 80)
	if err != nil {
		t.Fatal(err)
	}
	if moved.X != 0 || moved.Y != 80 {
		t.Fatalf("expected clamped position: %+v", moved)
	}
	updated, err := svc.UpdateCard(notes.CardInput{ID: c1.ID, NoteID: board.ID, Text: "Build a landing page", Color: "#eceafb", X: 20, Y: 40})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Text != "Build a landing page" || updated.Color != "#eceafb" {
		t.Fatalf("update card failed: %+v", updated)
	}

	// Convert to a new note.
	conv, err := svc.ConvertCard(c1.ID, "note")
	if err != nil {
		t.Fatal(err)
	}
	if conv.ToModule != "notes" || conv.ToID <= 0 || conv.Card.ConvertedToModule != "notes" {
		t.Fatalf("unexpected note conversion: %+v", conv)
	}
	created, err := svc.GetNote(conv.ToID)
	if err != nil {
		t.Fatal(err)
	}
	if created.Note.Title != "Build a landing page" || created.Note.BodyMD != "Build a landing page" {
		t.Fatalf("unexpected converted note: %+v", created.Note)
	}
	if _, err := svc.ConvertCard(c1.ID, "task"); err == nil {
		t.Fatal("expected convert of already converted card to fail")
	}

	// Empty idea cannot be converted.
	empty, err := svc.CreateCard(board.ID, "  ", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConvertCard(empty.ID, "note"); err == nil {
		t.Fatal("expected empty idea conversion to fail")
	}

	// Task and project conversion via the module interfaces.
	fakeTasks := &fakeTaskCreator{}
	fakeProjects := &fakeProjectCreator{}
	svc.SetTaskCreator(fakeTasks)
	svc.SetProjectCreator(fakeProjects)
	c2, _ := svc.CreateCard(board.ID, "Write launch email", "#fbe7ef", 0, 0)
	convTask, err := svc.ConvertCard(c2.ID, "task")
	if err != nil {
		t.Fatal(err)
	}
	if convTask.ToModule != "todos" || convTask.ToID != 42 || fakeTasks.title != "Write launch email" || fakeTasks.desc != "Write launch email" {
		t.Fatalf("unexpected task conversion: %+v / %+v", convTask, fakeTasks)
	}
	c3, _ := svc.CreateCard(board.ID, "New product", "#fbe7ef", 0, 0)
	convProj, err := svc.ConvertCard(c3.ID, "project")
	if err != nil {
		t.Fatal(err)
	}
	if convProj.ToModule != "projects" || convProj.ToID != 7 || fakeProjects.name != "New product" {
		t.Fatalf("unexpected project conversion: %+v / %+v", convProj, fakeProjects)
	}
	c4, _ := svc.CreateCard(board.ID, "Learn Go", "#fbe7ef", 0, 0)
	if _, err := svc.ConvertCard(c4.ID, "skill"); err == nil {
		t.Fatal("expected skill conversion without skills module to fail")
	}
	if _, err := svc.ConvertCard(c4.ID, "bogus"); err == nil {
		t.Fatal("expected bogus target to fail")
	}
	fakeSkills := &fakeSkillCreator{}
	svc.SetSkillCreator(fakeSkills)
	convSkill, err := svc.ConvertCard(c4.ID, "skill")
	if err != nil {
		t.Fatal(err)
	}
	if convSkill.ToModule != "skills" || convSkill.ToID != 11 || fakeSkills.name != "Learn Go" || fakeSkills.desc != "Learn Go" {
		t.Fatalf("unexpected skill conversion: %+v / %+v", convSkill, fakeSkills)
	}

	// Detail includes cards; deleting a card works.
	detail, err := svc.GetNote(board.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Cards) != 5 {
		t.Fatalf("expected 5 cards in detail, got %d", len(detail.Cards))
	}
	if err := svc.DeleteCard(c4.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteCard(c4.ID); err == nil {
		t.Fatal("expected deleting missing card to fail")
	}
	cards, err := svc.ListCards(board.ID)
	if err != nil || len(cards) != 4 {
		t.Fatalf("expected 4 cards left, got %d (%v)", len(cards), err)
	}
}

type fakeTaskCreator struct {
	title, desc string
}

func (f *fakeTaskCreator) CreateTaskFromIdea(title, description string) (int64, error) {
	f.title, f.desc = title, description
	return 42, nil
}

type fakeProjectCreator struct {
	name, desc string
}

func (f *fakeProjectCreator) CreateProjectFromIdea(name, description string) (int64, error) {
	f.name, f.desc = name, description
	return 7, nil
}

type fakeSkillCreator struct {
	name, desc string
}

func (f *fakeSkillCreator) CreateSkillFromIdea(name, description string) (int64, error) {
	f.name, f.desc = name, description
	return 11, nil
}

var _ = errors.New

func TestAttachmentLazyFetchHook(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	n, err := svc.CreateNote(notes.NoteInput{Title: "Synced files", BodyMD: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	content := []byte("synced attachment payload")
	att, err := svc.AddAttachment(n.ID, "synced.txt", "text/plain", base64.StdEncoding.EncodeToString(content))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(e.dir, "attachments", "notes")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected one stored file, got %d (%v)", len(entries), err)
	}
	storedPath := filepath.Join(dir, entries[0].Name())
	if err := os.Remove(storedPath); err != nil {
		t.Fatal(err)
	}
	// Metadata-only placeholder is marked pending in note detail.
	detail, err := svc.GetNote(n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Attachments) != 1 || !detail.Attachments[0].Pending {
		t.Fatalf("expected pending attachment placeholder, got %+v", detail.Attachments)
	}
	var fetched int64
	svc.SetAttachmentFetcher(func(id int64) error {
		fetched = id
		return os.WriteFile(storedPath, content, 0o600)
	})
	data, err := svc.GetAttachmentData(att.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fetched != att.ID {
		t.Fatalf("expected fetcher for attachment %d, got %d", att.ID, fetched)
	}
	raw, _ := base64.StdEncoding.DecodeString(data.Base64)
	if string(raw) != string(content) {
		t.Fatalf("unexpected fetched content %q", string(raw))
	}
	detail, err = svc.GetNote(n.ID)
	if err != nil || detail.Attachments[0].Pending {
		t.Fatalf("expected attachment no longer pending, got %+v (%v)", detail.Attachments, err)
	}
	// Fetcher errors propagate to the preview caller.
	if err := os.Remove(storedPath); err != nil {
		t.Fatal(err)
	}
	svc.SetAttachmentFetcher(func(id int64) error { return os.ErrNotExist })
	if _, err := svc.GetAttachmentData(att.ID); err == nil {
		t.Fatal("expected fetch error to propagate")
	}
}
