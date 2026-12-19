package backup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const maxManifestBytes = 1 << 20    // 1 MB
const maxSettingsBytes = 1 << 20    // 1 MB
const maxRestoreDBAttempt = 4 << 30 // 4 GB safety cap

// Restore archive limits protect against zip bombs / decompression bombs and
// runaway attachment counts. These are generous for real personal backups while
// bounding memory and disk usage during validation/extraction.
const (
	maxRestoreEntries          = 10000
	maxRestoreEntryBytes       = 2 << 30 // 2 GB per entry
	maxRestoreTotalBytes       = 8 << 30 // 8 GB uncompressed across the archive
	maxRestoreCompressionRatio = 200
	restoreRatioThresholdBytes = 8 << 20 // ignore ratio for tiny entries
)

// ValidateBackup checks the zip structure, manifest, database checksum and
// schema version. It does not change any data.
func (s *Service) ValidateBackup(path string) (Manifest, error) {
	return s.validateBackup(path)
}

func (s *Service) validateBackup(path string) (Manifest, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return Manifest{}, errors.New("choose a backup file first")
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("could not open the backup zip: %w", err)
	}
	defer zr.Close()

	if err := validateRestoreZipLimits(zr.File); err != nil {
		return Manifest{}, err
	}

	var manifest Manifest
	foundManifest := false
	foundDB := false
	seen := make(map[string]bool, len(zr.File))
	for _, f := range zr.File {
		name := normalizeZipName(f.Name)
		if name == "" || !safeZipPath(name) {
			return Manifest{}, fmt.Errorf("backup contains an unsafe path: %q", f.Name)
		}
		if seen[name] {
			return Manifest{}, fmt.Errorf("backup contains a duplicate entry: %q", f.Name)
		}
		seen[name] = true
		if f.Mode()&os.ModeSymlink != 0 {
			return Manifest{}, fmt.Errorf("backup contains an unsupported symlink: %q", f.Name)
		}
		switch {
		case name == "manifest.json":
			raw, err := readZipFile(f, maxManifestBytes)
			if err != nil {
				return Manifest{}, fmt.Errorf("could not read manifest.json: %w", err)
			}
			if err := json.Unmarshal(raw, &manifest); err != nil {
				return Manifest{}, errors.New("manifest.json is not valid JSON")
			}
			foundManifest = true
		case name == "persona.db":
			foundDB = true
		}
	}
	if !foundManifest {
		return Manifest{}, errors.New("backup has no manifest.json")
	}
	if !foundDB {
		return Manifest{}, errors.New("backup has no persona.db")
	}
	if manifest.AppVersion == "" || manifest.CreatedAt == "" {
		return Manifest{}, errors.New("backup manifest is incomplete")
	}
	if len(manifest.DatabaseSHA256) != 64 {
		return Manifest{}, errors.New("backup manifest has no valid database checksum")
	}
	if _, err := hex.DecodeString(manifest.DatabaseSHA256); err != nil {
		return Manifest{}, errors.New("backup manifest has no valid database checksum")
	}
	current, err := s.db.AppliedMigrations()
	if err != nil {
		return Manifest{}, err
	}
	if manifest.SchemaVersion > current {
		return Manifest{}, fmt.Errorf("this backup uses a newer schema (%d) than this Persona (%d). Update Persona before restoring.", manifest.SchemaVersion, current)
	}
	for _, f := range zr.File {
		if normalizeZipName(f.Name) == "persona.db" {
			sum, err := hashZipFile(f)
			if err != nil {
				return Manifest{}, fmt.Errorf("could not check persona.db: %w", err)
			}
			if !strings.EqualFold(sum, manifest.DatabaseSHA256) {
				return Manifest{}, errors.New("backup check failed: persona.db does not match the manifest checksum")
			}
			break
		}
	}
	return manifest, nil
}

func normalizeZipName(name string) string {
	return strings.ReplaceAll(name, "\\", "/")
}

func safeZipPath(name string) bool {
	if strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

func readZipFile(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("file is too large")
	}
	return data, nil
}

