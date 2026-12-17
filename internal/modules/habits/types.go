package habits

import "persona/internal/store"

// Habit is one habit definition.
type Habit struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	Icon         string  `json:"icon"`
	Color        string  `json:"color"`
	Kind         string  `json:"kind"`       // build | avoid
	TargetType   string  `json:"targetType"` // check | count | duration | weekly
	Unit         string  `json:"unit"`
	TargetValue  float64 `json:"targetValue"`  // check/avoid/weekly: 1, count: amount, duration: minutes
	TimesPerWeek int     `json:"timesPerWeek"` // weekly target
	ReminderTime string  `json:"reminderTime"` // HH:MM local time, empty means no reminder
	StartDate    string  `json:"startDate"`
	Notes        string  `json:"notes"`
	ArchivedAt   string  `json:"archivedAt"`
	CreatedAt    string  `json:"createdAt"`
	UpdatedAt    string  `json:"updatedAt"`
}

// HabitInput is the editable payload for create and update.
type HabitInput struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	Icon         string  `json:"icon"`
	Color        string  `json:"color"`
	Kind         string  `json:"kind"`
	TargetType   string  `json:"targetType"`
	Unit         string  `json:"unit"`
	TargetValue  float64 `json:"targetValue"`
	TimesPerWeek int     `json:"timesPerWeek"`
	ReminderTime string  `json:"reminderTime"`
	StartDate    string  `json:"startDate"`
	Notes        string  `json:"notes"`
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

// HabitStats holds derived numbers for one habit.
type HabitStats struct {
	CurrentStreak int     `json:"currentStreak"`
	BestStreak    int     `json:"bestStreak"`
	ThisWeek      int     `json:"thisWeek"`
	WeekTarget    int     `json:"weekTarget"`
	WeekDone      bool    `json:"weekDone"`
	Rate30        int     `json:"rate30"`
	TotalLogs     int     `json:"totalLogs"`
	TodayLogged   bool    `json:"todayLogged"`
	TodayDone     bool    `json:"todayDone"`
	TodaySlipped  bool    `json:"todaySlipped"`
	TodayValue    float64 `json:"todayValue"`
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

// HabitDetail is the habit detail payload: habit, stats, full log history and
// recent activity.
type HabitDetail struct {
	Habit      Habit            `json:"habit"`
	Stats      HabitStats       `json:"stats"`
	Logs       []HabitLog       `json:"logs"`
	Activities []store.Activity `json:"activities"`
}
