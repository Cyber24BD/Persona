package main

import (
	"errors"
	"path/filepath"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"persona/internal/app"
	"persona/internal/backup"
)

// BackupService exposes backup, restore, notes export and the folder picker
// to the UI.
type BackupService struct {
	rt *app.Runtime
}

func NewBackupService(rt *app.Runtime) *BackupService {
	return &BackupService{rt: rt}
}

// Status returns the backup settings, schema version and backup list.
func (s *BackupService) Status() (backup.Status, error) {
	return s.rt.Backup.Status()
}

// SetFolder stores the backup folder path.
func (s *BackupService) SetFolder(dir string) error {
	return s.rt.Backup.SetFolder(dir)
}

// PickFolder opens a native folder picker and stores the chosen folder.
// Android's Storage Access Framework does not provide filesystem directory
// paths, so Android uses the app's sandbox backups/ folder instead. Restoring
// an external backup zip still uses the SAF file picker (PickBackupFile).
func (s *BackupService) PickFolder() (string, error) {
	if runtime.GOOS == "android" {
		dir := filepath.Join(s.rt.Paths.DataDir, "backups")
		if err := s.rt.Backup.SetFolder(dir); err != nil {
			return "", err
		}
		return dir, nil
	}
	a := application.Get()
	if a == nil || a.Dialog == nil {
		return "", errors.New("the folder picker is only available in the desktop app")
	}
	dir, err := a.Dialog.OpenFile().
		CanChooseFiles(false).
		CanChooseDirectories(true).
		CanCreateDirectories(true).
		SetTitle("Choose a backup folder").
		PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	if dir == "" {
		return "", nil
	}
	if err := s.rt.Backup.SetFolder(dir); err != nil {
		return "", err
	}
	return dir, nil
}

// BackupNow writes a backup zip to the configured folder.
func (s *BackupService) BackupNow() (backup.Result, error) {
	return s.rt.Backup.CreateBackup(s.rt.Backup.Context())
}

// ListBackups returns the backup files in the configured folder.
func (s *BackupService) ListBackups() ([]backup.BackupFile, error) {
	return s.rt.Backup.ListBackups()
}

// GetSchedule returns the backup schedule settings.
func (s *BackupService) GetSchedule() (backup.ScheduleSettings, error) {
	return s.rt.Backup.GetSchedule()
}

// SetSchedule updates the backup schedule settings.
func (s *BackupService) SetSchedule(in backup.ScheduleSettings) error {
	return s.rt.Backup.SetSchedule(in)
}

// PickBackupFile opens a native file picker for a backup zip.
func (s *BackupService) PickBackupFile() (string, error) {
	a := application.Get()
	if a == nil || a.Dialog == nil {
		return "", errors.New("the file picker is only available in the desktop app")
	}
	path, err := a.Dialog.OpenFile().
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter("Persona backup (*.zip)", "*.zip").
		SetTitle("Choose a backup zip to restore").
		PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	return path, nil
}

// ValidateBackup checks a backup zip without restoring it.
func (s *BackupService) ValidateBackup(path string) (backup.Manifest, error) {
	return s.rt.Backup.ValidateBackup(path)
}

// RestoreBackup replaces all current data with the contents of a backup zip.
func (s *BackupService) RestoreBackup(path string) (backup.RestoreResult, error) {
	return s.rt.Backup.RestoreBackup(s.rt.Backup.Context(), path)
}

// ExportNotes writes all active notes as one zip of Markdown files.
func (s *BackupService) ExportNotes() (backup.NotesExport, error) {
	return s.rt.Backup.ExportNotes()
}
