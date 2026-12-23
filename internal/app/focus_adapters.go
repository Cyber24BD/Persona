package app

import (
	"errors"
	"fmt"
	"strings"

	"persona/internal/modules/business"
	"persona/internal/modules/focus"
	"persona/internal/modules/habits"
	"persona/internal/modules/planner"
	"persona/internal/modules/todos"
)

// focusTaskAdapter adapts todos to the focus module's TaskDirectory.
type focusTaskAdapter struct {
	svc *todos.Service
}

// NewFocusTaskAdapter builds the todos adapter for focus sessions.
func NewFocusTaskAdapter(svc *todos.Service) focus.TaskDirectory {
	return focusTaskAdapter{svc: svc}
}

func (a focusTaskAdapter) TaskBrief(id int64) (focus.TaskBrief, error) {
	if a.svc == nil {
		return focus.TaskBrief{}, errors.New("todos module is unavailable")
	}
	t, err := a.svc.GetTask(id)
	if err != nil {
		return focus.TaskBrief{}, err
	}
	return focus.TaskBrief{ID: t.ID, Title: t.Title, Status: t.Status, ProjectID: t.ProjectID}, nil
}

// focusPlannerAdapter adapts planner blocks to the focus module's
// PlannerDirectory.
type focusPlannerAdapter struct {
	svc *planner.Service
}

// NewFocusPlannerAdapter builds the planner adapter for focus sessions.
func NewFocusPlannerAdapter(svc *planner.Service) focus.PlannerDirectory {
	return focusPlannerAdapter{svc: svc}
}

func (a focusPlannerAdapter) BlockInfo(id int64) (focus.BlockBrief, error) {
	if a.svc == nil {
		return focus.BlockBrief{}, errors.New("planner module is unavailable")
	}
	b, err := a.svc.GetBlock(id)
	if err != nil {
		return focus.BlockBrief{}, err
	}
	return focus.BlockBrief{
		ID:       b.ID,
		Date:     b.Date,
		StartMin: b.StartMin,
		EndMin:   b.EndMin,
		Title:    b.Title,
		TaskID:   b.TaskID,
		Done:     b.Done,
	}, nil
}

func (a focusPlannerAdapter) CompleteBlock(id int64) error {
	if a.svc == nil {
		return errors.New("planner module is unavailable")
	}
	_, err := a.svc.SetDone(id, true)
	return err
}

// focusTimeAdapter adapts Business time entries to the focus module's
// TimeLogger.
type focusTimeAdapter struct {
	svc *business.Service
}

// NewFocusTimeAdapter builds the Business time-entry adapter for focus.
func NewFocusTimeAdapter(svc *business.Service) focus.TimeLogger {
	return focusTimeAdapter{svc: svc}
}

func (a focusTimeAdapter) LogFocusTime(in focus.FocusTimeInput) (int64, error) {
	if a.svc == nil {
		return 0, errors.New("business module is unavailable")
	}
	entry, err := a.svc.CreateTimeEntry(business.TimeEntryInput{
		ProjectID:       in.ProjectID,
		TaskID:          in.TaskID,
		Description:     in.Description,
		Date:            in.Date,
		StartTime:       in.StartTime,
		DurationMinutes: in.DurationMinutes,
	})
	if err != nil {
		return 0, err
	}
	return entry.ID, nil
}

// focusHabitAdapter adapts habits check-ins to the focus module's HabitLogger.
type focusHabitAdapter struct {
	svc *habits.Service
}

// NewFocusHabitAdapter builds the habits check-in adapter for focus.
func NewFocusHabitAdapter(svc *habits.Service) focus.HabitLogger {
	return focusHabitAdapter{svc: svc}
}

// LogFocusHabit records a check-in for a build habit:
//   - duration habits add the focused minutes to the day's value;
//   - count habits add one completion (one focused session);
//   - check and weekly habits are marked done (value 1) without overwriting an
//     existing check-in's note or mood;
//   - avoid habits are not auto-checked (returns an explanatory error that is
//     stored on the session without failing completion).
func (a focusHabitAdapter) LogFocusHabit(habitID int64, date string, minutes int, label string) (bool, error) {
	if a.svc == nil {
		return false, errors.New("habits module is unavailable")
	}
	detail, err := a.svc.GetHabit(habitID, date)
	if err != nil {
		return false, err
	}
	h := detail.Habit
	if h.ArchivedAt != "" {
		return false, errors.New("habit is archived")
	}
	if h.Kind == "avoid" {
		return false, errors.New("avoid habits cannot be auto-checked from a focus session")
	}
	if minutes < 1 {
		minutes = 1
	}
	cleanLabel := strings.TrimSpace(label)
	note := fmt.Sprintf("Focus session (%d min)", minutes)
	if cleanLabel != "" {
		note = fmt.Sprintf("Focus session: %s (%d min)", cleanLabel, minutes)
	}
	if len(note) > 2000 {
		note = note[:2000]
	}

	switch h.TargetType {
	case "duration":
		if _, err := a.svc.IncrementLog(habitID, date, float64(minutes)); err != nil {
			return false, err
		}
		return true, nil
	case "count":
		if _, err := a.svc.IncrementLog(habitID, date, 1); err != nil {
			return false, err
		}
		return true, nil
	default: // check, weekly
		for _, l := range detail.Logs {
			if l.Date == date && l.Value >= 1 {
				return true, nil
			}
		}
		existingNote, mood := "", 0
		for _, l := range detail.Logs {
			if l.Date == date {
				existingNote = l.Note
				mood = l.Mood
				break
			}
		}
		if strings.TrimSpace(existingNote) == "" {
			existingNote = note
		}
		if _, err := a.svc.SetLog(habits.LogInput{HabitID: habitID, Date: date, Value: 1, Note: existingNote, Mood: mood}); err != nil {
			return false, err
		}
		return true, nil
	}
}
