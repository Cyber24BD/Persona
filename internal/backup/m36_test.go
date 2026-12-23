package backup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"persona/internal/modules"
	"persona/internal/modules/focus"
	"persona/internal/modules/projects"
	"persona/internal/modules/todos"
	"persona/internal/store"
)

func TestBackupFocusTablesAndRestoreLegacySchemaMigrates(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(filepath.Join(dataDir, "attachments", "journal"), 0o700); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dataDir, "persona.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	reg := modules.NewRegistry(
		projects.NewModule(projects.NewService(st)),
		todos.NewModule(todos.NewService(st)),
		focus.NewModule(focus.NewService(st)),
	)
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	svc := NewService(st, reg, dataDir, "9.9.9")
	svc.now = func() time.Time { return time.Date(2026, 3, 4, 12, 0, 0, 0, time.Local) }
	backupDir := filepath.Join(t.TempDir(), "backups")
	if err := svc.SetFolder(backupDir); err != nil {
		t.Fatal(err)
	}

	ts := "2026-03-04T10:00:00Z"
	if _, err := st.DB().Exec(`INSERT INTO tasks(title, start_date, created_at, updated_at) VALUES('A', '2026-03-04', ?, ?)`, ts, ts); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`INSERT INTO tasks(title, start_date, created_at, updated_at) VALUES('B', '2026-03-05', ?, ?)`, ts, ts); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`INSERT INTO task_dependencies(task_id, depends_on_task_id, created_at) VALUES(1, 2, ?)`, ts); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`INSERT INTO focus_sessions(label, planned_min, break_min, focus_seconds, state, started_at, ended_at, created_at, updated_at)
		VALUES('Completed', 25, 5, 1500, 'completed', ?, ?, ?, ?)`, ts, ts, ts, ts); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "attachments", "journal", "memo.webm"), []byte("audio-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := svc.CreateBackup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	entries := zipEntries(t, res.Path)
	if _, ok := entries["attachments/journal/memo.webm"]; !ok {
		t.Fatal("journal attachment folder was not included in the backup")
	}
	var manifest Manifest
	if err := json.Unmarshal(entries["manifest.json"], &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.RowCounts["focus"] != 1 {
		t.Fatalf("focus row count = %d, want 1", manifest.RowCounts["focus"])
	}
	if manifest.RowCounts["todos"] < 3 {
		t.Fatalf("todos row count = %d, want at least 3 (tasks + dependency)", manifest.RowCounts["todos"])
	}

	// Rewrite the backed-up database to the pre-M36 schema (no focus_sessions,
	// no task_dependencies, no tasks.start_date and matching old migration
	// versions), then restore it and verify the current migrations run.
	legacyDir := t.TempDir()
	legacyPath := filepath.Join(legacyDir, "persona.db")
	if err := os.WriteFile(legacyPath, entries["persona.db"], 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite3", legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`PRAGMA journal_mode = DELETE`); err != nil {
		_ = raw.Close()
		t.Fatal(err)
	}
	for _, q := range []string{
		`ALTER TABLE tasks DROP COLUMN start_date`,
		`DROP TABLE task_dependencies`,
		`DROP TABLE focus_sessions`,
		`DELETE FROM schema_migrations WHERE module = 'focus' OR (module = 'todos' AND version = 3)`,
	} {
		if _, err := raw.Exec(q); err != nil {
			_ = raw.Close()
			t.Fatalf("legacy rewrite %q: %v", q, err)
		}
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	legacyBytes, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(legacyBytes)
	manifest.DatabaseSHA256 = hex.EncodeToString(sum[:])
	manifestRaw, _ := json.Marshal(manifest)
	entries["persona.db"] = legacyBytes
	entries["manifest.json"] = manifestRaw
	legacyZip := filepath.Join(t.TempDir(), "persona-backup-20260304-110000.zip")
	fw, err := os.Create(legacyZip)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(fw)
	for name, data := range entries {
		w, _ := zw.Create(name)
		_, _ = w.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := fw.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.RestoreBackup(context.Background(), legacyZip); err != nil {
		t.Fatalf("restore legacy backup: %v", err)
	}
	var startDateCol int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM pragma_table_info('tasks') WHERE name = 'start_date'`).Scan(&startDateCol); err != nil || startDateCol != 1 {
		t.Fatalf("tasks.start_date was not migrated: %d (%v)", startDateCol, err)
	}
	for _, table := range []string{"task_dependencies", "focus_sessions"} {
		var n int
		if err := st.DB().QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&n); err != nil || n != 1 {
			t.Fatalf("%s table was not recreated by migration: %d (%v)", table, n, err)
		}
	}
	if got := countBackupRows(t, st, "tasks"); got != 2 {
		t.Fatalf("legacy tasks lost during restore/migration: %d", got)
	}
	if got := countBackupRows(t, st, "focus_sessions"); got != 0 {
		t.Fatalf("focus_sessions should be empty for legacy backup: %d", got)
	}
}

func countBackupRows(t *testing.T, st *store.Store, table string) int {
	t.Helper()
	var n int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM ` + strings.TrimSpace(table)).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}
