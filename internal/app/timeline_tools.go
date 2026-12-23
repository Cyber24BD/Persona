package app

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"persona/internal/ai"
	"persona/internal/modules/todos"
)

type taskDependencyArgs struct {
	TaskID          int64 `json:"taskId"`
	DependsOnTaskID int64 `json:"dependsOnTaskId"`
}

type taskRemoveDependencyArgs struct {
	ID              int64 `json:"id"`
	TaskID          int64 `json:"taskId"`
	DependsOnTaskID int64 `json:"dependsOnTaskId"`
}

func resolveTaskDependency(t *todos.Service, in taskRemoveDependencyArgs) (todos.TaskDependency, error) {
	if in.ID > 0 {
		return t.GetTaskDependency(in.ID)
	}
	if in.TaskID <= 0 || in.DependsOnTaskID <= 0 {
		return todos.TaskDependency{}, errors.New("id or taskId and dependsOnTaskId are required")
	}
	deps, err := t.ListTaskDependencies(in.TaskID)
	if err != nil {
		return todos.TaskDependency{}, err
	}
	for _, d := range deps.BlockedBy {
		if d.DependsOnTaskID == in.DependsOnTaskID {
			return d, nil
		}
	}
	return todos.TaskDependency{}, errors.New("dependency not found")
}

// registerTimelineTools wires project timeline, task dependency and blocked
// task operations into the shared AI/MCP tool registry. The lead wiring should
// call registerTimelineTools(toolReg, todosSvc) from app.Start or BuildTools
// (next to registerBudgetTools / registerSearchTools).
func registerTimelineTools(reg *ai.Registry, t *todos.Service) {
	if reg == nil || t == nil {
		return
	}
	today := func() string { return time.Now().Format("2006-01-02") }

	addRead(reg, "project_timeline", "projects",
		"Get a project's Gantt timeline: project dates and status, tasks with duration days, projected start/end and slack days, blocked-by task ids, critical path task ids and total critical days, dependency edges, projected end date, project-late flag and scheduling warnings (dependency_violation, projected_late, overdue, missing_dates, cycle, project_late). today is YYYY-MM-DD (default today).",
		s(map[string]string{"projectId": tInteger, "today": tString}, "projectId"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				ProjectID int64  `json:"projectId"`
				Today     string `json:"today"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.ProjectID <= 0 {
				return nil, errors.New("projectId is required")
			}
			if in.Today == "" {
				in.Today = today()
			}
			return t.GetProjectTimeline(in.ProjectID, in.Today)
		})

	addRead(reg, "tasks_list_dependencies", "todos",
		"List a task's dependencies split into blockedBy (task it waits on) and blocks (tasks waiting on it), with titles, statuses and dates for both sides.",
		s(map[string]string{"taskId": tInteger}, "taskId"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				TaskID int64 `json:"taskId"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.TaskID <= 0 {
				return nil, errors.New("taskId is required")
			}
			return t.ListTaskDependencies(in.TaskID)
		})

	addRead(reg, "tasks_list_blocked", "todos",
		"List open tasks that are blocked by at least one unfinished (open) task, with project, due dates, overdue flags and blocker details. Capped at 50 tasks. today is YYYY-MM-DD (default today).",
		s(map[string]string{"today": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				Today string `json:"today"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.Today == "" {
				in.Today = today()
			}
			return t.ListBlockedTasks(in.Today)
		})

	addCreate(reg, "tasks_add_dependency", "todos",
		"Make taskId depend on dependsOnTaskId (taskId cannot start until dependsOnTaskId is done). Both tasks must be open or done and in the same project (or both standalone todos). Rejects self, duplicate, cross-project and circular dependencies.",
		s(map[string]string{"taskId": tInteger, "dependsOnTaskId": tInteger}, "taskId", "dependsOnTaskId"),
		func(in taskDependencyArgs) (todos.TaskDependency, error) {
			return t.AddTaskDependency(in.TaskID, in.DependsOnTaskID)
		},
		undoDelete(t.RemoveTaskDependency))

	reg.MustRegister(ai.Tool{
		Name: "tasks_remove_dependency", Module: "todos", Kind: ai.KindDelete,
		Description: "Remove a task dependency edge by edge id, or by taskId + dependsOnTaskId. Always asks approval; undo re-adds the edge.",
		InputSchema: s(map[string]string{"id": tInteger, "taskId": tInteger, "dependsOnTaskId": tInteger}),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in taskRemoveDependencyArgs
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			dep, err := resolveTaskDependency(t, in)
			if err != nil {
				return nil, err
			}
			if err := t.RemoveTaskDependency(dep.ID); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": dep.ID, "taskId": dep.TaskID, "dependsOnTaskId": dep.DependsOnTaskID}, nil
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in taskRemoveDependencyArgs
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			dep, err := resolveTaskDependency(t, in)
			if err != nil {
				return nil, err
			}
			return json.Marshal(dep)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var prev todos.TaskDependency
			if err := json.Unmarshal(before, &prev); err != nil {
				return errors.New("cannot read the removed dependency")
			}
			if prev.TaskID <= 0 || prev.DependsOnTaskID <= 0 {
				return errors.New("cannot read the removed dependency")
			}
			_, err := t.AddTaskDependency(prev.TaskID, prev.DependsOnTaskID)
			return err
		},
	})

	addUpdate(reg, "tasks_set_dates", "todos",
		"Set a task's startDate and/or dueDate (YYYY-MM-DD; empty clears the date). Send id plus only the dates to change. The start date cannot be after the due date. Undo restores the previous dates.",
		s(map[string]string{"id": tInteger, "startDate": tString, "dueDate": tString}, "id"),
		t.UpdateTask, t.GetTask)
}
