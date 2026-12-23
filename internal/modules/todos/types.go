package todos

// Task is a standalone todo or a card on a project board.
type Task struct {
	ID            int64  `json:"id"`
	ProjectID     int64  `json:"projectId"`
	BoardID       int64  `json:"boardId"`
	ColumnID      int64  `json:"columnId"`
	Title         string `json:"title"`
	DescriptionMD string `json:"descriptionMd"`
	StartDate     string `json:"startDate"`
	DueDate       string `json:"dueDate"`
	DueTime       string `json:"dueTime"`
	ReminderAt    string `json:"reminderAt"`
	Priority      int    `json:"priority"`
	Status        string `json:"status"`
	RepeatRule    string `json:"repeatRule"`
	CompletedAt   string `json:"completedAt"`
	Position      int    `json:"position"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`

	Tags           []string        `json:"tags"`
	Checklist      []ChecklistItem `json:"checklist"`
	Comments       []Comment       `json:"comments"`
	ChecklistTotal int             `json:"checklistTotal"`
	ChecklistDone  int             `json:"checklistDone"`
	CommentCount   int             `json:"commentCount"`
	ProjectName    string          `json:"projectName"`
	ProjectColor   string          `json:"projectColor"`
}

// ChecklistItem is one subtask of a task.
type ChecklistItem struct {
	ID       int64  `json:"id"`
	TaskID   int64  `json:"taskId"`
	Title    string `json:"title"`
	Done     bool   `json:"done"`
	Position int    `json:"position"`
}

// Comment is one comment on a task.
type Comment struct {
	ID        int64  `json:"id"`
	TaskID    int64  `json:"taskId"`
	Body      string `json:"body"`
	Actor     string `json:"actor"`
	CreatedAt string `json:"createdAt"`
}

// TaskInput is the editable payload for create and update.
type TaskInput struct {
	ID            int64    `json:"id"`
	Title         string   `json:"title"`
	DescriptionMD string   `json:"descriptionMd"`
	ProjectID     int64    `json:"projectId"`
	ColumnID      int64    `json:"columnId"`
	StartDate     string   `json:"startDate"`
	DueDate       string   `json:"dueDate"`
	DueTime       string   `json:"dueTime"`
	ReminderAt    string   `json:"reminderAt"`
	Priority      int      `json:"priority"`
	Status        string   `json:"status"`
	RepeatRule    string   `json:"repeatRule"`
	Tags          []string `json:"tags"`
}

// TaskFilter selects tasks for list views. View is one of:
// "" / "all" (open tasks), "today" (due today or overdue), "upcoming" (next
// 7 days), "inbox" (open standalone todos without a date), "completed",
// "project" or "board" (all non-canceled cards of a project or board).
type TaskFilter struct {
	View      string `json:"view"`
	ProjectID int64  `json:"projectId"`
	BoardID   int64  `json:"boardId"`
	ColumnID  int64  `json:"columnId"`
	Tag       string `json:"tag"`
	Priority  int    `json:"priority"`
	Search    string `json:"search"`
	Today     string `json:"today"`
}

// TodayCounts are the numbers shown on the Today screen.
type TodayCounts struct {
	DueToday       int `json:"dueToday"`
	Overdue        int `json:"overdue"`
	Open           int `json:"open"`
	CompletedToday int `json:"completedToday"`
}

// ProjectStats holds task counts for one project.
type ProjectStats struct {
	ProjectID int64 `json:"projectId"`
	Total     int   `json:"total"`
	Done      int   `json:"done"`
	Open      int   `json:"open"`
}

// ProjectTimelineMeta is the project metadata needed to build a timeline.
type ProjectTimelineMeta struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	StartDate string `json:"startDate"`
	DueDate   string `json:"dueDate"`
	Color     string `json:"color"`
}

// ProjectDirectory is the part of the projects module that todos needs.
type ProjectDirectory interface {
	DefaultColumn(projectID int64) (boardID, columnID int64, isDone bool, err error)
	ColumnInfo(columnID int64) (boardID, projectID int64, isDone bool, err error)
	FirstColumn(boardID int64) (columnID int64, isDone bool, err error)
	DoneColumn(boardID int64) (columnID int64, found bool, err error)
	ColumnDone(columnID int64) (bool, error)
	ProjectMetas() (names map[int64]string, colors map[int64]string, err error)
	ProjectTimelineMeta(projectID int64) (ProjectTimelineMeta, error)
}
