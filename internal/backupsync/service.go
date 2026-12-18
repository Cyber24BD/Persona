package backupsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"persona/internal/secrets"
	"persona/internal/store"
)

const (
	settingProvider          = "sync_provider"
	settingSupabaseURL       = "sync_supabase_url"
	settingFirebaseProjectID = "sync_firebase_project_id"
	settingFirebaseBucket    = "sync_firebase_bucket"
	settingEnabled           = "sync_enabled"
	settingAutoSync          = "sync_auto"

	secretSupabaseKey = "sync_supabase_anon_key"
	secretFirebaseKey = "sync_firebase_api_key"
	secretSyncKey     = "sync_key"

	autoSyncInterval = 60 * time.Second
	maxSyncRetries   = 5
)

// secretStore is implemented by internal/secrets.Store and test fakes.
type secretStore interface {
	Get(key string) (string, error)
	Set(key, value string) error
	Delete(key string) error
}

// Service owns Cloud Sync configuration, status, scheduling and attachment
// fetching for one device.
type Service struct {
	db        *store.Store
	secrets   secretStore
	dataDir   string
	attachDir string

	emit func(name string, payload any)
	now  func() time.Time

	httpClient *http.Client
	remoteFor  func(RemoteConfig) (Remote, error)

	ctx context.Context

	syncMu    sync.Mutex
	statusMu  sync.Mutex
	syncing   bool
	schedStop chan struct{}
	schedOnce sync.Once
	stopOnce  sync.Once
}

// NewService creates the Cloud Sync service for a data folder. sec may be nil
// only in tests, in which case a local fallback secrets store is used.
func NewService(st *store.Store, sec *secrets.Store, dataDir string) *Service {
	if sec == nil {
		sec = secrets.New(filepath.Join(dataDir, "secrets.fallback"))
	}
	s := &Service{
		db:        st,
		secrets:   sec,
		dataDir:   dataDir,
		attachDir: filepath.Join(dataDir, "attachments"),
		now:       time.Now,
		ctx:       context.Background(),
		schedStop: make(chan struct{}),
	}
	s.remoteFor = func(cfg RemoteConfig) (Remote, error) {
		return buildRemoteFromConfig(cfg, s.httpClient)
	}
	return s
}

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

// SetHTTPClient overrides the HTTP client used by provider adapters (tests).
func (s *Service) SetHTTPClient(c *http.Client) { s.httpClient = c }

// SetRemoteFactory overrides how remotes are built (tests).
func (s *Service) SetRemoteFactory(fn func(RemoteConfig) (Remote, error)) {
	if fn != nil {
		s.remoteFor = fn
	}
}

func (s *Service) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

func (s *Service) emitSync(action string, status *Status, summary *Summary) {
	ev := SyncEvent{Action: action, Summary: summary}
	if status != nil {
		st := *status
		ev.Status = &st
	}
	s.emitEvent("sync:changed", ev)
}

func (s *Service) setting(key, def string) string {
	if s.db == nil {
		return def
	}
	v, ok, err := s.db.GetSetting(key)
	if err != nil || !ok {
		return def
	}
	return strings.TrimSpace(v)
}

func (s *Service) setSetting(key, value string) error {
	return s.db.SetSetting(key, value)
}

func (s *Service) secret(key string) string {
	if s.secrets == nil {
		return ""
	}
	v, err := s.secrets.Get(key)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}

func (s *Service) setSecret(key, value string) error {
	if s.secrets == nil {
		return errors.New("secret storage is unavailable")
	}
	return s.secrets.Set(key, value)
}

func (s *Service) deleteSecret(key string) error {
	if s.secrets == nil {
		return nil
	}
	return s.secrets.Delete(key)
}

func (s *Service) storedSyncKey() (string, error) {
	raw := s.secret(secretSyncKey)
	if raw == "" {
		return "", nil
	}
	return NormalizeSyncKey(raw)
}

