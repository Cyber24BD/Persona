package projects

// Project is one project. Task statistics are derived fields: the app adapter
// fills them from the todos module.
type Project struct {
	ID            int64    `json:"id"`
	Name          string   `json:"name"`
	DescriptionMD string   `json:"descriptionMd"`
	Category      string   `json:"category"`
	Tags          []string `json:"tags"`
	Color         string   `json:"color"`
	Icon          string   `json:"icon"`
	Status        string   `json:"status"`
	StartDate     string   `json:"startDate"`
	DueDate       string   `json:"dueDate"`
	ClientID      int64    `json:"clientId"`
	Pinned        bool     `json:"pinned"`
	ArchivedAt    string   `json:"archivedAt"`
	CreatedAt     string   `json:"createdAt"`
	UpdatedAt     string   `json:"updatedAt"`

	TaskCount         int    `json:"taskCount"`
	DoneCount         int    `json:"doneCount"`
	OpenCount         int    `json:"openCount"`
	Progress          int    `json:"progress"`
	ClientName        string `json:"clientName"`
	CollaboratorCount int    `json:"collaboratorCount"`
	UpdateCount       int    `json:"updateCount"`
}

// TagCount is a project tag with the number of projects using it.
type TagCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// ProjectInput is the editable payload for create and update.
type ProjectInput struct {
	ID            int64    `json:"id"`
	Name          string   `json:"name"`
	DescriptionMD string   `json:"descriptionMd"`
	Category      string   `json:"category"`
	Tags          []string `json:"tags"`
	Color         string   `json:"color"`
	Icon          string   `json:"icon"`
	Status        string   `json:"status"`
	StartDate     string   `json:"startDate"`
	DueDate       string   `json:"dueDate"`
	ClientID      int64    `json:"clientId"`
	Pinned        bool     `json:"pinned"`
}

// ProjectFilter selects projects for the list screen.
// Status "" returns every project except archived ones; "all" returns all.
type ProjectFilter struct {
	Status   string `json:"status"`
	Category string `json:"category"`
	Tag      string `json:"tag"`
	Search   string `json:"search"`
}

// Collaborator is one person working on a project.
type Collaborator struct {
	ID        int64  `json:"id"`
	ProjectID int64  `json:"projectId"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Email     string `json:"email"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// CollaboratorInput is the editable payload for a project collaborator.
type CollaboratorInput struct {
	ID        int64  `json:"id"`
	ProjectID int64  `json:"projectId"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Email     string `json:"email"`
}

// ProjectUpdate is one manual progress note in a project's update list.
type ProjectUpdate struct {
	ID         int64  `json:"id"`
	ProjectID  int64  `json:"projectId"`
	Title      string `json:"title"`
	BodyMD     string `json:"bodyMd"`
	Kind       string `json:"kind"`
	UpdateDate string `json:"updateDate"`
	Author     string `json:"author"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

// ProjectUpdateInput is the editable payload for a project update.
type ProjectUpdateInput struct {
	ID         int64  `json:"id"`
	ProjectID  int64  `json:"projectId"`
	Title      string `json:"title"`
	BodyMD     string `json:"bodyMd"`
	Kind       string `json:"kind"`
	UpdateDate string `json:"updateDate"`
	Author     string `json:"author"`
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
