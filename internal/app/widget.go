package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"persona/internal/modules/habits"
	"persona/internal/modules/journal"
	"persona/internal/modules/todos"
	"persona/internal/store"
)

const widgetDateLayout = "2006-01-02"

// WidgetSnapshot is the small JSON payload rendered by Android home-screen
// widgets. It is produced by shared Go services (never duplicated in Java) so
// widget data matches the app exactly.
type WidgetSnapshot struct {
	Ready          bool          `json:"ready"`
	Today          string        `json:"today"`
	Weekday        string        `json:"weekday"`
	DateLabel      string        `json:"dateLabel"`
	ProfileName    string        `json:"profileName"`
	UpdatedAt      string        `json:"updatedAt"`
	DueToday       int           `json:"dueToday"`
	Overdue        int           `json:"overdue"`
	CompletedToday int           `json:"completedToday"`
	OpenTodos      int           `json:"openTodos"`
	FocusTotal     int           `json:"focusTotal"`
	Tasks          []WidgetTask  `json:"tasks"`
	HabitsDone     int           `json:"habitsDone"`
	HabitsTotal    int           `json:"habitsTotal"`
	BestStreak     int           `json:"bestStreak"`
	JournalDone    bool          `json:"journalDone"`
	JournalMood    int           `json:"journalMood"`
	Habits         []WidgetHabit `json:"habits"`
}

// WidgetTask is one focus task row in the Today widget.
type WidgetTask struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	Meta         string `json:"meta"`
	ProjectColor string `json:"projectColor"`
	Priority     int    `json:"priority"`
	Overdue      bool   `json:"overdue"`
}

// WidgetHabit is one habit row in the habit widgets.
type WidgetHabit struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Color  string `json:"color"`
	Meta   string `json:"meta"`
	State  string `json:"state"` // done | partial | slipped | todo
	Symbol string `json:"symbol"`
}

// WidgetActionResult is returned by the headless widget action bridge.
type WidgetActionResult struct {
	OK       bool           `json:"ok"`
	Error    string         `json:"error,omitempty"`
	Snapshot WidgetSnapshot `json:"snapshot"`
}

type widgetActionRequest struct {
	Action string `json:"action"`
	ID     int64  `json:"id"`
	Today  string `json:"today"`
}

func widgetToday(raw string, now time.Time) string {
	raw = strings.TrimSpace(raw)
	if t, err := time.ParseInLocation(widgetDateLayout, raw, time.Local); err == nil {
		return t.Format(widgetDateLayout)
	}
	return now.Format(widgetDateLayout)
}

func widgetDateParts(today string) (weekday, label string) {
	t, err := time.ParseInLocation(widgetDateLayout, today, time.Local)
	if err != nil {
		return "", today
	}
	return t.Format("Monday"), t.Format("Jan 2")
}

func widgetFormatNumber(v float64) string {
	if v == float64(int64(v)) {
		return fmt.Sprintf("%d", int64(v))
	}
	return fmt.Sprintf("%.1f", v)
}

func widgetTaskMeta(t todos.Task, today string) string {
	parts := []string{}
	if t.DueDate != "" {
		d, err := time.ParseInLocation(widgetDateLayout, t.DueDate, time.Local)
		if err == nil {
			switch {
			case t.DueDate < today:
				parts = append(parts, "Overdue · "+d.Format("Jan 2"))
			case t.DueDate == today:
				due := "Today"
				if t.DueTime != "" {
					due += " " + t.DueTime
				}
				parts = append(parts, due)
			default:
				parts = append(parts, d.Format("Jan 2")+(pickString(t.DueTime != "", " "+t.DueTime, "")))
			}
		} else if t.DueDate < today {
			parts = append(parts, "Overdue")
		} else if t.DueDate == today {
			parts = append(parts, "Today")
		}
	}
	if t.ProjectName != "" {
		parts = append(parts, t.ProjectName)
	}
	if t.Priority >= 4 {
		parts = append(parts, "Urgent")
	} else if t.Priority == 3 && len(parts) == 0 {
		parts = append(parts, "High priority")
	}
	if len(parts) == 0 {
		parts = append(parts, "Open task")
	}
	return strings.Join(parts, " · ")
}

