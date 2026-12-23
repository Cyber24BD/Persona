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

// GraphNode is one note in the knowledge graph.
type GraphNode struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Notebook string `json:"notebook"`
	Color    string `json:"color"`
	Pinned   bool   `json:"pinned"`
	Degree   int    `json:"degree"`
}

// GraphEdge is one resolved wiki link between two notes.
type GraphEdge struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

// NoteGraph is the notes + wiki-link graph for the graph view.
type NoteGraph struct {
	Nodes  []GraphNode `json:"nodes"`
	Edges  []GraphEdge `json:"edges"`
	Links  int         `json:"links"`
	Isolated int       `json:"isolated"`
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

// ImportResult reports the notes created by an import.
type ImportResult struct {
	Imported int    `json:"imported"`
	Notes    []Note `json:"notes"`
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
