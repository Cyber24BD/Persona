package todos_test

import (
	"fmt"
	"strings"
	"testing"

	"persona/internal/modules/projects"
	"persona/internal/modules/todos"
)

func findTimelineTask(tl todos.ProjectTimeline, id int64) (todos.TimelineTask, bool) {
	for _, task := range tl.Tasks {
		if task.ID == id {
			return task, true
		}
	}
	return todos.TimelineTask{}, false
}

func warningsByKind(warnings []todos.TimelineWarning, kind string) []todos.TimelineWarning {
	out := []todos.TimelineWarning{}
	for _, w := range warnings {
		if w.Kind == kind {
			out = append(out, w)
		}
	}
	return out
}

func TestComputeTimelineScheduleCriticalPathAndWarnings(t *testing.T) {
	meta := todos.ProjectTimelineMeta{
		ID: 1, Name: "Launch", Status: "active", StartDate: "2026-03-01", DueDate: "2026-03-20", Color: "#4f46e5",
	}
	tasks := []todos.TimelineTask{
		{ID: 1, Title: "Design", Status: "open", StartDate: "2026-03-02", DueDate: "2026-03-04"},
		{ID: 2, Title: "Build", Status: "open", StartDate: "2026-03-05", DueDate: "2026-03-09"},
		{ID: 3, Title: "Test", Status: "open", DueDate: "2026-03-10"},
		{ID: 4, Title: "Docs", Status: "open", StartDate: "2026-03-06", DueDate: "2026-03-08"},
		{ID: 5, Title: "Party", Status: "open", StartDate: "2026-03-16", DueDate: "2026-03-22"},
		{ID: 6, Title: "Ghost", Status: "canceled", StartDate: "2026-03-01", DueDate: "2026-03-02"},
		{ID: 7, Title: "Mystery", Status: "open"},
		{ID: 8, Title: "Parallel", Status: "done", StartDate: "2026-03-03", DueDate: "2026-03-03"},
	}
	deps := []todos.TaskDependency{
		{ID: 1, TaskID: 2, DependsOnTaskID: 1},
		{ID: 2, TaskID: 3, DependsOnTaskID: 2},
		{ID: 3, TaskID: 4, DependsOnTaskID: 2},
		{ID: 4, TaskID: 5, DependsOnTaskID: 3},
		{ID: 5, TaskID: 6, DependsOnTaskID: 5},
	}

	tl := todos.ComputeTimeline(todos.TimelineInput{Meta: meta, Today: "2026-03-10", Tasks: tasks, Dependencies: deps})
	if tl.ProjectID != 1 || tl.ProjectName != "Launch" || tl.ProjectStatus != "active" || tl.ProjectStartDate != "2026-03-01" || tl.ProjectDueDate != "2026-03-20" || tl.ProjectColor != "#4f46e5" {
		t.Fatalf("project fields = %+v", tl)
	}
	if len(tl.Tasks) != 8 || len(tl.Dependencies) != 5 {
		t.Fatalf("tasks/deps = %d/%d", len(tl.Tasks), len(tl.Dependencies))
	}
	// Ordering: start date, due date (empty last), id.
	wantOrder := []int64{6, 1, 8, 2, 4, 5, 3, 7}
	for i, want := range wantOrder {
		if tl.Tasks[i].ID != want {
			t.Fatalf("task order at %d = %d, want %d (order=%v)", i, tl.Tasks[i].ID, want, tl.Tasks)
		}
	}

	type wantTask struct {
		dur           int
		ps, pe        string
		slack         int
		critical      bool
		blocked       bool
		overdue       bool
		missing       bool
		projectedLate bool
	}
	want := map[int64]wantTask{
		1: {dur: 3, ps: "2026-03-02", pe: "2026-03-04", critical: true, overdue: true},
		2: {dur: 5, ps: "2026-03-05", pe: "2026-03-09", critical: true, blocked: true, overdue: true},
		3: {dur: 1, ps: "2026-03-10", pe: "2026-03-10", critical: true, blocked: true},
		4: {dur: 3, ps: "2026-03-10", pe: "2026-03-12", slack: -4, blocked: true, overdue: true, projectedLate: true},
		5: {dur: 7, ps: "2026-03-16", pe: "2026-03-22", critical: true, blocked: true},
		6: {dur: 2, ps: "2026-03-01", pe: "2026-03-02"},
		7: {dur: 1, ps: "2026-03-10", pe: "2026-03-10", missing: true},
		8: {dur: 1, ps: "2026-03-03", pe: "2026-03-03"},
	}
	for id, w := range want {
		got, ok := findTimelineTask(tl, id)
		if !ok {
			t.Fatalf("task %d missing", id)
		}
		if got.DurationDays != w.dur || got.ProjectedStart != w.ps || got.ProjectedEnd != w.pe || got.SlackDays != w.slack {
			t.Fatalf("task %d schedule = dur %d ps %q pe %q slack %d; want %+v", id, got.DurationDays, got.ProjectedStart, got.ProjectedEnd, got.SlackDays, w)
		}
		if got.Critical != w.critical || got.Blocked != w.blocked || got.Overdue != w.overdue || got.MissingDates != w.missing || got.ProjectedLate != w.projectedLate {
			t.Fatalf("task %d flags = critical %v blocked %v overdue %v missing %v late %v; want %+v", id, got.Critical, got.Blocked, got.Overdue, got.MissingDates, got.ProjectedLate, w)
		}
	}
	// BlockedBy lists unfinished blockers only.
	task5, _ := findTimelineTask(tl, 5)
	if len(task5.BlockedBy) != 1 || task5.BlockedBy[0] != 3 {
		t.Fatalf("task 5 blockedBy = %v", task5.BlockedBy)
	}
	task6, _ := findTimelineTask(tl, 6)
	if len(task6.BlockedBy) != 1 || task6.BlockedBy[0] != 5 {
		t.Fatalf("canceled task blockedBy = %v", task6.BlockedBy)
	}

	if len(tl.CriticalPath) != 4 || tl.CriticalPath[0] != 1 || tl.CriticalPath[1] != 2 || tl.CriticalPath[2] != 3 || tl.CriticalPath[3] != 5 {
		t.Fatalf("critical path = %v", tl.CriticalPath)
	}
	if tl.CriticalDays != 16 {
		t.Fatalf("critical days = %d, want 16", tl.CriticalDays)
	}
	if tl.ProjectedEndDate != "2026-03-22" || !tl.ProjectLate {
		t.Fatalf("projected end = %q late = %v", tl.ProjectedEndDate, tl.ProjectLate)
	}

	missing := warningsByKind(tl.Warnings, todos.WarningMissingDates)
	if len(missing) != 1 || missing[0].TaskID != 7 || missing[0].Severity != todos.SeverityWarn {
		t.Fatalf("missing_dates warnings = %+v", missing)
	}
	overdue := warningsByKind(tl.Warnings, todos.WarningOverdue)
	if len(overdue) != 3 {
		t.Fatalf("overdue warnings = %+v", overdue)
	}
	overdueIDs := map[int64]bool{}
	for _, w := range overdue {
		overdueIDs[w.TaskID] = true
	}
	if !overdueIDs[1] || !overdueIDs[2] || !overdueIDs[4] || overdueIDs[7] {
		t.Fatalf("overdue warning ids = %v", overdueIDs)
	}
	late := warningsByKind(tl.Warnings, todos.WarningProjectedLate)
	if len(late) != 1 || late[0].TaskID != 4 {
		t.Fatalf("projected_late warnings = %+v", late)
	}
	violations := warningsByKind(tl.Warnings, todos.WarningDependencyViolation)
	if len(violations) != 1 || violations[0].TaskID != 4 || !strings.Contains(violations[0].Message, "Docs") || !strings.Contains(violations[0].Message, "Build") {
		t.Fatalf("dependency_violation warnings = %+v", violations)
	}
	projLate := warningsByKind(tl.Warnings, todos.WarningProjectLate)
	if len(projLate) != 1 || projLate[0].TaskID != 0 || projLate[0].Severity != todos.SeverityError {
		t.Fatalf("project_late warnings = %+v", projLate)
	}
	if len(tl.Warnings) != 7 {
		t.Fatalf("total warnings = %d: %+v", len(tl.Warnings), tl.Warnings)
	}
	if tl.RangeStart != "2026-03-01" || tl.RangeEnd != "2026-03-22" {
		t.Fatalf("range = %q..%q", tl.RangeStart, tl.RangeEnd)
	}
}