func pickString(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}

func widgetHabitRow(e habits.TodayEntry) WidgetHabit {
	h := e.Habit
	row := WidgetHabit{
		ID:     h.ID,
		Name:   strings.TrimSpace(h.Name),
		Color:  h.Color,
		State:  "todo",
		Symbol: "○",
	}
	if row.Color == "" {
		row.Color = "#157f52"
	}
	if h.Kind == "avoid" {
		if e.Stats.TodaySlipped {
			row.State = "slipped"
			row.Symbol = "!"
			row.Meta = "Slipped today"
			return row
		}
		if e.Stats.TodayLogged && e.Log.Value >= 1 {
			row.State = "done"
			row.Symbol = "✓"
			if e.Stats.CurrentStreak > 1 {
				row.Meta = fmt.Sprintf("%d clean days", e.Stats.CurrentStreak)
			} else {
				row.Meta = "Clean today"
			}
			return row
		}
		if e.Stats.CurrentStreak > 0 {
			row.Meta = fmt.Sprintf("%d clean day%s", e.Stats.CurrentStreak, pickString(e.Stats.CurrentStreak == 1, "", "s"))
		} else {
			row.Meta = "Mark today clean"
		}
		return row
	}
	if e.Done {
		row.State = "done"
		row.Symbol = "✓"
		switch h.TargetType {
		case "weekly":
			row.Meta = fmt.Sprintf("%d/%d this week", e.Stats.ThisWeek, e.Stats.WeekTarget)
		default:
			if e.Stats.CurrentStreak > 1 {
				row.Meta = fmt.Sprintf("%d-day streak", e.Stats.CurrentStreak)
			} else {
				row.Meta = "Done today"
			}
		}
		return row
	}
	if e.Stats.TodayLogged {
		row.State = "partial"
		row.Symbol = "•"
		if h.TargetType == "count" || h.TargetType == "duration" {
			row.Meta = fmt.Sprintf("%s/%s %s", widgetFormatNumber(e.Stats.TodayValue), widgetFormatNumber(h.TargetValue), strings.TrimSpace(h.Unit))
			row.Meta = strings.TrimSpace(row.Meta)
		} else {
			row.Meta = "Logged today"
		}
		return row
	}
	switch h.TargetType {
	case "weekly":
		row.Meta = fmt.Sprintf("%d/%d this week", e.Stats.ThisWeek, e.Stats.WeekTarget)
	case "count", "duration":
		row.Meta = fmt.Sprintf("Target %s %s", widgetFormatNumber(h.TargetValue), strings.TrimSpace(h.Unit))
		row.Meta = strings.TrimSpace(row.Meta)
	default:
		if e.Stats.CurrentStreak > 0 {
			row.Meta = fmt.Sprintf("%d-day streak", e.Stats.CurrentStreak)
		} else {
			row.Meta = "Tap to check in"
		}
	}
	return row
}

func emptyWidgetSnapshot(today string, now time.Time) WidgetSnapshot {
	weekday, label := widgetDateParts(today)
	return WidgetSnapshot{
		Ready:       false,
		Today:       today,
		Weekday:     weekday,
		DateLabel:   label,
		ProfileName: "Persona",
		UpdatedAt:   now.UTC().Format(time.RFC3339),
		Tasks:       []WidgetTask{},
		Habits:      []WidgetHabit{},
	}
}

