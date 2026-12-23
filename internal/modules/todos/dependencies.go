package todos

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// TaskDependency is one directed edge: TaskID depends on DependsOnTaskID and
// cannot start until the blocker finishes. The DependsOn* fields describe the
// blocker, the Task* fields describe the dependent task, so BlockedBy and
// Blocks lists share one shape.
type TaskDependency struct {
	ID                 int64  `json:"id"`
	TaskID             int64  `json:"taskId"`
	DependsOnTaskID    int64  `json:"dependsOnTaskId"`
	DependsOnTitle     string `json:"dependsOnTitle"`
	DependsOnStatus    string `json:"dependsOnStatus"`
	DependsOnDueDate   string `json:"dependsOnDueDate"`
	DependsOnStartDate string `json:"dependsOnStartDate"`
	TaskTitle          string `json:"taskTitle"`
	TaskStatus         string `json:"taskStatus"`
	TaskDueDate        string `json:"taskDueDate"`
	TaskStartDate      string `json:"taskStartDate"`
	CreatedAt          string `json:"createdAt"`
}

// TaskDependencyInput is the payload for adding a dependency edge.
type TaskDependencyInput struct {
	TaskID          int64 `json:"taskId"`
	DependsOnTaskID int64 `json:"dependsOnTaskId"`
}

// TaskDependencies groups dependency edges for one task. BlockedBy lists the
// tasks this task waits on; Blocks lists the tasks waiting on this task.
type TaskDependencies struct {
	TaskID    int64            `json:"taskId"`
	BlockedBy []TaskDependency `json:"blockedBy"`
	Blocks    []TaskDependency `json:"blocks"`
}

// maxDependencyVisits bounds cycle-check graph walks so a corrupt database can
// never stall the app.
const maxDependencyVisits = 10000

const dependencySelect = `SELECT d.id, d.task_id, d.depends_on_task_id, d.created_at,
	t.title, t.status, t.due_date, t.start_date,
	p.title, p.status, p.due_date, p.start_date
	FROM task_dependencies d
	JOIN tasks t ON t.id = d.task_id
	JOIN tasks p ON p.id = d.depends_on_task_id`

func scanDependency(sc rowScanner) (TaskDependency, error) {
	var d TaskDependency
	err := sc.Scan(&d.ID, &d.TaskID, &d.DependsOnTaskID, &d.CreatedAt,
		&d.TaskTitle, &d.TaskStatus, &d.TaskDueDate, &d.TaskStartDate,
		&d.DependsOnTitle, &d.DependsOnStatus, &d.DependsOnDueDate, &d.DependsOnStartDate)
	return d, err
}

type dependencyTaskInfo struct {
	ID        int64
	ProjectID int64
	Title     string
	Status    string
	DueDate   string
	StartDate string
}

func (s *Service) dependencyTaskInfo(id int64) (dependencyTaskInfo, error) {
	var info dependencyTaskInfo
	var archived string
	err := s.db.DB().QueryRow(
		`SELECT id, COALESCE(project_id, 0), title, status, due_date, start_date, archived_at FROM tasks WHERE id = ?`, id,
	).Scan(&info.ID, &info.ProjectID, &info.Title, &info.Status, &info.DueDate, &info.StartDate, &archived)
	if err == sql.ErrNoRows {
		return dependencyTaskInfo{}, errors.New("task not found")
	}
	if err != nil {
		return dependencyTaskInfo{}, err
	}
	if archived != "" {
		return dependencyTaskInfo{}, errors.New("task is archived")
	}
	return info, nil
}

// GetTaskDependency returns one dependency edge by id.
func (s *Service) GetTaskDependency(id int64) (TaskDependency, error) {
	if id <= 0 {
		return TaskDependency{}, errors.New("dependency is required")
	}
	d, err := scanDependency(s.db.DB().QueryRow(dependencySelect+` WHERE d.id = ?`, id))
	if err == sql.ErrNoRows {
		return TaskDependency{}, errors.New("dependency not found")
	}
	if err != nil {
		return TaskDependency{}, err
	}
	return d, nil
}

