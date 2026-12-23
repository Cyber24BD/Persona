package todos

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const dateLayout = "2006-01-02"

// maxBlockedTasks bounds the Today blocked-tasks card payload.
const maxBlockedTasks = 50

// Timeline warning kinds and severities.
const (
	WarningDependencyViolation = "dependency_violation"
	WarningProjectedLate       = "projected_late"
	WarningOverdue             = "overdue"
	WarningMissingDates        = "missing_dates"
	WarningCycle               = "cycle"
	WarningProjectLate         = "project_late"

	SeverityWarn  = "warn"
	SeverityError = "error"
)

// TimelineTask is one project task on the timeline with computed schedule data.
type TimelineTask struct {
	ID             int64   `json:"id"`
	Title          string  `json:"title"`
	Status         string  `json:"status"`
	Priority       int     `json:"priority"`
	StartDate      string  `json:"startDate"`
	DueDate        string  `json:"dueDate"`
	CompletedAt    string  `json:"completedAt"`
	Position       int     `json:"position"`
	ColumnID       int64   `json:"columnId"`
	DurationDays   int     `json:"durationDays"`
	ProjectedStart string  `json:"projectedStart"`
	ProjectedEnd   string  `json:"projectedEnd"`
	SlackDays      int     `json:"slackDays"`
	Critical       bool    `json:"critical"`
	Blocked        bool    `json:"blocked"`
	BlockedBy      []int64 `json:"blockedBy"`
	Overdue        bool    `json:"overdue"`
	MissingDates   bool    `json:"missingDates"`
	ProjectedLate  bool    `json:"projectedLate"`
}

// TimelineWarning is one scheduling warning on a project timeline.
type TimelineWarning struct {
	TaskID    int64  `json:"taskId"`
	TaskTitle string `json:"taskTitle"`
	Kind      string `json:"kind"`
	Message   string `json:"message"`
	Severity  string `json:"severity"`
}

// ProjectTimeline is the full computed timeline for one project.
type ProjectTimeline struct {
	ProjectID        int64             `json:"projectId"`
	ProjectName      string            `json:"projectName"`
	ProjectStatus    string            `json:"projectStatus"`
	ProjectStartDate string            `json:"projectStartDate"`
	ProjectDueDate   string            `json:"projectDueDate"`
	ProjectColor     string            `json:"projectColor"`
	Today            string            `json:"today"`
	Tasks            []TimelineTask    `json:"tasks"`
	Dependencies     []TaskDependency  `json:"dependencies"`
	CriticalPath     []int64           `json:"criticalPath"`
	CriticalDays     int               `json:"criticalDays"`
	ProjectedEndDate string            `json:"projectedEndDate"`
	ProjectLate      bool              `json:"projectLate"`
	Warnings         []TimelineWarning `json:"warnings"`
	RangeStart       string            `json:"rangeStart"`
	RangeEnd         string            `json:"rangeEnd"`
}

// TimelineInput is the pure input for ComputeTimeline.
type TimelineInput struct {
	Meta         ProjectTimelineMeta
	Today        string
	Tasks        []TimelineTask
	Dependencies []TaskDependency
}

// BlockedTask is one open task that waits on at least one open blocker.
type BlockedTask struct {
	TaskID        int64         `json:"taskId"`
	TaskTitle     string        `json:"taskTitle"`
	TaskStatus    string        `json:"taskStatus"`
	TaskDueDate   string        `json:"taskDueDate"`
	TaskStartDate string        `json:"taskStartDate"`
	ProjectID     int64         `json:"projectId"`
	ProjectName   string        `json:"projectName"`
	ProjectColor  string        `json:"projectColor"`
	Overdue       bool          `json:"overdue"`
	Blockers      []TaskBlocker `json:"blockers"`
}