// BuildWidgetSnapshot computes the widget payload from the shared store and
// module services.
func BuildWidgetSnapshot(st *store.Store, rawToday string) (WidgetSnapshot, error) {
	now := time.Now()
	today := widgetToday(rawToday, now)
	out := emptyWidgetSnapshot(today, now)
	out.Ready = true
	weekday, label := widgetDateParts(today)
	out.Weekday = weekday
	out.DateLabel = label
	if profile, ok, err := st.GetSetting("profile_name"); err == nil && ok && strings.TrimSpace(profile) != "" {
		out.ProfileName = strings.TrimSpace(profile)
	}

	todosSvc := todos.NewService(st)
	counts, err := todosSvc.TodayCounts(today)
	if err != nil {
		return out, err
	}
	focus, err := todosSvc.ListTasks(todos.TaskFilter{View: "today", Today: today})
	if err != nil {
		return out, err
	}
	out.DueToday = counts.DueToday
	out.Overdue = counts.Overdue
	out.CompletedToday = counts.CompletedToday
	out.OpenTodos = counts.Open
	if focus == nil {
		focus = []todos.Task{}
	}
	out.FocusTotal = len(focus)
	const maxWidgetRows = 7
	for i, t := range focus {
		if i >= maxWidgetRows {
			break
		}
		overdue := t.DueDate != "" && t.DueDate < today
		out.Tasks = append(out.Tasks, WidgetTask{
			ID:           t.ID,
			Title:        strings.TrimSpace(t.Title),
			Meta:         widgetTaskMeta(t, today),
			ProjectColor: t.ProjectColor,
			Priority:     t.Priority,
			Overdue:      overdue,
		})
	}

	habitsSvc := habits.NewService(st)
	board, err := habitsSvc.TodayBoard(today)
	if err != nil {
		return out, err
	}
	out.HabitsDone = board.DoneCount
	out.HabitsTotal = board.Total
	out.BestStreak = board.BestStreak
	entries := board.Entries
	if entries == nil {
		entries = []habits.TodayEntry{}
	}
	for i, e := range entries {
		if i >= maxWidgetRows {
			break
		}
		out.Habits = append(out.Habits, widgetHabitRow(e))
	}

	journalSvc := journal.NewService(st)
	if entry, err := journalSvc.GetEntryByDate(today); err == nil {
		out.JournalDone = true
		out.JournalMood = entry.Mood
	}
	return out, nil
}

// ApplyWidgetAction runs a widget quick action (complete a task or toggle a
// habit) through the shared services so validation and side effects match the
// app (repeat rules, slips, notes, timestamps).
func ApplyWidgetAction(st *store.Store, action string, id int64, rawToday string) error {
	now := time.Now()
	today := widgetToday(rawToday, now)
	action = strings.ToLower(strings.TrimSpace(action))
	if id <= 0 {
		return errors.New("widget action needs a valid record id")
	}
	switch action {
	case "complete_task":
		svc := todos.NewService(st)
		if _, err := svc.CompleteTask(id); err != nil {
			return err
		}
		return nil
	case "toggle_habit":
		svc := habits.NewService(st)
		board, err := svc.TodayBoard(today)
		if err != nil {
			return err
		}
		var entry *habits.TodayEntry
		for i := range board.Entries {
			if board.Entries[i].Habit.ID == id {
				entry = &board.Entries[i]
				break
			}
		}
		if entry == nil {
			return errors.New("habit not found")
		}
		h := entry.Habit
		switch {
		case h.Kind == "avoid":
			if entry.Stats.TodaySlipped {
				return errors.New("today is already marked as a slip")
			}
			clean := entry.Logged && entry.Log.Value >= 1
			if clean {
				return svc.DeleteLog(id, today)
			}
			_, err := svc.SetLog(habits.LogInput{
				HabitID: id,
				Date:    today,
				Value:   1,
				Note:    entry.Log.Note,
				Mood:    entry.Log.Mood,
			})
			return err
		case h.TargetType == "weekly":
			doneToday := entry.Logged && entry.Log.Value >= 1
			if doneToday {
				return svc.DeleteLog(id, today)
			}
			_, err := svc.SetLog(habits.LogInput{HabitID: id, Date: today, Value: 1})
			return err
		default:
			if entry.Done {
				return svc.DeleteLog(id, today)
			}
			value := 1.0
			if (h.TargetType == "count" || h.TargetType == "duration") && h.TargetValue > 0 {
				value = h.TargetValue
			}
			_, err := svc.SetLog(habits.LogInput{
				HabitID: id,
				Date:    today,
				Value:   value,
				Note:    entry.Log.Note,
				Mood:    entry.Log.Mood,
			})
			return err
		}
	default:
		return errors.New("unsupported widget action")
	}
}

