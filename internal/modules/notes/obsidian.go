package notes

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxObsidianFiles = 5000
	maxObsidianBody  = maxBodyLen
)

const obsidianVaultSelect = `SELECT id, name, path, enabled, push_local, last_sync_at, last_error, last_stats_json, created_at, updated_at FROM obsidian_vaults`

func scanObsidianVaultRow(sc rowScanner) (ObsidianVault, error) {
	var v ObsidianVault
	var enabled, pushLocal int
	var statsRaw string
	err := sc.Scan(&v.ID, &v.Name, &v.Path, &enabled, &pushLocal, &v.LastSyncAt, &v.LastError, &statsRaw, &v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		return v, err
	}
	v.Enabled = enabled != 0
	v.PushLocal = pushLocal != 0
	v.LastStats = ObsidianSyncStats{Errors: []string{}, ConflictNotes: []string{}}
	if strings.TrimSpace(statsRaw) != "" {
		_ = json.Unmarshal([]byte(statsRaw), &v.LastStats)
	}
	if v.LastStats.Errors == nil {
		v.LastStats.Errors = []string{}
	}
	if v.LastStats.ConflictNotes == nil {
		v.LastStats.ConflictNotes = []string{}
	}
	return v, nil
}

func (s *Service) getObsidianVault(id int64) (ObsidianVault, error) {
	if id <= 0 {
		return ObsidianVault{}, errors.New("Obsidian vault not found")
	}
	v, err := scanObsidianVaultRow(s.db.DB().QueryRow(obsidianVaultSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return ObsidianVault{}, errors.New("Obsidian vault not found")
	}
	return v, err
}

// ListObsidianVaults returns configured Obsidian vault folders with their last
// sync stats.
func (s *Service) ListObsidianVaults() ([]ObsidianVault, error) {
	rows, err := s.db.DB().Query(obsidianVaultSelect + ` ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ObsidianVault{}
	for rows.Next() {
		v, err := scanObsidianVaultRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// SaveObsidianVault creates or updates a vault folder configuration.
func (s *Service) SaveObsidianVault(in ObsidianVaultInput) (ObsidianVault, error) {
	if in.ID < 0 {
		return ObsidianVault{}, errors.New("vault id is invalid")
	}
	rawPath := strings.TrimSpace(in.Path)
	if rawPath == "" {
		return ObsidianVault{}, errors.New("vault folder path is required")
	}
	abs, err := filepath.Abs(rawPath)
	if err != nil {
		return ObsidianVault{}, errors.New("vault folder path is invalid")
	}
	abs = filepath.Clean(abs)
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return ObsidianVault{}, errors.New("vault folder does not exist or is not a directory")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = filepath.Base(abs)
	}
	if utf8.RuneCountInString(name) > 120 {
		return ObsidianVault{}, errors.New("vault name is too long")
	}
	var dup int
	if err := s.db.DB().QueryRow(
		`SELECT COUNT(*) FROM obsidian_vaults WHERE path = ? COLLATE NOCASE AND id != ?`, abs, in.ID,
	).Scan(&dup); err != nil {
		return ObsidianVault{}, err
	}
	if dup > 0 {
		return ObsidianVault{}, errors.New("this vault folder is already configured")
	}
	now := nowRFC()
	if in.ID == 0 {
		res, err := s.db.DB().Exec(
			`INSERT INTO obsidian_vaults(name, path, enabled, push_local, created_at, updated_at)
			 VALUES(?, ?, ?, ?, ?, ?)`,
			name, abs, boolInt(in.Enabled), boolInt(in.PushLocal), now, now,
		)
		if err != nil {
			return ObsidianVault{}, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return ObsidianVault{}, err
		}
		return s.getObsidianVault(id)
	}
	res, err := s.db.DB().Exec(
		`UPDATE obsidian_vaults SET name = ?, path = ?, enabled = ?, push_local = ?, updated_at = ? WHERE id = ?`,
		name, abs, boolInt(in.Enabled), boolInt(in.PushLocal), now, in.ID,
	)
	if err != nil {
		return ObsidianVault{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ObsidianVault{}, errors.New("Obsidian vault not found")
	}
	return s.getObsidianVault(in.ID)
}

// DeleteObsidianVault removes a vault configuration and its sync mappings.
// Imported notes and the vault files are kept.
func (s *Service) DeleteObsidianVault(id int64) error {
	if _, err := s.getObsidianVault(id); err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM obsidian_files WHERE vault_id = ?`, id); err != nil {
		return err
	}
	prefix := fmt.Sprintf("%d:", id)
	if _, err := tx.Exec(
		`UPDATE notes SET source = '', source_ref = '' WHERE source = 'obsidian' AND source_ref LIKE ?`,
		prefix+"%",
	); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM obsidian_vaults WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

type obsidianFile struct {
	rel     string
	content string
	hash    string
	modTime time.Time
}

type obsidianMapping struct {
	relPath      string
	noteID       int64
	lastFileHash string
	lastNoteHash string
	lastTitle    string
	lastModTime  string
	syncedAt     string
	renamed      bool
}

func normalizeMD(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

func hashMD(content string) string {
	sum := sha256.Sum256([]byte(normalizeMD(content)))
	return hex.EncodeToString(sum[:])
}

func vaultRelTitle(rel string) string {
	base := path.Base(strings.TrimSpace(rel))
	base = strings.TrimSuffix(base, path.Ext(base))
	base = strings.TrimSpace(base)
	if base == "" {
		return "Untitled note"
	}
	if utf8.RuneCountInString(base) > maxTitleLen {
		base = string([]rune(base)[:maxTitleLen])
	}
	return base
}

func cleanVaultRel(rel string) (string, error) {
	rel = strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/")
	rel = strings.TrimPrefix(rel, "./")
	if rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, "\x00") {
		return "", errors.New("invalid vault path")
	}
	cleaned := path.Clean(rel)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, ":") {
		return "", errors.New("invalid vault path")
	}
	return cleaned, nil
}

func safeVaultPath(root, rel string) (string, error) {
	clean, err := cleanVaultRel(rel)
	if err != nil {
		return "", err
	}
	full := filepath.Join(root, filepath.FromSlash(clean))
	rootClean, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	fullAbs, err := filepath.Abs(full)
	if err != nil {
		return "", err
	}
	r, err := filepath.Rel(rootClean, fullAbs)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
		return "", errors.New("vault path escapes the vault folder")
	}
	return fullAbs, nil
}

