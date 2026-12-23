package todos

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"persona/internal/store"
)

const (
	minPriority = 0
	maxPriority = 4
)

// Service owns tasks, checklist items, comments and reminders.
type Service struct {
	db       *store.Store
	projects ProjectDirectory

	mu       sync.Mutex
	cancel   context.CancelFunc
	reminder func(Task)

	// depMu serializes dependency graph validation with project moves so two
	// concurrent writes cannot create a cross-project edge or a cycle.
	depMu sync.Mutex
}

// NewService builds the todos service.
func NewService(st *store.Store) *Service {
	return &Service{db: st}
}

// SetProjectDirectory wires the projects module.
func (s *Service) SetProjectDirectory(p ProjectDirectory) { s.projects = p }

// SetReminderHook sets the function called when a task reminder is due.
func (s *Service) SetReminderHook(fn func(Task)) { s.reminder = fn }

func nowRFC() string { return time.Now().UTC().Format(time.RFC3339) }

func nullID(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

func normPriority(p int) (int, error) {
	if p < minPriority || p > maxPriority {
		return 0, errors.New("priority must be between 0 and 4")
	}
	return p, nil
}

func normStatus(status, fallback string) (string, error) {
	status = strings.TrimSpace(status)
	if status == "" {
		status = fallback
	}
	switch status {
	case "open", "done", "canceled":
		return status, nil
	}
	return "", errors.New("status must be open, done or canceled")
}

func normRepeat(rule string) (string, error) {
	rule = strings.TrimSpace(rule)
	if rule == "" {
		return "none", nil
	}
	switch rule {
	case "none", "daily", "weekly", "monthly":
		return rule, nil
	}
	return "", errors.New("repeat rule must be none, daily, weekly or monthly")
}

func normDate(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if _, err := time.Parse("2006-01-02", raw); err != nil {
		return "", errors.New("due date must use YYYY-MM-DD")
	}
	return raw, nil
}

func normStartDate(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if _, err := time.Parse("2006-01-02", raw); err != nil {
		return "", errors.New("start date must use YYYY-MM-DD")
	}
	return raw, nil
}

func checkTaskDateRange(startDate, dueDate string) error {
	if startDate != "" && dueDate != "" && startDate > dueDate {
		return errors.New("start date cannot be after due date")
	}
	return nil
}

func normTime(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if len(raw) > 5 {
		raw = raw[:5]
	}
	if _, err := time.Parse("15:04", raw); err != nil {
		return "", errors.New("due time must use HH:MM")
	}
	return raw, nil
}

// normReminder accepts RFC 3339 or a local date-time without zone and returns
// RFC 3339 UTC. Empty means no reminder.
func normReminder(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.UTC().Format(time.RFC3339), nil
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return t.UTC().Format(time.RFC3339), nil
		}
	}
	return "", errors.New("reminder must be a valid date and time")
}

func nextDate(base, rule string) string {
	t, err := time.Parse("2006-01-02", base)
	if err != nil {
		n := time.Now()
		t = time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.Local)
	}
	switch rule {
	case "daily":
		t = t.AddDate(0, 0, 1)
	case "weekly":
		t = t.AddDate(0, 0, 7)
	case "monthly":
		y, m, d := t.Date()
		firstNext := time.Date(y, m+1, 1, 0, 0, 0, 0, t.Location())
		lastDay := firstNext.AddDate(0, 1, -1).Day()
		if d > lastDay {
			d = lastDay
		}
		t = time.Date(y, m+1, d, 0, 0, 0, 0, t.Location())
	}
	return t.Format("2006-01-02")
}

// shiftReminder keeps the reminder time of a repeating task relative to its
// due date when the next occurrence is created.
func shiftReminder(reminderAt, oldDue, newDue string) string {
	if reminderAt == "" || oldDue == "" || newDue == "" || oldDue == newDue {
		return reminderAt
	}
	rt, err := time.Parse(time.RFC3339, reminderAt)
	if err != nil {
		return ""
	}
	od, err1 := time.Parse("2006-01-02", oldDue)
	nd, err2 := time.Parse("2006-01-02", newDue)
	if err1 != nil || err2 != nil {
		return reminderAt
	}
	days := int(nd.Sub(od).Hours() / 24)
	if days == 0 {
		return reminderAt
	}
	return rt.AddDate(0, 0, days).UTC().Format(time.RFC3339)
}

// shiftStartDate keeps the start date of a repeating task in step with its due
// date when both are set: the next occurrence moves the start date by the same
// number of days the due date moved. When there is no old or new due date the
// start date is kept unchanged.
func shiftStartDate(startDate, oldDue, newDue string) string {
	if startDate == "" || oldDue == "" || newDue == "" || oldDue == newDue {
		return startDate
	}
	od, err1 := time.Parse("2006-01-02", oldDue)
	nd, err2 := time.Parse("2006-01-02", newDue)
	if err1 != nil || err2 != nil {
		return startDate
	}
	days := int(nd.Sub(od).Hours() / 24)
	if days == 0 {
		return startDate
	}
	st, err := time.Parse("2006-01-02", startDate)
	if err != nil {
		return startDate
	}
	return st.AddDate(0, 0, days).Format("2006-01-02")
}