func TestComputeTimelineTieBreakDoneBlockerAndEmpty(t *testing.T) {
	meta := todos.ProjectTimelineMeta{ID: 1, Name: "Tie", Status: "active"}
	// Two equal-weight critical chains; the one ending at the lower task id wins.
	tie := todos.ComputeTimeline(todos.TimelineInput{
		Meta:  meta,
		Today: "2026-03-10",
		Tasks: []todos.TimelineTask{
			{ID: 4, Title: "Path B2", Status: "open", StartDate: "2026-03-05", DueDate: "2026-03-06"},
			{ID: 3, Title: "Path B1", Status: "open", StartDate: "2026-03-01", DueDate: "2026-03-01"},
			{ID: 2, Title: "Path A2", Status: "open", StartDate: "2026-03-05", DueDate: "2026-03-05"},
			{ID: 1, Title: "Path A1", Status: "open", StartDate: "2026-03-01", DueDate: "2026-03-02"},
		},
		Dependencies: []todos.TaskDependency{
			{ID: 1, TaskID: 2, DependsOnTaskID: 1},
			{ID: 2, TaskID: 4, DependsOnTaskID: 3},
		},
	})
	if len(tie.CriticalPath) != 2 || tie.CriticalPath[0] != 1 || tie.CriticalPath[1] != 2 || tie.CriticalDays != 3 {
		t.Fatalf("tie critical path = %v (%d days)", tie.CriticalPath, tie.CriticalDays)
	}
	if t3, _ := findTimelineTask(tie, 3); t3.Critical {
		t.Fatalf("task 3 should not be critical: %+v", t3)
	}

	// Completed blockers no longer constrain schedules or block dependents, but
	// still belong to the weighted critical chain.
	done := todos.ComputeTimeline(todos.TimelineInput{
		Meta:  meta,
		Today: "2026-03-10",
		Tasks: []todos.TimelineTask{
			{ID: 1, Title: "Done prep", Status: "done"},
			{ID: 2, Title: "Follow-up", Status: "open", StartDate: "2026-03-10", DueDate: "2026-03-12"},
		},
		Dependencies: []todos.TaskDependency{{ID: 1, TaskID: 2, DependsOnTaskID: 1}},
	})
	t2, _ := findTimelineTask(done, 2)
	if t2.ProjectedStart != "2026-03-10" || t2.ProjectedEnd != "2026-03-12" || t2.ProjectedLate || t2.Blocked || len(t2.BlockedBy) != 0 || t2.SlackDays != 0 {
		t.Fatalf("done-blocker dependent = %+v", t2)
	}
	if len(done.Warnings) != 0 {
		t.Fatalf("done-blocker warnings = %+v", done.Warnings)
	}
	if len(done.CriticalPath) != 2 || done.CriticalPath[0] != 1 || done.CriticalPath[1] != 2 || done.CriticalDays != 4 {
		t.Fatalf("done-blocker critical = %v (%d days)", done.CriticalPath, done.CriticalDays)
	}

	// Empty project with a past project due date is not late (no work left).
	empty := todos.ComputeTimeline(todos.TimelineInput{
		Meta:  todos.ProjectTimelineMeta{ID: 2, Name: "Empty", Status: "active", DueDate: "2026-03-01"},
		Today: "2026-03-10",
	})
	if len(empty.Tasks) != 0 || len(empty.Dependencies) != 0 || len(empty.CriticalPath) != 0 || len(empty.Warnings) != 0 {
		t.Fatalf("empty timeline = %+v", empty)
	}
	if empty.CriticalDays != 0 || empty.ProjectedEndDate != "" || empty.ProjectLate {
		t.Fatalf("empty computed fields = %+v", empty)
	}
	if empty.RangeStart != "2026-03-01" || empty.RangeEnd != "2026-03-10" {
		t.Fatalf("empty range = %q..%q", empty.RangeStart, empty.RangeEnd)
	}

	// No-dependency single task: critical path is the task itself and duration
	// is inclusive (start..due).
	single := todos.ComputeTimeline(todos.TimelineInput{
		Meta:  meta,
		Today: "2026-03-10",
		Tasks: []todos.TimelineTask{{ID: 9, Title: "Solo", Status: "open", StartDate: "2026-03-10", DueDate: "2026-03-13"}},
	})
	if len(single.CriticalPath) != 1 || single.CriticalPath[0] != 9 || single.CriticalDays != 4 {
		t.Fatalf("single critical = %v (%d)", single.CriticalPath, single.CriticalDays)
	}
	solo, _ := findTimelineTask(single, 9)
	if solo.DurationDays != 4 || solo.ProjectedStart != "2026-03-10" || solo.ProjectedEnd != "2026-03-13" || solo.SlackDays != 0 || !solo.Critical {
		t.Fatalf("solo = %+v", solo)
	}
}