func skipObsidianDir(name string) bool {
	if name == "." || name == "" {
		return false
	}
	if strings.HasPrefix(name, ".") {
		return true
	}
	switch strings.ToLower(name) {
	case "node_modules", "__pycache__":
		return true
	}
	return false
}

func scanObsidianVault(root string) ([]obsidianFile, []string, int, error) {
	files := []obsidianFile{}
	errs := []string{}
	skipped := 0
	err := filepath.WalkDir(root, func(full string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", full, walkErr))
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if full == root {
			return nil
		}
		relOS, err := filepath.Rel(root, full)
		if err != nil {
			return nil
		}
		rel := filepath.ToSlash(relOS)
		name := d.Name()
		if d.IsDir() {
			if skipObsidianDir(name) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(name), ".md") {
			return nil
		}
		if len(files) >= maxObsidianFiles {
			return fmt.Errorf("vault has more than %d Markdown files", maxObsidianFiles)
		}
		info, err := d.Info()
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", rel, err))
			skipped++
			return nil
		}
		if info.Size() > maxObsidianBody {
			errs = append(errs, fmt.Sprintf("%s: file is larger than the note size limit", rel))
			skipped++
			return nil
		}
		data, err := os.ReadFile(full)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", rel, err))
			skipped++
			return nil
		}
		cleanRel, err := cleanVaultRel(rel)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: invalid file path", rel))
			skipped++
			return nil
		}
		content := normalizeMD(string(data))
		if !utf8.ValidString(content) {
			errs = append(errs, fmt.Sprintf("%s: not valid UTF-8 text", cleanRel))
			skipped++
			return nil
		}
		files = append(files, obsidianFile{rel: cleanRel, content: content, hash: hashMD(content), modTime: info.ModTime()})
		return nil
	})
	if err != nil {
		return nil, errs, skipped, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].rel < files[j].rel })
	return files, errs, skipped, nil
}

type obsidianNoteRow struct {
	ID         int64
	Title      string
	BodyMD     string
	NotebookID int64
	Pinned     bool
	Color      string
	Type       string
	UpdatedAt  string
	ArchivedAt string
}

