package main

import (
	"persona/internal/app"
	"persona/internal/modules/habits"
)

// HabitsService exposes habits, check-ins and stats to the Wails frontend.
type HabitsService struct {
	rt *app.Runtime
}

func NewHabitsService(rt *app.Runtime) *HabitsService {
	return &HabitsService{rt: rt}
}

func emitHabitChanged(action string, id int64) {
	emitChanged("habits", action, id)
}

// ListHabits returns habits in creation order.
func (s *HabitsService) ListHabits(includeArchived bool) ([]habits.Habit, error) {
	return s.rt.Habits.ListHabits(includeArchived)
}

// GetHabit returns one habit with its stats, history and activity.
func (s *HabitsService) GetHabit(id int64, today string) (habits.HabitDetail, error) {
	return s.rt.Habits.GetHabit(id, today)
}

// CreateHabit creates a habit.
func (s *HabitsService) CreateHabit(in habits.HabitInput) (habits.Habit, error) {
	h, err := s.rt.Habits.CreateHabit(in)
	if err != nil {
		return habits.Habit{}, err
	}
	emitHabitChanged("created", h.ID)
	return h, nil
}

// UpdateHabit updates a habit.
func (s *HabitsService) UpdateHabit(in habits.HabitInput) (habits.Habit, error) {
	h, err := s.rt.Habits.UpdateHabit(in)
	if err != nil {
		return habits.Habit{}, err
	}
	emitHabitChanged("updated", h.ID)
	return h, nil
}

// SetHabitArchived archives or restores a habit.
func (s *HabitsService) SetHabitArchived(id int64, archived bool) (habits.Habit, error) {
	h, err := s.rt.Habits.SetHabitArchived(id, archived)
	if err != nil {
		return habits.Habit{}, err
	}
	emitHabitChanged("status", h.ID)
	return h, nil
}

// DeleteHabit deletes a habit and all of its check-ins.
func (s *HabitsService) DeleteHabit(id int64) error {
	if err := s.rt.Habits.DeleteHabit(id); err != nil {
		return err
	}
	emitHabitChanged("deleted", id)
	return nil
}

// SetHabitLog sets the value, note and mood of one check-in.
func (s *HabitsService) SetHabitLog(in habits.LogInput) (habits.HabitLog, error) {
	l, err := s.rt.Habits.SetLog(in)
	if err != nil {
		return habits.HabitLog{}, err
	}
	emitHabitChanged("logged", in.HabitID)
	return l, nil
}

// IncrementHabitLog adds delta to the value of one check-in.
func (s *HabitsService) IncrementHabitLog(habitID int64, date string, delta float64) (habits.HabitLog, error) {
	l, err := s.rt.Habits.IncrementLog(habitID, date, delta)
	if err != nil {
		return habits.HabitLog{}, err
	}
	emitHabitChanged("logged", habitID)
	return l, nil
}

// DeleteHabitLog removes the check-in of a habit for one date.
func (s *HabitsService) DeleteHabitLog(habitID int64, date string) error {
	if err := s.rt.Habits.DeleteLog(habitID, date); err != nil {
		return err
	}
	emitHabitChanged("unlogged", habitID)
	return nil
}

// SaveHabitSlip creates or updates a slip on an avoid habit.
func (s *HabitsService) SaveHabitSlip(in habits.SlipInput) (habits.HabitSlip, error) {
	sl, err := s.rt.Habits.SaveSlip(in)
	if err != nil {
		return habits.HabitSlip{}, err
	}
	emitHabitChanged("slipped", sl.HabitID)
	return sl, nil
}

// DeleteHabitSlip removes one slip.
func (s *HabitsService) DeleteHabitSlip(id int64) error {
	if err := s.rt.Habits.DeleteSlip(id); err != nil {
		return err
	}
	emitHabitChanged("slip_removed", 0)
	return nil
}

// SaveHabitUrge logs an urge that was resisted on an avoid habit.
func (s *HabitsService) SaveHabitUrge(in habits.UrgeInput) (habits.HabitUrge, error) {
	u, err := s.rt.Habits.SaveUrge(in)
	if err != nil {
		return habits.HabitUrge{}, err
	}
	emitHabitChanged("urge_resisted", u.HabitID)
	return u, nil
}

// DeleteHabitUrge removes one resisted-urge entry.
func (s *HabitsService) DeleteHabitUrge(id int64) error {
	if err := s.rt.Habits.DeleteUrge(id); err != nil {
		return err
	}
	emitHabitChanged("urge_removed", 0)
	return nil
}

// GetTodayHabits returns the habit checklist for one date.
func (s *HabitsService) GetTodayHabits(today string) (habits.TodayBoard, error) {
	return s.rt.Habits.TodayBoard(today)
}