func TestComputeTimelineLargeGraph(t *testing.T) {
	const n = 1200
	tasks := make([]todos.TimelineTask, 0, n)
	deps := make([]todos.TaskDependency, 0, n-1)
	for i := 1; i <= n; i++ {
		tasks = append(tasks, todos.TimelineTask{
			ID: int64(i), Title: fmt.Sprintf("Chain task %d", i), Status: "open",
		})
		if i > 1 {
			deps = append(deps, todos.TaskDependency{
				ID: int64(i - 1), TaskID: int64(i), DependsOnTaskID: int64(i - 1),
			})
		}
	}
	tl := todos.ComputeTimeline(todos.TimelineInput{
		Meta:         todos.ProjectTimelineMeta{ID: 1, Name: "Large", Status: "active"},
		Today:        "2026-01-01",
		Tasks:        tasks,
		Dependencies: deps,
	})
	if len(tl.Tasks) != n || len(tl.Dependencies) != n-1 {
		t.Fatalf("large timeline tasks/deps = %d/%d", len(tl.Tasks), len(tl.Dependencies))
	}
	if len(tl.CriticalPath) != n || tl.CriticalDays != n {
		t.Fatalf("large timeline critical path len=%d days=%d, want %d", len(tl.CriticalPath), tl.CriticalDays, n)
	}
	for _, w := range tl.Warnings {
		if w.Kind == todos.WarningCycle {
			t.Fatalf("unexpected cycle warning in acyclic large graph: %+v", w)
		}
	}
	// Projecting 1200 chained one-day tasks pushes dependencies out linearly.
	last, ok := findTimelineTask(tl, n)
	if !ok || last.ProjectedStart != "2029-04-14" || !last.Critical || !last.Blocked {
		t.Fatalf("large timeline last task = %+v (ok=%v)", last, ok)
	}
	if tl.ProjectedEndDate != "2029-04-14" {
		t.Fatalf("large timeline projected end = %q", tl.ProjectedEndDate)
	}
}

