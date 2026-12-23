package focus

// ModuleName is the module key used in events, settings, backup and sync.
const ModuleName = "focus"

// Session states.
const (
	StateRunning   = "running"
	StatePaused    = "paused"
	StateCompleted = "completed"
	StateCancelled = "cancelled"
)

// Reminder event types emitted through the reminder hook.
const (
	EventSessionComplete = "session_complete"
	EventBreakStart      = "break_start"
	EventBreakEnd        = "break_end"
)

// Settings keys shared with the core settings table.
const (
	SettingPlannedMin = "focus_planned_min"
	SettingBreakMin   = "focus_break_min"
)

// Defaults applied when a session or the settings omit a duration.
const (
	DefaultPlannedMin = 25
	DefaultBreakMin   = 5
	MinPlannedMin     = 5
	MaxPlannedMin     = 480
	MinBreakMin       = 0
	MaxBreakMin       = 120
)

// FocusSession is one focus/pomodoro session.
//
// started_at is the start of the current running segment in RFC3339 UTC. When
// a session is paused the elapsed seconds of that segment are accumulated into
// focus_seconds and paused_at is set; resuming starts a fresh segment by
// setting started_at to "now" and clearing paused_at. created_at is the true
// start of the whole session and is used for date filtering and time logging.
type FocusSession struct {
	ID             int64  `json:"id"`
	Label          string `json:"label"`
	TaskID         int64  `json:"taskId"`
	ProjectID      int64  `json:"projectId"`
	PlannerBlockID int64  `json:"plannerBlockId"`
	HabitID        int64  `json:"habitId"`
	PlannedMin     int    `json:"plannedMin"`
	BreakMin       int    `json:"breakMin"`
	FocusSeconds   int    `json:"focusSeconds"`
	State          string `json:"state"`
	StartedAt      string `json:"startedAt"`
	EndedAt        string `json:"endedAt"`
	PausedAt       string `json:"pausedAt"`
	TimeEntryID    int64  `json:"timeEntryId"`
	TimeLogError   string `json:"timeLogError"`
	HabitLogged    bool   `json:"habitLogged"`
	HabitLogError  string `json:"habitLogError"`
	BreakDueAt     string `json:"breakDueAt"`
	BreakFiredAt   string `json:"breakFiredAt"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

// SessionInput starts a focus session. Zero planned/break minutes fall back to
// the saved focus settings (25/5 by default). A negative BreakMin explicitly
// disables the break and is stored as 0, so a UI "no break" choice is
// distinguishable from an omitted (zero) value.
type SessionInput struct {
	Label          string `json:"label"`
	TaskID         int64  `json:"taskId"`
	ProjectID      int64  `json:"projectId"`
	PlannerBlockID int64  `json:"plannerBlockId"`
	HabitID        int64  `json:"habitId"`
	PlannedMin     int    `json:"plannedMin"`
	BreakMin       int    `json:"breakMin"`
}

// SessionFilter selects focus session history. From/To are local dates
// (YYYY-MM-DD) matched against the local date of the session's start.
type SessionFilter struct {
	From      string `json:"from"`
	To        string `json:"to"`
	TaskID    int64  `json:"taskId"`
	ProjectID int64  `json:"projectId"`
	State     string `json:"state"`
	Limit     int    `json:"limit"`
}

// FocusSettings are the default session lengths.
type FocusSettings struct {
	PlannedMin int `json:"plannedMin"`
	BreakMin   int `json:"breakMin"`
}

// TodaySummary is the focus summary for one local day plus the active session.
type TodaySummary struct {
	Date               string        `json:"date"`
	Sessions           int           `json:"sessions"`
	Completed          int           `json:"completed"`
	Cancelled          int           `json:"cancelled"`
	FocusMinutes       int           `json:"focusMinutes"`
	FocusSeconds       int           `json:"focusSeconds"`
	BestSessionMinutes int           `json:"bestSessionMinutes"`
	CurrentStreakDays  int           `json:"currentStreakDays"`
	Active             *FocusSession `json:"active"`
}

// FocusStats aggregates completed focus sessions for a local date range.
type FocusStats struct {
	From               string  `json:"from"`
	To                 string  `json:"to"`
	TotalSessions      int     `json:"totalSessions"`
	CompletedSessions  int     `json:"completedSessions"`
	CancelledSessions  int     `json:"cancelledSessions"`
	FocusMinutes       int     `json:"focusMinutes"`
	FocusSeconds       int     `json:"focusSeconds"`
	AvgMinutes         float64 `json:"avgMinutes"`
	CompletionRate     int     `json:"completionRate"`
	BestSessionMinutes int     `json:"bestSessionMinutes"`
	CurrentStreakDays  int     `json:"currentStreakDays"`
}

// FocusEvent is emitted through the reminder hook for session completion and
// break reminders.
type FocusEvent struct {
	Module    string `json:"module"`
	Type      string `json:"type"`
	SessionID int64  `json:"sessionId"`
	Title     string `json:"title"`
	Message   string `json:"message"`
	DueDate   string `json:"dueDate"`
	DueTime   string `json:"dueTime"`
}

// TaskBrief is the minimal task information focus needs from todos.
type TaskBrief struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	ProjectID int64  `json:"projectId"`
}

// TaskDirectory resolves a linked task for a focus session.
type TaskDirectory interface {
	TaskBrief(id int64) (TaskBrief, error)
}

// BlockBrief is the minimal planner block information focus needs.
type BlockBrief struct {
	ID       int64  `json:"id"`
	Date     string `json:"date"`
	StartMin int    `json:"startMin"`
	EndMin   int    `json:"endMin"`
	Title    string `json:"title"`
	TaskID   int64  `json:"taskId"`
	Done     bool   `json:"done"`
}

// PlannerDirectory resolves and completes a linked planner block.
type PlannerDirectory interface {
	BlockInfo(id int64) (BlockBrief, error)
	CompleteBlock(id int64) error
}

// FocusTimeInput is the tracked-time entry requested when a session completes.
type FocusTimeInput struct {
	Date            string `json:"date"`
	StartTime       string `json:"startTime"`
	DurationMinutes int    `json:"durationMinutes"`
	Description     string `json:"description"`
	ProjectID       int64  `json:"projectId"`
	TaskID          int64  `json:"taskId"`
}

// TimeLogger creates a Business time entry for a completed focus session.
type TimeLogger interface {
	LogFocusTime(in FocusTimeInput) (int64, error)
}

// HabitLogger records an optional habit check-in for a completed session.
type HabitLogger interface {
	LogFocusHabit(habitID int64, date string, minutes int, label string) (bool, error)
}
