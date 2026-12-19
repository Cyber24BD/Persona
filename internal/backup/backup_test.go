package backup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"persona/internal/modules"
	"persona/internal/store"
)

type testModule struct{ modules.Base }

func (testModule) Name() string { return "testmod" }
func (testModule) Migrations() []store.Migration {
	return []store.Migration{{
		Version: 1,
		Name:    "test items",
		SQL:     `CREATE TABLE test_items (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT NOT NULL);`,
	}}
}

type fixture struct {
	svc       *Service
	st        *store.Store
	dataDir   string
	backupDir string
	now       time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dataDir := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(filepath.Join(dataDir, "attachments", "notes"), 0o700); err != nil {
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
	reg := modules.NewRegistry(testModule{})
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	svc := NewService(st, reg, dataDir, "9.9.9")
	svc.now = func() time.Time { return time.Date(2026, 3, 4, 12, 0, 0, 0, time.Local) }
	f := &fixture{
		svc:       svc,
		st:        st,
		dataDir:   dataDir,
		backupDir: filepath.Join(t.TempDir(), "backups"),
		now:       time.Date(2026, 3, 4, 12, 0, 0, 0, time.Local),
	}
	if err := svc.SetFolder(f.backupDir); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) setNow(t time.Time) {
	f.now = t
	f.svc.now = func() time.Time { return t }
}

func zipEntries(t *testing.T, path string) map[string][]byte {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	out := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = data
	}
	return out
}

func TestBackupZipContentsAndManifest(t *testing.T) {
	f := newFixture(t)
	if err := f.st.SetSetting("profile_name", "Sam"); err != nil {
		t.Fatal(err)
	}
	if err := f.st.SetSetting("mcp_token", "super-secret-token"); err != nil {
		t.Fatal(err)
	}
	if err := f.st.SetSetting("ai_api_key", "sk-secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.DB().Exec(`INSERT INTO test_items(title) VALUES('one'), ('two')`); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dataDir, "attachments", "notes", "abc.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := f.svc.CreateBackup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.FileName != "persona-backup-20260304-120000.zip" {
		t.Fatalf("unexpected file name %q", res.FileName)
	}
	if res.Path != filepath.Join(f.backupDir, res.FileName) {
		t.Fatalf("unexpected path %q", res.Path)
	}
	entries := zipEntries(t, res.Path)
	for _, want := range []string{"manifest.json", "settings.json", "persona.db", "attachments/notes/abc.txt"} {
		if _, ok := entries[want]; !ok {
			t.Fatalf("missing zip entry %q", want)
		}
	}
	if string(entries["attachments/notes/abc.txt"]) != "hello" {
		t.Fatalf("attachment content mismatch")
	}

	var m Manifest
	if err := json.Unmarshal(entries["manifest.json"], &m); err != nil {
		t.Fatal(err)
	}
	if m.AppVersion != "9.9.9" {
		t.Fatalf("app version = %q", m.AppVersion)
	}
	if m.SchemaVersion != 2 {
		t.Fatalf("schema version = %d, want 2", m.SchemaVersion)
	}
	if m.AttachmentCount != 1 {
		t.Fatalf("attachment count = %d", m.AttachmentCount)
	}
	if m.RowCounts["core"] == 0 {
		t.Fatalf("core row count = 0")
	}
	sum := sha256.Sum256(entries["persona.db"])
	if m.DatabaseSHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("database checksum mismatch")
	}

	var settings map[string]string
	if err := json.Unmarshal(entries["settings.json"], &settings); err != nil {
		t.Fatal(err)
	}
	if settings["profile_name"] != "Sam" {
		t.Fatalf("profile_name missing from settings.json")
	}
	for k := range settings {
		if k == "mcp_token" || k == "ai_api_key" {
			t.Fatalf("secret setting %q leaked into backup", k)
		}
	}

	got, err := f.svc.ValidateBackup(res.Path)
	if err != nil {
		t.Fatalf("validate failed: %v", err)
	}
	if got.DatabaseSHA256 != m.DatabaseSHA256 {
		t.Fatalf("validated manifest mismatch")
	}

	status, err := f.svc.Status()
	if err != nil {
		t.Fatal(err)
	}
	if len(status.Backups) != 1 || status.Backups[0].Name != res.FileName {
		t.Fatalf("unexpected backups list: %+v", status.Backups)
	}
	if status.Schedule.LastBackupAt == "" {
		t.Fatalf("last backup time not set")
	}
}

