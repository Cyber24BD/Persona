// Package backupsync implements end-to-end encrypted multi-device sync for
// Persona. User data, non-secret settings and attachment blobs are encrypted
// locally with a user-held Sync Key and replicated through a user-chosen
// Supabase or Firebase backend.
package backupsync

import "time"

// Supported sync providers.
const (
	ProviderSupabase = "supabase"
	ProviderFirebase = "firebase"
)

// Summary reports the work done by one sync cycle.
type Summary struct {
	Pushed             int    `json:"pushed"`
	Pulled             int    `json:"pulled"`
	Deleted            int    `json:"deleted"`
	Conflicts          int    `json:"conflicts"`
	BlobsUploaded      int    `json:"blobsUploaded"`
	BlobsDownloaded    int    `json:"blobsDownloaded"`
	PendingAttachments int    `json:"pendingAttachments"`
	Skipped            int    `json:"skipped"`
	StartedAt          string `json:"startedAt"`
	FinishedAt         string `json:"finishedAt"`
	Retries            int    `json:"retries"`
}

// ProviderConfigInput is the provider settings submitted by the UI. Secret
// fields may be left empty to keep the already stored secret.
type ProviderConfigInput struct {
	Provider          string `json:"provider"`
	SupabaseURL       string `json:"supabaseUrl"`
	SupabaseAnonKey   string `json:"supabaseAnonKey"`
	FirebaseProjectID string `json:"firebaseProjectId"`
	FirebaseBucket    string `json:"firebaseBucket"`
	FirebaseAPIKey    string `json:"firebaseApiKey"`
}

// SetupHelp contains copy-ready provider setup instructions and security
// rules for the active provider.
type SetupHelp struct {
	Provider            string   `json:"provider"`
	SupabaseSQL         string   `json:"supabaseSql"`
	SupabaseSteps       []string `json:"supabaseSteps"`
	FirebaseRules       string   `json:"firebaseRules"`
	FirebaseStorageRule string   `json:"firebaseStorageRules"`
	FirebaseSteps       []string `json:"firebaseSteps"`
	SecurityNotes       []string `json:"securityNotes"`
}

// Status is the Cloud Sync screen payload. It never includes secrets.
type Status struct {
	Provider               string    `json:"provider"`
	Enabled                bool      `json:"enabled"`
	AutoSync               bool      `json:"autoSync"`
	Configured             bool      `json:"configured"`
	ProviderConfigured     bool      `json:"providerConfigured"`
	SupabaseURL            string    `json:"supabaseUrl"`
	SupabaseKeyConfigured  bool      `json:"supabaseKeyConfigured"`
	FirebaseProjectID      string    `json:"firebaseProjectId"`
	FirebaseBucket         string    `json:"firebaseBucket"`
	FirebaseAPIKeySet      bool      `json:"firebaseApiKeyConfigured"`
	SyncKeyConfigured      bool      `json:"syncKeyConfigured"`
	SpaceID                string    `json:"spaceId"`
	DeviceID               string    `json:"deviceId"`
	LastSyncAt             string    `json:"lastSyncAt"`
	LastAttemptAt          string    `json:"lastAttemptAt"`
	LastError              string    `json:"lastError"`
	LastSummary            Summary   `json:"lastSummary"`
	Syncing                bool      `json:"syncing"`
	PendingAttachments     int       `json:"pendingAttachments"`
	AutoSyncIntervalSecond int       `json:"autoSyncIntervalSeconds"`
	Setup                  SetupHelp `json:"setup"`
}

// PendingAttachment describes an attachment row whose metadata has synced but
// whose encrypted file has not been downloaded to this device yet.
type PendingAttachment struct {
	ID          int64  `json:"id"`
	UID         string `json:"uid"`
	FileName    string `json:"fileName"`
	Mime        string `json:"mime"`
	SizeBytes   int64  `json:"sizeBytes"`
	OwnerModule string `json:"ownerModule"`
	SHA256      string `json:"sha256"`
	Status      string `json:"status"`
	CreatedAt   string `json:"createdAt"`
}

// SyncEvent is emitted as "sync:changed" for the UI.
type SyncEvent struct {
	Action  string   `json:"action"`
	Status  *Status  `json:"status,omitempty"`
	Summary *Summary `json:"summary,omitempty"`
}

// RemoteObject is one encrypted object listed from a provider.
type RemoteObject struct {
	Key     string
	Version string
	Payload []byte
}

// GeneratedKey wraps a newly generated Sync Key so it can be displayed once.
type GeneratedKey struct {
	Key    string `json:"key"`
	Status Status `json:"status"`
}

func nowRFC(t time.Time) string { return t.UTC().Format(time.RFC3339) }
