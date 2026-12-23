package main

import (
	"persona/internal/app"
	"persona/internal/modules/todos"
)

// TodosService exposes tasks, checklist items and comments to the UI.
type TodosService struct {
	rt *app.Runtime
}

func NewTodosService(rt *app.Runtime) *TodosService {
	return &TodosService{rt: rt}
}

func emitTaskChanged(action string, t todos.Task) {
	emitChanged("todos", action, t.ID)
	if t.ProjectID > 0 {
		emitChanged("projects", action, t.ProjectID)
	}
}

// ListTasks returns tasks for a view and its filters.
func (s *TodosService) ListTasks(filter todos.TaskFilter) ([]todos.Task, error) {
	return s.rt.Todos.ListTasks(filter)
}

// GetTask returns one task with its checklist and comments.
func (s *TodosService) GetTask(id int64) (todos.Task, error) {
	return s.rt.Todos.GetTask(id)
}

// CreateTask creates a todo or project card.
func (s *TodosService) CreateTask(in todos.TaskInput) (todos.Task, error) {
	t, err := s.rt.Todos.CreateTask(in)
	if err != nil {
		return todos.Task{}, err
	}
	emitTaskChanged("created", t)
	return t, nil
}

// UpdateTask updates a task.
func (s *TodosService) UpdateTask(in todos.TaskInput) (todos.Task, error) {
	t, err := s.rt.Todos.UpdateTask(in)
	if err != nil {
		return todos.Task{}, err
	}
	emitTaskChanged("updated", t)
	return t, nil
}

// DeleteTask deletes a task.
func (s *TodosService) DeleteTask(id int64) error {
	cur, err := s.rt.Todos.GetTask(id)
	if err != nil {
		return err
	}
	if err := s.rt.Todos.DeleteTask(id); err != nil {
		return err
	}
	emitTaskChanged("deleted", cur)
	return nil
}

// CompleteTask marks a task done.
func (s *TodosService) CompleteTask(id int64) (todos.Task, error) {
	t, err := s.rt.Todos.CompleteTask(id)
	if err != nil {
		return todos.Task{}, err
	}
	emitTaskChanged("completed", t)
	return t, nil
}

// UncompleteTask reopens a task.
func (s *TodosService) UncompleteTask(id int64) (todos.Task, error) {
	t, err := s.rt.Todos.UncompleteTask(id)
	if err != nil {
		return todos.Task{}, err
	}
	emitTaskChanged("reopened", t)
	return t, nil
}

// MoveTask moves a card to a column at an index.
func (s *TodosService) MoveTask(id, columnID int64, position int) (todos.Task, error) {
	t, err := s.rt.Todos.MoveTask(id, columnID, position)
	if err != nil {
		return todos.Task{}, err
	}
	emitTaskChanged("moved", t)
	return t, nil
}

// ClearCompleted deletes all completed tasks.
func (s *TodosService) ClearCompleted() (int64, error) {
	n, err := s.rt.Todos.ClearCompleted()
	if err != nil {
		return 0, err
	}
	emitChanged("todos", "cleared")
	emitChanged("projects", "cleared")
	return n, nil
}

// AddChecklistItem adds a subtask to a task.
func (s *TodosService) AddChecklistItem(taskID int64, title string) (todos.ChecklistItem, error) {
	item, err := s.rt.Todos.AddChecklistItem(taskID, title)
	if err != nil {
		return todos.ChecklistItem{}, err
	}
	emitChanged("todos", "checklist", taskID)
	return item, nil
}

// UpdateChecklistItem updates a subtask.
func (s *TodosService) UpdateChecklistItem(item todos.ChecklistItem) (todos.ChecklistItem, error) {
	out, err := s.rt.Todos.UpdateChecklistItem(item)
	if err != nil {
		return todos.ChecklistItem{}, err
	}
	emitChanged("todos", "checklist", out.TaskID)
	return out, nil
}

// DeleteChecklistItem removes a subtask.
func (s *TodosService) DeleteChecklistItem(id int64) error {
	if err := s.rt.Todos.DeleteChecklistItem(id); err != nil {
		return err
	}
	emitChanged("todos", "checklist")
	return nil
}

// AddComment adds a comment to a task.
func (s *TodosService) AddComment(taskID int64, body string) (todos.Comment, error) {
	c, err := s.rt.Todos.AddComment(taskID, body)
	if err != nil {
		return todos.Comment{}, err
	}
	emitChanged("todos", "comment", taskID)
	return c, nil
}

// DeleteComment removes a comment.
func (s *TodosService) DeleteComment(id int64) error {
	if err := s.rt.Todos.DeleteComment(id); err != nil {
		return err
	}
	emitChanged("todos", "comment")
	return nil
}

// ListTags returns every known tag name.
func (s *TodosService) ListTags() ([]string, error) {
	return s.rt.Store.ListTags()
}

// emitDependencyChanged tells open screens that a dependency edge changed on a
// task and, when the task belongs to a project, on that project too.
func (s *TodosService) emitDependencyChanged(action string, taskID int64) {
	emitChanged("todos", action, taskID)
	if t, err := s.rt.Todos.GetTask(taskID); err == nil && t.ProjectID > 0 {
		emitChanged("projects", action, t.ProjectID)
	}
}

// AddTaskDependency makes one task depend on another task in the same project.
func (s *TodosService) AddTaskDependency(taskID int64, dependsOnTaskID int64) (todos.TaskDependency, error) {
	dep, err := s.rt.Todos.AddTaskDependency(taskID, dependsOnTaskID)
	if err != nil {
		return todos.TaskDependency{}, err
	}
	s.emitDependencyChanged("dependency_added", dep.TaskID)
	return dep, nil
}

// RemoveTaskDependency deletes one dependency edge by id.
func (s *TodosService) RemoveTaskDependency(id int64) error {
	dep, err := s.rt.Todos.GetTaskDependency(id)
	if err != nil {
		return err
	}
	if err := s.rt.Todos.RemoveTaskDependency(id); err != nil {
		return err
	}
	s.emitDependencyChanged("dependency_removed", dep.TaskID)
	return nil
}

// ListTaskDependencies returns the blocked-by and blocks edges of one task.
func (s *TodosService) ListTaskDependencies(taskID int64) (todos.TaskDependencies, error) {
	return s.rt.Todos.ListTaskDependencies(taskID)
}

// GetProjectTimeline returns the computed Gantt timeline, critical path and
// warnings for one project. today is YYYY-MM-DD; empty means the local date.
func (s *TodosService) GetProjectTimeline(projectID int64, today string) (todos.ProjectTimeline, error) {
	return s.rt.Todos.GetProjectTimeline(projectID, today)
}

// ListBlockedTasks returns open tasks waiting on unfinished blockers for the
// Today screen card. today is YYYY-MM-DD; empty means the local date.
func (s *TodosService) ListBlockedTasks(today string) ([]todos.BlockedTask, error) {
	return s.rt.Todos.ListBlockedTasks(today)
}
