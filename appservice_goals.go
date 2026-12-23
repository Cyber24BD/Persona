package main

import (
	"persona/internal/app"
	"persona/internal/modules/goals"
)

// GoalsService exposes goals, milestones, progress and stats to the UI.
type GoalsService struct {
	rt *app.Runtime
}

func NewGoalsService(rt *app.Runtime) *GoalsService { return &GoalsService{rt: rt} }

func emitGoalChanged(action string, id int64) {
	emitChanged("goals", action, id)
}

func (s *GoalsService) ListGoals(filter goals.GoalFilter) ([]goals.Goal, error) {
	return s.rt.Goals.ListGoals(filter)
}

func (s *GoalsService) GetGoal(id int64) (goals.Goal, error) {
	return s.rt.Goals.GetGoal(id)
}

func (s *GoalsService) CreateGoal(in goals.GoalInput) (goals.Goal, error) {
	g, err := s.rt.Goals.CreateGoal(in)
	if err != nil {
		return goals.Goal{}, err
	}
	emitGoalChanged("created", g.ID)
	return g, nil
}

func (s *GoalsService) UpdateGoal(in goals.GoalInput) (goals.Goal, error) {
	g, err := s.rt.Goals.UpdateGoal(in)
	if err != nil {
		return goals.Goal{}, err
	}
	emitGoalChanged("updated", g.ID)
	return g, nil
}

func (s *GoalsService) DeleteGoal(id int64) error {
	if err := s.rt.Goals.DeleteGoal(id); err != nil {
		return err
	}
	emitGoalChanged("deleted", id)
	return nil
}

func (s *GoalsService) SetGoalProgress(id int64, progress int) (goals.Goal, error) {
	g, err := s.rt.Goals.SetGoalProgress(id, progress)
	if err != nil {
		return goals.Goal{}, err
	}
	emitGoalChanged("progress", g.ID)
	return g, nil
}

func (s *GoalsService) AddMilestone(in goals.MilestoneInput) (goals.Milestone, error) {
	m, err := s.rt.Goals.AddMilestone(in)
	if err != nil {
		return goals.Milestone{}, err
	}
	emitGoalChanged("milestone_added", m.GoalID)
	return m, nil
}

func (s *GoalsService) UpdateMilestone(in goals.MilestoneInput) (goals.Milestone, error) {
	m, err := s.rt.Goals.UpdateMilestone(in)
	if err != nil {
		return goals.Milestone{}, err
	}
	emitGoalChanged("milestone_updated", m.GoalID)
	return m, nil
}

func (s *GoalsService) DeleteMilestone(id int64) error {
	cur, err := s.rt.Goals.GetMilestone(id)
	if err != nil {
		return err
	}
	if err := s.rt.Goals.DeleteMilestone(id); err != nil {
		return err
	}
	emitGoalChanged("milestone_deleted", cur.GoalID)
	return nil
}

func (s *GoalsService) Summary(today string) (goals.Summary, error) {
	return s.rt.Goals.Summary(today)
}
