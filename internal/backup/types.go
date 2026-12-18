package backup

// Manifest describes one backup zip.
type Manifest struct {
	AppVersion      string         `json:"appVersion"`
	SchemaVersion   int            `json:"schemaVersion"`
	CreatedAt       string         `json:"createdAt"`
	RowCounts       map[string]int `json:"rowCounts"`
	AttachmentCount int            `json:"attachmentCount"`
	DatabaseSHA256  string         `json:"databaseSha256"`
}

// BackupFile is one backup file in the target folder.
type BackupFile struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	SizeBytes  int64  `json:"sizeBytes"`
	ModifiedAt string `json:"modifiedAt"`
	Safety     bool   `json:"safety"`
}

// Result reports a finished backup.
type Result struct {
	FileName  string   `json:"fileName"`
	Path      string   `json:"path"`
	SizeBytes int64    `json:"sizeBytes"`
	Manifest  Manifest `json:"manifest"`
	Removed   int      `json:"removed"`
}

// RestoreResult reports a finished restore.
type RestoreResult struct {
	RestoredFrom string   `json:"restoredFrom"`
	SafetyBackup string   `json:"safetyBackup"`
	Manifest     Manifest `json:"manifest"`
}

// ScheduleSettings controls automatic backups.
type ScheduleSettings struct {
	Folder       string `json:"folder"`
	Schedule     string `json:"schedule"` // off | on_start | daily | weekly
	Time         string `json:"time"`     // HH:MM local time
	Weekday      string `json:"weekday"`  // sunday..saturday
	Retention    int    `json:"retention"`
	LastBackupAt string `json:"lastBackupAt"`
}

// Status is the Backup & Data screen payload.
type Status struct {
	Folder        string           `json:"folder"`
	Schedule      ScheduleSettings `json:"schedule"`
	DataDir       string           `json:"dataDir"`
	AppVersion    string           `json:"appVersion"`
	SchemaVersion int              `json:"schemaVersion"`
	Backups       []BackupFile     `json:"backups"`
}

// NotesExport reports where the notes Markdown zip was written.
type NotesExport struct {
	Path     string `json:"path"`
	FileName string `json:"fileName"`
	Count    int    `json:"count"`
}