func hashZipFile(f *zip.File) (string, error) {
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	h := sha256.New()
	if _, err := io.Copy(h, rc); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// RestoreBackup validates the zip, makes a safety backup of current data,
// replaces the database, attachments and non-secret settings, and runs
// migrations so older backups open on the current schema.
func (s *Service) RestoreBackup(ctx context.Context, path string) (RestoreResult, error) {
	s.restoreMu.Lock()
	defer s.restoreMu.Unlock()
	path = strings.TrimSpace(path)
	manifest, err := s.validateBackup(path)
	if err != nil {
		return RestoreResult{}, err
	}

	// Safety backup first, into the configured folder or a local backups folder.
	safetyDir := s.setting("backup_folder", "")
	if safetyDir == "" {
		safetyDir = filepath.Join(s.dataDir, "backups")
	}
	safety, err := s.createBackupIn(ctx, safetyDir, safetyPrefix, false)
	if err != nil {
		return RestoreResult{}, fmt.Errorf("could not make a safety backup before restore: %w", err)
	}

	// Extract inside the data folder (see buildBackupZip for why process temp
	// directories are unusable on Android).
	tmpDir, err := os.MkdirTemp(s.dataDir, "persona-restore-*")
	if err != nil {
		return RestoreResult{}, err
	}
	defer os.RemoveAll(tmpDir)
	extractDB := filepath.Join(tmpDir, "persona.db")
	attachTmp := filepath.Join(tmpDir, "attachments")
	if err := extractRestoreZip(path, extractDB, attachTmp, &manifest); err != nil {
		return RestoreResult{}, err
	}
	var settings map[string]string
	hasSettings := false
	if err := readRestoreSettings(path, &settings); err == nil && settings != nil {
		hasSettings = true
	}

	if err := s.db.ReplaceDatabase(extractDB); err != nil {
		return RestoreResult{}, fmt.Errorf("could not swap the database (safety backup: %s): %w", safety.Path, err)
	}
	if s.registry != nil {
		if err := s.registry.ApplyMigrations(s.db); err != nil {
			return RestoreResult{}, fmt.Errorf("data restored but migrations failed (safety backup: %s): %w", safety.Path, err)
		}
	}
	if err := s.replaceAttachments(attachTmp); err != nil {
		return RestoreResult{}, fmt.Errorf("database restored but attachments failed (safety backup: %s): %w", safety.Path, err)
	}
	if hasSettings {
		if err := s.replaceSettings(settings); err != nil {
			return RestoreResult{}, fmt.Errorf("database restored but settings failed (safety backup: %s): %w", safety.Path, err)
		}
	}
	result := RestoreResult{RestoredFrom: path, SafetyBackup: safety.Path, Manifest: manifest}
	s.emitEvent("backup:changed", map[string]any{"action": "restored"})
	s.emitEvent("backup:restored", map[string]any{"from": path, "safetyBackup": safety.Path})
	return result, nil
}

// validateRestoreZipLimits rejects archives that would expand beyond safe
// limits before any entry is read or extracted.
func validateRestoreZipLimits(files []*zip.File) error {
	if len(files) > maxRestoreEntries {
		return fmt.Errorf("backup contains too many files (%d, limit %d)", len(files), maxRestoreEntries)
	}
	var total uint64
	for _, f := range files {
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("backup contains an unsupported symlink: %q", f.Name)
		}
		uncompressed := f.UncompressedSize64
		compressed := f.CompressedSize64
		if uncompressed > maxRestoreEntryBytes {
			return fmt.Errorf("backup entry %q is too large", f.Name)
		}
		if uncompressed > restoreRatioThresholdBytes && compressed > 0 &&
			uncompressed/compressed > maxRestoreCompressionRatio {
			return fmt.Errorf("backup entry %q has an unsafe compression ratio", f.Name)
		}
		if uncompressed > maxRestoreTotalBytes-total {
			return errors.New("backup expands beyond the safe restore size limit")
		}
		total += uncompressed
	}
	return nil
}

