package app

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"persona/internal/modules/focus"
	"persona/internal/modules/journal"
	"persona/internal/modules/notes"
	"persona/internal/modules/projects"
	"persona/internal/modules/todos"
)

func TestClearDataFocusTodosJournalAttachments(t *testing.T) {
	rt := newClearRuntime(t)

	// Project + linked tasks + dependency.
	proj, err := rt.Projects.CreateProject(projects.ProjectInput{Name: "Clear36 project"})
	if err != nil {
		t.Fatal(err)
	}
	taskA, err := rt.Todos.CreateTask(todos.TaskInput{Title: "Clear36 A", ProjectID: proj.ID})
	if err != nil {
		t.Fatal(err)
	}
	taskB, err := rt.Todos.CreateTask(todos.TaskInput{Title: "Clear36 B", ProjectID: proj.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Todos.AddTaskDependency(taskA.ID, taskB.ID); err != nil {
		t.Fatal(err)
	}

	// Focus session linked to the task.
	sess, err := rt.Focus.StartSession(focus.SessionInput{
		Label: "Clear36 focus", TaskID: taskA.ID, ProjectID: proj.ID, PlannedMin: 25, BreakMin: -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if sess.ID <= 0 {
		t.Fatal("focus session not created")
	}

	// Journal entry + audio memo file.
	entry, err := rt.Journal.SaveEntry(journal.EntryInput{Date: "2026-06-01", Title: "Clear36 memo"})
	if err != nil {
		t.Fatal(err)
	}
	audio := []byte("clear36-audio-memo-bytes")
	if _, err := rt.Journal.AddAttachment(entry.ID, "memo.webm", "audio/webm", base64.StdEncoding.EncodeToString(audio)); err != nil {
		t.Fatal(err)
	}
	journalDir := filepath.Join(rt.Paths.Attachments, "journal")
	memos, err := os.ReadDir(journalDir)
	if err != nil || len(memos) != 1 {
		t.Fatalf("expected 1 journal memo file, got %d (%v)", len(memos), err)
	}
	memoPath := filepath.Join(journalDir, memos[0].Name())
	if _, err := os.Stat(memoPath); err != nil {
		t.Fatalf("memo file missing: %v", err)
	}

	// A tampered stored_name must never escape the journal attachment folder.
	outside := filepath.Join(rt.Paths.Attachments, "outside-clear36.webm")
	if err := os.WriteFile(outside, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Store.DB().Exec(
		`INSERT INTO attachments(owner_module, owner_id, file_name, stored_name, mime, size_bytes, sha256, created_at)
		 VALUES('journal', ?, 'evil.webm', '../../outside-clear36.webm', 'audio/webm', 7, 'deadbeef', '2026-06-01T00:00:00Z')`,
		entry.ID,
	); err != nil {
		t.Fatal(err)
	}

	cats, err := rt.ClearCategories()
	if err != nil {
		t.Fatal(err)
	}
	foundFocus := false
	for _, c := range cats {
		if c.Key == "focus" {
			foundFocus = true
		}
	}
	if !foundFocus {
		t.Fatal("ClearCategories is missing the focus category")
	}

	res, err := rt.ClearData([]string{"journal"})
	if err != nil {
		t.Fatalf("clear journal: %v", err)
	}
	if countTable(t, rt, "journal_entries") != 0 {
		t.Fatal("journal entries remain after clear")
	}
	if countTable(t, rt, "attachments") != 0 {
		t.Fatal("journal attachment rows remain after clear")
	}
	if _, err := os.Stat(memoPath); !os.IsNotExist(err) {
		t.Fatalf("journal memo file was not removed: %v", err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("tampered stored_name deleted a file outside the owner folder: %v", err)
	}

	if _, err := rt.ClearData([]string{"focus"}); err != nil {
		t.Fatalf("clear focus: %v", err)
	}
	if countTable(t, rt, "focus_sessions") != 0 {
		t.Fatal("focus sessions remain after clear")
	}

	// Clearing projects cascades its tasks and their dependency edges.
	proj2, err := rt.Projects.CreateProject(projects.ProjectInput{Name: "Clear36 cascade"})
	if err != nil {
		t.Fatal(err)
	}
	p2a, err := rt.Todos.CreateTask(todos.TaskInput{Title: "Cascade A", ProjectID: proj2.ID})
	if err != nil {
		t.Fatal(err)
	}
	p2b, err := rt.Todos.CreateTask(todos.TaskInput{Title: "Cascade B", ProjectID: proj2.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Todos.AddTaskDependency(p2a.ID, p2b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.ClearData([]string{"projects"}); err != nil {
		t.Fatalf("clear projects: %v", err)
	}
	if got := countTable(t, rt, "task_dependencies"); got != 0 {
		t.Fatalf("project cascade left dependency edges: %d", got)
	}
	if got := countTable(t, rt, "tasks"); got != 0 {
		t.Fatalf("project cascade left tasks: %d", got)
	}
	if n := countTable(t, rt, "focus_sessions"); n != 0 {
		t.Fatal("focus_sessions should remain empty")
	}

	if _, err := rt.ClearData([]string{"todos"}); err != nil {
		t.Fatalf("clear todos: %v", err)
	}
	if countTable(t, rt, "task_dependencies") != 0 || countTable(t, rt, "tasks") != 0 {
		t.Fatal("tasks or task dependencies remain after clear")
	}

	// Clearing all attachments also removes journal memos and notifies Journal.
	entry, err = rt.Journal.SaveEntry(journal.EntryInput{Date: "2026-06-02", Title: "Clear36 memo 2"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Journal.AddAttachment(entry.ID, "memo2.webm", "audio/webm", base64.StdEncoding.EncodeToString(audio)); err != nil {
		t.Fatal(err)
	}
	note, err := rt.Notes.CreateNote(notes.NoteInput{Title: "Clear36 note"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Notes.AddAttachment(note.ID, "note.txt", "text/plain", base64.StdEncoding.EncodeToString([]byte("note"))); err != nil {
		t.Fatal(err)
	}
	res, err = rt.ClearData([]string{"attachments"})
	if err != nil {
		t.Fatalf("clear attachments: %v", err)
	}
	if countTable(t, rt, "attachments") != 0 {
		t.Fatal("attachments rows remain after clear")
	}
	hasJournalModule := false
	for _, m := range res.Modules {
		if m == "journal" {
			hasJournalModule = true
		}
	}
	if !hasJournalModule {
		t.Fatalf("clear attachments did not report the journal module: %+v", res.Modules)
	}
	if entries, err := os.ReadDir(journalDir); err == nil && len(entries) != 0 {
		t.Fatalf("journal memo files remain after clearing attachments: %d", len(entries))
	}
}
