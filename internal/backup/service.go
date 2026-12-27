package backup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"persona/internal/modules"
	"persona/internal/store"
)

// moduleTables lists the tables owned by each module for manifest row counts.
var moduleTables = map[string][]string{
	"core":        {"settings", "tags", "tag_links", "attachments", "activity_log"},
	"projects":    {"projects", "boards", "board_columns", "project_collaborators", "project_updates"},
	"todos":       {"tasks", "task_dependencies", "task_checklist_items", "task_comments"},
	"habits":      {"habits", "habit_logs", "habit_slips", "habit_urges"},
	"journal":     {"journal_entries"},
	"goals":       {"goals", "goal_milestones"},
	"notes":       {"notebooks", "notes", "note_links", "brainstorm_cards", "note_templates", "obsidian_vaults", "obsidian_files"},
	"bookmarks":   {"bookmark_collections", "bookmarks", "bookmark_highlights"},
	"media":       {"media_entries", "media_events"},
	"skills":      {"skills", "skill_logs", "skill_goals", "skill_resources", "skill_certificates"},
	"schedule":    {"calendar_books", "ics_subscriptions", "events", "event_links", "event_reminder_fires"},
	"business":    {"clients", "deal_stages", "deals", "products", "invoices", "invoice_items", "payments", "money_categories", "money_entries", "time_entries", "budgets", "recurring_money_rules", "subscription_price_history"},
	"money":       {"finance_currencies", "finance_rates", "finance_wallets", "finance_categories", "finance_budgets", "finance_transactions", "finance_transfers", "finance_subscriptions", "finance_subscription_history", "finance_recurring_rules", "finance_plan_items"},
	"whiteboards": {"whiteboards", "whiteboard_nodes", "whiteboard_edges"},
	"ai":          {"ai_providers", "ai_models", "ai_chat_sessions", "ai_chat_messages", "audit_log", "ai_automations", "ai_automation_runs"},
	"mcp":         {"mcp_servers", "mcp_server_tools", "mcp_call_log"},
	"focus":       {"focus_sessions"},
	"analysis":    {"reports", "weekly_reviews"},
}

// ModuleOrders is the fixed module order used in row counts.
var moduleOrder = []string{"core", "projects", "todos", "habits", "journal", "goals", "notes", "bookmarks", "media", "skills", "schedule", "business", "money", "whiteboards", "focus", "ai", "mcp", "analysis"}

// Service creates, validates, lists, prunes and restores backups and runs the
// backup scheduler.
type Service struct {
	db         *store.Store
	registry   *modules.Registry
	dataDir    string
	attachDir  string
	exportsDir string
	version    string
	emit       func(name string, payload any)

	notesExporter func() (path, fileName string, count int, err error)

	now func() time.Time
	ctx context.Context

	backupMu  sync.Mutex
	restoreMu sync.Mutex

	schedStartOnce sync.Once
	schedStopOnce  sync.Once
	schedStop      chan struct{}
	schedMu        sync.Mutex
}

// NewService builds the backup service for the given data folder.
func NewService(st *store.Store, reg *modules.Registry, dataDir, version string) *Service {
	return &Service{
		db:         st,
		registry:   reg,
		dataDir:    dataDir,
		attachDir:  filepath.Join(dataDir, "attachments"),
		exportsDir: filepath.Join(dataDir, "exports"),
		version:    version,
		now:        time.Now,
		ctx:        context.Background(),
		schedStop:  make(chan struct{}),
	}
}

// SetRegistry wires the module registry used for migrations after restore.
func (s *Service) SetRegistry(reg *modules.Registry) { s.registry = reg }

// SetContext stores the runtime context.
func (s *Service) SetContext(ctx context.Context) {
	if ctx != nil {
		s.ctx = ctx
	}
}

// Context returns the runtime context.
func (s *Service) Context() context.Context { return s.ctx }

// SetEmit wires the UI event emitter.
func (s *Service) SetEmit(fn func(name string, payload any)) { s.emit = fn }

// SetNoteExporter wires the notes module's Markdown zip export.
func (s *Service) SetNoteExporter(fn func() (path, fileName string, count int, err error)) {
	s.notesExporter = fn
}

func (s *Service) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

func nowRFC() string { return time.Now().UTC().Format(time.RFC3339) }

