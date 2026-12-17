package projects

// Project is one project. Task statistics are derived fields: the app adapter
// fills them from the todos module.
type Project struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	DescriptionMD string `json:"descriptionMd"`
	Color         string `json:"color"`
	Icon          string `json:"icon"`
	Status        string `json:"status"`
	StartDate     string `json:"startDate"`
	DueDate       string `json:"dueDate"`
	ClientID      int64  `json:"clientId"`
	Pinned        bool   `json:"pinned"`
	ArchivedAt    string `json:"archivedAt"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`

	TaskCount int `json:"taskCount"`
	DoneCount int `json:"doneCount"`
	OpenCount int `json:"openCount"`
	Progress  int `json:"progress"`
}

// ProjectInput is the editable payload for create and update.
type ProjectInput struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	DescriptionMD string `json:"descriptionMd"`
	Color         string `json:"color"`
	Icon          string `json:"icon"`
	Status        string `json:"status"`
	StartDate     string `json:"startDate"`
	DueDate       string `json:"dueDate"`
	ClientID      int64  `json:"clientId"`
	Pinned        bool   `json:"pinned"`
}

// ProjectFilter selects projects for the list screen.
// Status "" returns every project except archived ones; "all" returns all.
type ProjectFilter struct {
	Status string `json:"status"`
	Search string `json:"search"`
}

// Board is a project board with its ordered columns.
type Board struct {
	ID        int64    `json:"id"`
	ProjectID int64    `json:"projectId"`
	Name      string   `json:"name"`
	Position  int      `json:"position"`
	Columns   []Column `json:"columns"`
}

// Column is one board column.
type Column struct {
	ID       int64  `json:"id"`
	BoardID  int64  `json:"boardId"`
	Name     string `json:"name"`
	Position int    `json:"position"`
	WIPLimit int    `json:"wipLimit"`
	IsDone   bool   `json:"isDone"`
}

// ColumnInput is the editable payload for a column update.
type ColumnInput struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	WIPLimit int    `json:"wipLimit"`
	IsDone   bool   `json:"isDone"`
}
