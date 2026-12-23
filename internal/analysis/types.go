package analysis

// ReportStats holds the numbers stored with a report and shown in reports.
type ReportStats struct {
	TasksCompleted    int     `json:"tasksCompleted"`
	TasksCreated      int     `json:"tasksCreated"`
	TasksOverdue      int     `json:"tasksOverdue"`
	ActiveProjects    int     `json:"activeProjects"`
	HabitChecksDone   int     `json:"habitChecksDone"`
	HabitChecksTotal  int     `json:"habitChecksTotal"`
	HabitRate         int     `json:"habitRate"`
	BestHabitStreak   int     `json:"bestHabitStreak"`
	Income            float64 `json:"income"`
	Expenses          float64 `json:"expenses"`
	Profit            float64 `json:"profit"`
	SkillMinutes      int     `json:"skillMinutes"`
	SkillProgress     int     `json:"skillProgress"`
	TimeMinutes       int     `json:"timeMinutes"`
	BillableMinutes   int     `json:"billableMinutes"`
	JournalEntries    int     `json:"journalEntries"`
	AverageMood       float64 `json:"averageMood"`
	AverageEnergy     float64 `json:"averageEnergy"`
	GoalsActive       int     `json:"goalsActive"`
	GoalsCompleted    int     `json:"goalsCompleted"`
	HabitSlipDays     int     `json:"habitSlipDays"`
	JournalWrittenPct int     `json:"journalWrittenPct"`
}

// ForecastPoint is one projected day value on a trend line.
type ForecastPoint struct {
	Date  string  `json:"date"`
	Value float64 `json:"value"`
}

// MonthlyCount is one month with an event count.
type MonthlyCount struct {
	Month string `json:"month"`
	Count int    `json:"count"`
}

// WeeklyRatePoint is one week of overall habit completion.
type WeeklyRatePoint struct {
	WeekStart string `json:"weekStart"`
	Label     string `json:"label"`
	Done      int    `json:"done"`
	Total     int    `json:"total"`
	Rate      int    `json:"rate"`
}

// Correlation is a pairwise relationship between two daily metrics.
type Correlation struct {
	Key        string  `json:"key"`
	LeftLabel  string  `json:"leftLabel"`
	RightLabel string  `json:"rightLabel"`
	R          float64 `json:"r"`
	Strength   string  `json:"strength"`
	Direction  string  `json:"direction"`
	Samples    int     `json:"samples"`
	WindowDays int     `json:"windowDays"`
	Insight    string  `json:"insight"`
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
	ID             int64   `json:"id"`
	Name           string  `json:"name"`
	Color          string  `json:"color"`
	Kind           string  `json:"kind"`
	TargetType     string  `json:"targetType"`
	CompletionRate int     `json:"completionRate"`
	CurrentStreak  int     `json:"currentStreak"`
	BestStreak     int     `json:"bestStreak"`
	DoneDays       int     `json:"doneDays"`
	EligibleDays   int     `json:"eligibleDays"`
	SlipDays       int     `json:"slipDays"`
	TrendSlope     float64 `json:"trendSlope"`
	TrendDirection string  `json:"trendDirection"`
	ForecastRate   int     `json:"forecastRate"`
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
	Total           int               `json:"total"`
	WrittenDays     int               `json:"writtenDays"`
	AverageMood     float64           `json:"averageMood"`
	AverageEnergy   float64           `json:"averageEnergy"`
	MoodTrend       []JournalDayPoint `json:"moodTrend"`
	MoodSlope       float64           `json:"moodSlope"`
	EnergySlope     float64           `json:"energySlope"`
	MoodDirection   string            `json:"moodDirection"`
	EnergyDirection string            `json:"energyDirection"`
	MoodForecast    []ForecastPoint   `json:"moodForecast"`
	EnergyForecast  []ForecastPoint   `json:"energyForecast"`
}

// GoalInsight is one goal row in analysis.
type GoalInsight struct {
	ID              int64   `json:"id"`
	Title           string  `json:"title"`
	Status          string  `json:"status"`
	Category        string  `json:"category"`
	Progress        int     `json:"progress"`
	TargetDate      string  `json:"targetDate"`
	MilestonesTotal int     `json:"milestonesTotal"`
	MilestonesDone  int     `json:"milestonesDone"`
	DaysLeft        int     `json:"daysLeft"`
	Velocity        float64 `json:"velocity"`
	RequiredPerWeek float64 `json:"requiredPerWeek"`
	ProjectedDate   string  `json:"projectedDate"`
	Pace            string  `json:"pace"`
}

// GoalsAnalysis summarizes goals and milestone progress.
type GoalsAnalysis struct {
	Total            int            `json:"total"`
	Active           int            `json:"active"`
	Completed        int            `json:"completed"`
	Paused           int            `json:"paused"`
	Overdue          int            `json:"overdue"`
	DueSoon          int            `json:"dueSoon"`
	AtRisk           int            `json:"atRisk"`
	AverageProgress  int            `json:"averageProgress"`
	TopGoals         []GoalInsight  `json:"topGoals"`
	CompletedByMonth []MonthlyCount `json:"completedByMonth"`
}

// FocusDayPoint is one day of completed focus minutes in the range.
type FocusDayPoint struct {
	Date      string `json:"date"`
	Minutes   int    `json:"minutes"`
	Sessions  int    `json:"sessions"`
	Completed int    `json:"completed"`
}

// FocusTaskInsight is one task ranked by focus time in the range.
type FocusTaskInsight struct {
	TaskID   int64  `json:"taskId"`
	Title    string `json:"title"`
	Sessions int    `json:"sessions"`
	Minutes  int    `json:"minutes"`
}

