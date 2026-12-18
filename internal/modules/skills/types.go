package skills

import "persona/internal/store"

// Skill is one skill being learned. Derived counts are filled on read.
type Skill struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Category      string `json:"category"`
	DescriptionMD string `json:"descriptionMd"`
	Color         string `json:"color"`
	Icon          string `json:"icon"`
	Status        string `json:"status"` // learning | practicing | proficient | paused | archived
	Progress      int    `json:"progress"`
	Level         int    `json:"level"`
	StartDate     string `json:"startDate"`
	TargetDate    string `json:"targetDate"`
	ArchivedAt    string `json:"archivedAt"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`

	Tags             []string `json:"tags"`
	LogCount         int      `json:"logCount"`
	TotalMinutes     int      `json:"totalMinutes"`
	LastLogDate      string   `json:"lastLogDate"`
	LastLogMinutes   int      `json:"lastLogMinutes"`
	GoalCount        int      `json:"goalCount"`
	GoalDoneCount    int      `json:"goalDoneCount"`
	ResourceCount    int      `json:"resourceCount"`
	CertificateCount int      `json:"certificateCount"`
}

// SkillInput is the editable payload for create and update.
type SkillInput struct {
	ID            int64    `json:"id"`
	Name          string   `json:"name"`
	Category      string   `json:"category"`
	DescriptionMD string   `json:"descriptionMd"`
	Color         string   `json:"color"`
	Icon          string   `json:"icon"`
	Status        string   `json:"status"`
	Progress      int      `json:"progress"`
	Level         int      `json:"level"`
	StartDate     string   `json:"startDate"`
	TargetDate    string   `json:"targetDate"`
	Tags          []string `json:"tags"`
}

// SkillFilter selects skills for the list screen.
type SkillFilter struct {
	Status          string `json:"status"`
	Category        string `json:"category"`
	Search          string `json:"search"`
	IncludeArchived bool   `json:"includeArchived"`
}

// SkillLog is one progress log entry.
type SkillLog struct {
	ID            int64  `json:"id"`
	SkillID       int64  `json:"skillId"`
	Date          string `json:"date"`
	Minutes       int    `json:"minutes"`
	ProgressDelta int    `json:"progressDelta"`
	Note          string `json:"note"`
	CreatedAt     string `json:"createdAt"`
}

// SkillLogInput creates a progress log entry and adjusts the skill progress.
type SkillLogInput struct {
	SkillID       int64  `json:"skillId"`
	Date          string `json:"date"`
	Minutes       int    `json:"minutes"`
	ProgressDelta int    `json:"progressDelta"`
	Note          string `json:"note"`
}

// SkillGoal is a checklist milestone for one skill.
type SkillGoal struct {
	ID        int64  `json:"id"`
	SkillID   int64  `json:"skillId"`
	Title     string `json:"title"`
	Done      bool   `json:"done"`
	DueDate   string `json:"dueDate"`
	Position  int    `json:"position"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// SkillGoalInput is the editable payload for a goal.
type SkillGoalInput struct {
	ID       int64  `json:"id"`
	SkillID  int64  `json:"skillId"`
	Title    string `json:"title"`
	Done     bool   `json:"done"`
	DueDate  string `json:"dueDate"`
	Position int    `json:"position"`
}

// SkillResource is a learning resource for one skill.
type SkillResource struct {
	ID        int64  `json:"id"`
	SkillID   int64  `json:"skillId"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Kind      string `json:"kind"`   // link | book | course | doc
	Status    string `json:"status"` // planned | in_progress | done
	Notes     string `json:"notes"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// SkillResourceInput is the editable payload for a resource.
type SkillResourceInput struct {
	ID      int64  `json:"id"`
	SkillID int64  `json:"skillId"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	Kind    string `json:"kind"`
	Status  string `json:"status"`
	Notes   string `json:"notes"`
}

// SkillCertificate is one certificate with an optional image/PDF attachment.
type SkillCertificate struct {
	ID           int64  `json:"id"`
	SkillID      int64  `json:"skillId"`
	Title        string `json:"title"`
	Issuer       string `json:"issuer"`
	IssuedOn     string `json:"issuedOn"`
	ExpiresOn    string `json:"expiresOn"`
	CredentialID string `json:"credentialId"`
	URL          string `json:"url"`
	AttachmentID int64  `json:"attachmentId"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`

	AttachmentFileName string `json:"attachmentFileName"`
	AttachmentMime     string `json:"attachmentMime"`
	AttachmentSize     int64  `json:"attachmentSize"`
	AttachmentPending  bool   `json:"attachmentPending"`
	Expired            bool   `json:"expired"`
	ExpiringSoon       bool   `json:"expiringSoon"`
}

// SkillCertificateInput is the editable payload for a certificate.
type SkillCertificateInput struct {
	ID           int64  `json:"id"`
	SkillID      int64  `json:"skillId"`
	Title        string `json:"title"`
	Issuer       string `json:"issuer"`
	IssuedOn     string `json:"issuedOn"`
	ExpiresOn    string `json:"expiresOn"`
	CredentialID string `json:"credentialId"`
	URL          string `json:"url"`
}

// CertificateAttachmentData carries an attachment's bytes for preview.
type CertificateAttachmentData struct {
	ID       int64  `json:"id"`
	FileName string `json:"fileName"`
	Mime     string `json:"mime"`
	Base64   string `json:"base64"`
}

// SkillDetail is the full payload for the skill detail screen.
type SkillDetail struct {
	Skill        Skill              `json:"skill"`
	Logs         []SkillLog         `json:"logs"`
	Goals        []SkillGoal        `json:"goals"`
	Resources    []SkillResource    `json:"resources"`
	Certificates []SkillCertificate `json:"certificates"`
	Activities   []store.Activity   `json:"activities"`
}