const taskSelect = `SELECT t.id, COALESCE(t.project_id, 0), COALESCE(t.board_id, 0), COALESCE(t.column_id, 0),
	t.title, t.description_md, t.start_date, t.due_date, t.due_time, t.reminder_at, t.priority, t.status, t.repeat_rule,
	t.completed_at, t.position, t.created_at, t.updated_at,
	(SELECT COUNT(*) FROM task_checklist_items c WHERE c.task_id = t.id),
	(SELECT COALESCE(SUM(c.done), 0) FROM task_checklist_items c WHERE c.task_id = t.id),
	(SELECT COUNT(*) FROM task_comments cm WHERE cm.task_id = t.id)
	FROM tasks t`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTask(sc rowScanner) (Task, error) {
	var t Task
	err := sc.Scan(
		&t.ID, &t.ProjectID, &t.BoardID, &t.ColumnID, &t.Title, &t.DescriptionMD,
		&t.StartDate, &t.DueDate, &t.DueTime, &t.ReminderAt, &t.Priority, &t.Status, &t.RepeatRule,
		&t.CompletedAt, &t.Position, &t.CreatedAt, &t.UpdatedAt,
		&t.ChecklistTotal, &t.ChecklistDone, &t.CommentCount,
	)
	if err != nil {
		return Task{}, err
	}
	t.Tags = []string{}
	t.Checklist = []ChecklistItem{}
	t.Comments = []Comment{}
	return t, nil
}

func (s *Service) projectMeta() (map[int64]string, map[int64]string) {
	if s.projects == nil {
		return nil, nil
	}
	names, colors, err := s.projects.ProjectMetas()
	if err != nil {
		return nil, nil
	}
	return names, colors
}

// GetTask returns one task with tags, checklist and comments.
func (s *Service) GetTask(id int64) (Task, error) {
	if id <= 0 {
		return Task{}, errors.New("task not found")
	}
	t, err := scanTask(s.db.DB().QueryRow(taskSelect+` WHERE t.id = ? AND t.archived_at = ''`, id))
	if err == sql.ErrNoRows {
		return Task{}, errors.New("task not found")
	}
	if err != nil {
		return Task{}, err
	}
	t.Tags, err = store.EntityTags(s.db.DB(), "todos", id)
	if err != nil {
		return Task{}, err
	}
	items, err := s.listChecklist(id)
	if err != nil {
		return Task{}, err
	}
	t.Checklist = items
	t.ChecklistTotal = len(items)
	done := 0
	for _, it := range items {
		if it.Done {
			done++
		}
	}
	t.ChecklistDone = done
	comments, err := s.listComments(id)
	if err != nil {
		return Task{}, err
	}
	t.Comments = comments
	t.CommentCount = len(comments)
	if t.ProjectID > 0 {
		names, colors := s.projectMeta()
		t.ProjectName = names[t.ProjectID]
		t.ProjectColor = colors[t.ProjectID]
	}
	return t, nil
}

func (s *Service) listChecklist(taskID int64) ([]ChecklistItem, error) {
	rows, err := s.db.DB().Query(
		`SELECT id, task_id, title, done, position FROM task_checklist_items WHERE task_id = ? ORDER BY position, id`,
		taskID,
	)
	if err != nil {
		return nil, err
	}
	out := []ChecklistItem{}
	for rows.Next() {
		var it ChecklistItem
		var done int
		if err := rows.Scan(&it.ID, &it.TaskID, &it.Title, &done, &it.Position); err != nil {
			_ = rows.Close()
			return nil, err
		}
		it.Done = done != 0
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return out, nil
}

func (s *Service) listComments(taskID int64) ([]Comment, error) {
	rows, err := s.db.DB().Query(
		`SELECT id, task_id, body, actor, created_at FROM task_comments WHERE task_id = ? ORDER BY id ASC`,
		taskID,
	)
	if err != nil {
		return nil, err
	}
	out := []Comment{}
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.ID, &c.TaskID, &c.Body, &c.Actor, &c.CreatedAt); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return out, nil
}

