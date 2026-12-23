package analysis

// ReportStats holds the numbers stored with a report and shown in reports.
type ReportStats struct {
	TasksCompleted   int     `json:"tasksCompleted"`
	TasksCreated     int     `json:"tasksCreated"`
	TasksOverdue     int     `json:"tasksOverdue"`
	ActiveProjects   int     `json:"activeProjects"`
	HabitChecksDone  int     `json:"habitChecksDone"`
	HabitChecksTotal int     `json:"habitChecksTotal"`
	HabitRate        int     `json:"habitRate"`
	BestHabitStreak  int     `json:"bestHabitStreak"`
	Income           float64 `json:"income"`
	Expenses         float64 `json:"expenses"`
	Profit           float64 `json:"profit"`
	SkillMinutes     int     `json:"skillMinutes"`
	SkillProgress    int     `json:"skillProgress"`
	TimeMinutes      int     `json:"timeMinutes"`
	BillableMinutes  int     `json:"billableMinutes"`
	JournalEntries   int     `json:"journalEntries"`
	AverageMood      float64 `json:"averageMood"`
	AverageEnergy    float64 `json:"averageEnergy"`
	GoalsActive      int     `json:"goalsActive"`
	GoalsCompleted   int     `json:"goalsCompleted"`
}

// TaskPoint is one week of completed tasks.
type TaskPoint struct {
	Label     string `json:"label"`
	WeekStart string `json:"weekStart"`
	Count     int    `json:"count"`
}

// ProjectProgress is one project with task progress.
type ProjectProgress struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	Status   string `json:"status"`
	Total    int    `json:"total"`
	Done     int    `json:"done"`
	Progress int    `json:"progress"`
}

// HabitAnalysis is one habit's numbers for the selected range.
type HabitAnalysis struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Color          string `json:"color"`
	TargetType     string `json:"targetType"`
	CompletionRate int    `json:"completionRate"`
	CurrentStreak  int    `json:"currentStreak"`
	BestStreak     int    `json:"bestStreak"`
	DoneDays       int    `json:"doneDays"`
	EligibleDays   int    `json:"eligibleDays"`
}

// HeatCell is one day of the habit heatmap.
type HeatCell struct {
	Date  string `json:"date"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

// MonthMoney is income and expense totals for one month.
type MonthMoney struct {
	Month   string  `json:"month"`
	Income  float64 `json:"income"`
	Expense float64 `json:"expense"`
}

// ClientIncome is a client ranked by income in the range.
type ClientIncome struct {
	ClientID int64   `json:"clientId"`
	Name     string  `json:"name"`
	Income   float64 `json:"income"`
}

// SkillActivity is skill practice and progress in the range.
type SkillActivity struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Color         string `json:"color"`
	Category      string `json:"category"`
	Progress      int    `json:"progress"`
	Minutes       int    `json:"minutes"`
	ProgressDelta int    `json:"progressDelta"`
	LogCount      int    `json:"logCount"`
}

// ProjectTime is tracked time for one project in the range.
type ProjectTime struct {
	ProjectID       int64   `json:"projectId"`
	Name            string  `json:"name"`
	Color           string  `json:"color"`
	Minutes         int     `json:"minutes"`
	BillableMinutes int     `json:"billableMinutes"`
	Amount          float64 `json:"amount"`
}

// JournalDayPoint is one journal day in the range.
type JournalDayPoint struct {
	Date   string `json:"date"`
	Mood   int    `json:"mood"`
	Energy int    `json:"energy"`
}

// JournalAnalysis summarizes journal entries in the selected range.
type JournalAnalysis struct {
	Total          int               `json:"total"`
	WrittenDays    int               `json:"writtenDays"`
	AverageMood    float64           `json:"averageMood"`
	AverageEnergy  float64           `json:"averageEnergy"`
	MoodTrend      []JournalDayPoint `json:"moodTrend"`
}

// GoalInsight is one goal row in analysis.
type GoalInsight struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	Status     string `json:"status"`
	Category   string `json:"category"`
	Progress   int    `json:"progress"`
	TargetDate string `json:"targetDate"`
}

// GoalsAnalysis summarizes goals and milestone progress.
type GoalsAnalysis struct {
	Total           int           `json:"total"`
	Active          int           `json:"active"`
	Completed       int           `json:"completed"`
	Paused          int           `json:"paused"`
	Overdue         int           `json:"overdue"`
	DueSoon         int           `json:"dueSoon"`
	AverageProgress int           `json:"averageProgress"`
	TopGoals        []GoalInsight `json:"topGoals"`
}

// Analysis is the cross-module analysis payload for a date range.
type Analysis struct {
	Preset           string            `json:"preset"`
	From             string            `json:"from"`
	To               string            `json:"to"`
	Today            string            `json:"today"`
	Currency         string            `json:"currency"`
	Summary          ReportStats       `json:"summary"`
	TaskFlow         []TaskPoint       `json:"taskFlow"`
	Projects         []ProjectProgress `json:"projects"`
	Habits           []HabitAnalysis   `json:"habits"`
	HabitHeatmap     []HeatCell        `json:"habitHeatmap"`
	Monthly          []MonthMoney      `json:"monthly"`
	TopClients       []ClientIncome    `json:"topClients"`
	OutstandingTotal float64           `json:"outstandingTotal"`
	OutstandingCount int               `json:"outstandingCount"`
	PipelineValue    float64           `json:"pipelineValue"`
	Skills           []SkillActivity   `json:"skills"`
	TimeByProject    []ProjectTime     `json:"timeByProject"`
	Journal          JournalAnalysis   `json:"journal"`
	Goals            GoalsAnalysis     `json:"goals"`
}

// Report is one stored daily or weekly progress report.
type Report struct {
	ID           int64       `json:"id"`
	Kind         string      `json:"kind"` // daily | weekly
	PeriodStart  string      `json:"periodStart"`
	PeriodEnd    string      `json:"periodEnd"`
	Title        string      `json:"title"`
	Currency     string      `json:"currency"`
	Stats        ReportStats `json:"stats"`
	SummaryMD    string      `json:"summaryMd"`
	AISummary    bool        `json:"aiSummary"`
	CreatedAt    string      `json:"createdAt"`
	SummaryError string      `json:"summaryError,omitempty"`
}

// ReportSettings controls the report scheduler.
type ReportSettings struct {
	DailyEnabled  bool   `json:"dailyEnabled"`
	DailyTime     string `json:"dailyTime"`
	WeeklyEnabled bool   `json:"weeklyEnabled"`
	WeeklyTime    string `json:"weeklyTime"`
	WeeklyDay     string `json:"weeklyDay"`
	AutoAI        bool   `json:"autoAi"`
}
