package habits

import "persona/internal/store"

// Habit is one habit definition.
type Habit struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	Icon          string  `json:"icon"`
	Color         string  `json:"color"`
	Kind          string  `json:"kind"`       // build | avoid
	TargetType    string  `json:"targetType"` // check | count | duration | weekly
	Unit          string  `json:"unit"`
	TargetValue   float64 `json:"targetValue"`  // check/avoid/weekly: 1, count: amount, duration: minutes
	TimesPerWeek  int     `json:"timesPerWeek"` // weekly target
	ReminderTime  string  `json:"reminderTime"` // HH:MM local time, empty means no reminder
	StartDate     string  `json:"startDate"`
	Notes         string  `json:"notes"`
	QuitReason    string  `json:"quitReason"`    // avoid habits: why quit
	HarmPerSlip   float64 `json:"harmPerSlip"`   // avoid habits: harm points per slip occurrence
	HarmPerMinute float64 `json:"harmPerMinute"` // avoid habits: harm points per minute of use
	ArchivedAt    string  `json:"archivedAt"`
	CreatedAt     string  `json:"createdAt"`
	UpdatedAt     string  `json:"updatedAt"`
}

// HabitInput is the editable payload for create and update.
type HabitInput struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	Icon          string  `json:"icon"`
	Color         string  `json:"color"`
	Kind          string  `json:"kind"`
	TargetType    string  `json:"targetType"`
	Unit          string  `json:"unit"`
	TargetValue   float64 `json:"targetValue"`
	TimesPerWeek  int     `json:"timesPerWeek"`
	ReminderTime  string  `json:"reminderTime"`
	StartDate     string  `json:"startDate"`
	Notes         string  `json:"notes"`
	QuitReason    string  `json:"quitReason"`
	HarmPerSlip   float64 `json:"harmPerSlip"`
	HarmPerMinute float64 `json:"harmPerMinute"`
}

// HabitLog is one check-in for one habit on one date.
type HabitLog struct {
	ID        int64   `json:"id"`
	HabitID   int64   `json:"habitId"`
	Date      string  `json:"date"`
	Value     float64 `json:"value"`
	Note      string  `json:"note"`
	Mood      int     `json:"mood"`
	CreatedAt string  `json:"createdAt"`
	UpdatedAt string  `json:"updatedAt"`
}

// LogInput sets the value, note and mood of one check-in.
type LogInput struct {
	HabitID int64   `json:"habitId"`
	Date    string  `json:"date"`
	Value   float64 `json:"value"`
	Note    string  `json:"note"`
	Mood    int     `json:"mood"`
}

// HabitSlip is one logged slip (relapse) of an avoid habit. Avoid habits can
// have several slips per day, each with a time, duration and context.
type HabitSlip struct {
	ID          int64   `json:"id"`
	HabitID     int64   `json:"habitId"`
	Date        string  `json:"date"`
	Time        string  `json:"time"` // HH:MM local time, empty when unknown
	Amount      float64 `json:"amount"`
	DurationMin float64 `json:"durationMin"`
	Severity    int     `json:"severity"` // 1 mild .. 5 severe
	Trigger     string  `json:"trigger"`
	MoodBefore  int     `json:"moodBefore"`
	MoodAfter   int     `json:"moodAfter"`
	Note        string  `json:"note"`
	Harm        float64 `json:"harm"` // computed from the habit's harm weights
	CreatedAt   string  `json:"createdAt"`
	UpdatedAt   string  `json:"updatedAt"`
}

// SlipInput creates (ID 0) or updates (ID > 0) one slip.
type SlipInput struct {
	ID          int64   `json:"id"`
	HabitID     int64   `json:"habitId"`
	Date        string  `json:"date"`
	Time        string  `json:"time"`
	Amount      float64 `json:"amount"`
	DurationMin float64 `json:"durationMin"`
	Severity    int     `json:"severity"`
	Trigger     string  `json:"trigger"`
	MoodBefore  int     `json:"moodBefore"`
	MoodAfter   int     `json:"moodAfter"`
	Note        string  `json:"note"`
}

// HabitUrge is an urge that was surfed or resisted for an avoid habit.
type HabitUrge struct {
	ID        int64  `json:"id"`
	HabitID   int64  `json:"habitId"`
	Date      string `json:"date"`
	Time      string `json:"time"`
	Intensity int    `json:"intensity"` // 1 mild .. 5 severe
	Trigger   string `json:"trigger"`
	Note      string `json:"note"`
	CreatedAt string `json:"createdAt"`
}

// UrgeInput logs one resisted urge.
type UrgeInput struct {
	HabitID   int64  `json:"habitId"`
	Date      string `json:"date"`
	Time      string `json:"time"`
	Intensity int    `json:"intensity"`
	Trigger   string `json:"trigger"`
	Note      string `json:"note"`
}

