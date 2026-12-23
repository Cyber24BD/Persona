package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"persona/internal/modules/habits"
	"persona/internal/modules/notes"
	"persona/internal/modules/projects"
	"persona/internal/modules/todos"
	"persona/internal/secrets"
)

func newClearRuntime(t *testing.T) *Runtime {
	t.Helper()
	rt, err := Start(Config{DataDirOverride: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Close() })
	// Keep tests away from the OS keychain: only use a file inside the temp data dir.
	rt.Secrets = secrets.NewFallback(filepath.Join(rt.Paths.DataDir, "test-secrets.fallback"))
	return rt
}

func countTable(t *testing.T, rt *Runtime, table string) int {
	t.Helper()
	n, err := countRows(rt.Store.DB(), `SELECT COUNT(*) FROM `+table)
	if err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func TestClearCategoriesListsAllGroups(t *testing.T) {
	rt := newClearRuntime(t)
	cats, err := rt.ClearCategories()
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != len(clearSpecs()) {
		t.Fatalf("got %d categories, want %d", len(cats), len(clearSpecs()))
	}
	keys := map[string]ClearCategory{}
	for _, c := range cats {
		keys[c.Key] = c
		if c.Label == "" || c.Description == "" {
			t.Errorf("category %s is missing label or description", c.Key)
		}
	}
	for _, want := range []string{
		"projects", "todos", "habits", "journal", "goals", "notes", "skills", "schedule", "business", "whiteboards",
		"ai_chats", "ai_providers", "mcp", "reports", "tags", "logs", "attachments", "secrets", "settings",
	} {
		if _, ok := keys[want]; !ok {
			t.Errorf("missing category %q", want)
		}
	}
	if err := rt.Store.SetSetting("profile_name", "Alex"); err != nil {
		t.Fatal(err)
	}
	cats, err = rt.ClearCategories()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cats {
		if c.Key == "settings" && c.Count < 1 {
			t.Errorf("settings count = %d, want at least 1", c.Count)
		}
	}
}

func TestClearDataHabitsProjectsAndCascade(t *testing.T) {
	rt := newClearRuntime(t)
	today := time.Now().Format("2006-01-02")

	proj, err := rt.Projects.CreateProject(projects.ProjectInput{Name: "Proj"})
	if err != nil {
		t.Fatal(err)
	}
	standalone, err := rt.Todos.CreateTask(todos.TaskInput{Title: "standalone"})
	if err != nil {
		t.Fatal(err)
	}
	ts := time.Now().UTC().Format(time.RFC3339)
	res, err := rt.Store.DB().Exec(
		`INSERT INTO tasks(project_id, title, created_at, updated_at) VALUES(?, 'card', ?, ?)`,
		proj.ID, ts, ts,
	)
	if err != nil {
		t.Fatal(err)
	}
	cardID, _ := res.LastInsertId()

	hb, err := rt.Habits.CreateHabit(habits.HabitInput{Name: "Quit", Kind: "avoid", TargetType: "check"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Habits.SaveSlip(habits.SlipInput{HabitID: hb.ID, Date: today, Amount: 1, DurationMin: 15}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Notes.CreateNote(notes.NoteInput{Title: "Keep me"}); err != nil {
		t.Fatal(err)
	}

	// Tag the card, the standalone task and the project.
	if _, err := rt.Store.DB().Exec(`INSERT INTO tags(name) VALUES('focus')`); err != nil {
		t.Fatal(err)
	}
	var tagID int64
	if err := rt.Store.DB().QueryRow(`SELECT id FROM tags WHERE name = 'focus'`).Scan(&tagID); err != nil {
		t.Fatal(err)
	}
	for _, link := range []struct {
		module string
		id     int64
	}{{"todos", cardID}, {"todos", standalone.ID}, {"projects", proj.ID}} {
		if _, err := rt.Store.DB().Exec(`INSERT INTO tag_links(tag_id, entity_module, entity_id) VALUES(?, ?, ?)`, tagID, link.module, link.id); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := rt.ClearData(nil); err == nil {
		t.Fatal("expected an error for an empty selection")
	}
	if _, err := rt.ClearData([]string{"bogus"}); err == nil {
		t.Fatal("expected an error for an unknown category")
	}

	cleared, err := rt.ClearData([]string{"habits"})
	if err != nil {
		t.Fatal(err)
	}
	if len(cleared.Categories) != 1 || cleared.Categories[0] != "habits" {
		t.Fatalf("categories = %v", cleared.Categories)
	}
	if cleared.Removed < 2 {
		t.Errorf("removed = %d, want at least 2", cleared.Removed)
	}
	for _, table := range []string{"habits", "habit_logs", "habit_slips", "habit_urges"} {
		if n := countTable(t, rt, table); n != 0 {
			t.Errorf("%s has %d rows after clearing habits", table, n)
		}
	}
	if n := countTable(t, rt, "notes"); n != 1 {
		t.Errorf("notes table has %d rows, want 1", n)
	}
	if n := countTable(t, rt, "tasks"); n != 2 {
		t.Errorf("tasks table has %d rows, want 2", n)
	}

	cleared, err = rt.ClearData([]string{"projects"})
	if err != nil {
		t.Fatal(err)
	}
	if n := countTable(t, rt, "projects"); n != 0 {
		t.Errorf("projects has %d rows after clearing", n)
	}
	if n := countTable(t, rt, "tasks"); n != 1 {
		t.Errorf("tasks has %d rows, want 1 standalone task", n)
	}
	if n := countTable(t, rt, "tag_links"); n != 1 {
		t.Errorf("tag_links has %d rows, want 1 link for the standalone task", n)
	}
	if cleared.Removed < 2 {
		t.Errorf("removed = %d, want at least 2", cleared.Removed)
	}
}

func TestClearDataAttachmentsSecretsSettingsAndAll(t *testing.T) {
	rt := newClearRuntime(t)

	note, err := rt.Notes.CreateNote(notes.NoteInput{Title: "With file"})
	if err != nil {
		t.Fatal(err)
	}
	attachDir := filepath.Join(rt.Paths.Attachments, "notes")
	if err := os.MkdirAll(attachDir, 0o700); err != nil {
		t.Fatal(err)
	}
	stored := "file1.txt"
	filePath := filepath.Join(attachDir, stored)
	if err := os.WriteFile(filePath, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	ts := time.Now().UTC().Format(time.RFC3339)
	if _, err := rt.Store.DB().Exec(
		`INSERT INTO attachments(owner_module, owner_id, file_name, stored_name, mime, size_bytes, sha256, created_at)
		 VALUES('notes', ?, 'f.txt', ?, 'text/plain', 5, '', ?)`, note.ID, stored, ts,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Store.DB().Exec(
		`INSERT INTO ai_providers(name, base_url, key_ref, default_model, enabled, is_keyroute_preset, created_at, updated_at)
		 VALUES('Test', 'https://example.test', 'ai_provider_1', '', 1, 0, ?, ?)`, ts, ts,
	); err != nil {
		t.Fatal(err)
	}
	if err := rt.Secrets.Set("ai_provider_1", "sk-test-123"); err != nil {
		t.Fatal(err)
	}
	if err := rt.Secrets.Set("mcp_token", "mcp-token-123"); err != nil {
		t.Fatal(err)
	}
	if err := rt.Store.SetSetting("profile_name", "Alex"); err != nil {
		t.Fatal(err)
	}
	if err := rt.Store.SetSetting("currency", "USD"); err != nil {
		t.Fatal(err)
	}

	cleared, err := rt.ClearData([]string{"notes"})
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Files != 1 {
		t.Errorf("files = %d, want 1", cleared.Files)
	}
	if n := countTable(t, rt, "notes"); n != 0 {
		t.Errorf("notes has %d rows", n)
	}
	if n := countTable(t, rt, "attachments"); n != 0 {
		t.Errorf("attachments has %d rows", n)
	}
	if _, err := os.Stat(filePath); !os.IsNotExist(err) {
		t.Errorf("attachment file still exists (err=%v)", err)
	}
	if got, _ := rt.Secrets.Get("mcp_token"); got != "mcp-token-123" {
		t.Errorf("unrelated secret was changed: %q", got)
	}
	if got, _, _ := rt.Store.GetSetting("profile_name"); got != "Alex" {
		t.Errorf("settings were changed: %q", got)
	}

	cleared, err = rt.ClearData([]string{"secrets"})
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Secrets != 2 {
		t.Errorf("secrets = %d, want 2", cleared.Secrets)
	}
	for _, key := range []string{"ai_provider_1", "mcp_token"} {
		if v, _ := rt.Secrets.Get(key); v != "" {
			t.Errorf("secret %s still set: %q", key, v)
		}
	}
	var keyRef string
	if err := rt.Store.DB().QueryRow(`SELECT key_ref FROM ai_providers`).Scan(&keyRef); err != nil {
		t.Fatal(err)
	}
	if keyRef != "" {
		t.Errorf("key_ref = %q, want empty", keyRef)
	}
	if n := countTable(t, rt, "ai_providers"); n != 1 {
		t.Errorf("secrets clear removed providers: %d", n)
	}

	cleared, err = rt.ClearData([]string{"settings"})
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Removed < 2 {
		t.Errorf("removed = %d, want at least 2 settings rows", cleared.Removed)
	}
	if n := countTable(t, rt, "settings"); n != 0 {
		t.Errorf("settings has %d rows", n)
	}

	if _, err := rt.Store.DB().Exec(
		`INSERT INTO ai_providers(name, base_url, key_ref, default_model, enabled, is_keyroute_preset, created_at, updated_at)
		 VALUES('Again', 'https://example.test', 'ai_provider_2', '', 1, 0, ?, ?)`, ts, ts,
	); err != nil {
		t.Fatal(err)
	}
	if err := rt.Secrets.Set("ai_provider_2", "sk-again"); err != nil {
		t.Fatal(err)
	}
	cleared, err = rt.ClearData([]string{"ai_providers"})
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Secrets != 1 {
		t.Errorf("provider key secrets = %d, want 1", cleared.Secrets)
	}
	if v, _ := rt.Secrets.Get("ai_provider_2"); v != "" {
		t.Errorf("provider secret still set: %q", v)
	}
	if n := countTable(t, rt, "ai_providers"); n != 0 {
		t.Errorf("ai_providers has %d rows", n)
	}

	// Seed a little of everything, then clear every category.
	if _, err := rt.Projects.CreateProject(projects.ProjectInput{Name: "P"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Todos.CreateTask(todos.TaskInput{Title: "T"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Habits.CreateHabit(habits.HabitInput{Name: "H", Kind: "build", TargetType: "check"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Notes.CreateNote(notes.NoteInput{Title: "N"}); err != nil {
		t.Fatal(err)
	}
	if err := rt.Store.SetSetting("currency", "EUR"); err != nil {
		t.Fatal(err)
	}
	if err := rt.Secrets.Set("mcp_token", "tok"); err != nil {
		t.Fatal(err)
	}
	var allKeys []string
	for _, spec := range clearSpecs() {
		allKeys = append(allKeys, spec.key)
	}
	cleared, err = rt.ClearData(allKeys)
	if err != nil {
		t.Fatal(err)
	}
	if len(cleared.Categories) != len(allKeys) {
		t.Errorf("cleared %d categories, want %d", len(cleared.Categories), len(allKeys))
	}
	cats, err := rt.ClearCategories()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cats {
		if c.Count != 0 {
			t.Errorf("category %s still has count %d after clearing everything", c.Key, c.Count)
		}
	}
	if v, _ := rt.Secrets.Get("mcp_token"); v != "" {
		t.Errorf("mcp_token still set after clearing everything")
	}
}