func (s *Service) loadObsidianNote(id int64) (obsidianNoteRow, error) {
	var n obsidianNoteRow
	var pinned int
	err := s.db.DB().QueryRow(
		`SELECT id, title, body_md, COALESCE(notebook_id, 0), pinned, color, type, updated_at, archived_at
		 FROM notes WHERE id = ?`, id,
	).Scan(&n.ID, &n.Title, &n.BodyMD, &n.NotebookID, &pinned, &n.Color, &n.Type, &n.UpdatedAt, &n.ArchivedAt)
	n.Pinned = pinned != 0
	return n, err
}

func noteUpdatedTime(raw string) time.Time {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t
	}
	return time.Time{}
}

func (s *Service) addObsidianSource(noteID int64, vaultID int64, rel string) error {
	_, err := s.db.DB().Exec(
		`UPDATE notes SET source = 'obsidian', source_ref = ? WHERE id = ?`,
		fmt.Sprintf("%d:%s", vaultID, rel), noteID,
	)
	return err
}

func (s *Service) upsertObsidianMapping(vaultID int64, rel string, noteID int64, fileHash, noteHash, title string, modTime time.Time, syncedAt string) error {
	_, err := s.db.DB().Exec(
		`INSERT INTO obsidian_files(vault_id, rel_path, note_id, last_file_hash, last_note_hash, last_title, last_file_mod_time, synced_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(vault_id, rel_path) DO UPDATE SET
		   note_id = excluded.note_id,
		   last_file_hash = excluded.last_file_hash,
		   last_note_hash = excluded.last_note_hash,
		   last_title = excluded.last_title,
		   last_file_mod_time = excluded.last_file_mod_time,
		   synced_at = excluded.synced_at`,
		vaultID, rel, noteID, fileHash, noteHash, title, modTime.UTC().Format(time.RFC3339Nano), syncedAt,
	)
	return err
}

func writeVaultFile(root, rel, content string) (time.Time, error) {
	full, err := safeVaultPath(root, rel)
	if err != nil {
		return time.Time{}, err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return time.Time{}, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(full), ".persona-sync-*.tmp")
	if err != nil {
		return time.Time{}, err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = tmp.Close(); _ = os.Remove(tmpName) }
	if _, err := tmp.WriteString(normalizeMD(content)); err != nil {
		cleanup()
		return time.Time{}, err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return time.Time{}, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return time.Time{}, err
	}
	_ = os.Chmod(tmpName, 0o644)
	if err := os.Rename(tmpName, full); err != nil {
		_ = os.Remove(tmpName)
		return time.Time{}, err
	}
	info, err := os.Stat(full)
	if err != nil {
		return time.Now(), nil
	}
	return info.ModTime(), nil
}

func appendObsidianError(stats *ObsidianSyncStats, format string, args ...any) {
	if len(stats.Errors) >= 30 {
		return
	}
	stats.Errors = append(stats.Errors, fmt.Sprintf(format, args...))
}

// SyncObsidianVault performs a two-way sync between Persona notes and one
// Obsidian vault folder. It pulls new/changed Markdown files, pushes local note
// edits, propagates deletes in both directions, handles file renames, and
// optionally pushes unmapped Persona notes when PushLocal is enabled.
func (s *Service) SyncObsidianVault(id int64) (ObsidianSyncResult, error) {
	s.obsSyncMu.Lock()
	defer s.obsSyncMu.Unlock()
	vault, err := s.getObsidianVault(id)
	if err != nil {
		return ObsidianSyncResult{}, err
	}
	stats := ObsidianSyncStats{VaultID: vault.ID, Errors: []string{}, ConflictNotes: []string{}}
	started := time.Now()
	syncErr := s.syncObsidianVault(&vault, &stats)
	stats.DurationMs = time.Since(started).Milliseconds()
	stats.SyncedAt = nowRFC()
	raw, err := json.Marshal(stats)
	if err != nil {
		return ObsidianSyncResult{}, err
	}
	lastErr := ""
	if syncErr != nil {
		lastErr = syncErr.Error()
	} else if len(stats.Errors) > 0 {
		lastErr = stats.Errors[0]
	}
	if _, err := s.db.DB().Exec(
		`UPDATE obsidian_vaults SET last_sync_at = ?, last_error = ?, last_stats_json = ?, updated_at = ? WHERE id = ?`,
		stats.SyncedAt, lastErr, string(raw), stats.SyncedAt, vault.ID,
	); err != nil {
		return ObsidianSyncResult{}, err
	}
	if syncErr != nil {
		return ObsidianSyncResult{}, syncErr
	}
	updated, err := s.getObsidianVault(vault.ID)
	if err != nil {
		return ObsidianSyncResult{}, err
	}
	return ObsidianSyncResult{Vault: updated, Stats: stats}, nil
}

