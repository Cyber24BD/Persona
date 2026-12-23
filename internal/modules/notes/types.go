package notes

// Notebook groups notes. NoteCount is derived.
type Notebook struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Position  int    `json:"position"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`

	NoteCount int `json:"noteCount"`
}

// NotebookInput is the editable payload for create and update.
type NotebookInput struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	Position int    `json:"position"`
}

// Note is one note or brainstorm board. Derived fields are filled on read.
type Note struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	BodyMD     string `json:"bodyMd"`
	NotebookID int64  `json:"notebookId"`
	Pinned     bool   `json:"pinned"`
	Color      string `json:"color"`
	Type       string `json:"type"` // note | brainstorm
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
	ArchivedAt string `json:"archivedAt"`
	Source     string `json:"source"`
	SourceRef  string `json:"sourceRef"`

	Tags            []string `json:"tags"`
	NotebookName    string   `json:"notebookName"`
	NotebookColor   string   `json:"notebookColor"`
	Excerpt         string   `json:"excerpt"`
	WordCount       int      `json:"wordCount"`
	AttachmentCount int      `json:"attachmentCount"`
	BacklinkCount   int      `json:"backlinkCount"`
	CardCount       int      `json:"cardCount"`
}

// NoteInput is the editable payload for create and update.
type NoteInput struct {
	ID         int64    `json:"id"`
	Title      string   `json:"title"`
	BodyMD     string   `json:"bodyMd"`
	NotebookID int64    `json:"notebookId"`
	Pinned     bool     `json:"pinned"`
	Color      string   `json:"color"`
	Type       string   `json:"type"`
	Tags       []string `json:"tags"`
}

// NoteFilter selects notes for the list pane.
// View is one of: "" / "all", "pinned", "recent", "brainstorm".
// NotebookID > 0 filters to that notebook; NoNotebook filters notes with no
// notebook. Tag filters by tag name. Type filters "note" or "brainstorm".
type NoteFilter struct {
	View       string `json:"view"`
	NotebookID int64  `json:"notebookId"`
	NoNotebook bool   `json:"noNotebook"`
	Tag        string `json:"tag"`
	Type       string `json:"type"`
	Search     string `json:"search"`
}

// NoteLink is one outgoing wiki or entity link of a note.
type NoteLink struct {
	ID         int64  `json:"id"`
	FromNoteID int64  `json:"fromNoteId"`
	Kind       string `json:"kind"` // wiki | entity
	ToNoteID   int64  `json:"toNoteId"`
	ToModule   string `json:"toModule"`
	ToID       int64  `json:"toId"`
	Label      string `json:"label"`
	CreatedAt  string `json:"createdAt"`
}

// Backlink is one note that links to the open note.
type Backlink struct {
	NoteID    int64  `json:"noteId"`
	Title     string `json:"title"`
	Excerpt   string `json:"excerpt"`
	Context   string `json:"context"`
	Kind      string `json:"kind"`
	UpdatedAt string `json:"updatedAt"`
}

// Attachment is one file attached to a note.
type Attachment struct {
	ID        int64  `json:"id"`
	NoteID    int64  `json:"noteId"`
	FileName  string `json:"fileName"`
	Mime      string `json:"mime"`
	SizeBytes int64  `json:"sizeBytes"`
	CreatedAt string `json:"createdAt"`
	Pending   bool   `json:"pending"`
}

// AttachmentData carries an attachment's bytes for preview.
type AttachmentData struct {
	ID       int64  `json:"id"`
	FileName string `json:"fileName"`
	Mime     string `json:"mime"`
	Base64   string `json:"base64"`
}

// BrainstormCard is one sticky idea on a brainstorm board.
type BrainstormCard struct {
	ID                int64   `json:"id"`
	NoteID            int64   `json:"noteId"`
	Text              string  `json:"text"`
	Color             string  `json:"color"`
	X                 float64 `json:"x"`
	Y                 float64 `json:"y"`
	ConvertedToModule string  `json:"convertedToModule"`
	ConvertedToID     int64   `json:"convertedToId"`
	CreatedAt         string  `json:"createdAt"`
	UpdatedAt         string  `json:"updatedAt"`
}