func (s *Service) providerName() string {
	p := strings.ToLower(s.setting(settingProvider, ""))
	if p != ProviderSupabase && p != ProviderFirebase {
		return ProviderSupabase
	}
	return p
}

func parseBoolSetting(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func (s *Service) enabled() bool  { return parseBoolSetting(s.setting(settingEnabled, "0")) }
func (s *Service) autoSync() bool { return parseBoolSetting(s.setting(settingAutoSync, "0")) }
func (s *Service) providerConfigured() bool {
	switch s.providerName() {
	case ProviderSupabase:
		return s.setting(settingSupabaseURL, "") != "" && s.secret(secretSupabaseKey) != ""
	case ProviderFirebase:
		return s.setting(settingFirebaseProjectID, "") != "" && s.secret(secretFirebaseKey) != ""
	}
	return false
}

func (s *Service) resolvedConfig() (RemoteConfig, error) {
	cfg := RemoteConfig{
		Provider:          s.providerName(),
		SupabaseURL:       s.setting(settingSupabaseURL, ""),
		SupabaseAnonKey:   s.secret(secretSupabaseKey),
		FirebaseProjectID: s.setting(settingFirebaseProjectID, ""),
		FirebaseBucket:    s.setting(settingFirebaseBucket, ""),
		FirebaseAPIKey:    s.secret(secretFirebaseKey),
	}
	if cfg.SupabaseURL == "" && cfg.FirebaseProjectID == "" {
		return cfg, ErrNotConfigured
	}
	return ValidateRemoteConfig(cfg)
}

func (s *Service) configuredSecrets() []string {
	out := []string{}
	for _, k := range []string{secretSupabaseKey, secretFirebaseKey, secretSyncKey} {
		if v := s.secret(k); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func (s *Service) sanitizeError(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.TrimSpace(err.Error())
	if msg == "" {
		msg = "Cloud Sync failed"
	}
	msg = redactSecrets(msg, s.configuredSecrets()...)
	if len(msg) > 500 {
		msg = truncateRunes(msg, 500)
	}
	return msg
}

// GetSetupHelp returns provider setup steps and security notes.
func (s *Service) GetSetupHelp() SetupHelp {
	help := syncSetupHelp()
	help.Provider = s.providerName()
	return help
}

// Status returns the Cloud Sync screen payload without any secret values.
func (s *Service) Status() (Status, error) {
	provider := s.providerName()
	status := Status{
		Provider:               provider,
		Enabled:                s.enabled(),
		AutoSync:               s.autoSync(),
		ProviderConfigured:     s.providerConfigured(),
		SupabaseURL:            s.setting(settingSupabaseURL, ""),
		SupabaseKeyConfigured:  s.secret(secretSupabaseKey) != "",
		FirebaseProjectID:      s.setting(settingFirebaseProjectID, ""),
		FirebaseBucket:         s.setting(settingFirebaseBucket, ""),
		FirebaseAPIKeySet:      s.secret(secretFirebaseKey) != "",
		AutoSyncIntervalSecond: int(autoSyncInterval / time.Second),
		Setup:                  s.GetSetupHelp(),
	}
	key, keyErr := s.storedSyncKey()
	status.SyncKeyConfigured = keyErr == nil && key != ""
	if status.SyncKeyConfigured {
		status.SpaceID = DeriveSpaceID(key)
	}
	status.Configured = status.ProviderConfigured && status.SyncKeyConfigured
	if s.db != nil {
		status.LastSyncAt = getMeta(s.db.DB(), "last_sync_at", "")
		status.LastAttemptAt = getMeta(s.db.DB(), "last_attempt_at", "")
		status.LastError = getMeta(s.db.DB(), "last_error", "")
		if raw := getMeta(s.db.DB(), "last_summary", ""); raw != "" {
			var sum Summary
			if json.Unmarshal([]byte(raw), &sum) == nil {
				status.LastSummary = sum
			}
		}
		if ok, _ := tableExists(s.db.DB(), "sync_attachments"); ok {
			var n int
			if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM sync_attachments WHERE status = 'pending'`).Scan(&n); err == nil {
				status.PendingAttachments = n
			}
		}
		if dev, err := loadOrCreateDevice(s.dataDir); err == nil {
			status.DeviceID = dev.ID
		}
	}
	s.statusMu.Lock()
	status.Syncing = s.syncing
	s.statusMu.Unlock()
	return status, nil
}

func (s *Service) setSyncing(v bool) {
	s.statusMu.Lock()
	s.syncing = v
	s.statusMu.Unlock()
}

// SaveProvider validates and stores provider configuration. Secret inputs may
// be empty to keep the already stored key. Changing the provider or its
// location resets local sync mappings so all data uploads to the new target.
func (s *Service) SaveProvider(in ProviderConfigInput) (Status, error) {
	provider := strings.ToLower(strings.TrimSpace(in.Provider))
	if provider != ProviderSupabase && provider != ProviderFirebase {
		return Status{}, errors.New("choose Supabase or Firebase as the sync provider")
	}
	oldTarget := s.providerTarget()
	newTarget := provider
	supabaseURL := s.setting(settingSupabaseURL, "")
	projectID := s.setting(settingFirebaseProjectID, "")
	bucket := s.setting(settingFirebaseBucket, "")

	switch provider {
	case ProviderSupabase:
		if raw := strings.TrimSpace(in.SupabaseURL); raw != "" {
			u, err := NormalizeSupabaseURL(raw)
			if err != nil {
				return Status{}, err
			}
			supabaseURL = u
		}
		if raw := strings.TrimSpace(in.SupabaseAnonKey); raw != "" {
			if err := ValidateSupabaseKey(raw); err != nil {
				return Status{}, err
			}
			if err := s.setSecret(secretSupabaseKey, raw); err != nil {
				return Status{}, errors.New("could not save the Supabase anon key")
			}
		}
		newTarget = provider + "|" + supabaseURL
	case ProviderFirebase:
		if raw := strings.ToLower(strings.TrimSpace(in.FirebaseProjectID)); raw != "" {
			if err := ValidateFirebaseProjectID(raw); err != nil {
				return Status{}, err
			}
			projectID = raw
		}
		if raw := strings.TrimSpace(in.FirebaseBucket); raw != "" {
			b, err := NormalizeFirebaseBucket(raw, projectID)
			if err != nil {
				return Status{}, err
			}
			bucket = b
		}
		if raw := strings.TrimSpace(in.FirebaseAPIKey); raw != "" {
			if err := ValidateFirebaseAPIKey(raw); err != nil {
				return Status{}, err
			}
			if err := s.setSecret(secretFirebaseKey, raw); err != nil {
				return Status{}, errors.New("could not save the Firebase Web API key")
			}
		}
		if projectID != "" && bucket == "" {
			b, err := NormalizeFirebaseBucket("", projectID)
			if err != nil {
				return Status{}, err
			}
			bucket = b
		}
		newTarget = provider + "|" + projectID + "|" + bucket
	}

	pairs := [][2]string{
		{settingProvider, provider},
		{settingSupabaseURL, supabaseURL},
		{settingFirebaseProjectID, projectID},
		{settingFirebaseBucket, bucket},
	}
	for _, p := range pairs {
		if err := s.setSetting(p[0], p[1]); err != nil {
			return Status{}, err
		}
	}
	if oldTarget != "" && oldTarget != newTarget {
		if err := s.resetMetadata(); err != nil {
			return Status{}, err
		}
	}
	status, _ := s.Status()
	s.emitSync("provider", &status, nil)
	return status, nil
}

func (s *Service) providerTarget() string {
	provider := strings.ToLower(s.setting(settingProvider, ""))
	if provider == "" {
		return ""
	}
	switch provider {
	case ProviderSupabase:
		return provider + "|" + s.setting(settingSupabaseURL, "")
	case ProviderFirebase:
		return provider + "|" + s.setting(settingFirebaseProjectID, "") + "|" + s.setting(settingFirebaseBucket, "")
	}
	return provider
}

func (s *Service) resetMetadata() error {
	if s.db == nil {
		return nil
	}
	return resetSyncMetadata(s.db.DB())
}

func (s *Service) resetMetadataSafe() error {
	if s.db == nil {
		return nil
	}
	if err := resetSyncMetadata(s.db.DB()); err != nil {
		return err
	}
	_, _ = s.db.DB().Exec(`DELETE FROM sync_meta WHERE key = 'space_id'`)
	return nil
}

// GenerateSyncKey creates a random Sync Key, stores it and resets sync state.
// The generated key is returned once so the UI can show it to the user.
func (s *Service) GenerateSyncKey() (GeneratedKey, error) {
	key, err := GenerateSyncKey()
	if err != nil {
		return GeneratedKey{}, err
	}
	if err := s.setSecret(secretSyncKey, key); err != nil {
		return GeneratedKey{}, errors.New("could not save the Sync Key in secure storage")
	}
	if err := s.resetMetadataSafe(); err != nil {
		return GeneratedKey{}, err
	}
	status, err := s.Status()
	if err != nil {
		return GeneratedKey{}, err
	}
	s.emitSync("key", &status, nil)
	return GeneratedKey{Key: key, Status: status}, nil
}

// SetSyncKey validates and stores a user-entered Sync Key. When the key
// differs from the stored key, local sync mappings are reset so the new space
// receives a full copy of the data.
func (s *Service) SetSyncKey(raw string) (Status, error) {
	key, err := NormalizeSyncKey(raw)
	if err != nil {
		return Status{}, err
	}
	old, _ := s.storedSyncKey()
	if old != key {
		if err := s.setSecret(secretSyncKey, key); err != nil {
			return Status{}, errors.New("could not save the Sync Key in secure storage")
		}
		if err := s.resetMetadataSafe(); err != nil {
			return Status{}, err
		}
	}
	status, err := s.Status()
	if err != nil {
		return Status{}, err
	}
	s.emitSync("key", &status, nil)
	return status, nil
}

// ClearSyncKey removes the Sync Key from secure storage and resets sync state.
func (s *Service) ClearSyncKey() (Status, error) {
	if err := s.deleteSecret(secretSyncKey); err != nil {
		return Status{}, errors.New("could not remove the Sync Key")
	}
	if err := s.resetMetadataSafe(); err != nil {
		return Status{}, err
	}
	status, err := s.Status()
	if err != nil {
		return Status{}, err
	}
	s.emitSync("key", &status, nil)
	return status, nil
}

// SetEnabled turns Cloud Sync on or off. Turning it off stops automatic sync
// but keeps data and credentials in place.
func (s *Service) SetEnabled(enabled bool) (Status, error) {
	v := "0"
	if enabled {
		v = "1"
	}
	if err := s.setSetting(settingEnabled, v); err != nil {
		return Status{}, err
	}
	status, _ := s.Status()
	s.emitSync("options", &status, nil)
	return status, nil
}

// SetAutoSync turns automatic scheduled sync on or off.
func (s *Service) SetAutoSync(auto bool) (Status, error) {
	v := "0"
	if auto {
		v = "1"
	}
	if err := s.setSetting(settingAutoSync, v); err != nil {
		return Status{}, err
	}
	status, _ := s.Status()
	s.emitSync("options", &status, nil)
	return status, nil
}

// TestConnection verifies provider settings and read access without changing
// synced data.
func (s *Service) TestConnection(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	cfg, err := s.resolvedConfig()
	if err != nil {
		if errors.Is(err, ErrNotConfigured) {
			return errors.New("enter the provider URL/details and API key first")
		}
		return err
	}
	remote, err := s.remoteFor(cfg)
	if err != nil {
		return errors.New(s.sanitizeError(err))
	}
	if _, err := remote.ListObjects(ctx); err != nil {
		return errors.New(s.sanitizeError(fmt.Errorf("connection test failed: %w", err)))
	}
	return nil
}

// SyncNow runs one full sync cycle: scan local changes, pull remote changes,
// push local changes and upload missing attachment blobs.
func (s *Service) SyncNow(ctx context.Context) (Summary, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	return s.runSyncLocked(ctx)
}

func (s *Service) runSyncLocked(ctx context.Context) (Summary, error) {
	started := s.now().UTC()
	e, err := s.prepareEngine()
	if err != nil {
		s.recordSyncFailure(started, err)
		return Summary{StartedAt: started.Format(time.RFC3339)}, err
	}
	e.summary.StartedAt = started.Format(time.RFC3339)
	s.setSyncing(true)
	s.emitSync("syncing", nil, nil)
	defer s.setSyncing(false)

	summary, err := s.executeCycle(ctx, e)
	finished := s.now().UTC()
	summary.FinishedAt = finished.Format(time.RFC3339)
	s.recordSyncResult(finished, summary, err)
	status, _ := s.Status()
	s.emitSync("synced", &status, &summary)
	if err != nil {
		return summary, errors.New(s.sanitizeError(err))
	}
	// Notify open screens about modules whose data changed.
	for module, ids := range e.takeTouched() {
		if module == "" {
			continue
		}
		s.emitEvent("persona:changed", map[string]any{"module": module, "action": "sync", "ids": ids})
	}
	return summary, nil
}

func (s *Service) prepareEngine() (*engine, error) {
	if !s.providerConfigured() {
		return nil, errors.New("finish provider settings in Backup & Data first")
	}
	key, err := s.storedSyncKey()
	if err != nil {
		return nil, err
	}
	if key == "" {
		return nil, errors.New("create or enter a Sync Key first")
	}
	cfg, err := s.resolvedConfig()
	if err != nil {
		return nil, err
	}
	remote, err := s.remoteFor(cfg)
	if err != nil {
		return nil, err
	}
	return newEngine(s, remote)
}

func (s *Service) executeCycle(ctx context.Context, e *engine) (Summary, error) {
	for attempt := 0; attempt < maxSyncRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return e.summary, err
		}
		if err := e.scanLocal(); err != nil {
			return e.summary, err
		}
		snaps, _, err := e.listAndDecryptRemote(ctx)
		if err != nil {
			return e.summary, err
		}
		if err := e.applyRemoteSnapshots(snaps); err != nil {
			return e.summary, err
		}
		conflict, err := e.pushDirty(ctx)
		if err != nil {
			return e.summary, err
		}
		e.summary.PendingAttachments = e.countPendingAttachments()
		if e.summary.PendingAttachments > 0 {
			// Nothing extra here; downloading is explicit or lazy.
		}
		if conflict {
			e.summary.Retries++
			continue
		}
		if err := e.uploadBlobs(ctx); err != nil {
			return e.summary, err
		}
		e.summary.PendingAttachments = e.countPendingAttachments()
		return e.summary, nil
	}
	return e.summary, errors.New("sync could not finish because the remote changed repeatedly; try again")
}

func (s *Service) recordSyncFailure(started time.Time, err error) {
	if s.db == nil {
		return
	}
	now := s.now().UTC().Format(time.RFC3339)
	_ = setMeta(s.db.DB(), "last_attempt_at", now)
	_ = setMeta(s.db.DB(), "last_error", s.sanitizeError(err))
	_ = started
}

func (s *Service) recordSyncResult(finished time.Time, sum Summary, err error) {
	if s.db == nil {
		return
	}
	now := finished.UTC().Format(time.RFC3339)
	_ = setMeta(s.db.DB(), "last_attempt_at", now)
	if err != nil {
		_ = setMeta(s.db.DB(), "last_error", s.sanitizeError(err))
		return
	}
	_ = setMeta(s.db.DB(), "last_sync_at", now)
	_ = setMeta(s.db.DB(), "last_error", "")
	if raw, jerr := json.Marshal(sum); jerr == nil {
		_ = setMeta(s.db.DB(), "last_summary", string(raw))
	}
}

// PendingAttachments lists attachments whose metadata is present but whose
// encrypted file has not been downloaded to this device yet.
func (s *Service) PendingAttachments() ([]PendingAttachment, error) {
	if s.db == nil {
		return []PendingAttachment{}, nil
	}
	ok, err := tableExists(s.db.DB(), "sync_attachments")
	if err != nil || !ok {
		return []PendingAttachment{}, err
	}
	out, err := (&engine{db: s.db, attachDir: s.attachDir}).pendingAttachments()
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []PendingAttachment{}
	}
	return out, nil
}

// FetchPendingAttachments downloads all pending attachment files.
func (s *Service) FetchPendingAttachments(ctx context.Context) (Summary, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	e, err := s.prepareEngine()
	if err != nil {
		return Summary{}, err
	}
	sum, err := e.fetchAllPending(ctx)
	if err != nil {
		return sum, errors.New(s.sanitizeError(err))
	}
	s.emitSync("attachments", nil, &sum)
	return sum, nil
}

// FetchAttachment downloads one pending attachment file.
func (s *Service) FetchAttachment(ctx context.Context, attachmentID int64) (Summary, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	e, err := s.prepareEngine()
	if err != nil {
		return Summary{}, err
	}
	if err := e.fetchAttachment(ctx, attachmentID); err != nil {
		return e.summary, errors.New(s.sanitizeError(err))
	}
	if err := e.refreshAttachmentSync(); err != nil {
		return e.summary, err
	}
	e.summary.PendingAttachments = e.countPendingAttachments()
	s.emitSync("attachments", nil, &e.summary)
	return e.summary, nil
}

// EnsureAttachmentLocal downloads a missing attachment file on demand. It is
// wired into note, certificate and receipt preview getters.
func (s *Service) EnsureAttachmentLocal(ctx context.Context, attachmentID int64) error {
	if attachmentID <= 0 || s.db == nil {
		return errors.New("attachment not found")
	}
	var stored string
	err := s.db.DB().QueryRow(`SELECT stored_name FROM attachments WHERE id = ?`, attachmentID).Scan(&stored)
	if err == nil && strings.TrimSpace(stored) != "" {
		var owner string
		_ = s.db.DB().QueryRow(`SELECT owner_module FROM attachments WHERE id = ?`, attachmentID).Scan(&owner)
		if path := (&engine{attachDir: s.attachDir}).attachmentPath(owner, stored); path != "" {
			if info, statErr := os.Stat(path); statErr == nil && !info.IsDir() {
				return nil
			}
		}
	}
	if _, err := s.storedSyncKey(); err != nil {
		return err
	}
	if key, _ := s.storedSyncKey(); key == "" {
		return errors.New("this attachment is ready to sync, but this device is not connected to Cloud Sync with the same Sync Key")
	}
	if !s.providerConfigured() {
		return errors.New("this attachment is ready to sync, but Cloud Sync is not configured on this device")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	_, err = s.FetchAttachment(ctx, attachmentID)
	return err
}

// ClearProviderSecrets removes stored provider credentials and sync key. It is
// used by tests and by a full disconnect action.
func (s *Service) ClearProviderSecrets() error {
	for _, k := range []string{secretSupabaseKey, secretFirebaseKey, secretSyncKey} {
		if err := s.deleteSecret(k); err != nil {
			return err
		}
	}
	return s.resetMetadataSafe()
}