func (s *Service) syncObsidianVault(vault *ObsidianVault, stats *ObsidianSyncStats) error {
	root := strings.TrimSpace(vault.Path)
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return errors.New("vault folder path is invalid")
	}
	absRoot = filepath.Clean(absRoot)
	info, err := os.Stat(absRoot)
	if err != nil || !info.IsDir() {
		return errors.New("vault folder does not exist or is not a directory")
	}
	files, scanErrs, skipped, err := scanObsidianVault(absRoot)
	if err != nil {
		return err
	}
	stats.TotalFiles = len(files)
	stats.Skipped += skipped
	for _, e := range scanErrs {
		if len(stats.Errors) >= 30 {
			break
		}
		stats.Errors = append(stats.Errors, e)
	}

	// Load mappings for this vault.
	mappings := []*obsidianMapping{}
	rows, err := s.db.DB().Query(
		`SELECT rel_path, note_id, last_file_hash, last_note_hash, last_title, last_file_mod_time, synced_at
		 FROM obsidian_files WHERE vault_id = ? ORDER BY rel_path`, vault.ID,
	)
	if err != nil {
		return err
	}
	for rows.Next() {
		m := &obsidianMapping{}
		if err := rows.Scan(&m.relPath, &m.noteID, &m.lastFileHash, &m.lastNoteHash, &m.lastTitle, &m.lastModTime, &m.syncedAt); err != nil {
			_ = rows.Close()
			return err
		}
		mappings = append(mappings, m)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	fileByRel := map[string]obsidianFile{}
	usedFile := map[string]bool{}
	for _, f := range files {
		fileByRel[f.rel] = f
	}

	// Detect renamed files: a mapped file disappeared, and a new file has the
	// same content hash or the same Obsidian title/basename.
	claimed := map[string]string{} // new rel -> old rel
	for _, m := range mappings {
		if _, ok := fileByRel[m.relPath]; ok {
			continue
		}
		var match *obsidianFile
		// First pass: identical content hash.
		for i := range files {
			f := &files[i]
			if usedFile[f.rel] || claimed[f.rel] != "" {
				continue
			}
			if fileByRel[f.rel].hash == m.lastFileHash {
				match = f
				break
			}
		}
		// Second pass: matching basename/title.
		if match == nil && m.lastTitle != "" {
			for i := range files {
				f := &files[i]
				if usedFile[f.rel] || claimed[f.rel] != "" {
					continue
				}
				if strings.EqualFold(vaultRelTitle(f.rel), m.lastTitle) {
					match = f
					break
				}
			}
		}
		if match != nil {
			oldRel := m.relPath
			claimed[match.rel] = oldRel
			if _, err := s.db.DB().Exec(
				`DELETE FROM obsidian_files WHERE vault_id = ? AND rel_path = ?`, vault.ID, oldRel,
			); err != nil {
				appendObsidianError(stats, "%s: %v", oldRel, err)
				continue
			}
			m.relPath = match.rel
			m.renamed = true
			if err := s.upsertObsidianMapping(vault.ID, m.relPath, m.noteID, m.lastFileHash, m.lastNoteHash, m.lastTitle, match.modTime, nowRFC()); err != nil {
				appendObsidianError(stats, "%s: %v", oldRel, err)
				continue
			}
			if _, err := s.loadObsidianNote(m.noteID); err == nil {
				_ = s.addObsidianSource(m.noteID, vault.ID, m.relPath)
			}
			stats.Renamed++
		}
	}

	now := nowRFC()

	mapByRel := map[string]*obsidianMapping{}
	for _, m := range mappings {
		mapByRel[m.relPath] = m
	}

	handlePullUpdate := func(m *obsidianMapping, file obsidianFile, note obsidianNoteRow) error {
		title := vaultRelTitle(file.rel)
		full, err := s.getNoteRow(note.ID)
		if err != nil {
			return err
		}
		updated, err := s.UpdateNote(NoteInput{
			ID:         note.ID,
			Title:      title,
			BodyMD:     file.content,
			NotebookID: note.NotebookID,
			Pinned:     note.Pinned,
			Color:      note.Color,
			Type:       note.Type,
			Tags:       full.Tags,
		})
		if err != nil {
			return err
		}
		_ = s.addObsidianSource(updated.ID, vault.ID, file.rel)
		m.lastFileHash = file.hash
		m.lastNoteHash = hashMD(file.content)
		m.lastTitle = updated.Title
		m.lastModTime = file.modTime.UTC().Format(time.RFC3339Nano)
		m.syncedAt = now
		m.noteID = updated.ID
		return s.upsertObsidianMapping(vault.ID, file.rel, updated.ID, m.lastFileHash, m.lastNoteHash, m.lastTitle, file.modTime, now)
	}

	handlePushUpdate := func(m *obsidianMapping, file obsidianFile, note obsidianNoteRow) error {
		targetRel := file.rel
		oldRel := file.rel
		renamed := false
		if note.Title != "" && note.Title != m.lastTitle {
			dir := path.Dir(oldRel)
			base := safeFileName(note.Title, vaultRelTitle(oldRel))
			rel := base + ".md"
			if dir != "." && dir != "" {
				rel = dir + "/" + rel
			}
			if cleaned, err := cleanVaultRel(rel); err == nil && cleaned != oldRel {
				occupied := false
				if _, exists := fileByRel[cleaned]; exists {
					occupied = true
				}
				// Never overwrite a file mapped to another note.
				var other int64
				if err := s.db.DB().QueryRow(
					`SELECT note_id FROM obsidian_files WHERE vault_id = ? AND rel_path = ? AND note_id != ?`,
					vault.ID, cleaned, note.ID,
				).Scan(&other); err == nil && other > 0 {
					occupied = true
				}
				if !occupied {
					targetRel = cleaned
					renamed = true
				}
			}
		}
		mod, err := writeVaultFile(absRoot, targetRel, note.BodyMD)
		if err != nil {
			return err
		}
		if renamed {
			oldFull, err := safeVaultPath(absRoot, oldRel)
			if err == nil {
				_ = os.Remove(oldFull)
			}
			if _, err := s.db.DB().Exec(
				`DELETE FROM obsidian_files WHERE vault_id = ? AND rel_path = ?`, vault.ID, oldRel,
			); err != nil {
				return err
			}
			delete(mapByRel, oldRel)
			m.relPath = targetRel
			if err := s.addObsidianSource(note.ID, vault.ID, targetRel); err != nil {
				return err
			}
			stats.Renamed++
		}
		noteHash := hashMD(note.BodyMD)
		fileHash := hashMD(note.BodyMD)
		m.lastFileHash = fileHash
		m.lastNoteHash = noteHash
		m.lastTitle = note.Title
		m.lastModTime = mod.UTC().Format(time.RFC3339Nano)
		m.syncedAt = now
		mapByRel[targetRel] = m
		if err := s.upsertObsidianMapping(vault.ID, targetRel, note.ID, fileHash, noteHash, note.Title, mod, now); err != nil {
			return err
		}
		stats.Pushed++
		return nil
	}

	// Process existing files.
	processed := map[*obsidianMapping]bool{}
	for _, file := range files {
		if usedFile[file.rel] {
			continue
		}
		usedFile[file.rel] = true
		m, hasMapping := mapByRel[file.rel]
		if !hasMapping {
			// New remote note (or a renamed file that could not be matched).
			title := vaultRelTitle(file.rel)
			tags := parseFrontmatterTags(file.content)
			n, err := s.CreateNote(NoteInput{
				Title:  title,
				BodyMD: file.content,
				Type:   "note",
				Tags:   tags,
			})
			if err != nil {
				appendObsidianError(stats, "%s: %v", file.rel, err)
				continue
			}
			if err := s.addObsidianSource(n.ID, vault.ID, file.rel); err != nil {
				appendObsidianError(stats, "%s: %v", file.rel, err)
				continue
			}
			if err := s.upsertObsidianMapping(vault.ID, file.rel, n.ID, file.hash, hashMD(file.content), n.Title, file.modTime, now); err != nil {
				appendObsidianError(stats, "%s: %v", file.rel, err)
				continue
			}
			stats.Pulled++
			continue
		}
		processed[m] = true
		note, err := s.loadObsidianNote(m.noteID)
		if err == sql.ErrNoRows {
			remoteChanged := file.hash != m.lastFileHash
			if remoteChanged {
				// Remote changed after local delete: resurrect from the newer file.
				title := vaultRelTitle(file.rel)
				created, cerr := s.CreateNote(NoteInput{Title: title, BodyMD: file.content, Type: "note", Tags: parseFrontmatterTags(file.content)})
				if cerr != nil {
					appendObsidianError(stats, "%s: %v", file.rel, cerr)
					continue
				}
				_ = s.addObsidianSource(created.ID, vault.ID, file.rel)
				if err := s.upsertObsidianMapping(vault.ID, file.rel, created.ID, file.hash, hashMD(file.content), created.Title, file.modTime, now); err != nil {
					appendObsidianError(stats, "%s: %v", file.rel, err)
					continue
				}
				m.noteID = created.ID
				stats.Pulled++
			} else {
				// Propagate local delete to the vault.
				full, perr := safeVaultPath(absRoot, file.rel)
				if perr != nil || os.Remove(full) != nil {
					appendObsidianError(stats, "%s: could not remove deleted note file", file.rel)
					continue
				}
				_, _ = s.db.DB().Exec(`DELETE FROM obsidian_files WHERE vault_id = ? AND rel_path = ?`, vault.ID, file.rel)
				stats.DeletedRemote++
			}
			continue
		}
		if err != nil {
			appendObsidianError(stats, "%s: %v", file.rel, err)
			continue
		}
		if note.ArchivedAt != "" {
			stats.Skipped++
			continue
		}
		noteHash := hashMD(note.BodyMD)
		localChanged := noteHash != m.lastNoteHash || note.Title != m.lastTitle
		remoteChanged := file.hash != m.lastFileHash || m.renamed
		if !localChanged && !remoteChanged {
			continue
		}
		sameContent := normalizeMD(note.BodyMD) == normalizeMD(file.content) && note.Title == vaultRelTitle(file.rel)
		if localChanged && remoteChanged && !sameContent {
			// Conflict: newest wins, and every conflict is reported.
			noteTime := noteUpdatedTime(note.UpdatedAt)
			localNewer := noteTime.IsZero() || !file.modTime.After(noteTime)
			stats.Conflicts++
			if len(stats.ConflictNotes) < 20 {
				stats.ConflictNotes = append(stats.ConflictNotes, vaultRelTitle(file.rel))
			}
			if localNewer {
				if err := handlePushUpdate(m, file, note); err != nil {
					appendObsidianError(stats, "%s: %v", file.rel, err)
				}
			} else {
				if err := handlePullUpdate(m, file, note); err != nil {
					appendObsidianError(stats, "%s: %v", file.rel, err)
				} else {
					stats.Updated++
				}
			}
			continue
		}
		if remoteChanged {
			if err := handlePullUpdate(m, file, note); err != nil {
				appendObsidianError(stats, "%s: %v", file.rel, err)
			} else {
				stats.Updated++
			}
			continue
		}
		if localChanged {
			if err := handlePushUpdate(m, file, note); err != nil {
				appendObsidianError(stats, "%s: %v", file.rel, err)
			}
		}
	}

	// Mappings whose vault file disappeared: propagate deletes or restore the
	// file when the local note was edited.
	for _, m := range mappings {
		if processed[m] {
			continue
		}
		if _, stillExists := fileByRel[m.relPath]; stillExists {
			continue
		}
		note, err := s.loadObsidianNote(m.noteID)
		if err == sql.ErrNoRows {
			_, _ = s.db.DB().Exec(`DELETE FROM obsidian_files WHERE vault_id = ? AND rel_path = ?`, vault.ID, m.relPath)
			continue
		}
		if err != nil || note.ArchivedAt != "" {
			continue
		}
		localChanged := hashMD(note.BodyMD) != m.lastNoteHash || note.Title != m.lastTitle
		if localChanged {
			mod, werr := writeVaultFile(absRoot, m.relPath, note.BodyMD)
			if werr != nil {
				appendObsidianError(stats, "%s: %v", m.relPath, werr)
				continue
			}
			m.lastFileHash = hashMD(note.BodyMD)
			m.lastNoteHash = hashMD(note.BodyMD)
			m.lastTitle = note.Title
			m.lastModTime = mod.UTC().Format(time.RFC3339Nano)
			m.syncedAt = now
			if err := s.upsertObsidianMapping(vault.ID, m.relPath, note.ID, m.lastFileHash, m.lastNoteHash, m.lastTitle, mod, now); err != nil {
				appendObsidianError(stats, "%s: %v", m.relPath, err)
				continue
			}
			stats.Pushed++
		} else {
			if err := s.DeleteNote(note.ID); err != nil {
				appendObsidianError(stats, "%s: %v", m.relPath, err)
				continue
			}
			_, _ = s.db.DB().Exec(`DELETE FROM obsidian_files WHERE vault_id = ? AND rel_path = ?`, vault.ID, m.relPath)
			stats.DeletedLocal++
		}
	}

	// Optionally push local Persona notes that are not connected to any vault.
	if vault.PushLocal {
		usedRels := map[string]bool{}
		for _, f := range files {
			usedRels[f.rel] = true
		}
		localRows, err := s.db.DB().Query(
			`SELECT id, title, body_md FROM notes
			 WHERE archived_at = '' AND type = 'note' AND source = '' AND source_ref = ''
			   AND id NOT IN (SELECT note_id FROM obsidian_files WHERE vault_id = ?)
			 ORDER BY id`, vault.ID,
		)
		if err != nil {
			return err
		}
		localNotes := []obsidianNoteRow{}
		for localRows.Next() {
			var n obsidianNoteRow
			if err := localRows.Scan(&n.ID, &n.Title, &n.BodyMD); err != nil {
				_ = localRows.Close()
				return err
			}
			localNotes = append(localNotes, n)
		}
		if err := localRows.Err(); err != nil {
			_ = localRows.Close()
			return err
		}
		_ = localRows.Close()
		for _, n := range localNotes {
			if len(fileByRel) >= maxObsidianFiles {
				appendObsidianError(stats, "file limit reached; remaining local notes were not pushed")
				break
			}
			base := safeFileName(n.Title, fmt.Sprintf("note-%d", n.ID))
			rel := base + ".md"
			for i := 2; usedRels[rel] || obsidianPathExists(absRoot, rel); i++ {
				rel = fmt.Sprintf("%s-%d.md", base, i)
			}
			mod, werr := writeVaultFile(absRoot, rel, n.BodyMD)
			if werr != nil {
				appendObsidianError(stats, "%s: %v", rel, werr)
				continue
			}
			title := n.Title
			if strings.TrimSpace(title) == "" {
				title = vaultRelTitle(rel)
			}
			if err := s.addObsidianSource(n.ID, vault.ID, rel); err != nil {
				appendObsidianError(stats, "%s: %v", rel, err)
				continue
			}
			if err := s.upsertObsidianMapping(vault.ID, rel, n.ID, hashMD(n.BodyMD), hashMD(n.BodyMD), title, mod, now); err != nil {
				appendObsidianError(stats, "%s: %v", rel, err)
				continue
			}
			usedRels[rel] = true
			fileByRel[rel] = obsidianFile{rel: rel}
			stats.Pushed++
		}
	}
	return nil
}