// FocusProjectInsight is one project ranked by focus time in the range.
type FocusProjectInsight struct {
	ProjectID int64  `json:"projectId"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Sessions  int    `json:"sessions"`
	Minutes   int    `json:"minutes"`
}

// FocusAnalysis summarizes focus/pomodoro sessions in the selected range.
type FocusAnalysis struct {
	TotalSessions     int                   `json:"totalSessions"`
	CompletedSessions int                   `json:"completedSessions"`
	CancelledSessions int                   `json:"cancelledSessions"`
	FocusSeconds      int                   `json:"focusSeconds"`
	FocusMinutes      int                   `json:"focusMinutes"`
	AvgMinutes        float64               `json:"avgMinutes"`
	CompletionRate    int                   `json:"completionRate"`
	CurrentStreakDays int                   `json:"currentStreakDays"`
	BestDay           string                `json:"bestDay"`
	BestDayMinutes    int                   `json:"bestDayMinutes"`
	TodayMinutes      int                   `json:"todayMinutes"`
	Daily             []FocusDayPoint       `json:"daily"`
	TopTasks          []FocusTaskInsight    `json:"topTasks"`
	TopProjects       []FocusProjectInsight `json:"topProjects"`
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
	HabitTrend       []WeeklyRatePoint `json:"habitTrend"`
	HabitForecast    []ForecastPoint   `json:"habitForecast"`
	Correlations     []Correlation     `json:"correlations"`
	Insights         []string          `json:"insights"`
	Monthly          []MonthMoney      `json:"monthly"`
	TopClients       []ClientIncome    `json:"topClients"`
	OutstandingTotal float64           `json:"outstandingTotal"`
	OutstandingCount int               `json:"outstandingCount"`
	PipelineValue    float64           `json:"pipelineValue"`
	Skills           []SkillActivity   `json:"skills"`
	TimeByProject    []ProjectTime     `json:"timeByProject"`
	Journal          JournalAnalysis   `json:"journal"`
	Goals            GoalsAnalysis     `json:"goals"`
	SpendForecast    SpendForecast     `json:"spendForecast"`
	Focus            FocusAnalysis     `json:"focus"`
}

// ReviewPrompt is one reflection question in the weekly review wizard.
type ReviewPrompt struct {
	Key      string `json:"key"`
	Question string `json:"question"`
	Hint     string `json:"hint"`
}

// WeeklyReview is the wizard payload and saved review for one week.
type WeeklyReview struct {
	WeekStart     string          `json:"weekStart"`
	WeekEnd       string          `json:"weekEnd"`
	PreviousStart string          `json:"previousStart"`
	PreviousEnd   string          `json:"previousEnd"`
	Saved         bool            `json:"saved"`
	Rating        int             `json:"rating"`
	Wins          string          `json:"wins"`
	Challenges    string          `json:"challenges"`
	Lessons       string          `json:"lessons"`
	NextFocus     string          `json:"nextFocus"`
	HabitPlan     string          `json:"habitPlan"`
	GoalPlan      string          `json:"goalPlan"`
	Gratitude     string          `json:"gratitude"`
	Stats         ReportStats     `json:"stats"`
	PreviousStats ReportStats     `json:"previousStats"`
	Habits        []HabitAnalysis `json:"habits"`
	Journal       JournalAnalysis `json:"journal"`
	Goals         GoalsAnalysis   `json:"goals"`
	Correlations  []Correlation   `json:"correlations"`
	AutoWins      []string        `json:"autoWins"`
	Prompts       []ReviewPrompt  `json:"prompts"`
	SummaryMD     string          `json:"summaryMd"`
	ReportID      int64           `json:"reportId"`
	UpdatedAt     string          `json:"updatedAt"`
}

// WeeklyReviewInput is what the wizard saves.
type WeeklyReviewInput struct {
	WeekStart  string `json:"weekStart"`
	Rating     int    `json:"rating"`
	Wins       string `json:"wins"`
	Challenges string `json:"challenges"`
	Lessons    string `json:"lessons"`
	NextFocus  string `json:"nextFocus"`
	HabitPlan  string `json:"habitPlan"`
	GoalPlan   string `json:"goalPlan"`
	Gratitude  string `json:"gratitude"`
}

// WeeklyReviewDraft is optional AI-suggested wizard text.
type WeeklyReviewDraft struct {
	Wins       string `json:"wins"`
	Challenges string `json:"challenges"`
	Lessons    string `json:"lessons"`
	NextFocus  string `json:"nextFocus"`
	HabitPlan  string `json:"habitPlan"`
	GoalPlan   string `json:"goalPlan"`
	Gratitude  string `json:"gratitude"`
	UsedAI     bool   `json:"usedAi"`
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
	DailyEnabled       bool   `json:"dailyEnabled"`
	DailyTime          string `json:"dailyTime"`
	WeeklyEnabled      bool   `json:"weeklyEnabled"`
	WeeklyTime         string `json:"weeklyTime"`
	WeeklyDay          string `json:"weeklyDay"`
	AutoAI             bool   `json:"autoAi"`
	WeeklyNudgeEnabled bool   `json:"weeklyNudgeEnabled"`
	WeeklyNudgeDay     string `json:"weeklyNudgeDay"`
	WeeklyNudgeTime    string `json:"weeklyNudgeTime"`
}

// WeeklyReviewNudge is emitted when the scheduled weekly review reminder is
// due and the current week's review has not been saved yet.
type WeeklyReviewNudge struct {
	WeekStart string `json:"weekStart"`
	WeekEnd   string `json:"weekEnd"`
	Day       string `json:"day"`
	Time      string `json:"time"`
}
