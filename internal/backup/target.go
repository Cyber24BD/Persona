package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Target is one destination for backup files. The local folder target is the
// default; future Google Drive and Dropbox modules can implement this
// interface without changing the backup service.
type Target interface {
	ID() string
	Label() string
	// Save stores one file with the given name from r.
	Save(ctx context.Context, name string, r io.Reader) error
	// List returns Persona backup files, newest first.
	List(ctx context.Context) ([]BackupFile, error)
	// Delete removes one backup file by name.
	Delete(ctx context.Context, name string) error
	// LocalDir returns the folder path for a local folder target, or "".
	LocalDir() string
}

// FolderTarget stores backup files in one local folder. It works with any
// folder, including a Google Drive, Dropbox or OneDrive synced folder.
type FolderTarget struct {
	dir string
}

// NewFolderTarget validates a folder path and creates it when missing.
func NewFolderTarget(dir string) (*FolderTarget, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, errors.New("backup folder is required")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, fmt.Errorf("could not create the backup folder: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("the backup folder path is not a folder")
	}
	return &FolderTarget{dir: abs}, nil
}

func (f *FolderTarget) ID() string       { return "folder" }
func (f *FolderTarget) Label() string    { return "Local folder" }
func (f *FolderTarget) LocalDir() string { return f.dir }

// Save writes the file through a temporary file and renames it into place.
func (f *FolderTarget) Save(ctx context.Context, name string, r io.Reader) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name = filepath.Base(name)
	if name == "" || name == "." || name == ".." {
		return errors.New("invalid backup file name")
	}
	if err := os.MkdirAll(f.dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(f.dir, ".persona-backup-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := io.Copy(tmp, r); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	final := filepath.Join(f.dir, name)
	if err := os.Rename(tmpName, final); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// List returns Persona backup and safety files, newest first.
func (f *FolderTarget) List(ctx context.Context) ([]BackupFile, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []BackupFile{}, nil
		}
		return nil, err
	}
	out := []BackupFile{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !isPersonaZip(name) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		out = append(out, BackupFile{
			Name:       name,
			Path:       filepath.Join(f.dir, name),
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime().UTC().Format(time.RFC3339),
			Safety:     strings.HasPrefix(name, safetyPrefix),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out, nil
}

// Delete removes one Persona backup file. It never deletes other files.
func (f *FolderTarget) Delete(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	base := filepath.Base(name)
	if base != name || !isPersonaZip(base) {
		return errors.New("not a Persona backup file")
	}
	err := os.Remove(filepath.Join(f.dir, base))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

const (
	backupPrefix = "persona-backup-"
	safetyPrefix = "persona-safety-"
)

func isPersonaZip(name string) bool {
	if !strings.HasSuffix(name, ".zip") {
		return false
	}
	return strings.HasPrefix(name, backupPrefix) || strings.HasPrefix(name, safetyPrefix)
}

// IsBackupFile reports whether name is a regular Persona backup file counted
// by retention.
func IsBackupFile(name string) bool {
	return strings.HasPrefix(name, backupPrefix) && strings.HasSuffix(name, ".zip")
}