// TaskBlocker describes one unfinished blocker of a blocked task.
type TaskBlocker struct {
	TaskID    int64  `json:"taskId"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	DueDate   string `json:"dueDate"`
	StartDate string `json:"startDate"`
	Overdue   bool   `json:"overdue"`
}

func parseISODate(raw string) (time.Time, bool) {
	if raw == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(dateLayout, raw)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func daysBetweenDates(from, to string) int {
	a, ok1 := parseISODate(from)
	b, ok2 := parseISODate(to)
	if !ok1 || !ok2 {
		return 0
	}
	return int(b.Sub(a).Hours() / 24)
}

func addDaysISO(raw string, days int) string {
	t, ok := parseISODate(raw)
	if !ok {
		return ""
	}
	return t.AddDate(0, 0, days).Format(dateLayout)
}

func minDate(a, b string) string {
	if _, ok := parseISODate(a); !ok {
		return b
	}
	if _, ok := parseISODate(b); !ok {
		return a
	}
	if a <= b {
		return a
	}
	return b
}

func maxDate(a, b string) string {
	if _, ok := parseISODate(a); !ok {
		return b
	}
	if _, ok := parseISODate(b); !ok {
		return a
	}
	if a >= b {
		return a
	}
	return b
}

func taskDurationDays(startDate, dueDate string) int {
	if startDate != "" && dueDate != "" {
		d := daysBetweenDates(startDate, dueDate) + 1
		if d < 1 {
			return 1
		}
		return d
	}
	return 1
}

// ComputeTimeline computes duration, projected schedule, slack, critical path,
// blocked flags, warnings and chart range from a project's tasks and
// dependency edges. It is pure (no database access) so it is easy to test.
//
// Rules:
//   - Duration is inclusive: start..due = days between + 1; missing dates give 1.
//   - Projected schedule runs in topological order. An unfinished (open) blocker
//     delays its dependents to the day after its projected end. Dates already in
//     the past are kept as given; tasks without a start date start at today.
//   - Critical path is the longest weighted chain (sum of duration days) through
//     the active (non-canceled) dependency graph; ties prefer lower task ids.
//   - Canceled tasks stay on the timeline for context but do not constrain
//     scheduling, blocked state or the critical path.
//   - Corrupt/legacy cycles are broken deterministically and reported with
//     "cycle" warnings instead of looping forever.
func ComputeTimeline(in TimelineInput) ProjectTimeline {
	if _, ok := parseISODate(in.Today); !ok {
		in.Today = time.Now().Format(dateLayout)
	}
	today := in.Today

	out := ProjectTimeline{
		ProjectID:        in.Meta.ID,
		ProjectName:      in.Meta.Name,
		ProjectStatus:    in.Meta.Status,
		ProjectStartDate: in.Meta.StartDate,
		ProjectDueDate:   in.Meta.DueDate,
		ProjectColor:     in.Meta.Color,
		Today:            today,
		Tasks:            make([]TimelineTask, 0, len(in.Tasks)),
		Dependencies:     []TaskDependency{},
		CriticalPath:     []int64{},
		Warnings:         []TimelineWarning{},
	}

	idxByID := make(map[int64]int, len(in.Tasks))
	for i := range in.Tasks {
		t := in.Tasks[i]
		t.BlockedBy = []int64{}
		t.Critical = false
		t.Blocked = false
		t.Overdue = false
		t.MissingDates = t.StartDate == "" && t.DueDate == ""
		t.ProjectedLate = false
		t.ProjectedStart = ""
		t.ProjectedEnd = ""
		t.SlackDays = 0
		t.DurationDays = taskDurationDays(t.StartDate, t.DueDate)
		if t.Status == "open" && t.DueDate != "" && t.DueDate < today {
			t.Overdue = true
		}
		idxByID[t.ID] = len(out.Tasks)
		out.Tasks = append(out.Tasks, t)
	}

	// Keep only edges whose endpoints are among the timeline tasks.
	deps := make([]TaskDependency, 0, len(in.Dependencies))
	for _, dep := range in.Dependencies {
		if dep.TaskID == dep.DependsOnTaskID {
			continue
		}
		if _, ok := idxByID[dep.TaskID]; !ok {
			continue
		}
		if _, ok := idxByID[dep.DependsOnTaskID]; !ok {
			continue
		}
		deps = append(deps, dep)
	}
	sort.Slice(deps, func(i, j int) bool {
		if deps[i].ID != deps[j].ID {
			return deps[i].ID < deps[j].ID
		}
		if deps[i].TaskID != deps[j].TaskID {
			return deps[i].TaskID < deps[j].TaskID
		}
		return deps[i].DependsOnTaskID < deps[j].DependsOnTaskID
	})
	out.Dependencies = deps

	depsOf := map[int64][]int64{}   // task -> blockers
	blocksOf := map[int64][]int64{} // blocker -> dependents
	for _, dep := range deps {
		depsOf[dep.TaskID] = append(depsOf[dep.TaskID], dep.DependsOnTaskID)
		blocksOf[dep.DependsOnTaskID] = append(blocksOf[dep.DependsOnTaskID], dep.TaskID)
	}
	for id := range depsOf {
		sortIDsAsc(depsOf[id])
	}
	for id := range blocksOf {
		sortIDsAsc(blocksOf[id])
	}

	// Blocked flags use unfinished (open) blockers only.
	for i := range out.Tasks {
		t := &out.Tasks[i]
		blockedBy := []int64{}
		for _, bid := range depsOf[t.ID] {
			if j, ok := idxByID[bid]; ok && out.Tasks[j].Status == "open" {
				blockedBy = append(blockedBy, bid)
			}
		}
		t.BlockedBy = blockedBy
		t.Blocked = t.Status == "open" && len(blockedBy) > 0
	}

	// Active graph = every non-canceled task.
	active := map[int64]bool{}
	activeIDs := make([]int64, 0, len(out.Tasks))
	for i := range out.Tasks {
		if out.Tasks[i].Status == "canceled" {
			continue
		}
		active[out.Tasks[i].ID] = true
		activeIDs = append(activeIDs, out.Tasks[i].ID)
	}
	sortIDsAsc(activeIDs)

	// Kahn topological sort with deterministic (lowest id first) ready order.
	indeg := map[int64]int{}
	for _, id := range activeIDs {
		n := 0
		for _, b := range depsOf[id] {
			if active[b] {
				n++
			}
		}
		indeg[id] = n
	}
	ready := make([]int64, 0, len(activeIDs))
	for _, id := range activeIDs {
		if indeg[id] == 0 {
			ready = append(ready, id)
		}
	}
	topo := make([]int64, 0, len(activeIDs))
	processed := map[int64]bool{}
	for len(ready) > 0 {
		id := ready[0]
		ready = ready[1:]
		topo = append(topo, id)
		processed[id] = true
		for _, dep := range blocksOf[id] {
			if !active[dep] {
				continue
			}
			indeg[dep]--
			if indeg[dep] == 0 {
				pos := sort.Search(len(ready), func(i int) bool { return ready[i] >= dep })
				ready = append(ready, 0)
				copy(ready[pos+1:], ready[pos:])
				ready[pos] = dep
			}
		}
	}
	cyclic := map[int64]bool{}
	for _, id := range activeIDs {
		if !processed[id] {
			cyclic[id] = true
		}
	}

	projectedStart := map[int64]string{}
	projectedEnd := map[int64]string{}
	schedule := func(id int64) {
		t := &out.Tasks[idxByID[id]]
		ps := t.StartDate
		if ps == "" {
			ps = today
		}
		for _, bid := range depsOf[id] {
			if !active[bid] || cyclic[bid] {
				continue
			}
			b := &out.Tasks[idxByID[bid]]
			// Only unfinished blockers push the projected schedule.
			if b.Status != "open" {
				continue
			}
			end, ok := projectedEnd[bid]
			if !ok || end == "" {
				continue
			}
			next := addDaysISO(end, 1)
			if next != "" && next > ps {
				ps = next
			}
		}
		pe := addDaysISO(ps, t.DurationDays-1)
		if pe == "" {
			pe = ps
		}
		projectedStart[id] = ps
		projectedEnd[id] = pe
		t.ProjectedStart = ps
		t.ProjectedEnd = pe
		t.SlackDays = 0
		if t.DueDate != "" {
			t.SlackDays = daysBetweenDates(pe, t.DueDate)
		}
	}
	for _, id := range topo {
		schedule(id)
	}
	// Corrupt/legacy cyclic tasks: compute deterministically without cyclic
	// blocker constraints, never looping.
	for _, id := range activeIDs {
		if cyclic[id] {
			schedule(id)
		}
	}
	// Canceled tasks keep a simple fallback display window.
	for i := range out.Tasks {
		t := &out.Tasks[i]
		if t.Status != "canceled" {
			continue
		}
		ps := t.StartDate
		if ps == "" {
			ps = today
		}
		pe := addDaysISO(ps, t.DurationDays-1)
		if pe == "" {
			pe = ps
		}
		t.ProjectedStart = ps
		t.ProjectedEnd = pe
		if t.DueDate != "" {
			t.SlackDays = daysBetweenDates(pe, t.DueDate)
		}
	}

	// Critical path: longest weighted chain over processed (acyclic) active tasks.
	dist := map[int64]int{}
	pred := map[int64]int64{}
	for _, id := range topo {
		dur := out.Tasks[idxByID[id]].DurationDays
		bestDist := 0
		bestPred := int64(0)
		for _, bid := range depsOf[id] { // ascending ids: ties keep the lowest id
			if !active[bid] || cyclic[bid] {
				continue
			}
			d, ok := dist[bid]
			if !ok {
				continue
			}
			if d > bestDist {
				bestDist = d
				bestPred = bid
			}
		}
		dist[id] = dur + bestDist
		pred[id] = bestPred
	}
	bestEnd := int64(0)
	bestDays := 0
	for _, id := range topo {
		d := dist[id]
		if bestEnd == 0 || d > bestDays || (d == bestDays && id < bestEnd) {
			bestDays = d
			bestEnd = id
		}
	}
	if bestEnd > 0 {
		chain := []int64{}
		for id := bestEnd; id != 0; id = pred[id] {
			chain = append(chain, id)
			if len(chain) > len(topo) {
				break
			}
		}
		for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
			chain[i], chain[j] = chain[j], chain[i]
		}
		out.CriticalPath = chain
		out.CriticalDays = bestDays
		for _, id := range chain {
			if idx, ok := idxByID[id]; ok {
				out.Tasks[idx].Critical = true
			}
		}
	}

	// Projected project end: latest open active task, falling back to all active.
	maxOpenEnd := ""
	maxActiveEnd := ""
	for i := range out.Tasks {
		t := &out.Tasks[i]
		if !active[t.ID] || t.ProjectedEnd == "" {
			continue
		}
		maxActiveEnd = maxDate(maxActiveEnd, t.ProjectedEnd)
		if t.Status == "open" {
			maxOpenEnd = maxDate(maxOpenEnd, t.ProjectedEnd)
		}
	}
	out.ProjectedEndDate = maxOpenEnd
	if out.ProjectedEndDate == "" {
		out.ProjectedEndDate = maxActiveEnd
	}
	out.ProjectLate = out.ProjectDueDate != "" && out.ProjectedEndDate != "" && out.ProjectedEndDate > out.ProjectDueDate

	// Warnings in deterministic order: cycles, per-task warnings (by id), project.
	for _, id := range activeIDs {
		if !cyclic[id] {
			continue
		}
		t := out.Tasks[idxByID[id]]
		out.Warnings = append(out.Warnings, TimelineWarning{
			TaskID:    t.ID,
			TaskTitle: t.Title,
			Kind:      WarningCycle,
			Message:   fmt.Sprintf("\"%s\" is part of a dependency cycle; schedule it manually", t.Title),
			Severity:  SeverityError,
		})
	}
	for _, id := range activeIDs {
		t := out.Tasks[idxByID[id]]
		if t.Status != "open" {
			continue
		}
		if t.MissingDates {
			out.Warnings = append(out.Warnings, TimelineWarning{
				TaskID:    t.ID,
				TaskTitle: t.Title,
				Kind:      WarningMissingDates,
				Message:   fmt.Sprintf("\"%s\" has no start or due date; bars fall back to the projected schedule", t.Title),
				Severity:  SeverityWarn,
			})
		}
		if t.Overdue {
			out.Warnings = append(out.Warnings, TimelineWarning{
				TaskID:    t.ID,
				TaskTitle: t.Title,
				Kind:      WarningOverdue,
				Message:   fmt.Sprintf("\"%s\" is overdue (due %s)", t.Title, t.DueDate),
				Severity:  SeverityWarn,
			})
		}
		if t.DueDate != "" && t.ProjectedEnd != "" && t.ProjectedEnd > t.DueDate {
			if idx, ok := idxByID[id]; ok {
				out.Tasks[idx].ProjectedLate = true
			}
			out.Warnings = append(out.Warnings, TimelineWarning{
				TaskID:    t.ID,
				TaskTitle: t.Title,
				Kind:      WarningProjectedLate,
				Message:   fmt.Sprintf("\"%s\" is projected to end %s, after its due date %s", t.Title, t.ProjectedEnd, t.DueDate),
				Severity:  SeverityWarn,
			})
		}
		for _, bid := range depsOf[id] {
			if !active[bid] {
				continue
			}
			b := out.Tasks[idxByID[bid]]
			if b.Status != "open" || b.DueDate == "" {
				continue
			}
			if t.StartDate != "" && t.StartDate < b.DueDate {
				out.Warnings = append(out.Warnings, TimelineWarning{
					TaskID:    t.ID,
					TaskTitle: t.Title,
					Kind:      WarningDependencyViolation,
					Message:   fmt.Sprintf("\"%s\" starts %s, before its dependency \"%s\" is due %s", t.Title, t.StartDate, b.Title, b.DueDate),
					Severity:  SeverityWarn,
				})
				continue
			}
			if t.DueDate != "" && t.DueDate < b.DueDate {
				out.Warnings = append(out.Warnings, TimelineWarning{
					TaskID:    t.ID,
					TaskTitle: t.Title,
					Kind:      WarningDependencyViolation,
					Message:   fmt.Sprintf("\"%s\" is due %s, before its dependency \"%s\" is due %s", t.Title, t.DueDate, b.Title, b.DueDate),
					Severity:  SeverityWarn,
				})
			}
		}
	}
	if out.ProjectLate {
		out.Warnings = append(out.Warnings, TimelineWarning{
			TaskID:    0,
			TaskTitle: out.ProjectName,
			Kind:      WarningProjectLate,
			Message:   fmt.Sprintf("Project is projected to end %s, after its due date %s", out.ProjectedEndDate, out.ProjectDueDate),
			Severity:  SeverityError,
		})
	}

	// Chart range: project dates, task dates/projections and today.
	rangeStart := today
	rangeEnd := today
	addRange := func(d string) {
		if _, ok := parseISODate(d); !ok {
			return
		}
		rangeStart = minDate(rangeStart, d)
		rangeEnd = maxDate(rangeEnd, d)
	}
	addRange(out.ProjectStartDate)
	addRange(out.ProjectDueDate)
	for i := range out.Tasks {
		t := &out.Tasks[i]
		addRange(t.StartDate)
		addRange(t.DueDate)
		addRange(t.ProjectedStart)
		addRange(t.ProjectedEnd)
	}
	out.RangeStart = rangeStart
	out.RangeEnd = rangeEnd

	// Stable display order: start date, due date (empty last), then id.
	sort.SliceStable(out.Tasks, func(i, j int) bool {
		a, b := out.Tasks[i], out.Tasks[j]
		if a.StartDate != b.StartDate {
			if a.StartDate == "" {
				return false
			}
			if b.StartDate == "" {
				return true
			}
			return a.StartDate < b.StartDate
		}
		if a.DueDate != b.DueDate {
			if a.DueDate == "" {
				return false
			}
			if b.DueDate == "" {
				return true
			}
			return a.DueDate < b.DueDate
		}
		return a.ID < b.ID
	})
	return out
}

// GetProjectTimeline builds the timeline for one project. today is YYYY-MM-DD;
// empty means the local date of the backend.
func (s *Service) GetProjectTimeline(projectID int64, today string) (ProjectTimeline, error) {
	if projectID <= 0 {
		return ProjectTimeline{}, errors.New("project is required")
	}
	if s.projects == nil {
		return ProjectTimeline{}, errors.New("projects module is not available")
	}
	today = strings.TrimSpace(today)
	if today == "" {
		today = time.Now().Format(dateLayout)
	}
	if _, err := time.Parse(dateLayout, today); err != nil {
		return ProjectTimeline{}, errors.New("today must use YYYY-MM-DD")
	}
	meta, err := s.projects.ProjectTimelineMeta(projectID)
	if err != nil {
		return ProjectTimeline{}, err
	}
	rows, err := s.db.DB().Query(
		`SELECT id, title, status, priority, start_date, due_date, completed_at, position, COALESCE(column_id, 0)
		 FROM tasks WHERE project_id = ? AND archived_at = '' ORDER BY id ASC`, projectID,
	)
	if err != nil {
		return ProjectTimeline{}, err
	}
	tasks := []TimelineTask{}
	for rows.Next() {
		var t TimelineTask
		if err := rows.Scan(&t.ID, &t.Title, &t.Status, &t.Priority, &t.StartDate, &t.DueDate, &t.CompletedAt, &t.Position, &t.ColumnID); err != nil {
			_ = rows.Close()
			return ProjectTimeline{}, err
		}
		t.BlockedBy = []int64{}
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ProjectTimeline{}, err
	}
	_ = rows.Close()

	deps, err := s.ListProjectDependencies(projectID)
	if err != nil {
		return ProjectTimeline{}, err
	}
	return ComputeTimeline(TimelineInput{Meta: meta, Today: today, Tasks: tasks, Dependencies: deps}), nil
}

// ListBlockedTasks returns open, non-archived tasks that are waiting on at least
// one unfinished (open), non-archived blocker. Tasks with only done or canceled
// blockers are not blocked. Results are capped at 50 tasks and ordered by due
// date then id; today is YYYY-MM-DD (empty means today).
func (s *Service) ListBlockedTasks(today string) ([]BlockedTask, error) {
	today = strings.TrimSpace(today)
	if today == "" {
		today = time.Now().Format(dateLayout)
	}
	if _, err := time.Parse(dateLayout, today); err != nil {
		return nil, errors.New("today must use YYYY-MM-DD")
	}
	rows, err := s.db.DB().Query(
		`SELECT t.id, t.title, t.status, t.due_date, t.start_date, COALESCE(t.project_id, 0),
		        p.id, p.title, p.status, p.due_date, p.start_date
		 FROM task_dependencies d
		 JOIN tasks t ON t.id = d.task_id AND t.archived_at = '' AND t.status = 'open'
		 JOIN tasks p ON p.id = d.depends_on_task_id AND p.archived_at = '' AND p.status = 'open'
		 WHERE COALESCE(t.project_id, 0) = COALESCE(p.project_id, 0)
		 ORDER BY CASE WHEN t.due_date = '' THEN 1 ELSE 0 END, t.due_date ASC, t.id ASC,
		          CASE WHEN p.due_date = '' THEN 1 ELSE 0 END, p.due_date ASC, p.id ASC`,
	)
	if err != nil {
		return nil, err
	}
	out := []BlockedTask{}
	indexByTask := map[int64]int{}
	for rows.Next() {
		var taskID, projectID int64
		var taskTitle, taskStatus, taskDue, taskStart string
		var blocker TaskBlocker
		if err := rows.Scan(&taskID, &taskTitle, &taskStatus, &taskDue, &taskStart, &projectID,
			&blocker.TaskID, &blocker.Title, &blocker.Status, &blocker.DueDate, &blocker.StartDate); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if idx, ok := indexByTask[taskID]; ok {
			blocker.Overdue = blocker.Status == "open" && blocker.DueDate != "" && blocker.DueDate < today
			out[idx].Blockers = append(out[idx].Blockers, blocker)
			continue
		}
		if len(out) >= maxBlockedTasks {
			// Rows are grouped by task, so the first 50 tasks are complete.
			break
		}
		blocker.Overdue = blocker.Status == "open" && blocker.DueDate != "" && blocker.DueDate < today
		indexByTask[taskID] = len(out)
		out = append(out, BlockedTask{
			TaskID:        taskID,
			TaskTitle:     taskTitle,
			TaskStatus:    taskStatus,
			TaskDueDate:   taskDue,
			TaskStartDate: taskStart,
			ProjectID:     projectID,
			Overdue:       taskStatus == "open" && taskDue != "" && taskDue < today,
			Blockers:      []TaskBlocker{blocker},
		})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	if len(out) == 0 {
		return out, nil
	}
	names, colors := s.projectMeta()
	for i := range out {
		if out[i].ProjectID > 0 {
			out[i].ProjectName = names[out[i].ProjectID]
			out[i].ProjectColor = colors[out[i].ProjectID]
		}
	}
	return out, nil
}