// CardInput is the editable payload for updating an idea card.
type CardInput struct {
	ID     int64   `json:"id"`
	NoteID int64   `json:"noteId"`
	Text   string  `json:"text"`
	Color  string  `json:"color"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
}

// GraphNode is one note in the knowledge graph. Missing/unresolved wiki targets
// are included as synthetic nodes with Kind "missing" and negative IDs.
type GraphNode struct {
	ID         int64    `json:"id"`
	Title      string   `json:"title"`
	Notebook   string   `json:"notebook"`
	Color      string   `json:"color"`
	Pinned     bool     `json:"pinned"`
	Degree     int      `json:"degree"`
	Incoming   int      `json:"incoming"`
	Outgoing   int      `json:"outgoing"`
	Kind       string   `json:"kind"` // note | missing
	Source     string   `json:"source"`
	Tags       []string `json:"tags"`
	UpdatedAt  string   `json:"updatedAt"`
	Unresolved bool     `json:"unresolved"`
}

// GraphEdge is one resolved wiki/entity link or unresolved target edge.
type GraphEdge struct {
	From  int64  `json:"from"`
	To    int64  `json:"to"`
	Kind  string `json:"kind"` // wiki | entity | mixed | unresolved
	Count int    `json:"count"`
}

// NoteGraph is the notes + wiki-link graph for the graph view.
type NoteGraph struct {
	Nodes           []GraphNode `json:"nodes"`
	Edges           []GraphEdge `json:"edges"`
	Links           int         `json:"links"`
	Isolated        int         `json:"isolated"`
	Notes           int         `json:"notes"`
	Missing         int         `json:"missing"`
	UnresolvedLinks int         `json:"unresolvedLinks"`
	EntityLinks     int         `json:"entityLinks"`
	Backlinks       int         `json:"backlinks"`
	Hub             GraphNode   `json:"hub"`
}

// NoteDetail is the full payload for the open note editor.
type NoteDetail struct {
	Note        Note             `json:"note"`
	Links       []NoteLink       `json:"links"`
	Backlinks   []Backlink       `json:"backlinks"`
	Attachments []Attachment     `json:"attachments"`
	Cards       []BrainstormCard `json:"cards"`
}

// ImportFile is one Markdown file passed from the UI for import.
type ImportFile struct {
	FileName string `json:"fileName"`
	Content  string `json:"content"`
}

// ImportResult reports the notes created by an import. Skipped lists files or
// folders that could not be imported.
type ImportResult struct {
	Imported int      `json:"imported"`
	Notes    []Note   `json:"notes"`
	Skipped  []string `json:"skipped"`
}

// NoteTemplate is a reusable note skeleton with optional default tags.
type NoteTemplate struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Icon        string   `json:"icon"`
	Color       string   `json:"color"`
	Type        string   `json:"type"` // note | brainstorm
	BodyMD      string   `json:"bodyMd"`
	Tags        []string `json:"tags"`
	BuiltIn     bool     `json:"builtIn"`
	Position    int      `json:"position"`
	CreatedAt   string   `json:"createdAt"`
	UpdatedAt   string   `json:"updatedAt"`
}

// NoteTemplateInput is the editable payload for creating or updating a template.
type NoteTemplateInput struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Icon        string   `json:"icon"`
	Color       string   `json:"color"`
	Type        string   `json:"type"`
	BodyMD      string   `json:"bodyMd"`
	Tags        []string `json:"tags"`
	Position    int      `json:"position"`
}

// ApplyNoteTemplateInput creates a note from a template. Title is optional and
// defaults to the template name; Date defaults to today.
type ApplyNoteTemplateInput struct {
	TemplateID int64    `json:"templateId"`
	Title      string   `json:"title"`
	NotebookID int64    `json:"notebookId"`
	Tags       []string `json:"tags"`
}

// ObsidianVault is a configured local Obsidian vault folder.
type ObsidianVault struct {
	ID         int64             `json:"id"`
	Name       string            `json:"name"`
	Path       string            `json:"path"`
	Enabled    bool              `json:"enabled"`
	PushLocal  bool              `json:"pushLocal"`
	LastSyncAt string            `json:"lastSyncAt"`
	LastError  string            `json:"lastError"`
	LastStats  ObsidianSyncStats `json:"lastStats"`
	CreatedAt  string            `json:"createdAt"`
	UpdatedAt  string            `json:"updatedAt"`
}

// ObsidianVaultInput is the editable vault configuration.
type ObsidianVaultInput struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Enabled   bool   `json:"enabled"`
	PushLocal bool   `json:"pushLocal"`
}

// ObsidianSyncStats summarizes one sync run.
type ObsidianSyncStats struct {
	VaultID       int64    `json:"vaultId"`
	TotalFiles    int      `json:"totalFiles"`
	Pulled        int      `json:"pulled"`
	Updated       int      `json:"updated"`
	Pushed        int      `json:"pushed"`
	DeletedLocal  int      `json:"deletedLocal"`
	DeletedRemote int      `json:"deletedRemote"`
	Renamed       int      `json:"renamed"`
	Conflicts     int      `json:"conflicts"`
	Skipped       int      `json:"skipped"`
	Errors        []string `json:"errors"`
	ConflictNotes []string `json:"conflictNotes"`
	DurationMs    int64    `json:"durationMs"`
	SyncedAt      string   `json:"syncedAt"`
}

// ObsidianSyncResult is returned by SyncObsidianVault.
type ObsidianSyncResult struct {
	Vault ObsidianVault     `json:"vault"`
	Stats ObsidianSyncStats `json:"stats"`
}

// ExportResult reports where an export file was written.
type ExportResult struct {
	Path     string `json:"path"`
	FileName string `json:"fileName"`
	Count    int    `json:"count"`
}

// ConvertResult reports the record an idea card was converted into.
type ConvertResult struct {
	Card     BrainstormCard `json:"card"`
	ToModule string         `json:"toModule"`
	ToID     int64          `json:"toId"`
}

// TaskCreator is the part of the todos module that notes needs for converting
// an idea into a standalone todo.
type TaskCreator interface {
	CreateTaskFromIdea(title, description string) (int64, error)
}

// ProjectCreator is the part of the projects module that notes needs for
// converting an idea into a project.
type ProjectCreator interface {
	CreateProjectFromIdea(name, description string) (int64, error)
}

// SkillCreator is the part of the skills module that notes needs for
// converting an idea into a skill (wired when Skills ships).
type SkillCreator interface {
	CreateSkillFromIdea(name, description string) (int64, error)
}
