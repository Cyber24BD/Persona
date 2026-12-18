package whiteboards

// Whiteboard is one planning canvas.
type Whiteboard struct {
	ID          int64   `json:"id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Background  string  `json:"background"` // dots | grid | plain
	Accent      string  `json:"accent"`
	Pinned      bool    `json:"pinned"`
	ViewX       float64 `json:"viewX"`
	ViewY       float64 `json:"viewY"`
	ViewZoom    float64 `json:"viewZoom"`
	CreatedAt   string  `json:"createdAt"`
	UpdatedAt   string  `json:"updatedAt"`

	NodeCount int `json:"nodeCount"`
	EdgeCount int `json:"edgeCount"`
	LinkCount int `json:"linkCount"`
}

// WhiteboardInput is the editable payload for create and update.
type WhiteboardInput struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Background  string `json:"background"`
	Accent      string `json:"accent"`
	Pinned      bool   `json:"pinned"`
	Template    string `json:"template"`
}

// WhiteboardFilter selects boards for the library view.
type WhiteboardFilter struct {
	Search     string `json:"search"`
	PinnedOnly bool   `json:"pinnedOnly"`
}

// WhiteboardSummary is a library card with a small preview of its content.
type WhiteboardSummary struct {
	Whiteboard
	PreviewNodes []Node `json:"previewNodes"`
	PreviewEdges []Edge `json:"previewEdges"`
}

// WhiteboardDetail is the full board payload used by the editor.
type WhiteboardDetail struct {
	Whiteboard
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

// Node is one item on a whiteboard: sticky, text, shape, frame or linked card.
type Node struct {
	ID             int64   `json:"id"`
	BoardID        int64   `json:"boardId"`
	Kind           string  `json:"kind"` // sticky | text | shape | frame | card
	Shape          string  `json:"shape"`
	X              float64 `json:"x"`
	Y              float64 `json:"y"`
	W              float64 `json:"w"`
	H              float64 `json:"h"`
	Color          string  `json:"color"`
	Title          string  `json:"title"`
	Body           string  `json:"body"`
	LinkedModule   string  `json:"linkedModule"`
	LinkedID       int64   `json:"linkedId"`
	LinkedLabel    string  `json:"linkedLabel"`
	LinkedSubtitle string  `json:"linkedSubtitle"`
	LinkedMissing  bool    `json:"linkedMissing"`
	Z              int     `json:"z"`
	CreatedAt      string  `json:"createdAt"`
	UpdatedAt      string  `json:"updatedAt"`
}

// NodeInput is the editable payload for create and update.
type NodeInput struct {
	ID             int64   `json:"id"`
	BoardID        int64   `json:"boardId"`
	Kind           string  `json:"kind"`
	Shape          string  `json:"shape"`
	X              float64 `json:"x"`
	Y              float64 `json:"y"`
	W              float64 `json:"w"`
	H              float64 `json:"h"`
	Color          string  `json:"color"`
	Title          string  `json:"title"`
	Body           string  `json:"body"`
	LinkedModule   string  `json:"linkedModule"`
	LinkedID       int64   `json:"linkedId"`
	LinkedLabel    string  `json:"linkedLabel"`
	LinkedSubtitle string  `json:"linkedSubtitle"`
	Z              int     `json:"z"`
}

// NodeMove updates the geometry of one node in a batch.
type NodeMove struct {
	ID int64   `json:"id"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	W  float64 `json:"w"`
	H  float64 `json:"h"`
}

// Edge is a connector between two whiteboard nodes.
type Edge struct {
	ID         int64  `json:"id"`
	BoardID    int64  `json:"boardId"`
	FromNodeID int64  `json:"fromNodeId"`
	ToNodeID   int64  `json:"toNodeId"`
	Label      string `json:"label"`
	Color      string `json:"color"`
	Style      string `json:"style"` // solid | dashed | dotted
	ArrowStart bool   `json:"arrowStart"`
	ArrowEnd   bool   `json:"arrowEnd"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

// EdgeInput is the editable payload for create and update.
type EdgeInput struct {
	ID         int64  `json:"id"`
	BoardID    int64  `json:"boardId"`
	FromNodeID int64  `json:"fromNodeId"`
	ToNodeID   int64  `json:"toNodeId"`
	Label      string `json:"label"`
	Color      string `json:"color"`
	Style      string `json:"style"`
	ArrowStart bool   `json:"arrowStart"`
	ArrowEnd   bool   `json:"arrowEnd"`
}

// TemplateInfo describes a built-in board template.
type TemplateInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Background  string `json:"background"`
	Accent      string `json:"accent"`
	NodeCount   int    `json:"nodeCount"`
	EdgeCount   int    `json:"edgeCount"`
}

// LinkDirectory resolves linked Persona records to fresh display labels.
type LinkDirectory interface {
	DescribeLink(module string, id int64) (label, subtitle string, ok bool)
}