func extractRestoreZip(path, destDB, destAttach string, manifest *Manifest) error {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer zr.Close()
	if err := validateRestoreZipLimits(zr.File); err != nil {
		return err
	}
	gotDB := false
	var total int64
	for _, f := range zr.File {
		name := normalizeZipName(f.Name)
		if !safeZipPath(name) {
			return fmt.Errorf("backup contains an unsafe path: %q", f.Name)
		}
		switch {
		case name == "persona.db":
			if gotDB {
				return errors.New("backup contains duplicate persona.db entries")
			}
			rc, err := f.Open()
			if err != nil {
				return err
			}
			out, err := os.OpenFile(destDB, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
			if err != nil {
				_ = rc.Close()
				return err
			}
			limit := int64(maxRestoreDBAttempt)
			if remaining := int64(maxRestoreTotalBytes) - total; remaining < limit {
				limit = remaining
			}
			h := sha256.New()
			written, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(rc, limit+1))
			if err != nil {
				_ = rc.Close()
				_ = out.Close()
				return err
			}
			if written > limit {
				_ = rc.Close()
				_ = out.Close()
				return errors.New("backup database is too large to restore")
			}
			total += written
			_ = rc.Close()
			if err := out.Close(); err != nil {
				return err
			}
			if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), manifest.DatabaseSHA256) {
				return errors.New("backup check failed: persona.db changed after validation")
			}
			gotDB = true
		case strings.HasPrefix(name, "attachments/"):
			rel := strings.TrimPrefix(name, "attachments/")
			if rel == "" || strings.HasSuffix(rel, "/") {
				continue
			}
			dest := filepath.Join(destAttach, filepath.FromSlash(rel))
			absDest, err := filepath.Abs(dest)
			if err != nil {
				return err
			}
			absBase, err := filepath.Abs(destAttach)
			if err != nil {
				return err
			}
			if absDest != absBase && !strings.HasPrefix(absDest, absBase+string(filepath.Separator)) {
				return fmt.Errorf("unsafe attachment path: %q", f.Name)
			}
			remaining := int64(maxRestoreTotalBytes) - total
			if remaining < 0 {
				return errors.New("backup expands beyond the safe restore size limit")
			}
			written, err := extractZipToFileLimited(f, dest, remaining)
			if err != nil {
				return err
			}
			total += written
		}
	}
	if !gotDB {
		return errors.New("backup has no persona.db")
	}
	return nil
}

func extractZipToFile(f *zip.File, dest string) error {
	_, err := extractZipToFileLimited(f, dest, int64(maxRestoreEntryBytes))
	return err
}

func extractZipToFileLimited(f *zip.File, dest string, limit int64) (int64, error) {
	if limit < 0 || limit > int64(maxRestoreEntryBytes) {
		if limit < 0 {
			limit = 0
		} else {
			limit = int64(maxRestoreEntryBytes)
		}
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return 0, err
	}
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, err
	}
	written, err := io.Copy(out, io.LimitReader(rc, limit+1))
	if err != nil {
		_ = out.Close()
		return written, err
	}
	if written > limit {
		_ = out.Close()
		_ = os.Remove(dest)
		return written, fmt.Errorf("backup entry %q is too large", f.Name)
	}
	if err := out.Close(); err != nil {
		return written, err
	}
	return written, nil
}

func readRestoreSettings(path string, out *map[string]string) error {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if normalizeZipName(f.Name) != "settings.json" {
			continue
		}
		raw, err := readZipFile(f, maxSettingsBytes)
		if err != nil {
			return err
		}
		parsed := map[string]string{}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return errors.New("settings.json is not valid JSON")
		}
		clean := map[string]string{}
		for k, v := range parsed {
			if isSecretSetting(k) {
				continue
			}
			clean[k] = v
		}
		*out = clean
		return nil
	}
	return errors.New("settings.json not found")
}

func (s *Service) replaceAttachments(srcDir string) error {
	if err := os.RemoveAll(s.attachDir); err != nil {
		return err
	}
	if err := os.MkdirAll(s.attachDir, 0o700); err != nil {
		return err
	}
	info, err := os.Stat(srcDir)
	if err != nil || !info.IsDir() {
		return nil
	}
	return filepath.WalkDir(srcDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		dest := filepath.Join(s.attachDir, rel)
		if d.IsDir() {
			return os.MkdirAll(dest, 0o700)
		}
		return copyFileSimple(path, dest)
	})
}

func copyFileSimple(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func (s *Service) replaceSettings(settings map[string]string) error {
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM settings`); err != nil {
		return err
	}
	for k, v := range settings {
		if isSecretSetting(k) || strings.HasPrefix(strings.ToLower(strings.TrimSpace(k)), "sync_") {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO settings(key, value) VALUES(?, ?)`, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}
