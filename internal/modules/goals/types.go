package goals

// Goal is one personal or work goal with optional milestones and tags.
type Goal struct {
	ID             int64       `json:"id"`
	Title          string      `json:"title"`
	DescriptionMD  string      `json:"descriptionMd"`
	Category       string      `json:"category"`
	Period         string      `json:"period"` // year | quarter | month | custom
	StartDate      string      `json:"startDate"`
	TargetDate     string      `json:"targetDate"`
	Status         string      `json:"status"` // active | completed | paused | archived
	Progress       int         `json:"progress"`
	Color          string      `json:"color"`
	Tags           []string    `json:"tags"`
	Milestones     []Milestone `json:"milestones"`
	MilestoneTotal int         `json:"milestoneTotal"`
	MilestoneDone  int         `json:"milestoneDone"`
	CreatedAt      string      `json:"createdAt"`
	UpdatedAt      string      `json:"updatedAt"`
}

// GoalInput is the editable payload for create and update.
type GoalInput struct {
	ID            int64    `json:"id"`
	Title         string   `json:"title"`
	DescriptionMD string   `json:"descriptionMd"`
	Category      string   `json:"category"`
	Period        string   `json:"period"`
	StartDate     string   `json:"startDate"`
	TargetDate    string   `json:"targetDate"`
	Status        string   `json:"status"`
	Progress      int      `json:"progress"`
	Color         string   `json:"color"`
	Tags          []string `json:"tags"`
}

// Milestone is one step toward a goal.
type Milestone struct {
	ID       int64  `json:"id"`
	GoalID   int64  `json:"goalId"`
	Title    string `json:"title"`
	Done     bool   `json:"done"`
	DueDate  string `json:"dueDate"`
	Position int    `json:"position"`
}

// MilestoneInput is the editable payload for a milestone.
type MilestoneInput struct {
	ID       int64  `json:"id"`
	GoalID   int64  `json:"goalId"`
	Title    string `json:"title"`
	Done     bool   `json:"done"`
	DueDate  string `json:"dueDate"`
	Position int    `json:"position"`
}

// GoalFilter selects goals for the list.
// Status: "" / "current" (not archived), "all", or active/completed/paused/archived.
type GoalFilter struct {
	Status   string `json:"status"`
	Category string `json:"category"`
	Period   string `json:"period"`
	Tag      string `json:"tag"`
	Search   string `json:"search"`
}

// CategoryCount is one row of the goal category breakdown.
type CategoryCount struct {
	Category string `json:"category"`
	Count    int    `json:"count"`
}

// Summary holds goal dashboard counts and averages.
type Summary struct {
	Total           int             `json:"total"`
	Active          int             `json:"active"`
	Completed       int             `json:"completed"`
	Paused          int             `json:"paused"`
	Archived        int             `json:"archived"`
	DueSoon         int             `json:"dueSoon"`
	Overdue         int             `json:"overdue"`
	AverageProgress int             `json:"averageProgress"`
	ByCategory      []CategoryCount `json:"byCategory"`
}