func (s *Service) setting(key, def string) string {
	if v, ok, _ := s.db.GetSetting(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

// --- Settings ---

const (
	scheduleOff     = "off"
	scheduleOnStart = "on_start"
	scheduleDaily   = "daily"
	scheduleWeekly  = "weekly"
)

var weekdays = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

func isValidClock(raw string) bool {
	_, err := time.Parse("15:04", raw)
	return err == nil && len(raw) == 5
}

func (s *Service) retention() int {
	raw := s.setting("backup_retention", "10")
	n := 0
	for _, r := range raw {
		if r < '0' || r > '9' {
			return 10
		}
		n = n*10 + int(r-'0')
		if n > 100 {
			return 100
		}
	}
	if n < 1 {
		return 10
	}
	return n
}

// GetSchedule returns the backup folder and schedule settings.
func (s *Service) GetSchedule() (ScheduleSettings, error) {
	out := ScheduleSettings{
		Folder:       s.setting("backup_folder", ""),
		Schedule:     s.setting("backup_schedule", scheduleOff),
		Time:         s.setting("backup_time", "10:00"),
		Weekday:      s.setting("backup_weekday", "sunday"),
		Retention:    s.retention(),
		LastBackupAt: s.setting("backup_last_at", ""),
	}
	switch out.Schedule {
	case scheduleOff, scheduleOnStart, scheduleDaily, scheduleWeekly:
	default:
		out.Schedule = scheduleOff
	}
	if !isValidClock(out.Time) {
		out.Time = "10:00"
	}
	validDay := false
	for _, d := range weekdays {
		if strings.EqualFold(out.Weekday, d) {
			out.Weekday = d
			validDay = true
			break
		}
	}
	if !validDay {
		out.Weekday = "sunday"
	}
	return out, nil
}

// SetSchedule validates and stores the schedule settings.
func (s *Service) SetSchedule(in ScheduleSettings) error {
	in.Folder = strings.TrimSpace(in.Folder)
	if in.Folder != "" {
		abs, err := filepath.Abs(in.Folder)
		if err != nil {
			return err
		}
		in.Folder = abs
	}
	in.Schedule = strings.ToLower(strings.TrimSpace(in.Schedule))
	if in.Schedule == "" {
		in.Schedule = scheduleOff
	}
	switch in.Schedule {
	case scheduleOff, scheduleOnStart, scheduleDaily, scheduleWeekly:
	default:
		return errors.New("schedule must be off, on_start, daily or weekly")
	}
	in.Time = strings.TrimSpace(in.Time)
	if !isValidClock(in.Time) {
		return errors.New("backup time must use HH:MM")
	}
	in.Weekday = strings.ToLower(strings.TrimSpace(in.Weekday))
	validDay := false
	for _, d := range weekdays {
		if in.Weekday == d {
			validDay = true
			break
		}
	}
	if !validDay {
		return errors.New("backup weekday must be a weekday name")
	}
	if in.Retention < 1 || in.Retention > 100 {
		return errors.New("retention must be between 1 and 100 backups")
	}
	pairs := [][2]string{
		{"backup_folder", in.Folder},
		{"backup_schedule", in.Schedule},
		{"backup_time", in.Time},
		{"backup_weekday", in.Weekday},
		{"backup_retention", fmt.Sprintf("%d", in.Retention)},
	}
	for _, p := range pairs {
		if err := s.db.SetSetting(p[0], p[1]); err != nil {
			return err
		}
	}
	s.emitEvent("backup:changed", map[string]any{"action": "schedule"})
	return nil
}

// SetFolder sets and creates the backup folder.
func (s *Service) SetFolder(dir string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		if err := s.db.SetSetting("backup_folder", ""); err != nil {
			return err
		}
		s.emitEvent("backup:changed", map[string]any{"action": "folder"})
		return nil
	}
	target, err := NewFolderTarget(dir)
	if err != nil {
		return err
	}
	if err := s.db.SetSetting("backup_folder", target.LocalDir()); err != nil {
		return err
	}
	s.emitEvent("backup:changed", map[string]any{"action": "folder"})
	return nil
}

// Status returns the Backup & Data screen payload.
func (s *Service) Status() (Status, error) {
	sch, err := s.GetSchedule()
	if err != nil {
		return Status{}, err
	}
	schema, _ := s.db.AppliedMigrations()
	backups, err := s.ListBackups()
	if err != nil {
		return Status{}, err
	}
	return Status{
		Folder:        sch.Folder,
		Schedule:      sch,
		DataDir:       s.dataDir,
		AppVersion:    s.version,
		SchemaVersion: schema,
		Backups:       backups,
	}, nil
}

// ListBackups returns backup files in the configured folder, newest first.
func (s *Service) ListBackups() ([]BackupFile, error) {
	folder := s.setting("backup_folder", "")
	if folder == "" {
		return []BackupFile{}, nil
	}
	target, err := NewFolderTarget(folder)
	if err != nil {
		return nil, err
	}
	files, err := target.List(context.Background())
	if err != nil {
		return nil, err
	}
	if files == nil {
		files = []BackupFile{}
	}
	return files, nil
}

// --- Backup creation ---

// CreateBackup writes a new backup zip to the configured folder and applies
// retention.
func (s *Service) CreateBackup(ctx context.Context) (Result, error) {
	folder := s.setting("backup_folder", "")
	if folder == "" {
		return Result{}, errors.New("choose a backup folder first")
	}
	return s.createBackupIn(ctx, folder, backupPrefix, true)
}

func (s *Service) createBackupIn(ctx context.Context, folder, prefix string, normal bool) (Result, error) {
	s.backupMu.Lock()
	defer s.backupMu.Unlock()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	target, err := NewFolderTarget(folder)
	if err != nil {
		return Result{}, err
	}
	now := s.now()
	zipPath, manifest, cleanup, err := s.buildBackupZip(ctx, now)
	if err != nil {
		return Result{}, err
	}
	defer cleanup()
	f, err := os.Open(zipPath)
	if err != nil {
		return Result{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Result{}, err
	}
	name := prefix + now.Format("20060102-150405") + ".zip"
	if err := target.Save(ctx, name, f); err != nil {
		return Result{}, err
	}
	res := Result{
		FileName:  name,
		Path:      filepath.Join(target.LocalDir(), name),
		SizeBytes: info.Size(),
		Manifest:  manifest,
	}
	if normal {
		removed, _ := s.applyRetention(ctx, target, s.retention())
		res.Removed = removed
		_ = s.db.SetSetting("backup_last_at", now.UTC().Format(time.RFC3339))
	}
	s.emitEvent("backup:changed", map[string]any{"action": "backup", "file": name})
	return res, nil
}

func (s *Service) applyRetention(ctx context.Context, target Target, keep int) (int, error) {
	if keep < 1 {
		keep = 10
	}
	files, err := target.List(ctx)
	if err != nil {
		return 0, err
	}
	backups := make([]BackupFile, 0, len(files))
	for _, f := range files {
		if IsBackupFile(f.Name) {
			backups = append(backups, f)
		}
	}
	sort.Slice(backups, func(i, j int) bool { return backups[i].Name > backups[j].Name })
	removed := 0
	for i := keep; i < len(backups); i++ {
		if err := target.Delete(ctx, backups[i].Name); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

type attachmentEntry struct {
	rel  string
	full string
}

// buildBackupZip makes a consistent database snapshot, hashes it and writes
// the zip to a temporary file. The caller must call cleanup.
func (s *Service) buildBackupZip(ctx context.Context, now time.Time) (string, Manifest, func(), error) {
	// Keep temporary files inside Persona's data folder. Android's process
	// temp directory (/data/local/tmp) is not writable by apps, and the data
	// folder is guaranteed to exist and be writable on every platform.
	tmpDir, err := os.MkdirTemp(s.dataDir, "persona-backup-*")
	cleanup := func() { _ = os.RemoveAll(tmpDir) }
	if err != nil {
		return "", Manifest{}, cleanup, err
	}
	snapshot := filepath.Join(tmpDir, "persona.db")
	if err := s.snapshotDatabase(ctx, snapshot); err != nil {
		cleanup()
		return "", Manifest{}, cleanup, err
	}
	if err := scrubSnapshot(snapshot); err != nil {
		cleanup()
		return "", Manifest{}, cleanup, fmt.Errorf("could not prepare the database snapshot: %w", err)
	}
	dbHash, err := fileSHA256(snapshot)
	if err != nil {
		cleanup()
		return "", Manifest{}, cleanup, err
	}
	schemaVersion, _ := s.db.AppliedMigrations()
	settings, err := s.nonSecretSettings()
	if err != nil {
		cleanup()
		return "", Manifest{}, cleanup, err
	}
	settingsJSON, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		cleanup()
		return "", Manifest{}, cleanup, err
	}
	attachments, err := s.listAttachments()
	if err != nil {
		cleanup()
		return "", Manifest{}, cleanup, err
	}
	counts, err := s.rowCounts()
	if err != nil {
		cleanup()
		return "", Manifest{}, cleanup, err
	}
	manifest := Manifest{
		AppVersion:      s.version,
		SchemaVersion:   schemaVersion,
		CreatedAt:       now.UTC().Format(time.RFC3339),
		RowCounts:       counts,
		AttachmentCount: len(attachments),
		DatabaseSHA256:  dbHash,
	}
	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		cleanup()
		return "", Manifest{}, cleanup, err
	}

	tmpZip, err := os.CreateTemp(tmpDir, "persona-backup-*.zip")
	if err != nil {
		cleanup()
		return "", Manifest{}, cleanup, err
	}
	zipPath := tmpZip.Name()
	fail := func(err error) (string, Manifest, func(), error) {
		_ = tmpZip.Close()
		_ = os.Remove(zipPath)
		cleanup()
		return "", Manifest{}, func() {}, err
	}
	zw := zip.NewWriter(tmpZip)
	writeBytes := func(name string, data []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	if err := writeBytes("manifest.json", manifestJSON); err != nil {
		_ = zw.Close()
		return fail(err)
	}
	if err := writeBytes("settings.json", settingsJSON); err != nil {
		_ = zw.Close()
		return fail(err)
	}
	if err := addFileToZip(zw, "persona.db", snapshot); err != nil {
		_ = zw.Close()
		return fail(err)
	}
	for _, a := range attachments {
		if err := addFileToZip(zw, "attachments/"+a.rel, a.full); err != nil {
			_ = zw.Close()
			return fail(err)
		}
	}
	if err := zw.Close(); err != nil {
		return fail(err)
	}
	if err := tmpZip.Close(); err != nil {
		_ = os.Remove(zipPath)
		cleanup()
		return "", Manifest{}, func() {}, err
	}
	return zipPath, manifest, func() {
		_ = os.Remove(zipPath)
		cleanup()
	}, nil
}

func (s *Service) snapshotDatabase(ctx context.Context, dest string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Stat(dest); err == nil {
		return errors.New("snapshot target already exists")
	}
	escaped := strings.ReplaceAll(dest, "'", "''")
	_, err := s.db.DB().ExecContext(ctx, "VACUUM INTO '"+escaped+"'")
	if err != nil {
		return fmt.Errorf("could not make the database snapshot: %w", err)
	}
	return nil
}

// scrubSnapshot removes device-local Cloud Sync state and sync settings from
// the backup copy so backups never carry sync credentials/configuration,
// device mappings or sync bookkeeping. Restoring on a device rebuilds fresh
// sync metadata through migrations.
func scrubSnapshot(path string) error {
	db, err := sql.Open("sqlite3", "file:"+path+"?_busy_timeout=5000")
	if err != nil {
		return err
	}
	defer db.Close()
	for _, table := range []string{"sync_local", "sync_attachments", "sync_meta"} {
		var name string
		err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&name)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := db.Exec(`DELETE FROM ` + table); err != nil {
			return err
		}
	}
	var hasSettings string
	if err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'settings'`).Scan(&hasSettings); err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return err
	}
	_, err = db.Exec(`DELETE FROM settings WHERE substr(key, 1, 5) = 'sync_'`)
	return err
}

func addFileToZip(zw *zip.Writer, name, path string) error {
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return err
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = name
	header.Method = zip.Deflate
	w, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, src)
	return err
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func isSecretSetting(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	for _, bad := range []string{"token", "secret", "password", "api_key", "apikey", "private_key", "credential"} {
		if strings.Contains(k, bad) {
			return true
		}
	}
	return strings.HasSuffix(k, "_key") || k == "key"
}

func (s *Service) nonSecretSettings() (map[string]string, error) {
	all, err := s.db.AllSettings()
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for k, v := range all {
		if isSecretSetting(k) || strings.HasPrefix(strings.ToLower(strings.TrimSpace(k)), "sync_") {
			continue
		}
		out[k] = v
	}
	return out, nil
}

func (s *Service) rowCounts() (map[string]int, error) {
	out := map[string]int{}
	for _, module := range moduleOrder {
		total := 0
		for _, table := range moduleTables[module] {
			var n int
			if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err == nil {
				total += n
			}
		}
		out[module] = total
	}
	return out, nil
}

func (s *Service) listAttachments() ([]attachmentEntry, error) {
	out := []attachmentEntry{}
	info, err := os.Stat(s.attachDir)
	if err != nil || !info.IsDir() {
		return out, nil
	}
	err = filepath.WalkDir(s.attachDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(s.attachDir, path)
		if err != nil {
			return err
		}
		out = append(out, attachmentEntry{rel: filepath.ToSlash(rel), full: path})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	return out, nil
}

// ExportNotes exports all active notes as one zip of Markdown files through
// the notes module.
func (s *Service) ExportNotes() (NotesExport, error) {
	if s.notesExporter == nil {
		return NotesExport{}, errors.New("notes export is not available")
	}
	path, fileName, count, err := s.notesExporter()
	if err != nil {
		return NotesExport{}, err
	}
	return NotesExport{Path: path, FileName: fileName, Count: count}, nil
}