// HabitStats holds derived numbers for one habit.
type HabitStats struct {
	CurrentStreak    int     `json:"currentStreak"`
	BestStreak       int     `json:"bestStreak"`
	ThisWeek         int     `json:"thisWeek"`
	WeekTarget       int     `json:"weekTarget"`
	WeekDone         bool    `json:"weekDone"`
	Rate30           int     `json:"rate30"`
	TotalLogs        int     `json:"totalLogs"`
	TodayLogged      bool    `json:"todayLogged"`
	TodayDone        bool    `json:"todayDone"`
	TodaySlipped     bool    `json:"todaySlipped"`
	TodayValue       float64 `json:"todayValue"`
	CleanDays        int     `json:"cleanDays"`
	SlipDays         int     `json:"slipDays"`
	TotalSlips       int     `json:"totalSlips"`
	SlipsToday       int     `json:"slipsToday"`
	TotalSlipMinutes float64 `json:"totalSlipMinutes"`
	SlipMinutesToday float64 `json:"slipMinutesToday"`
	TotalSlipAmount  float64 `json:"totalSlipAmount"`
	TotalHarm        float64 `json:"totalHarm"`
	HarmToday        float64 `json:"harmToday"`
	UrgesTotal       int     `json:"urgesTotal"`
	UrgesToday       int     `json:"urgesToday"`
	LastSlipDate     string  `json:"lastSlipDate"`
	LastSlipTime     string  `json:"lastSlipTime"`
}

// HarmBucket groups slips by time of day.
type HarmBucket struct {
	Key     string  `json:"key"`
	Label   string  `json:"label"`
	Slips   int     `json:"slips"`
	Minutes float64 `json:"minutes"`
	Harm    float64 `json:"harm"`
	Share   int     `json:"share"` // percent of all slips
}

// TriggerStat groups slips by their trigger.
type TriggerStat struct {
	Trigger string  `json:"trigger"`
	Slips   int     `json:"slips"`
	Minutes float64 `json:"minutes"`
	Harm    float64 `json:"harm"`
	Share   int     `json:"share"` // percent of harm
}

// DailyHarm is one day in the 30-day harm chart.
type DailyHarm struct {
	Date    string  `json:"date"`
	Slips   int     `json:"slips"`
	Minutes float64 `json:"minutes"`
	Harm    float64 `json:"harm"`
}

// QuitMilestone is one clean-streak milestone for an avoid habit.
type QuitMilestone struct {
	Days     int    `json:"days"`
	Label    string `json:"label"`
	Reached  bool   `json:"reached"`
	Progress int    `json:"progress"` // percent of the milestone reached by the current streak
}

// HarmAnalysis is the quit dashboard for an avoid habit: how often, how long,
// when, what triggered it, and how much harm accumulated.
type HarmAnalysis struct {
	TotalHarm       float64         `json:"totalHarm"`
	HarmToday       float64         `json:"harmToday"`
	HarmThisWeek    float64         `json:"harmThisWeek"`
	Harm30          float64         `json:"harm30"`
	HarmPrev30      float64         `json:"harmPrev30"`
	TotalSlips      int             `json:"totalSlips"`
	SlipsToday      int             `json:"slipsToday"`
	SlipsThisWeek   int             `json:"slipsThisWeek"`
	Slips30         int             `json:"slips30"`
	SlipsPrev30     int             `json:"slipsPrev30"`
	TotalMinutes    float64         `json:"totalMinutes"`
	MinutesToday    float64         `json:"minutesToday"`
	MinutesThisWeek float64         `json:"minutesThisWeek"`
	Minutes30       float64         `json:"minutes30"`
	MinutesPrev30   float64         `json:"minutesPrev30"`
	AvgSlipsPerWeek float64         `json:"avgSlipsPerWeek"`
	AvgSlipMinutes  float64         `json:"avgSlipMinutes"`
	AvgSeverity     float64         `json:"avgSeverity"`
	WorstDay        string          `json:"worstDay"`
	WorstDayHarm    float64         `json:"worstDayHarm"`
	WorstDaySlips   int             `json:"worstDaySlips"`
	CleanDays       int             `json:"cleanDays"`
	SlipDays        int             `json:"slipDays"`
	ElapsedDays     int             `json:"elapsedDays"`
	CleanRate       int             `json:"cleanRate"` // percent of elapsed days without a slip
	TimeBuckets     []HarmBucket    `json:"timeBuckets"`
	TopTriggers     []TriggerStat   `json:"topTriggers"`
	Daily           []DailyHarm     `json:"daily"`
	Milestones      []QuitMilestone `json:"milestones"`
}

// TodayEntry is one habit row on the Today checklist or the Habits today view.
type TodayEntry struct {
	Habit    Habit      `json:"habit"`
	Logged   bool       `json:"logged"`
	Log      HabitLog   `json:"log"`
	Done     bool       `json:"done"`
	WeekDots []bool     `json:"weekDots"`
	Stats    HabitStats `json:"stats"`
}

// TodayBoard is the habits checklist payload for one date.
type TodayBoard struct {
	Date       string       `json:"date"`
	BestStreak int          `json:"bestStreak"`
	DoneCount  int          `json:"doneCount"`
	Total      int          `json:"total"`
	Entries    []TodayEntry `json:"entries"`
}

// HabitDetail is the habit detail payload: habit, stats, full log history,
// slips, resisted urges, harm analysis and recent activity.
type HabitDetail struct {
	Habit      Habit            `json:"habit"`
	Stats      HabitStats       `json:"stats"`
	Logs       []HabitLog       `json:"logs"`
	Slips      []HabitSlip      `json:"slips"`
	Urges      []HabitUrge      `json:"urges"`
	Analysis   *HarmAnalysis    `json:"analysis"`
	Activities []store.Activity `json:"activities"`
}
