package app

import (
	"strings"
	"time"

	"persona/internal/modules/planner"
	"persona/internal/modules/todos"
)

// plannerTaskDirectory adapts the todos module for planner blocks without the
// planner package importing todos directly.
type plannerTaskDirectory struct {
	svc *todos.Service
}

func briefFromTask(t todos.Task) planner.TaskBrief {
	return planner.TaskBrief{
		ID:           t.ID,
		Title:        t.Title,
		Status:       t.Status,
		DueDate:      t.DueDate,
		DueTime:      t.DueTime,
		Priority:     t.Priority,
		ProjectName:  t.ProjectName,
		ProjectColor: t.ProjectColor,
		CompletedAt:  t.CompletedAt,
	}
}

func (d plannerTaskDirectory) TaskBrief(id int64) (planner.TaskBrief, error) {
	t, err := d.svc.GetTask(id)
	if err != nil {
		return planner.TaskBrief{}, err
	}
	return briefFromTask(t), nil
}

func (d plannerTaskDirectory) ListOpenTasks() ([]planner.TaskBrief, error) {
	list, err := d.svc.ListTasks(todos.TaskFilter{View: "all", Today: time.Now().Format("2006-01-02")})
	if err != nil {
		return nil, err
	}
	out := make([]planner.TaskBrief, 0, len(list))
	for _, t := range list {
		if strings.TrimSpace(t.Title) == "" {
			continue
		}
		out = append(out, briefFromTask(t))
		if len(out) >= 200 {
			break
		}
	}
	return out, nil
}

func (d plannerTaskDirectory) CompleteTask(id int64) error {
	_, err := d.svc.CompleteTask(id)
	return err
}

func (d plannerTaskDirectory) UncompleteTask(id int64) error {
	_, err := d.svc.UncompleteTask(id)
	return err
}
