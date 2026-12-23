package planner

// Block is one time block on a day's plan. Times are minutes from midnight
// (0..1440) in the user's local day.
type Block struct {
	ID        int64  `json:"id"`
	Date      string `json:"date"`
	StartMin  int    `json:"startMin"`
	EndMin    int    `json:"endMin"`
	Title     string `json:"title"`
	NotesMD   string `json:"notesMd"`
	Kind      string `json:"kind"` // focus | task | break | admin | personal | block
	Color     string `json:"color"`
	TaskID    int64  `json:"taskId"`
	Done      bool   `json:"done"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`

	TaskProjectName  string `json:"taskProjectName"`
	TaskProjectColor string `json:"taskProjectColor"`
}

// BlockInput is the editable payload for creating or updating a block.
type BlockInput struct {
	ID       int64  `json:"id"`
	Date     string `json:"date"`
	StartMin int    `json:"startMin"`
	EndMin   int    `json:"endMin"`
	Title    string `json:"title"`
	NotesMD  string `json:"notesMd"`
	Kind     string `json:"kind"`
	Color    string `json:"color"`
	TaskID   int64  `json:"taskId"`
	Done     bool   `json:"done"`
}

// DayPlan is the full day view payload with stats.
type DayPlan struct {
	Date         string  `json:"date"`
	Blocks       []Block `json:"blocks"`
	PlannedMin   int     `json:"plannedMin"`
	FreeMin      int     `json:"freeMin"`
	BlockCount   int     `json:"blockCount"`
	DoneCount    int     `json:"doneCount"`
	TaskBlockCnt int     `json:"taskBlockCount"`
	Earliest     int     `json:"earliest"` // minutes
	Latest       int     `json:"latest"`
}

// TaskBrief is the task metadata the planner needs for linked blocks and the
// unscheduled-task sidebar.
type TaskBrief struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	Status       string `json:"status"`
	DueDate      string `json:"dueDate"`
	DueTime      string `json:"dueTime"`
	Priority     int    `json:"priority"`
	ProjectName  string `json:"projectName"`
	ProjectColor string `json:"projectColor"`
	CompletedAt  string `json:"completedAt"`
}

// TaskDirectory bridges planner blocks to the todos module without importing it.
type TaskDirectory interface {
	TaskBrief(id int64) (TaskBrief, error)
	ListOpenTasks() ([]TaskBrief, error)
	CompleteTask(id int64) error
	UncompleteTask(id int64) error
}
