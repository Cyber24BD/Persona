package main

import (
	"persona/internal/app"
	"persona/internal/modules/planner"
)

// PlannerService exposes daily planner time blocks to the UI.
type PlannerService struct {
	rt *app.Runtime
}

func NewPlannerService(rt *app.Runtime) *PlannerService {
	return &PlannerService{rt: rt}
}

func emitPlannerChanged(action string, id int64) {
	emitChanged("planner", action, id)
}

// ListDay returns the day plan for a YYYY-MM-DD date (empty means today).
func (s *PlannerService) ListDay(date string) (planner.DayPlan, error) {
	return s.rt.Planner.ListDay(date)
}

// ListForDate is an alias kept for Wails-friendly naming.
func (s *PlannerService) ListForDate(date string) (planner.DayPlan, error) {
	return s.rt.Planner.ListForDate(date)
}

// GetBlock returns one time block.
func (s *PlannerService) GetBlock(id int64) (planner.Block, error) {
	return s.rt.Planner.GetBlock(id)
}

// ListOpenTasks returns open tasks available to schedule into time blocks.
func (s *PlannerService) ListOpenTasks() ([]planner.TaskBrief, error) {
	return s.rt.Planner.ListOpenTasks()
}

// CreateBlock adds a validated time block.
func (s *PlannerService) CreateBlock(in planner.BlockInput) (planner.Block, error) {
	b, err := s.rt.Planner.CreateBlock(in)
	if err != nil {
		return planner.Block{}, err
	}
	emitPlannerChanged("created", b.ID)
	return b, nil
}

// UpdateBlock changes a time block's day, times, details or linked task.
func (s *PlannerService) UpdateBlock(in planner.BlockInput) (planner.Block, error) {
	b, err := s.rt.Planner.UpdateBlock(in)
	if err != nil {
		return planner.Block{}, err
	}
	emitPlannerChanged("updated", b.ID)
	if b.TaskID > 0 {
		emitChanged("todos", "updated", b.TaskID)
	}
	return b, nil
}

// DeleteBlock removes one time block.
func (s *PlannerService) DeleteBlock(id int64) error {
	if err := s.rt.Planner.DeleteBlock(id); err != nil {
		return err
	}
	emitPlannerChanged("deleted", id)
	return nil
}

// SetDone marks a time block complete and syncs its linked task when present.
func (s *PlannerService) SetDone(id int64, done bool) (planner.Block, error) {
	b, err := s.rt.Planner.SetDone(id, done)
	if err != nil {
		return planner.Block{}, err
	}
	emitPlannerChanged("done", b.ID)
	if b.TaskID > 0 {
		emitChanged("todos", "updated", b.TaskID)
	}
	return b, nil
}
