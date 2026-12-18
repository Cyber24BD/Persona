package main

import (
	"context"
	"time"

	"persona/internal/app"
	"persona/internal/backupsync"
)

// SyncService exposes Cloud Sync configuration, status, manual sync and
// pending attachment download to the UI.
type SyncService struct {
	rt *app.Runtime
}

func NewSyncService(rt *app.Runtime) *SyncService {
	return &SyncService{rt: rt}
}

func (s *SyncService) syncCtx(timeout time.Duration) (context.Context, context.CancelFunc) {
	base := s.rt.BackupSync.Context()
	if base == nil {
		base = context.Background()
	}
	return context.WithTimeout(base, timeout)
}

// Status returns provider configuration flags, Sync Key state, device id,
// last sync summary/error and the provider setup help (never secret values).
func (s *SyncService) Status() (backupsync.Status, error) {
	return s.rt.BackupSync.Status()
}

// SaveProvider validates and stores Supabase or Firebase provider settings.
func (s *SyncService) SaveProvider(in backupsync.ProviderConfigInput) (backupsync.Status, error) {
	return s.rt.BackupSync.SaveProvider(in)
}

// GenerateSyncKey creates a new random Sync Key and returns it once.
func (s *SyncService) GenerateSyncKey() (backupsync.GeneratedKey, error) {
	return s.rt.BackupSync.GenerateSyncKey()
}

// SetSyncKey stores a user-entered Sync Key from another device.
func (s *SyncService) SetSyncKey(key string) (backupsync.Status, error) {
	return s.rt.BackupSync.SetSyncKey(key)
}

// ClearSyncKey removes the stored Sync Key and local sync mappings.
func (s *SyncService) ClearSyncKey() (backupsync.Status, error) {
	return s.rt.BackupSync.ClearSyncKey()
}

// SetEnabled turns Cloud Sync on or off.
func (s *SyncService) SetEnabled(enabled bool) (backupsync.Status, error) {
	return s.rt.BackupSync.SetEnabled(enabled)
}

// SetAutoSync turns scheduled automatic sync on or off.
func (s *SyncService) SetAutoSync(auto bool) (backupsync.Status, error) {
	return s.rt.BackupSync.SetAutoSync(auto)
}

// TestConnection verifies the provider configuration and read access.
func (s *SyncService) TestConnection() error {
	ctx, cancel := s.syncCtx(30 * time.Second)
	defer cancel()
	return s.rt.BackupSync.TestConnection(ctx)
}

// SyncNow runs one manual sync cycle (data, settings and attachment uploads).
func (s *SyncService) SyncNow() (backupsync.Summary, error) {
	ctx, cancel := s.syncCtx(5 * time.Minute)
	defer cancel()
	return s.rt.BackupSync.SyncNow(ctx)
}

// PendingAttachments lists synced attachment metadata whose files have not
// been downloaded to this device yet.
func (s *SyncService) PendingAttachments() ([]backupsync.PendingAttachment, error) {
	return s.rt.BackupSync.PendingAttachments()
}

// FetchPendingAttachments downloads all pending attachment files.
func (s *SyncService) FetchPendingAttachments() (backupsync.Summary, error) {
	ctx, cancel := s.syncCtx(10 * time.Minute)
	defer cancel()
	return s.rt.BackupSync.FetchPendingAttachments(ctx)
}

// FetchAttachment downloads one pending attachment file.
func (s *SyncService) FetchAttachment(attachmentID int64) (backupsync.Summary, error) {
	ctx, cancel := s.syncCtx(2 * time.Minute)
	defer cancel()
	return s.rt.BackupSync.FetchAttachment(ctx, attachmentID)
}