// AddTaskDependency makes taskID depend on dependsOnTaskID. Both tasks must
// exist and not be archived. Mixing tasks from different projects (or a project
// task with a standalone task) is rejected, duplicates and self-dependencies are
// rejected, and cycles are rejected with the offending path.
func (s *Service) AddTaskDependency(taskID, dependsOnTaskID int64) (TaskDependency, error) {
	if taskID <= 0 {
		return TaskDependency{}, errors.New("task is required")
	}
	if dependsOnTaskID <= 0 {
		return TaskDependency{}, errors.New("blocking task is required")
	}
	if taskID == dependsOnTaskID {
		return TaskDependency{}, errors.New("a task cannot depend on itself")
	}
	s.depMu.Lock()
	defer s.depMu.Unlock()
	task, err := s.dependencyTaskInfo(taskID)
	if err != nil {
		return TaskDependency{}, err
	}
	blocker, err := s.dependencyTaskInfo(dependsOnTaskID)
	if err != nil {
		return TaskDependency{}, fmt.Errorf("blocking task: %w", err)
	}
	// Tasks in a project may only depend on tasks of the same project; two
	// standalone todos (project 0) may depend on each other.
	if task.ProjectID != blocker.ProjectID {
		return TaskDependency{}, errors.New("dependencies must be between tasks in the same project")
	}

	var existingID int64
	err = s.db.DB().QueryRow(
		`SELECT id FROM task_dependencies WHERE task_id = ? AND depends_on_task_id = ?`, taskID, dependsOnTaskID,
	).Scan(&existingID)
	if err == nil {
		return TaskDependency{}, errors.New("this dependency already exists")
	}
	if err != sql.ErrNoRows {
		return TaskDependency{}, err
	}

	adj, err := s.dependencyAdjacency()
	if err != nil {
		return TaskDependency{}, err
	}
	// Adding taskID -> dependsOnTaskID creates a cycle when dependsOnTaskID
	// already depends (directly or transitively) on taskID.
	path, found, err := findDependencyPath(adj, dependsOnTaskID, taskID, maxDependencyVisits)
	if err != nil {
		return TaskDependency{}, err
	}
	if found {
		labels := s.dependencyPathLabels(append(path, dependsOnTaskID))
		return TaskDependency{}, fmt.Errorf("circular dependency: %s", strings.Join(labels, " → "))
	}

	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO task_dependencies(task_id, depends_on_task_id, created_at) VALUES(?, ?, ?)`,
		taskID, dependsOnTaskID, now,
	)
	if err != nil {
		return TaskDependency{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return TaskDependency{}, err
	}
	return s.GetTaskDependency(id)
}

// dependencyAdjacency loads the dependency graph between non-archived tasks as
// task id -> blockers. Rows are collected and closed before any other query.
func (s *Service) dependencyAdjacency() (map[int64][]int64, error) {
	rows, err := s.db.DB().Query(
		`SELECT d.task_id, d.depends_on_task_id FROM task_dependencies d
		 JOIN tasks t ON t.id = d.task_id AND t.archived_at = ''
		 JOIN tasks p ON p.id = d.depends_on_task_id AND p.archived_at = ''
		 ORDER BY d.id ASC`,
	)
	if err != nil {
		return nil, err
	}
	adj := map[int64][]int64{}
	for rows.Next() {
		var taskID, dependsOn int64
		if err := rows.Scan(&taskID, &dependsOn); err != nil {
			_ = rows.Close()
			return nil, err
		}
		adj[taskID] = append(adj[taskID], dependsOn)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return adj, nil
}

// findDependencyPath walks "depends on" edges from start to target with a
// bounded breadth-first search. It returns the id path (start ... target) when
// target is reachable.
func findDependencyPath(adj map[int64][]int64, start, target int64, maxVisits int) ([]int64, bool, error) {
	if start == target {
		return []int64{start}, true, nil
	}
	parent := map[int64]int64{}
	seen := map[int64]bool{start: true}
	queue := []int64{start}
	visits := 0
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		visits++
		if visits > maxVisits {
			return nil, false, errors.New("dependency graph is too large to validate")
		}
		for _, next := range adj[cur] {
			if seen[next] {
				continue
			}
			seen[next] = true
			parent[next] = cur
			if next == target {
				path := []int64{target}
				for node := cur; ; node = parent[node] {
					path = append(path, node)
					if node == start {
						break
					}
				}
				for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
					path[i], path[j] = path[j], path[i]
				}
				return path, true, nil
			}
			queue = append(queue, next)
		}
	}
	return nil, false, nil
}

func (s *Service) dependencyPathLabels(ids []int64) []string {
	labels := make([]string, 0, len(ids))
	for _, id := range ids {
		var title string
		err := s.db.DB().QueryRow(`SELECT title FROM tasks WHERE id = ?`, id).Scan(&title)
		if err != nil || strings.TrimSpace(title) == "" {
			labels = append(labels, fmt.Sprintf("task #%d", id))
			continue
		}
		labels = append(labels, `"`+title+`"`)
	}
	return labels
}

// RemoveTaskDependency deletes one dependency edge by id.
func (s *Service) RemoveTaskDependency(id int64) error {
	if id <= 0 {
		return errors.New("dependency is required")
	}
	s.depMu.Lock()
	defer s.depMu.Unlock()
	res, err := s.db.DB().Exec(`DELETE FROM task_dependencies WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("dependency not found")
	}
	return nil
}