func obsidianPathExists(root, rel string) bool {
	full, err := safeVaultPath(root, rel)
	if err != nil {
		return true
	}
	_, err = os.Stat(full)
	return err == nil
}

// StartObsidianSyncLoop starts the background auto-sync loop for enabled
// vaults (every 5 minutes while the app is running).
func (s *Service) StartObsidianSyncLoop() {
	s.obsStartOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(5 * time.Minute)
			defer ticker.Stop()
			for {
				select {
				case <-s.obsStopCh:
					return
				case <-ticker.C:
					s.syncEnabledObsidianVaults()
				}
			}
		}()
	})
}

// StopObsidianSyncLoop stops the background vault sync loop.
func (s *Service) StopObsidianSyncLoop() {
	s.obsStopOnce.Do(func() {
		close(s.obsStopCh)
	})
}

func (s *Service) syncEnabledObsidianVaults() {
	vaults, err := s.ListObsidianVaults()
	if err != nil {
		return
	}
	for _, v := range vaults {
		if !v.Enabled || strings.TrimSpace(v.Path) == "" {
			continue
		}
		res, err := s.SyncObsidianVault(v.ID)
		if err != nil {
			continue
		}
		st := res.Stats
		if st.Pulled+st.Updated+st.Pushed+st.DeletedLocal+st.DeletedRemote+st.Renamed > 0 {
			if s.changedHook != nil {
				s.changedHook("notes", "obsidian_synced", v.ID)
			}
		}
	}
}