func TestRetentionKeepsNewestAndIgnoresOtherFiles(t *testing.T) {
	f := newFixture(t)
	sch, err := f.svc.GetSchedule()
	if err != nil {
		t.Fatal(err)
	}
	sch.Retention = 2
	if err := f.svc.SetSchedule(sch); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(f.backupDir, "my-notes.txt")
	if err := os.WriteFile(other, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	safety := filepath.Join(f.backupDir, "persona-safety-20200101-000000.zip")
	if err := os.WriteFile(safety, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}

	var names []string
	for i := 0; i < 3; i++ {
		f.setNow(time.Date(2026, 3, 4, 12, 0, i, 0, time.Local))
		res, err := f.svc.CreateBackup(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, res.FileName)
	}
	files, err := os.ReadDir(f.backupDir)
	if err != nil {
		t.Fatal(err)
	}
	remaining := map[string]bool{}
	for _, e := range files {
		remaining[e.Name()] = true
	}
	if !remaining[names[1]] || !remaining[names[2]] {
		t.Fatalf("newest backups were removed: %v", remaining)
	}
	if remaining[names[0]] {
		t.Fatalf("oldest backup was not removed: %s", names[0])
	}
	if !remaining["my-notes.txt"] || !remaining["persona-safety-20200101-000000.zip"] {
		t.Fatalf("non-backup files were removed: %v", remaining)
	}
	if len(remaining) != 4 {
		t.Fatalf("unexpected file count %d: %v", len(remaining), remaining)
	}
}

func TestRestoreRoundTripWithSafetyBackup(t *testing.T) {
	f := newFixture(t)
	if err := f.st.SetSetting("profile_name", "Sam"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.DB().Exec(`INSERT INTO test_items(title) VALUES('one')`); err != nil {
		t.Fatal(err)
	}
	attach := filepath.Join(f.dataDir, "attachments", "notes", "abc.txt")
	if err := os.WriteFile(attach, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	res, err := f.svc.CreateBackup(ctx)
	if err != nil {
		t.Fatal(err)
	}

	// Change data after the backup.
	if err := f.st.SetSetting("profile_name", "Changed"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.DB().Exec(`INSERT INTO test_items(title) VALUES('two')`); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dataDir, "attachments", "notes", "extra.txt"), []byte("extra"), 0o600); err != nil {
		t.Fatal(err)
	}

	f.setNow(time.Date(2026, 3, 4, 13, 0, 0, 0, time.Local))
	rr, err := f.svc.RestoreBackup(ctx, res.Path)
	if err != nil {
		t.Fatal(err)
	}
	if rr.SafetyBackup == "" {
		t.Fatalf("no safety backup reported")
	}
	if !strings.Contains(filepath.Base(rr.SafetyBackup), "persona-safety-") {
		t.Fatalf("unexpected safety backup name %q", rr.SafetyBackup)
	}
	if _, err := os.Stat(rr.SafetyBackup); err != nil {
		t.Fatalf("safety backup file missing: %v", err)
	}
	// The safety backup holds the pre-restore state.
	safetyEntries := zipEntries(t, rr.SafetyBackup)
	var safetySettings map[string]string
	if err := json.Unmarshal(safetyEntries["settings.json"], &safetySettings); err != nil {
		t.Fatal(err)
	}
	if safetySettings["profile_name"] != "Changed" {
		t.Fatalf("safety backup did not keep pre-restore settings")
	}

	// Restored state.
	if v, ok, _ := f.st.GetSetting("profile_name"); !ok || v != "Sam" {
		t.Fatalf("profile_name = %q, want Sam", v)
	}
	var items int
	if err := f.st.DB().QueryRow(`SELECT COUNT(*) FROM test_items`).Scan(&items); err != nil {
		t.Fatal(err)
	}
	if items != 1 {
		t.Fatalf("test_items count = %d, want 1", items)
	}
	if _, err := os.Stat(attach); err != nil {
		t.Fatalf("restored attachment missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.dataDir, "attachments", "notes", "extra.txt")); !os.IsNotExist(err) {
		t.Fatalf("extra attachment was not removed")
	}
	// The restored settings contain the backup folder from backup time, so the
	// backup service still works.
	if _, err := f.svc.CreateBackup(ctx); err != nil {
		t.Fatalf("backup after restore failed: %v", err)
	}
}

func TestValidateRejectsBadChecksumAndNewerSchema(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	res, err := f.svc.CreateBackup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	good := zipEntries(t, res.Path)
	var manifest Manifest
	if err := json.Unmarshal(good["manifest.json"], &manifest); err != nil {
		t.Fatal(err)
	}

	rewrite := func(name string, mutate func(m *Manifest, entries map[string][]byte)) string {
		t.Helper()
		entries := map[string][]byte{}
		for k, v := range good {
			entries[k] = append([]byte(nil), v...)
		}
		mutate(&manifest, entries)
		out := filepath.Join(t.TempDir(), name)
		zwFile, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(zwFile)
		for k, v := range entries {
			w, err := zw.Create(k)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write(v); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := zwFile.Close(); err != nil {
			t.Fatal(err)
		}
		return out
	}

	// Bad database checksum.
	badDB := rewrite("bad-db.zip", func(m *Manifest, entries map[string][]byte) {
		entries["persona.db"] = append(entries["persona.db"], []byte("tamper")...)
	})
	if _, err := f.svc.ValidateBackup(badDB); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("expected checksum error, got %v", err)
	}

	// Newer schema version.
	newer := rewrite("newer.zip", func(m *Manifest, entries map[string][]byte) {
		m.SchemaVersion = 99
		raw, _ := json.Marshal(m)
		entries["manifest.json"] = raw
	})
	if _, err := f.svc.ValidateBackup(newer); err == nil || !strings.Contains(err.Error(), "newer schema") {
		t.Fatalf("expected newer schema error, got %v", err)
	}
	if _, err := f.svc.RestoreBackup(ctx, newer); err == nil {
		t.Fatalf("restore of newer schema should fail")
	}

	// Missing manifest.
	noManifest := rewrite("no-manifest.zip", func(m *Manifest, entries map[string][]byte) {
		delete(entries, "manifest.json")
	})
	if _, err := f.svc.ValidateBackup(noManifest); err == nil {
		t.Fatalf("expected error for missing manifest")
	}

	// Unsafe path.
	unsafe := rewrite("unsafe.zip", func(m *Manifest, entries map[string][]byte) {
		entries["attachments/../../evil.txt"] = []byte("x")
	})
	if _, err := f.svc.ValidateBackup(unsafe); err == nil || !strings.Contains(err.Error(), "unsafe") {
		t.Fatalf("expected unsafe path error, got %v", err)
	}
}

func TestRestoreRefusesNewerSchemaBeforeSafetyBackup(t *testing.T) {
	f := newFixture(t)
	res, err := f.svc.CreateBackup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// Make a fake newer backup by changing manifest schema version.
	entries := zipEntries(t, res.Path)
	var m Manifest
	if err := json.Unmarshal(entries["manifest.json"], &m); err != nil {
		t.Fatal(err)
	}
	m.SchemaVersion = 50
	raw, _ := json.Marshal(m)
	entries["manifest.json"] = raw
	path := filepath.Join(t.TempDir(), "persona-backup-20990101-000000.zip")
	fw, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(fw)
	for k, v := range entries {
		w, _ := zw.Create(k)
		_, _ = w.Write(v)
	}
	_ = zw.Close()
	_ = fw.Close()

	if _, err := f.svc.RestoreBackup(context.Background(), path); err == nil {
		t.Fatalf("restore should refuse a newer schema")
	}
	files, _ := os.ReadDir(f.backupDir)
	for _, e := range files {
		if strings.HasPrefix(e.Name(), "persona-safety-") {
			t.Fatalf("safety backup was made for a refused restore")
		}
	}
}

func TestSchedulerDailyWeeklyAndOnStart(t *testing.T) {
	ctx := context.Background()
	_ = ctx
	f := newFixture(t)
	countBackups := func() int {
		files, err := os.ReadDir(f.backupDir)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, e := range files {
			if strings.HasPrefix(e.Name(), "persona-backup-") {
				n++
			}
		}
		return n
	}

	// Daily at 21:00.
	sch, _ := f.svc.GetSchedule()
	sch.Schedule = "daily"
	sch.Time = "21:00"
	sch.Retention = 5
	if err := f.svc.SetSchedule(sch); err != nil {
		t.Fatal(err)
	}
	f.setNow(time.Date(2026, 3, 4, 20, 59, 0, 0, time.Local))
	f.svc.runScheduled(f.now)
	if n := countBackups(); n != 0 {
		t.Fatalf("backup ran before time: %d", n)
	}
	f.setNow(time.Date(2026, 3, 4, 21, 0, 0, 0, time.Local))
	f.svc.runScheduled(f.now)
	if n := countBackups(); n != 1 {
		t.Fatalf("expected 1 backup, got %d", n)
	}
	// Same day again does nothing.
	f.setNow(time.Date(2026, 3, 4, 22, 0, 0, 0, time.Local))
	f.svc.runScheduled(f.now)
	if n := countBackups(); n != 1 {
		t.Fatalf("backup ran twice in one day: %d", n)
	}
	// Next day runs again.
	f.setNow(time.Date(2026, 3, 5, 21, 1, 0, 0, time.Local))
	f.svc.runScheduled(f.now)
	if n := countBackups(); n != 2 {
		t.Fatalf("expected 2 backups, got %d", n)
	}

	// Weekly on Sunday at 18:00 (2026-03-08 is a Sunday).
	f2 := newFixture(t)
	sch2, _ := f2.svc.GetSchedule()
	sch2.Schedule = "weekly"
	sch2.Time = "18:00"
	sch2.Weekday = "sunday"
	sch2.Retention = 5
	if err := f2.svc.SetSchedule(sch2); err != nil {
		t.Fatal(err)
	}
	f2.setNow(time.Date(2026, 3, 7, 18, 30, 0, 0, time.Local)) // Saturday
	f2.svc.runScheduled(f2.now)
	if files, _ := os.ReadDir(f2.backupDir); len(files) != 0 {
		t.Fatalf("weekly backup ran on the wrong day")
	}
	f2.setNow(time.Date(2026, 3, 8, 17, 59, 0, 0, time.Local))
	f2.svc.runScheduled(f2.now)
	if files, _ := os.ReadDir(f2.backupDir); len(files) != 0 {
		t.Fatalf("weekly backup ran before time")
	}
	f2.setNow(time.Date(2026, 3, 8, 18, 0, 0, 0, time.Local))
	f2.svc.runScheduled(f2.now)
	if files, _ := os.ReadDir(f2.backupDir); len(files) != 1 {
		t.Fatalf("weekly backup did not run, files=%d", len(files))
	}
	// Same week does not run again.
	f2.setNow(time.Date(2026, 3, 11, 18, 30, 0, 0, time.Local))
	f2.svc.runScheduled(f2.now)
	if files, _ := os.ReadDir(f2.backupDir); len(files) != 1 {
		t.Fatalf("weekly backup ran twice in one week")
	}

	// On start: runs when no backup or older than 24h.
	f3 := newFixture(t)
	sch3, _ := f3.svc.GetSchedule()
	sch3.Schedule = "on_start"
	sch3.Retention = 5
	if err := f3.svc.SetSchedule(sch3); err != nil {
		t.Fatal(err)
	}
	f3.setNow(time.Date(2026, 3, 4, 12, 0, 0, 0, time.Local))
	f3.svc.checkOnStart(f3.now)
	if files, _ := os.ReadDir(f3.backupDir); len(files) != 1 {
		t.Fatalf("on_start backup did not run for missing backup")
	}
	// Recent backup: no new backup.
	f3.setNow(time.Date(2026, 3, 4, 23, 0, 0, 0, time.Local))
	f3.svc.checkOnStart(f3.now)
	if files, _ := os.ReadDir(f3.backupDir); len(files) != 1 {
		t.Fatalf("on_start backup ran when the last backup is fresh")
	}
	// Older than 24h: runs again.
	f3.setNow(time.Date(2026, 3, 6, 12, 30, 0, 0, time.Local))
	f3.svc.checkOnStart(f3.now)
	if files, _ := os.ReadDir(f3.backupDir); len(files) != 2 {
		t.Fatalf("on_start backup did not run after 24 hours")
	}
}

func TestSetFolderValidationAndNotesExport(t *testing.T) {
	f := newFixture(t)
	newDir := filepath.Join(t.TempDir(), "nested", "backup-dir")
	if err := f.svc.SetFolder(newDir); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(newDir)
	if err != nil || !info.IsDir() {
		t.Fatalf("backup folder was not created: %v", err)
	}
	filePath := filepath.Join(t.TempDir(), "not-a-folder.txt")
	if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.SetFolder(filePath); err == nil {
		t.Fatalf("expected error for a file path")
	}

	sch, _ := f.svc.GetSchedule()
	sch.Schedule = "sometimes"
	if err := f.svc.SetSchedule(sch); err == nil {
		t.Fatalf("expected error for bad schedule")
	}
	sch, _ = f.svc.GetSchedule()
	sch.Schedule = "daily"
	sch.Time = "25:99"
	if err := f.svc.SetSchedule(sch); err == nil {
		t.Fatalf("expected error for bad time")
	}
	sch, _ = f.svc.GetSchedule()
	sch.Schedule = "daily"
	sch.Time = "10:00"
	sch.Weekday = "funday"
	if err := f.svc.SetSchedule(sch); err == nil {
		t.Fatalf("expected error for bad weekday")
	}
	sch.Weekday = "sunday"
	sch.Retention = 0
	if err := f.svc.SetSchedule(sch); err == nil {
		t.Fatalf("expected error for bad retention")
	}
	sch.Retention = 255
	if err := f.svc.SetSchedule(sch); err == nil {
		t.Fatalf("expected error for too large retention")
	}

	// Notes export delegates to the wired exporter.
	f.svc.SetNoteExporter(func() (string, string, int, error) {
		return filepath.Join(f.dataDir, "exports", "persona-notes-1.zip"), "persona-notes-1.zip", 4, nil
	})
	out, err := f.svc.ExportNotes()
	if err != nil {
		t.Fatal(err)
	}
	if out.FileName != "persona-notes-1.zip" || out.Count != 4 {
		t.Fatalf("unexpected export result %+v", out)
	}
}

func TestCreateBackupNeedsFolder(t *testing.T) {
	f := newFixture(t)
	if err := f.svc.SetFolder(""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateBackup(context.Background()); err == nil {
		t.Fatalf("expected error when backup folder is not set")
	}
	status, err := f.svc.Status()
	if err != nil {
		t.Fatal(err)
	}
	if status.Folder != "" || len(status.Backups) != 0 {
		t.Fatalf("unexpected status with no folder: %+v", status)
	}
}

func TestBackupExcludesSyncStateAndRestoreKeepsItLocal(t *testing.T) {
	f := newFixture(t)
	if err := f.st.SetSetting("profile_name", "Sam"); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE sync_local (table_name TEXT NOT NULL, item_key TEXT NOT NULL, uid TEXT NOT NULL)`,
		`CREATE TABLE sync_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE sync_attachments (attachment_id INTEGER PRIMARY KEY, uid TEXT, sha256 TEXT, status TEXT)`,
	} {
		if _, err := f.st.DB().Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.st.DB().Exec(`INSERT INTO sync_local VALUES('notes', '1', 'uid1')`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.DB().Exec(`INSERT INTO sync_meta VALUES('last_error', 'boom'), ('space_id', 'abc')`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.DB().Exec(`INSERT INTO sync_attachments VALUES(1, 'uid1', 'sha', 'pending')`); err != nil {
		t.Fatal(err)
	}
	for _, kv := range [][2]string{
		{"sync_provider", "supabase"},
		{"sync_enabled", "1"},
		{"sync_supabase_url", "https://example.supabase.co"},
		{"sync_auto", "0"},
	} {
		if err := f.st.SetSetting(kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}
	res, err := f.svc.CreateBackup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	entries := zipEntries(t, res.Path)
	var settings map[string]string
	if err := json.Unmarshal(entries["settings.json"], &settings); err != nil {
		t.Fatal(err)
	}
	if settings["profile_name"] != "Sam" {
		t.Fatal("profile_name missing from backup settings")
	}
	for k := range settings {
		if strings.HasPrefix(k, "sync_") {
			t.Fatalf("sync setting %q leaked into settings.json", k)
		}
	}
	// Snapshot database must have empty sync metadata tables and no sync_* settings.
	snapPath := filepath.Join(t.TempDir(), "snapshot.db")
	if err := os.WriteFile(snapPath, entries["persona.db"], 0o600); err != nil {
		t.Fatal(err)
	}
	snap, err := store.Open(snapPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"sync_local", "sync_meta", "sync_attachments"} {
		var n int
		if err := snap.DB().QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
			t.Fatalf("snapshot table %s: %v", table, err)
		}
		if n != 0 {
			t.Fatalf("snapshot %s has %d rows", table, n)
		}
	}
	var syncSettings int
	if err := snap.DB().QueryRow(`SELECT COUNT(*) FROM settings WHERE substr(key,1,5)='sync_'`).Scan(&syncSettings); err != nil {
		t.Fatal(err)
	}
	if syncSettings != 0 {
		t.Fatalf("snapshot has %d sync settings", syncSettings)
	}
	_ = snap.Close()

	// Creating the backup must not scrub the live database.
	var live int
	if err := f.st.DB().QueryRow(`SELECT COUNT(*) FROM sync_local`).Scan(&live); err != nil || live != 1 {
		t.Fatalf("live sync_local changed: %d %v", live, err)
	}
	if v, ok, _ := f.st.GetSetting("sync_provider"); !ok || v != "supabase" {
		t.Fatalf("live sync_provider changed: %q %v", v, ok)
	}

	// Restoring the backup drops sync settings and metadata from the restored DB.
	if _, err := f.svc.RestoreBackup(context.Background(), res.Path); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if v, ok, _ := f.st.GetSetting("profile_name"); !ok || v != "Sam" {
		t.Fatalf("profile_name lost on restore: %q %v", v, ok)
	}
	if v, ok, _ := f.st.GetSetting("sync_provider"); ok {
		t.Fatalf("sync_provider restored: %q", v)
	}
	if err := f.st.DB().QueryRow(`SELECT COUNT(*) FROM sync_local`).Scan(&live); err != nil || live != 0 {
		t.Fatalf("restored sync_local not empty: %d %v", live, err)
	}
}

func TestRestoreArchiveLimits(t *testing.T) {
	entry := func(name string, uncompressed, compressed uint64) *zip.File {
		return &zip.File{FileHeader: zip.FileHeader{
			Name:               name,
			UncompressedSize64: uncompressed,
			CompressedSize64:   compressed,
		}}
	}
	symlink := entry("attachments/link", 4, 4)
	symlink.SetMode(os.ModeSymlink | 0o777)

	many := make([]*zip.File, maxRestoreEntries+1)
	for i := range many {
		many[i] = entry("attachments/f"+strconv.Itoa(i), 1, 1)
	}
	overflow := make([]*zip.File, 0, 5)
	for i := 0; i < 5; i++ {
		overflow = append(overflow, entry("attachments/chunk"+strconv.Itoa(i), maxRestoreEntryBytes, maxRestoreEntryBytes))
	}

	cases := []struct {
		name    string
		files   []*zip.File
		wantErr string
	}{
		{name: "too many entries", files: many, wantErr: "too many files"},
		{name: "oversized entry", files: []*zip.File{entry("attachments/huge.bin", maxRestoreEntryBytes+1, maxRestoreEntryBytes+1)}, wantErr: "too large"},
		{name: "compression ratio", files: []*zip.File{entry("attachments/bomb.bin", restoreRatioThresholdBytes+1, 1024)}, wantErr: "compression ratio"},
		{name: "total overflow", files: overflow, wantErr: "safe restore size limit"},
		{name: "symlink", files: []*zip.File{symlink}, wantErr: "symlink"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateRestoreZipLimits(tc.files)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("validateRestoreZipLimits() error = %v, want containing %q", err, tc.wantErr)
			}
		})
	}

	// Small, well-formed entries remain accepted.
	if err := validateRestoreZipLimits([]*zip.File{
		entry("manifest.json", 128, 100),
		entry("attachments/note.txt", 1024, 512),
	}); err != nil {
		t.Fatalf("valid archive rejected: %v", err)
	}

	f := newFixture(t)
	res, err := f.svc.CreateBackup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	entries := zipEntries(t, res.Path)

	writeArchive := func(name string, extra func(*zip.Writer)) string {
		t.Helper()
		out := filepath.Join(t.TempDir(), name)
		fw, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(fw)
		for k, v := range entries {
			w, err := zw.Create(k)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write(v); err != nil {
				t.Fatal(err)
			}
		}
		if extra != nil {
			extra(zw)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := fw.Close(); err != nil {
			t.Fatal(err)
		}
		return out
	}

	bomb := writeArchive("bomb.zip", func(zw *zip.Writer) {
		w, err := zw.Create("attachments/bomb.bin")
		if err != nil {
			t.Fatal(err)
		}
		chunk := make([]byte, 1<<20)
		for i := 0; i < 9; i++ {
			if _, err := w.Write(chunk); err != nil {
				t.Fatal(err)
			}
		}
	})
	if _, err := f.svc.ValidateBackup(bomb); err == nil || !strings.Contains(err.Error(), "compression ratio") {
		t.Fatalf("expected compression ratio error, got %v", err)
	}

	linked := writeArchive("symlink.zip", func(zw *zip.Writer) {
		hdr := &zip.FileHeader{Name: "attachments/link"}
		hdr.SetMode(os.ModeSymlink | 0o777)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("target")); err != nil {
			t.Fatal(err)
		}
	})
	if _, err := f.svc.ValidateBackup(linked); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink error, got %v", err)
	}

	crowded := writeArchive("too-many.zip", func(zw *zip.Writer) {
		for i := 0; i < maxRestoreEntries; i++ {
			if _, err := zw.Create("attachments/f" + strconv.Itoa(i)); err != nil {
				t.Fatal(err)
			}
		}
	})
	if _, err := f.svc.ValidateBackup(crowded); err == nil || !strings.Contains(err.Error(), "too many files") {
		t.Fatalf("expected too many files error, got %v", err)
	}

	// Bounded extraction aborts oversized entries and removes the partial file.
	small := filepath.Join(t.TempDir(), "extract.zip")
	fw, err := os.Create(small)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(fw)
	w, err := zw.Create("attachments/large.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(make([]byte, 4096)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := fw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(small)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	dest := filepath.Join(t.TempDir(), "out", "large.bin")
	if _, err := extractZipToFileLimited(zr.File[0], dest, 1024); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("expected extraction limit error, got %v", err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("partial extraction file was not removed: %v", err)
	}
}