// RemoveTaskDependencyPair deletes the edge taskID -> dependsOnTaskID.
func (s *Service) RemoveTaskDependencyPair(taskID, dependsOnTaskID int64) error {
	if taskID <= 0 || dependsOnTaskID <= 0 {
		return errors.New("task and blocking task are required")
	}
	s.depMu.Lock()
	defer s.depMu.Unlock()
	res, err := s.db.DB().Exec(
		`DELETE FROM task_dependencies WHERE task_id = ? AND depends_on_task_id = ?`, taskID, dependsOnTaskID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("dependency not found")
	}
	return nil
}

// ListTaskDependencies returns the edges of one task split into blockedBy
// (tasks it waits on) and blocks (tasks waiting on it). Edges touching archived
// tasks are omitted.
func (s *Service) ListTaskDependencies(taskID int64) (TaskDependencies, error) {
	if taskID <= 0 {
		return TaskDependencies{}, errors.New("task is required")
	}
	if err := s.taskExists(taskID); err != nil {
		return TaskDependencies{}, err
	}
	out := TaskDependencies{TaskID: taskID, BlockedBy: []TaskDependency{}, Blocks: []TaskDependency{}}

	rows, err := s.db.DB().Query(
		dependencySelect+` WHERE d.task_id = ? AND t.archived_at = '' AND p.archived_at = '' ORDER BY d.id ASC`,
		taskID,
	)
	if err != nil {
		return TaskDependencies{}, err
	}
	for rows.Next() {
		d, err := scanDependency(rows)
		if err != nil {
			_ = rows.Close()
			return TaskDependencies{}, err
		}
		out.BlockedBy = append(out.BlockedBy, d)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return TaskDependencies{}, err
	}
	_ = rows.Close()

	rows, err = s.db.DB().Query(
		dependencySelect+` WHERE d.depends_on_task_id = ? AND t.archived_at = '' AND p.archived_at = '' ORDER BY d.id ASC`,
		taskID,
	)
	if err != nil {
		return TaskDependencies{}, err
	}
	for rows.Next() {
		d, err := scanDependency(rows)
		if err != nil {
			_ = rows.Close()
			return TaskDependencies{}, err
		}
		out.Blocks = append(out.Blocks, d)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return TaskDependencies{}, err
	}
	_ = rows.Close()
	return out, nil
}

// ListProjectDependencies returns every dependency edge between non-archived
// tasks of one project, ordered by edge id.
func (s *Service) ListProjectDependencies(projectID int64) ([]TaskDependency, error) {
	if projectID <= 0 {
		return nil, errors.New("project is required")
	}
	rows, err := s.db.DB().Query(
		dependencySelect+` WHERE t.project_id = ? AND p.project_id = ? AND t.archived_at = '' AND p.archived_at = '' ORDER BY d.id ASC`,
		projectID, projectID,
	)
	if err != nil {
		return nil, err
	}
	out := []TaskDependency{}
	for rows.Next() {
		d, err := scanDependency(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return out, nil
}

// sortIDsAsc sorts task ids ascending for deterministic output.
func sortIDsAsc(ids []int64) {
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
}