func TestProjectTimelineServiceIntegration(t *testing.T) {
	ts, ps := newEnv(t)
	p, err := ps.CreateProject(projects.ProjectInput{
		Name: "Spring Launch", Color: "#157f52", StartDate: "2026-04-01", DueDate: "2026-04-20",
	})
	if err != nil {
		t.Fatal(err)
	}
	mustTask := func(in todos.TaskInput) todos.Task {
		t.Helper()
		card, err := ts.CreateTask(in)
		if err != nil {
			t.Fatal(err)
		}
		return card
	}
	a := mustTask(todos.TaskInput{Title: "A", ProjectID: p.ID, StartDate: "2026-04-01", DueDate: "2026-04-03"})
	d := mustTask(todos.TaskInput{Title: "D", ProjectID: p.ID, StartDate: "2026-04-01", DueDate: "2026-04-02", Status: "done"})
	b := mustTask(todos.TaskInput{Title: "B", ProjectID: p.ID, StartDate: "2026-04-04", DueDate: "2026-04-06"})
	c := mustTask(todos.TaskInput{Title: "C", ProjectID: p.ID})
	e := mustTask(todos.TaskInput{Title: "E canceled", ProjectID: p.ID, Status: "canceled", StartDate: "2026-04-02", DueDate: "2026-04-03"})
	mustTask(todos.TaskInput{Title: "Standalone", StartDate: "2026-04-01", DueDate: "2026-04-02"})

	if _, err := ts.AddTaskDependency(b.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.AddTaskDependency(c.ID, b.ID); err != nil {
		t.Fatal(err)
	}

	tl, err := ts.GetProjectTimeline(p.ID, "2026-04-05")
	if err != nil {
		t.Fatal(err)
	}
	if tl.ProjectID != p.ID || tl.ProjectName != "Spring Launch" || tl.ProjectStatus != "active" ||
		tl.ProjectStartDate != "2026-04-01" || tl.ProjectDueDate != "2026-04-20" || tl.ProjectColor != "#157f52" {
		t.Fatalf("timeline meta = %+v", tl)
	}
	if len(tl.Tasks) != 5 || len(tl.Dependencies) != 2 {
		t.Fatalf("timeline tasks/deps = %d/%d", len(tl.Tasks), len(tl.Dependencies))
	}
	// Order: start 04-01 (D due 04-02, A due 04-03, E due 04-03? E id greater),
	// then B 04-04, then C (no dates).
	wantOrder := []int64{d.ID, a.ID, e.ID, b.ID, c.ID}
	for i, want := range wantOrder {
		if tl.Tasks[i].ID != want {
			t.Fatalf("timeline order at %d = %d, want %d", i, tl.Tasks[i].ID, want)
		}
	}
	if tl.Tasks[0].ID != wantOrder[0] {
		t.Fatalf("unexpected first task")
	}
	taskC, _ := findTimelineTask(tl, c.ID)
	if taskC.ProjectedStart != "2026-04-07" || taskC.ProjectedEnd != "2026-04-07" || !taskC.MissingDates || !taskC.Blocked || !taskC.Critical {
		t.Fatalf("task C = %+v", taskC)
	}
	taskE, _ := findTimelineTask(tl, e.ID)
	if taskE.Critical {
		t.Fatalf("canceled task should not be critical: %+v", taskE)
	}
	if len(tl.CriticalPath) != 3 || tl.CriticalPath[0] != a.ID || tl.CriticalPath[1] != b.ID || tl.CriticalPath[2] != c.ID || tl.CriticalDays != 7 {
		t.Fatalf("critical = %v (%d)", tl.CriticalPath, tl.CriticalDays)
	}
	if tl.ProjectedEndDate != "2026-04-07" || tl.ProjectLate {
		t.Fatalf("projected end = %q late = %v", tl.ProjectedEndDate, tl.ProjectLate)
	}
	missing := warningsByKind(tl.Warnings, todos.WarningMissingDates)
	overdue := warningsByKind(tl.Warnings, todos.WarningOverdue)
	if len(tl.Warnings) != 2 || len(missing) != 1 || missing[0].TaskID != c.ID || len(overdue) != 1 || overdue[0].TaskID != a.ID {
		t.Fatalf("warnings = %+v", tl.Warnings)
	}
	if tl.Dependencies[0].TaskTitle != "B" || tl.Dependencies[0].DependsOnTitle != "A" || tl.Dependencies[1].TaskTitle != "C" || tl.Dependencies[1].DependsOnTitle != "B" {
		t.Fatalf("dependency enrichment = %+v", tl.Dependencies)
	}

	// Project without tasks yields an empty, valid timeline.
	empty, err := ps.CreateProject(projects.ProjectInput{Name: "Empty"})
	if err != nil {
		t.Fatal(err)
	}
	etl, err := ts.GetProjectTimeline(empty.ID, "2026-04-05")
	if err != nil {
		t.Fatal(err)
	}
	if etl.Tasks == nil || etl.Dependencies == nil || etl.Warnings == nil || etl.CriticalPath == nil {
		t.Fatalf("empty timeline slices should be non-nil: %+v", etl)
	}
	if len(etl.Tasks) != 0 || len(etl.Warnings) != 0 || etl.ProjectedEndDate != "" || etl.ProjectLate {
		t.Fatalf("empty timeline = %+v", etl)
	}

	// Errors.
	if _, err := ts.GetProjectTimeline(0, "2026-04-05"); err == nil {
		t.Fatal("expected project required error")
	}
	if _, err := ts.GetProjectTimeline(999999, "2026-04-05"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected project not found, got %v", err)
	}
	if _, err := ts.GetProjectTimeline(p.ID, "04/05/2026"); err == nil || !strings.Contains(err.Error(), "today") {
		t.Fatalf("expected today format error, got %v", err)
	}
	// Empty today defaults without error.
	if _, err := ts.GetProjectTimeline(p.ID, ""); err != nil {
		t.Fatal(err)
	}
}