func widgetDBPath(filesDir string) string {
	filesDir = strings.TrimSpace(filesDir)
	if filesDir == "" {
		return ""
	}
	return filepath.Join(filepath.Clean(filesDir), "Persona", "persona.db")
}

// WidgetSnapshotJSON opens the Persona database from the Android app files
// directory (without starting the Wails UI) and returns the widget snapshot as
// JSON. If the database does not exist yet it returns a not-ready snapshot.
func WidgetSnapshotJSON(filesDir, today string) (out string) {
	defer func() {
		if r := recover(); r != nil {
			now := time.Now()
			snap := emptyWidgetSnapshot(widgetToday(today, now), now)
			raw, _ := json.Marshal(snap)
			out = string(raw)
		}
	}()
	now := time.Now()
	today = widgetToday(today, now)
	dbPath := widgetDBPath(filesDir)
	if dbPath == "" {
		raw, _ := json.Marshal(emptyWidgetSnapshot(today, now))
		return string(raw)
	}
	if info, err := os.Stat(dbPath); err != nil || info.IsDir() {
		raw, _ := json.Marshal(emptyWidgetSnapshot(today, now))
		return string(raw)
	}
	st, err := store.Open(dbPath)
	if err != nil {
		raw, _ := json.Marshal(emptyWidgetSnapshot(today, now))
		return string(raw)
	}
	defer func() { _ = st.Close() }()
	snap, err := BuildWidgetSnapshot(st, today)
	if err != nil {
		snap = emptyWidgetSnapshot(today, now)
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

// WidgetActionJSON applies a widget action and returns a JSON envelope with
// the fresh snapshot. Used by the Android widget BroadcastReceiver.
func WidgetActionJSON(filesDir, actionJSON string) (out string) {
	now := time.Now()
	today := now.Format(widgetDateLayout)
	var req widgetActionRequest
	if err := json.Unmarshal([]byte(actionJSON), &req); err != nil {
		snap := emptyWidgetSnapshot(today, now)
		raw, _ := json.Marshal(WidgetActionResult{OK: false, Error: "invalid action payload", Snapshot: snap})
		return string(raw)
	}
	today = widgetToday(req.Today, now)
	dbPath := widgetDBPath(filesDir)
	fail := func(msg string, snap WidgetSnapshot) string {
		raw, _ := json.Marshal(WidgetActionResult{OK: false, Error: msg, Snapshot: snap})
		return string(raw)
	}
	if dbPath == "" {
		return fail("storage unavailable", emptyWidgetSnapshot(today, now))
	}
	if _, err := os.Stat(dbPath); err != nil {
		return fail("Persona has not been opened yet", emptyWidgetSnapshot(today, now))
	}
	st, err := store.Open(dbPath)
	if err != nil {
		return fail("could not open Persona data", emptyWidgetSnapshot(today, now))
	}
	defer func() { _ = st.Close() }()
	if err := ApplyWidgetAction(st, req.Action, req.ID, today); err != nil {
		snap, _ := BuildWidgetSnapshot(st, today)
		return fail(err.Error(), snap)
	}
	snap, err := BuildWidgetSnapshot(st, today)
	if err != nil {
		return fail("could not refresh widget data", emptyWidgetSnapshot(today, now))
	}
	raw, err := json.Marshal(WidgetActionResult{OK: true, Snapshot: snap})
	if err != nil {
		return "{}"
	}
	return string(raw)
}