// ListTasks returns tasks for a view and its filters.
func (s *Service) ListTasks(filter TaskFilter) ([]Task, error) {
	view := strings.TrimSpace(filter.View)
	if view == "" {
		view = "all"
	}
	today := strings.TrimSpace(filter.Today)
	if today == "" {
		today = time.Now().Format("2006-01-02")
	}
	where := []string{"t.archived_at = ''"}
	args := []any{}
	order := ` ORDER BY CASE WHEN t.due_date = '' THEN 1 ELSE 0 END, t.due_date, t.priority DESC, t.id ASC`

	switch view {
	case "all":
		where = append(where, "t.status = 'open'")
	case "today":
		where = append(where, "t.status = 'open'", "t.due_date != ''", "t.due_date <= ?")
		args = append(args, today)
	case "upcoming":
		t, _ := time.ParseInLocation("2006-01-02", today, time.Local)
		limit := t.AddDate(0, 0, 7).Format("2006-01-02")
		where = append(where, "t.status = 'open'", "t.due_date > ?", "t.due_date <= ?")
		args = append(args, today, limit)
	case "inbox":
		where = append(where, "t.status = 'open'", "t.due_date = ''", "t.project_id IS NULL")
	case "completed":
		where = append(where, "t.status = 'done'")
		order = ` ORDER BY t.completed_at DESC, t.id DESC`
	case "project":
		if filter.ProjectID <= 0 {
			return nil, errors.New("project filter is required")
		}
		where = append(where, "t.project_id = ?", "t.status != 'canceled'")
		args = append(args, filter.ProjectID)
		order = ` ORDER BY t.column_id, t.position, t.id`
	case "board":
		if filter.BoardID <= 0 {
			return nil, errors.New("board filter is required")
		}
		where = append(where, "t.board_id = ?", "t.status != 'canceled'")
		args = append(args, filter.BoardID)
		order = ` ORDER BY t.column_id, t.position, t.id`
	default:
		return nil, errors.New("unknown task view: " + view)
	}

	if view != "project" && view != "board" && filter.ProjectID > 0 {
		where = append(where, "t.project_id = ?")
		args = append(args, filter.ProjectID)
	}
	if filter.ColumnID > 0 {
		where = append(where, "t.column_id = ?")
		args = append(args, filter.ColumnID)
	}
	if filter.Priority > 0 {
		where = append(where, "t.priority = ?")
		args = append(args, filter.Priority)
	}
	if tag := strings.TrimSpace(filter.Tag); tag != "" {
		where = append(where, `EXISTS (SELECT 1 FROM tag_links tl JOIN tags tg ON tg.id = tl.tag_id
			WHERE tl.entity_module = 'todos' AND tl.entity_id = t.id AND tg.name = ?)`)
		args = append(args, tag)
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		like := "%" + q + "%"
		where = append(where, "(t.title LIKE ? OR t.description_md LIKE ?)")
		args = append(args, like, like)
	}

	query := taskSelect + " WHERE " + strings.Join(where, " AND ") + order
	rows, err := s.db.DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	out := []Task{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	tags, err := store.EntityTagsForModule(s.db.DB(), "todos")
	if err != nil {
		return nil, err
	}
	names, colors := s.projectMeta()
	for i := range out {
		if names, ok := tags[out[i].ID]; ok {
			out[i].Tags = names
		}
		if out[i].ProjectID > 0 {
			out[i].ProjectName = names[out[i].ProjectID]
			out[i].ProjectColor = colors[out[i].ProjectID]
		}
	}
	return out, nil
}

// resolvePlacement finds the project, board and column for a task. When a
// column is given, the project comes from the column's board.
func (s *Service) resolvePlacement(projectID, columnID int64) (outProject, outBoard, outColumn int64, isDone bool, err error) {
	if columnID > 0 {
		if s.projects == nil {
			return 0, 0, 0, false, errors.New("projects module is not available")
		}
		boardID, projID, done, err := s.projects.ColumnInfo(columnID)
		if err != nil {
			return 0, 0, 0, false, err
		}
		return projID, boardID, columnID, done, nil
	}
	if projectID > 0 {
		if s.projects == nil {
			return 0, 0, 0, false, errors.New("projects module is not available")
		}
		boardID, colID, done, err := s.projects.DefaultColumn(projectID)
		if err != nil {
			return 0, 0, 0, false, err
		}
		return projectID, boardID, colID, done, nil
	}
	return 0, 0, 0, false, nil
}

// CreateTask creates a standalone todo or a project card.
func (s *Service) CreateTask(in TaskInput) (Task, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return Task{}, errors.New("title is required")
	}
	if len(title) > 500 {
		return Task{}, errors.New("title is too long")
	}
	priority, err := normPriority(in.Priority)
	if err != nil {
		return Task{}, err
	}
	status, err := normStatus(in.Status, "open")
	if err != nil {
		return Task{}, err
	}
	repeat, err := normRepeat(in.RepeatRule)
	if err != nil {
		return Task{}, err
	}
	dueDate, err := normDate(in.DueDate)
	if err != nil {
		return Task{}, err
	}
	startDate, err := normStartDate(in.StartDate)
	if err != nil {
		return Task{}, err
	}
	if err := checkTaskDateRange(startDate, dueDate); err != nil {
		return Task{}, err
	}
	dueTime, err := normTime(in.DueTime)
	if err != nil {
		return Task{}, err
	}
	reminderAt, err := normReminder(in.ReminderAt)
	if err != nil {
		return Task{}, err
	}
	projID, boardID, colID, isDone, err := s.resolvePlacement(in.ProjectID, in.ColumnID)
	if err != nil {
		return Task{}, err
	}
	if isDone {
		status = "done"
	}
	now := nowRFC()
	completedAt := ""
	if status == "done" {
		completedAt = now
	}

	tx, err := s.db.DB().Begin()
	if err != nil {
		return Task{}, err
	}
	defer func() { _ = tx.Rollback() }()

	position := 0
	if colID > 0 {
		if err := tx.QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM tasks WHERE column_id = ?`, colID).Scan(&position); err != nil {
			return Task{}, err
		}
	}
	res, err := tx.Exec(
		`INSERT INTO tasks(project_id, board_id, column_id, title, description_md, start_date, due_date, due_time, reminder_at, priority, status, repeat_rule, completed_at, position, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		nullID(projID), nullID(boardID), nullID(colID), title, strings.TrimSpace(in.DescriptionMD),
		startDate, dueDate, dueTime, reminderAt, priority, status, repeat, completedAt, position, now, now,
	)
	if err != nil {
		return Task{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Task{}, err
	}
	if err := store.SetEntityTags(tx, "todos", id, in.Tags); err != nil {
		return Task{}, err
	}
	if err := store.LogActivity(tx, "todos", id, "created", "Task created", "user"); err != nil {
		return Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return Task{}, err
	}
	return s.GetTask(id)
}

// UpdateTask updates every editable field of a task.
func (s *Service) UpdateTask(in TaskInput) (Task, error) {
	if in.ID <= 0 {
		return Task{}, errors.New("task is required")
	}
	s.depMu.Lock()
	defer s.depMu.Unlock()
	cur, err := s.GetTask(in.ID)
	if err != nil {
		return Task{}, err
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return Task{}, errors.New("title is required")
	}
	if len(title) > 500 {
		return Task{}, errors.New("title is too long")
	}
	priority, err := normPriority(in.Priority)
	if err != nil {
		return Task{}, err
	}
	status, err := normStatus(in.Status, cur.Status)
	if err != nil {
		return Task{}, err
	}
	repeat, err := normRepeat(in.RepeatRule)
	if err != nil {
		return Task{}, err
	}
	dueDate, err := normDate(in.DueDate)
	if err != nil {
		return Task{}, err
	}
	startDate, err := normStartDate(in.StartDate)
	if err != nil {
		return Task{}, err
	}
	if err := checkTaskDateRange(startDate, dueDate); err != nil {
		return Task{}, err
	}
	dueTime, err := normTime(in.DueTime)
	if err != nil {
		return Task{}, err
	}
	reminderAt, err := normReminder(in.ReminderAt)
	if err != nil {
		return Task{}, err
	}
	projID, boardID, colID, isDone, err := s.resolvePlacement(in.ProjectID, in.ColumnID)
	if err != nil {
		return Task{}, err
	}
	if projID != cur.ProjectID {
		if err := s.validateDependenciesForProject(cur.ID, projID); err != nil {
			return Task{}, err
		}
	}
	now := nowRFC()
	if isDone && status != "done" {
		status = "done"
	}
	completedAt := cur.CompletedAt
	if status == "done" {
		if cur.Status != "done" || completedAt == "" {
			completedAt = now
		}
	} else {
		completedAt = ""
	}
	position := cur.Position
	columnChanged := colID != cur.ColumnID

	tx, err := s.db.DB().Begin()
	if err != nil {
		return Task{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if columnChanged {
		if colID > 0 {
			if err := tx.QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM tasks WHERE column_id = ? AND id != ?`, colID, cur.ID).Scan(&position); err != nil {
				return Task{}, err
			}
		} else {
			position = 0
		}
	}
	_, err = tx.Exec(
		`UPDATE tasks SET project_id = ?, board_id = ?, column_id = ?, title = ?, description_md = ?,
		 start_date = ?, due_date = ?, due_time = ?, reminder_at = ?,
		 reminder_fired_at = CASE WHEN reminder_at != ? THEN '' ELSE reminder_fired_at END,
		 priority = ?, status = ?, repeat_rule = ?, completed_at = ?, position = ?, updated_at = ?
		 WHERE id = ?`,
		nullID(projID), nullID(boardID), nullID(colID), title, strings.TrimSpace(in.DescriptionMD),
		startDate, dueDate, dueTime, reminderAt, reminderAt,
		priority, status, repeat, completedAt, position, now, cur.ID,
	)
	if err != nil {
		return Task{}, err
	}
	if err := store.SetEntityTags(tx, "todos", cur.ID, in.Tags); err != nil {
		return Task{}, err
	}
	if err := store.LogActivity(tx, "todos", cur.ID, "updated", "Task updated", "user"); err != nil {
		return Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return Task{}, err
	}
	return s.GetTask(cur.ID)
}

// DeleteTask deletes one task with its checklist, comments, tags and activity.
func (s *Service) DeleteTask(id int64) error {
	if _, err := s.GetTask(id); err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM tasks WHERE id = ?`, id); err != nil {
		return err
	}
	if err := store.DeleteEntityTags(tx, "todos", id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM activity_log WHERE entity_module = 'todos' AND entity_id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// validateDependenciesForProject rejects moving a task to another project (or
// to/from standalone) while it still has dependency edges to tasks of its old
// project, keeping the same-project dependency invariant intact.
func (s *Service) validateDependenciesForProject(taskID, newProjectID int64) error {
	rows, err := s.db.DB().Query(
		`SELECT COALESCE(o.project_id, 0)
		 FROM task_dependencies d
		 JOIN tasks o ON o.id = CASE WHEN d.task_id = ? THEN d.depends_on_task_id ELSE d.task_id END
		 WHERE d.task_id = ? OR d.depends_on_task_id = ?`,
		taskID, taskID, taskID,
	)
	if err != nil {
		return err
	}
	cross := false
	for rows.Next() {
		var otherProject int64
		if err := rows.Scan(&otherProject); err != nil {
			_ = rows.Close()
			return err
		}
		if otherProject != newProjectID {
			cross = true
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	if cross {
		return errors.New("remove dependencies before moving this task to another project")
	}
	return nil
}

// CompleteTask marks a task done. Cards move to the done column of their
// board. Repeating tasks get their next open occurrence.
func (s *Service) CompleteTask(id int64) (Task, error) {
	cur, err := s.GetTask(id)
	if err != nil {
		return Task{}, err
	}
	if cur.Status == "done" {
		return cur, nil
	}
	now := nowRFC()

	// Work out the done-column move and the next repeating occurrence before
	// the transaction starts (the projects lookups use the same SQLite handle).
	newCol := cur.ColumnID
	if cur.ColumnID > 0 && s.projects != nil {
		colDone, _ := s.projects.ColumnDone(cur.ColumnID)
		if !colDone && cur.BoardID > 0 {
			if doneCol, found, err := s.projects.DoneColumn(cur.BoardID); err == nil && found {
				newCol = doneCol
			}
		}
	}

	type nextOccurrence struct {
		enabled     bool
		startDate   string
		dueDate     string
		reminderAt  string
		projectID   int64
		boardID     int64
		columnID    int64
		status      string
		completedAt string
	}
	var next nextOccurrence
	if cur.RepeatRule != "" && cur.RepeatRule != "none" {
		base := cur.DueDate
		if base == "" {
			base = time.Now().Format("2006-01-02")
		}
		nextDateStr := nextDate(base, cur.RepeatRule)
		next = nextOccurrence{
			enabled:    true,
			startDate:  shiftStartDate(cur.StartDate, cur.DueDate, nextDateStr),
			dueDate:    nextDateStr,
			reminderAt: shiftReminder(cur.ReminderAt, cur.DueDate, nextDateStr),
			projectID:  cur.ProjectID,
			boardID:    cur.BoardID,
			status:     "open",
		}
		if cur.ProjectID > 0 && s.projects != nil {
			if b, c, done, err := s.projects.DefaultColumn(cur.ProjectID); err == nil {
				next.boardID, next.columnID = b, c
				if done {
					next.status = "done"
					next.completedAt = now
				}
			}
		}
	}

	tx, err := s.db.DB().Begin()
	if err != nil {
		return Task{}, err
	}
	defer func() { _ = tx.Rollback() }()

	position := cur.Position
	if newCol != cur.ColumnID && newCol > 0 {
		if err := tx.QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM tasks WHERE column_id = ? AND id != ?`, newCol, cur.ID).Scan(&position); err != nil {
			return Task{}, err
		}
	}
	if _, err := tx.Exec(
		`UPDATE tasks SET status = 'done', completed_at = ?, column_id = ?, position = ?, updated_at = ? WHERE id = ?`,
		now, nullID(newCol), position, now, cur.ID,
	); err != nil {
		return Task{}, err
	}

	if next.enabled {
		nextPos := 0
		if next.columnID > 0 {
			if err := tx.QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM tasks WHERE column_id = ?`, next.columnID).Scan(&nextPos); err != nil {
				return Task{}, err
			}
		}
		res, err := tx.Exec(
			`INSERT INTO tasks(project_id, board_id, column_id, title, description_md, start_date, due_date, due_time, reminder_at, priority, status, repeat_rule, completed_at, position, created_at, updated_at)
			 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			nullID(next.projectID), nullID(next.boardID), nullID(next.columnID), cur.Title, cur.DescriptionMD,
			next.startDate, next.dueDate, cur.DueTime, next.reminderAt, cur.Priority, next.status, cur.RepeatRule, next.completedAt, nextPos, now, now,
		)
		if err != nil {
			return Task{}, err
		}
		nextID, err := res.LastInsertId()
		if err != nil {
			return Task{}, err
		}
		if err := store.SetEntityTags(tx, "todos", nextID, cur.Tags); err != nil {
			return Task{}, err
		}
		for _, item := range cur.Checklist {
			if _, err := tx.Exec(
				`INSERT INTO task_checklist_items(task_id, title, done, position) VALUES(?, ?, 0, ?)`,
				nextID, item.Title, item.Position,
			); err != nil {
				return Task{}, err
			}
		}
		if err := store.LogActivity(tx, "todos", nextID, "created", "Next occurrence created", "user"); err != nil {
			return Task{}, err
		}
	}

	if err := store.LogActivity(tx, "todos", cur.ID, "completed", "Task completed", "user"); err != nil {
		return Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return Task{}, err
	}
	return s.GetTask(id)
}

// UncompleteTask reopens a task. Cards move out of a done column.
func (s *Service) UncompleteTask(id int64) (Task, error) {
	cur, err := s.GetTask(id)
	if err != nil {
		return Task{}, err
	}
	if cur.Status == "open" {
		return cur, nil
	}
	now := nowRFC()
	newCol := cur.ColumnID
	reopen := false
	if cur.ColumnID > 0 && s.projects != nil {
		if done, err := s.projects.ColumnDone(cur.ColumnID); err == nil && done {
			reopen = true
			if first, _, err := s.projects.FirstColumn(cur.BoardID); err == nil {
				newCol = first
			}
		}
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Task{}, err
	}
	defer func() { _ = tx.Rollback() }()
	position := cur.Position
	if reopen && newCol != cur.ColumnID {
		if err := tx.QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM tasks WHERE column_id = ? AND id != ?`, newCol, cur.ID).Scan(&position); err != nil {
			return Task{}, err
		}
	}
	if _, err := tx.Exec(
		`UPDATE tasks SET status = 'open', completed_at = '', column_id = ?, position = ?, updated_at = ? WHERE id = ?`,
		nullID(newCol), position, now, cur.ID,
	); err != nil {
		return Task{}, err
	}
	if err := store.LogActivity(tx, "todos", cur.ID, "reopened", "Task reopened", "user"); err != nil {
		return Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return Task{}, err
	}
	return s.GetTask(id)
}

// MoveTask moves a card to a column at a given index (0 = top).
func (s *Service) MoveTask(id, columnID int64, position int) (Task, error) {
	if columnID <= 0 {
		return Task{}, errors.New("column is required")
	}
	s.depMu.Lock()
	defer s.depMu.Unlock()
	cur, err := s.GetTask(id)
	if err != nil {
		return Task{}, err
	}
	if s.projects == nil {
		return Task{}, errors.New("projects module is not available")
	}
	boardID, projectID, isDone, err := s.projects.ColumnInfo(columnID)
	if err != nil {
		return Task{}, err
	}
	if projectID != cur.ProjectID {
		if err := s.validateDependenciesForProject(cur.ID, projectID); err != nil {
			return Task{}, err
		}
	}
	now := nowRFC()
	status := cur.Status
	completedAt := cur.CompletedAt
	if isDone {
		if status != "done" {
			status = "done"
			completedAt = now
		}
	} else if cur.ColumnID > 0 {
		wasDone, _ := s.projects.ColumnDone(cur.ColumnID)
		if wasDone && status == "done" {
			status = "open"
			completedAt = ""
		}
	}

	targetIDs, err := s.columnTaskIDs(columnID, cur.ID)
	if err != nil {
		return Task{}, err
	}
	if position < 0 {
		position = 0
	}
	if position > len(targetIDs) {
		position = len(targetIDs)
	}
	newOrder := make([]int64, 0, len(targetIDs)+1)
	newOrder = append(newOrder, targetIDs[:position]...)
	newOrder = append(newOrder, cur.ID)
	newOrder = append(newOrder, targetIDs[position:]...)

	var sourceIDs []int64
	if cur.ColumnID > 0 && cur.ColumnID != columnID {
		sourceIDs, err = s.columnTaskIDs(cur.ColumnID, cur.ID)
		if err != nil {
			return Task{}, err
		}
	}

	tx, err := s.db.DB().Begin()
	if err != nil {
		return Task{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE tasks SET project_id = ?, board_id = ?, column_id = ?, status = ?, completed_at = ?, position = ?, updated_at = ? WHERE id = ?`,
		nullID(projectID), nullID(boardID), columnID, status, completedAt, position, now, cur.ID,
	); err != nil {
		return Task{}, err
	}
	for i, tid := range newOrder {
		if tid == cur.ID {
			continue
		}
		if _, err := tx.Exec(`UPDATE tasks SET position = ? WHERE id = ?`, i, tid); err != nil {
			return Task{}, err
		}
	}
	for i, tid := range sourceIDs {
		if _, err := tx.Exec(`UPDATE tasks SET position = ? WHERE id = ?`, i, tid); err != nil {
			return Task{}, err
		}
	}
	if err := store.LogActivity(tx, "todos", cur.ID, "moved", "Card moved", "user"); err != nil {
		return Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return Task{}, err
	}
	return s.GetTask(id)
}

func (s *Service) columnTaskIDs(columnID, excludeID int64) ([]int64, error) {
	rows, err := s.db.DB().Query(
		`SELECT id FROM tasks WHERE column_id = ? AND id != ? AND archived_at = '' AND status != 'canceled' ORDER BY position, id`,
		columnID, excludeID,
	)
	if err != nil {
		return nil, err
	}
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return out, nil
}

// --- Checklist ---

func (s *Service) taskExists(taskID int64) error {
	var one int
	err := s.db.DB().QueryRow(`SELECT 1 FROM tasks WHERE id = ? AND archived_at = ''`, taskID).Scan(&one)
	if err == sql.ErrNoRows {
		return errors.New("task not found")
	}
	return err
}

func (s *Service) touchTask(taskID int64) error {
	_, err := s.db.DB().Exec(`UPDATE tasks SET updated_at = ? WHERE id = ?`, nowRFC(), taskID)
	return err
}

// AddChecklistItem adds a subtask to a task.
func (s *Service) AddChecklistItem(taskID int64, title string) (ChecklistItem, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return ChecklistItem{}, errors.New("checklist item title is required")
	}
	if err := s.taskExists(taskID); err != nil {
		return ChecklistItem{}, err
	}
	var pos int
	if err := s.db.DB().QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM task_checklist_items WHERE task_id = ?`, taskID).Scan(&pos); err != nil {
		return ChecklistItem{}, err
	}
	res, err := s.db.DB().Exec(
		`INSERT INTO task_checklist_items(task_id, title, done, position) VALUES(?, ?, 0, ?)`, taskID, title, pos,
	)
	if err != nil {
		return ChecklistItem{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return ChecklistItem{}, err
	}
	_ = s.touchTask(taskID)
	return ChecklistItem{ID: id, TaskID: taskID, Title: title, Done: false, Position: pos}, nil
}

// UpdateChecklistItem updates the title or done state of a subtask.
func (s *Service) UpdateChecklistItem(item ChecklistItem) (ChecklistItem, error) {
	if item.ID <= 0 {
		return ChecklistItem{}, errors.New("checklist item is required")
	}
	title := strings.TrimSpace(item.Title)
	if title == "" {
		return ChecklistItem{}, errors.New("checklist item title is required")
	}
	var taskID int64
	var pos int
	err := s.db.DB().QueryRow(`SELECT task_id, position FROM task_checklist_items WHERE id = ?`, item.ID).Scan(&taskID, &pos)
	if err == sql.ErrNoRows {
		return ChecklistItem{}, errors.New("checklist item not found")
	}
	if err != nil {
		return ChecklistItem{}, err
	}
	done := 0
	if item.Done {
		done = 1
	}
	if _, err := s.db.DB().Exec(`UPDATE task_checklist_items SET title = ?, done = ? WHERE id = ?`, title, done, item.ID); err != nil {
		return ChecklistItem{}, err
	}
	_ = s.touchTask(taskID)
	item.TaskID = taskID
	item.Title = title
	item.Position = pos
	return item, nil
}

// DeleteChecklistItem removes a subtask.
func (s *Service) DeleteChecklistItem(id int64) error {
	var taskID int64
	err := s.db.DB().QueryRow(`SELECT task_id FROM task_checklist_items WHERE id = ?`, id).Scan(&taskID)
	if err == sql.ErrNoRows {
		return errors.New("checklist item not found")
	}
	if err != nil {
		return err
	}
	if _, err := s.db.DB().Exec(`DELETE FROM task_checklist_items WHERE id = ?`, id); err != nil {
		return err
	}
	_ = s.touchTask(taskID)
	return nil
}

// --- Comments ---

// AddComment adds a comment to a task.
func (s *Service) AddComment(taskID int64, body string) (Comment, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return Comment{}, errors.New("comment is required")
	}
	if err := s.taskExists(taskID); err != nil {
		return Comment{}, err
	}
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO task_comments(task_id, body, actor, created_at) VALUES(?, ?, 'user', ?)`, taskID, body, now,
	)
	if err != nil {
		return Comment{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Comment{}, err
	}
	_ = s.touchTask(taskID)
	return Comment{ID: id, TaskID: taskID, Body: body, Actor: "user", CreatedAt: now}, nil
}

// DeleteComment removes a comment.
func (s *Service) DeleteComment(id int64) error {
	var taskID int64
	err := s.db.DB().QueryRow(`SELECT task_id FROM task_comments WHERE id = ?`, id).Scan(&taskID)
	if err == sql.ErrNoRows {
		return errors.New("comment not found")
	}
	if err != nil {
		return err
	}
	if _, err := s.db.DB().Exec(`DELETE FROM task_comments WHERE id = ?`, id); err != nil {
		return err
	}
	_ = s.touchTask(taskID)
	return nil
}

// ClearCompleted deletes all completed tasks and returns the number deleted.
func (s *Service) ClearCompleted() (int64, error) {
	rows, err := s.db.DB().Query(`SELECT id FROM tasks WHERE status = 'done'`)
	if err != nil {
		return 0, err
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()
	if len(ids) == 0 {
		return 0, nil
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM tasks WHERE status = 'done'`); err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := store.DeleteEntityTags(tx, "todos", id); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(`DELETE FROM activity_log WHERE entity_module = 'todos' AND entity_id = ?`, id); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int64(len(ids)), nil
}

// --- Counts and stats ---

// TodayCounts returns the numbers for the Today screen.
func (s *Service) TodayCounts(today string) (TodayCounts, error) {
	today = strings.TrimSpace(today)
	if today == "" {
		today = time.Now().Format("2006-01-02")
	}
	var c TodayCounts
	db := s.db.DB()
	if err := db.QueryRow(`SELECT COUNT(*) FROM tasks WHERE archived_at = '' AND status = 'open' AND due_date = ?`, today).Scan(&c.DueToday); err != nil {
		return c, err
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM tasks WHERE archived_at = '' AND status = 'open' AND due_date != '' AND due_date < ?`, today).Scan(&c.Overdue); err != nil {
		return c, err
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM tasks WHERE archived_at = '' AND status = 'open'`).Scan(&c.Open); err != nil {
		return c, err
	}
	start, err := time.ParseInLocation("2006-01-02", today, time.Local)
	if err != nil {
		return c, fmt.Errorf("today must use YYYY-MM-DD")
	}
	from := start.UTC().Format(time.RFC3339)
	to := start.AddDate(0, 0, 1).UTC().Format(time.RFC3339)
	if err := db.QueryRow(`SELECT COUNT(*) FROM tasks WHERE archived_at = '' AND status = 'done' AND completed_at >= ? AND completed_at < ?`, from, to).Scan(&c.CompletedToday); err != nil {
		return c, err
	}
	return c, nil
}

// ProjectStats returns task counts per project.
func (s *Service) ProjectStats() (map[int64]ProjectStats, error) {
	rows, err := s.db.DB().Query(
		`SELECT project_id, COUNT(*),
		 SUM(CASE WHEN status = 'done' THEN 1 ELSE 0 END),
		 SUM(CASE WHEN status = 'open' THEN 1 ELSE 0 END)
		 FROM tasks WHERE project_id IS NOT NULL AND archived_at = '' AND status != 'canceled'
		 GROUP BY project_id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]ProjectStats{}
	for rows.Next() {
		var st ProjectStats
		if err := rows.Scan(&st.ProjectID, &st.Total, &st.Done, &st.Open); err != nil {
			return nil, err
		}
		out[st.ProjectID] = st
	}
	return out, rows.Err()
}

// --- Card integration points used by projects ---

// MoveCardsOnColumnDelete moves all cards of a deleted column to another column.
func (s *Service) MoveCardsOnColumnDelete(fromColumnID, toColumnID int64) error {
	if fromColumnID == toColumnID {
		return nil
	}
	if s.projects == nil {
		return errors.New("projects module is not available")
	}
	toBoard, _, toDone, err := s.projects.ColumnInfo(toColumnID)
	if err != nil {
		return err
	}
	fromDone, err := s.projects.ColumnDone(fromColumnID)
	if err != nil {
		return err
	}
	rows, err := s.db.DB().Query(
		`SELECT id, status, completed_at FROM tasks WHERE column_id = ? AND archived_at = '' ORDER BY position, id`, fromColumnID,
	)
	if err != nil {
		return err
	}
	type card struct {
		id          int64
		status      string
		completedAt string
	}
	cards := []card{}
	for rows.Next() {
		var c card
		if err := rows.Scan(&c.id, &c.status, &c.completedAt); err != nil {
			_ = rows.Close()
			return err
		}
		cards = append(cards, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	if len(cards) == 0 {
		return nil
	}
	var startPos int
	if err := s.db.DB().QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM tasks WHERE column_id = ?`, toColumnID).Scan(&startPos); err != nil {
		return err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for i, c := range cards {
		status, completedAt := c.status, c.completedAt
		if toDone && status != "done" {
			status, completedAt = "done", now
		} else if !toDone && fromDone && status == "done" {
			status, completedAt = "open", ""
		}
		if _, err := tx.Exec(
			`UPDATE tasks SET column_id = ?, board_id = ?, position = ?, status = ?, completed_at = ?, updated_at = ? WHERE id = ?`,
			toColumnID, toBoard, startPos+i, status, completedAt, now, c.id,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MoveCardsOnBoardDelete moves all cards of a deleted board to the first
// column of another board of the same project.
func (s *Service) MoveCardsOnBoardDelete(fromBoardID, toBoardID int64) error {
	if fromBoardID == toBoardID {
		return nil
	}
	if s.projects == nil {
		return errors.New("projects module is not available")
	}
	toColumnID, toDone, err := s.projects.FirstColumn(toBoardID)
	if err != nil {
		return err
	}
	rows, err := s.db.DB().Query(
		`SELECT id, column_id, status, completed_at FROM tasks WHERE board_id = ? AND archived_at = '' ORDER BY column_id, position, id`, fromBoardID,
	)
	if err != nil {
		return err
	}
	type card struct {
		id          int64
		columnID    int64
		status      string
		completedAt string
	}
	cards := []card{}
	for rows.Next() {
		var c card
		if err := rows.Scan(&c.id, &c.columnID, &c.status, &c.completedAt); err != nil {
			_ = rows.Close()
			return err
		}
		cards = append(cards, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	if len(cards) == 0 {
		return nil
	}
	var startPos int
	if err := s.db.DB().QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM tasks WHERE column_id = ?`, toColumnID).Scan(&startPos); err != nil {
		return err
	}
	doneByColumn := map[int64]bool{}
	for _, c := range cards {
		if _, ok := doneByColumn[c.columnID]; !ok {
			done, _ := s.projects.ColumnDone(c.columnID)
			doneByColumn[c.columnID] = done
		}
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for i, c := range cards {
		status, completedAt := c.status, c.completedAt
		if toDone && status != "done" {
			status, completedAt = "done", now
		} else if !toDone && doneByColumn[c.columnID] && status == "done" {
			status, completedAt = "open", ""
		}
		if _, err := tx.Exec(
			`UPDATE tasks SET column_id = ?, board_id = ?, position = ?, status = ?, completed_at = ?, updated_at = ? WHERE id = ?`,
			toColumnID, toBoardID, startPos+i, status, completedAt, now, c.id,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MarkColumnDone marks every card of a column done or open.
func (s *Service) MarkColumnDone(columnID int64, done bool) error {
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if done {
		if _, err := tx.Exec(
			`UPDATE tasks SET status = 'done', completed_at = CASE WHEN completed_at = '' THEN ? ELSE completed_at END, updated_at = ?
			 WHERE column_id = ? AND archived_at = '' AND status = 'open'`,
			now, now, columnID,
		); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(
			`UPDATE tasks SET status = 'open', completed_at = '', updated_at = ? WHERE column_id = ? AND archived_at = '' AND status = 'done'`,
			now, columnID,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteProjectCards deletes every task of a project.
func (s *Service) DeleteProjectCards(projectID int64) error {
	rows, err := s.db.DB().Query(`SELECT id FROM tasks WHERE project_id = ?`, projectID)
	if err != nil {
		return err
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	if len(ids) == 0 {
		return nil
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, id := range ids {
		if err := store.DeleteEntityTags(tx, "todos", id); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM activity_log WHERE entity_module = 'todos' AND entity_id = ?`, id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM tasks WHERE project_id = ?`, projectID); err != nil {
		return err
	}
	return tx.Commit()
}

// --- Reminders ---

func (s *Service) startReminders(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.cancel = cancel
	s.mu.Unlock()
	go func() {
		s.checkReminders()
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.checkReminders()
			}
		}
	}()
}

func (s *Service) stopReminders() {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.mu.Unlock()
}

func (s *Service) checkReminders() {
	now := time.Now().UTC().Format(time.RFC3339)
	rows, err := s.db.DB().Query(
		taskSelect+` WHERE t.status = 'open' AND t.archived_at = '' AND t.reminder_at != '' AND t.reminder_fired_at = '' AND t.reminder_at <= ? ORDER BY t.reminder_at`,
		now,
	)
	if err != nil {
		return
	}
	due := []Task{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			_ = rows.Close()
			return
		}
		due = append(due, t)
	}
	_ = rows.Close()
	for _, t := range due {
		if _, err := s.db.DB().Exec(`UPDATE tasks SET reminder_fired_at = ? WHERE id = ?`, now, t.ID); err != nil {
			continue
		}
		if hook := s.reminder; hook != nil {
			hook(t)
		}
	}
}
