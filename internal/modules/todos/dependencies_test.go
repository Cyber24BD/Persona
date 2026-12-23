package todos_test

import (
	"strings"
	"sync"
	"testing"

	"persona/internal/modules/projects"
	"persona/internal/modules/todos"
)

func TestTaskStartDateCRUDValidationAndRepeatShift(t *testing.T) {
	ts, ps := newEnv(t)
	p, err := ps.CreateProject(projects.ProjectInput{Name: "Timeline"})
	if err != nil {
		t.Fatal(err)
	}

	// Invalid formats and inverted ranges are rejected.
	if _, err := ts.CreateTask(todos.TaskInput{Title: "Bad start", StartDate: "2026/01/05"}); err == nil || !strings.Contains(err.Error(), "start date") {
		t.Fatalf("expected start date format error, got %v", err)
	}
	if _, err := ts.CreateTask(todos.TaskInput{Title: "Inverted", StartDate: "2026-02-05", DueDate: "2026-02-01"}); err == nil {
		t.Fatal("expected start after due to fail on create")
	}

	task, err := ts.CreateTask(todos.TaskInput{
		Title: "Build", ProjectID: p.ID, StartDate: "2026-02-01", DueDate: "2026-02-05", Priority: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if task.StartDate != "2026-02-01" || task.DueDate != "2026-02-05" {
		t.Fatalf("start/due = %q/%q", task.StartDate, task.DueDate)
	}
	got, err := ts.GetTask(task.ID)
	if err != nil || got.StartDate != "2026-02-01" {
		t.Fatalf("GetTask start = %q, %v", got.StartDate, err)
	}
	list, err := ts.ListTasks(todos.TaskFilter{View: "project", ProjectID: p.ID})
	if err != nil || len(list) != 1 || list[0].StartDate != "2026-02-01" {
		t.Fatalf("ListTasks start = %+v, %v", list, err)
	}

	// Empty dates stay allowed; start-only and due-only are fine.
	if _, err := ts.CreateTask(todos.TaskInput{Title: "Start only", StartDate: "2026-02-10"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.CreateTask(todos.TaskInput{Title: "Due only", DueDate: "2026-02-10"}); err != nil {
		t.Fatal(err)
	}

	// Update validates range and can clear the start date.
	if _, err := ts.UpdateTask(todos.TaskInput{ID: task.ID, Title: "Build", ProjectID: p.ID, DueDate: "2026-02-05", StartDate: "2026-02-06"}); err == nil {
		t.Fatal("expected start after due to fail on update")
	}
	upd, err := ts.UpdateTask(todos.TaskInput{ID: task.ID, Title: "Build", ProjectID: p.ID, StartDate: "2026-02-02", DueDate: "2026-02-07"})
	if err != nil || upd.StartDate != "2026-02-02" || upd.DueDate != "2026-02-07" {
		t.Fatalf("update = %+v, %v", upd, err)
	}
	cleared, err := ts.UpdateTask(todos.TaskInput{ID: task.ID, Title: "Build", ProjectID: p.ID, DueDate: "2026-02-07"})
	if err != nil || cleared.StartDate != "" {
		t.Fatalf("cleared start = %q, %v", cleared.StartDate, err)
	}

	// Repeating task: start date shifts by the same delta as the due date.
	repeat, err := ts.CreateTask(todos.TaskInput{
		Title: "Weekly report", StartDate: "2026-01-05", DueDate: "2026-01-07", RepeatRule: "weekly",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.CompleteTask(repeat.ID); err != nil {
		t.Fatal(err)
	}
	var next *todos.Task
	all, _ := ts.ListTasks(todos.TaskFilter{View: "all"})
	for i := range all {
		if all[i].Title == "Weekly report" && all[i].Status == "open" {
			next = &all[i]
		}
	}
	if next == nil {
		t.Fatal("next repeating occurrence not found")
	}
	if next.DueDate != "2026-01-14" {
		t.Fatalf("next due = %q, want 2026-01-14", next.DueDate)
	}
	if next.StartDate != "2026-01-12" {
		t.Fatalf("next start = %q, want 2026-01-12", next.StartDate)
	}

	// Repeating task with only a due date keeps the next start empty.
	dueOnly, err := ts.CreateTask(todos.TaskInput{Title: "Due only repeat", DueDate: "2026-01-07", RepeatRule: "weekly"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.CompleteTask(dueOnly.ID); err != nil {
		t.Fatal(err)
	}
	open, _ := ts.ListTasks(todos.TaskFilter{View: "all"})
	foundDueOnly := false
	for i := range open {
		if open[i].Title == "Due only repeat" && open[i].Status == "open" {
			foundDueOnly = true
			if open[i].StartDate != "" {
				t.Fatalf("due-only repeat start = %q, want empty", open[i].StartDate)
			}
			if open[i].DueDate != "2026-01-14" {
				t.Fatalf("due-only repeat due = %q", open[i].DueDate)
			}
		}
	}
	if !foundDueOnly {
		t.Fatal("due-only repeat next occurrence not found")
	}

	// Repeating task with only a start date keeps the start date unchanged
	// (there is no due-date delta to shift by).
	startOnly, err := ts.CreateTask(todos.TaskInput{Title: "Start only repeat", StartDate: "2026-01-05", RepeatRule: "weekly"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.CompleteTask(startOnly.ID); err != nil {
		t.Fatal(err)
	}
	open, _ = ts.ListTasks(todos.TaskFilter{View: "all"})
	foundStartOnly := false
	for i := range open {
		if open[i].Title == "Start only repeat" && open[i].Status == "open" {
			foundStartOnly = true
			if open[i].StartDate != "2026-01-05" {
				t.Fatalf("start-only repeat start = %q, want unchanged 2026-01-05", open[i].StartDate)
			}
		}
	}
	if !foundStartOnly {
		t.Fatal("start-only repeat next occurrence not found")
	}
}

func TestConcurrentOppositeDependenciesCannotFormCycle(t *testing.T) {
	ts, ps := newEnv(t)
	p, err := ps.CreateProject(projects.ProjectInput{Name: "Race"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := ts.CreateTask(todos.TaskInput{Title: "A", ProjectID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	b, err := ts.CreateTask(todos.TaskInput{Title: "B", ProjectID: p.ID})
	if err != nil {
		t.Fatal(err)
	}

	type result struct {
		err error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, err := ts.AddTaskDependency(a.ID, b.ID)
		results <- result{err: err}
	}()
	go func() {
		defer wg.Done()
		_, err := ts.AddTaskDependency(b.ID, a.ID)
		results <- result{err: err}
	}()
	wg.Wait()
	close(results)
	okCount, errCount := 0, 0
	for r := range results {
		if r.err == nil {
			okCount++
		} else {
			errCount++
		}
	}
	if okCount != 1 || errCount != 1 {
		t.Fatalf("opposite concurrent dependencies: ok=%d err=%d, want exactly one success", okCount, errCount)
	}
	deps, err := ts.ListProjectDependencies(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(deps) != 1 {
		t.Fatalf("dependencies after race = %+v, want one edge", deps)
	}
}

func TestTaskDependencyCRUDAndValidation(t *testing.T) {
	ts, ps := newEnv(t)
	p1, err := ps.CreateProject(projects.ProjectInput{Name: "P1"})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := ps.CreateProject(projects.ProjectInput{Name: "P2"})
	if err != nil {
		t.Fatal(err)
	}

	mustTask := func(in todos.TaskInput) todos.Task {
		t.Helper()
		task, err := ts.CreateTask(in)
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	a := mustTask(todos.TaskInput{Title: "A", ProjectID: p1.ID, StartDate: "2026-02-05", DueDate: "2026-02-08"})
	b := mustTask(todos.TaskInput{Title: "B", ProjectID: p1.ID, StartDate: "2026-02-01", DueDate: "2026-02-04"})
	c := mustTask(todos.TaskInput{Title: "C", ProjectID: p1.ID})
	a2 := mustTask(todos.TaskInput{Title: "A2", ProjectID: p1.ID})
	d := mustTask(todos.TaskInput{Title: "D", ProjectID: p2.ID})
	s1 := mustTask(todos.TaskInput{Title: "S1"})
	s2 := mustTask(todos.TaskInput{Title: "S2"})

	// Validation: missing, self, cross-project.
	if _, err := ts.AddTaskDependency(0, b.ID); err == nil {
		t.Fatal("expected missing task error")
	}
	if _, err := ts.AddTaskDependency(a.ID, 0); err == nil {
		t.Fatal("expected missing blocker error")
	}
	if _, err := ts.AddTaskDependency(a.ID, 999999); err == nil {
		t.Fatal("expected unknown blocker error")
	}
	if _, err := ts.AddTaskDependency(999999, a.ID); err == nil {
		t.Fatal("expected unknown task error")
	}
	if _, err := ts.AddTaskDependency(a.ID, a.ID); err == nil || !strings.Contains(strings.ToLower(err.Error()), "itself") {
		t.Fatalf("expected self dependency error, got %v", err)
	}
	if _, err := ts.AddTaskDependency(a.ID, d.ID); err == nil || !strings.Contains(err.Error(), "same project") {
		t.Fatalf("expected cross-project error, got %v", err)
	}
	if _, err := ts.AddTaskDependency(a.ID, s1.ID); err == nil || !strings.Contains(err.Error(), "same project") {
		t.Fatalf("expected project/standalone error, got %v", err)
	}
	if _, err := ts.AddTaskDependency(s1.ID, a.ID); err == nil || !strings.Contains(err.Error(), "same project") {
		t.Fatalf("expected standalone/project error, got %v", err)
	}

	// Add valid edge A depends on B.
	dep, err := ts.AddTaskDependency(a.ID, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if dep.ID <= 0 || dep.TaskID != a.ID || dep.DependsOnTaskID != b.ID || dep.CreatedAt == "" {
		t.Fatalf("dependency = %+v", dep)
	}
	if dep.DependsOnTitle != "B" || dep.DependsOnStatus != "open" || dep.DependsOnDueDate != "2026-02-04" || dep.DependsOnStartDate != "2026-02-01" {
		t.Fatalf("blocker enrichment = %+v", dep)
	}
	if dep.TaskTitle != "A" || dep.TaskDueDate != "2026-02-08" {
		t.Fatalf("task enrichment = %+v", dep)
	}

	// Duplicate rejected.
	if _, err := ts.AddTaskDependency(a.ID, b.ID); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("expected duplicate error, got %v", err)
	}

	// Lists.
	depsA, err := ts.ListTaskDependencies(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(depsA.BlockedBy) != 1 || depsA.BlockedBy[0].ID != dep.ID || depsA.BlockedBy[0].DependsOnTitle != "B" || len(depsA.Blocks) != 0 {
		t.Fatalf("deps A = %+v", depsA)
	}
	depsB, err := ts.ListTaskDependencies(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(depsB.BlockedBy) != 0 || len(depsB.Blocks) != 1 || depsB.Blocks[0].ID != dep.ID || depsB.Blocks[0].TaskID != a.ID || depsB.Blocks[0].TaskTitle != "A" {
		t.Fatalf("deps B = %+v", depsB)
	}
	projectDeps, err := ts.ListProjectDependencies(p1.ID)
	if err != nil || len(projectDeps) != 1 || projectDeps[0].ID != dep.ID {
		t.Fatalf("project deps = %+v, %v", projectDeps, err)
	}
	if _, err := ts.ListTaskDependencies(0); err == nil {
		t.Fatal("expected missing task id error")
	}
	if _, err := ts.ListTaskDependencies(999999); err == nil {
		t.Fatal("expected unknown task error")
	}
	if _, err := ts.ListProjectDependencies(0); err == nil {
		t.Fatal("expected missing project id error")
	}

	// Remove by id, then by pair.
	if err := ts.RemoveTaskDependency(dep.ID); err != nil {
		t.Fatal(err)
	}
	if err := ts.RemoveTaskDependency(dep.ID); err == nil {
		t.Fatal("expected removing a missing dependency to fail")
	}
	depsA, _ = ts.ListTaskDependencies(a.ID)
	if len(depsA.BlockedBy) != 0 {
		t.Fatalf("deps after remove = %+v", depsA)
	}
	if _, err := ts.AddTaskDependency(a.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := ts.RemoveTaskDependencyPair(a.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := ts.RemoveTaskDependencyPair(a.ID, b.ID); err == nil {
		t.Fatal("expected removing a missing pair to fail")
	}

	// Cycles: direct and indirect.
	if _, err := ts.AddTaskDependency(a.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.AddTaskDependency(b.ID, a.ID); err == nil || !strings.Contains(strings.ToLower(err.Error()), "circular") {
		t.Fatalf("expected direct cycle error, got %v", err)
	}
	if _, err := ts.AddTaskDependency(b.ID, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.AddTaskDependency(c.ID, a.ID); err == nil || !strings.Contains(strings.ToLower(err.Error()), "circular") {
		t.Fatalf("expected indirect cycle error, got %v", err)
	}
	if _, pathErr := ts.AddTaskDependency(c.ID, a.ID); pathErr == nil || !strings.Contains(pathErr.Error(), "A") {
		t.Fatalf("cycle error should include task titles: %v", pathErr)
	}
	// Diamond is allowed: A2 depends on both B and C (B already depends on C).
	if _, err := ts.AddTaskDependency(a2.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.AddTaskDependency(a2.ID, c.ID); err != nil {
		t.Fatal(err)
	}

	// Standalone tasks may depend on each other.
	sdep, err := ts.AddTaskDependency(s1.ID, s2.ID)
	if err != nil {
		t.Fatalf("standalone dependency: %v", err)
	}
	if err := ts.RemoveTaskDependency(sdep.ID); err != nil {
		t.Fatal(err)
	}

	// Deleting a task cascades its dependency edges at the DB level.
	if err := ts.DeleteTask(b.ID); err != nil {
		t.Fatal(err)
	}
	if err := ts.DeleteTask(a.ID); err != nil {
		t.Fatal(err)
	}
	left, err := ts.ListProjectDependencies(p1.ID)
	if err != nil {
		t.Fatal(err)
	}
	// a2 -> c remains; edges touching a/b are gone.
	for _, e := range left {
		if e.TaskID == a.ID || e.DependsOnTaskID == b.ID || e.TaskID == b.ID || e.DependsOnTaskID == a.ID {
			t.Fatalf("edge survived task deletion: %+v", e)
		}
	}
	if len(left) != 1 || left[0].TaskID != a2.ID || left[0].DependsOnTaskID != c.ID {
		t.Fatalf("remaining project deps = %+v", left)
	}

	// Moving a task that still has dependencies to another project (or to
	// standalone) is rejected until the dependencies are removed.
	x := mustTask(todos.TaskInput{Title: "Move me", ProjectID: p1.ID})
	y := mustTask(todos.TaskInput{Title: "Partner", ProjectID: p1.ID})
	if _, err := ts.AddTaskDependency(x.ID, y.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.UpdateTask(todos.TaskInput{ID: x.ID, Title: "Move me", ProjectID: p2.ID}); err == nil || !strings.Contains(err.Error(), "remove dependencies") {
		t.Fatalf("expected move with dependencies to fail, got %v", err)
	}
	if _, err := ts.UpdateTask(todos.TaskInput{ID: x.ID, Title: "Move me", ProjectID: 0}); err == nil {
		t.Fatalf("expected move to standalone with dependencies to fail, got %v", err)
	}
	if err := ts.RemoveTaskDependencyPair(x.ID, y.ID); err != nil {
		t.Fatal(err)
	}
	moved, err := ts.UpdateTask(todos.TaskInput{ID: x.ID, Title: "Move me", ProjectID: p2.ID})
	if err != nil || moved.ProjectID != p2.ID {
		t.Fatalf("move after removing dependencies = %+v, %v", moved, err)
	}

	// Deleting the project removes its tasks and dependencies.
	if err := ps.DeleteProject(p1.ID); err != nil {
		t.Fatal(err)
	}
	left, err = ts.ListProjectDependencies(p1.ID)
	if err != nil || len(left) != 0 {
		t.Fatalf("deps after project delete = %+v, %v", left, err)
	}
}

func TestBlockedTasksListAndBlockerStatuses(t *testing.T) {
	ts, ps := newEnv(t)
	p, err := ps.CreateProject(projects.ProjectInput{Name: "Blocked Project", Color: "#0f7a7a"})
	if err != nil {
		t.Fatal(err)
	}
	mustTask := func(in todos.TaskInput) todos.Task {
		t.Helper()
		task, err := ts.CreateTask(in)
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	today := "2026-03-10"
	blocker := mustTask(todos.TaskInput{Title: "Blocker", ProjectID: p.ID, StartDate: "2026-03-01", DueDate: "2026-03-05"})
	blockedA := mustTask(todos.TaskInput{Title: "Blocked A", ProjectID: p.ID, DueDate: "2026-03-12"})
	blockedH := mustTask(todos.TaskInput{Title: "Blocked H", ProjectID: p.ID, DueDate: "2026-03-09"})
	doneBlocker := mustTask(todos.TaskInput{Title: "Done blocker", ProjectID: p.ID, Status: "done"})
	canceledBlocker := mustTask(todos.TaskInput{Title: "Canceled blocker", ProjectID: p.ID, Status: "canceled"})
	notBlocked := mustTask(todos.TaskInput{Title: "Free task", ProjectID: p.ID})
	blockedByDone := mustTask(todos.TaskInput{Title: "After done", ProjectID: p.ID})
	blockedByCanceled := mustTask(todos.TaskInput{Title: "After canceled", ProjectID: p.ID})

	if _, err := ts.AddTaskDependency(blockedA.ID, blocker.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.AddTaskDependency(blockedH.ID, blocker.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.AddTaskDependency(blockedH.ID, doneBlocker.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.AddTaskDependency(blockedByDone.ID, doneBlocker.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.AddTaskDependency(blockedByCanceled.ID, canceledBlocker.ID); err != nil {
		t.Fatal(err)
	}

	list, err := ts.ListBlockedTasks(today)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("blocked tasks = %+v, want Blocked H and Blocked A", list)
	}
	// Ordered by due date: Blocked H (03-09) then Blocked A (03-12).
	if list[0].TaskID != blockedH.ID || list[1].TaskID != blockedA.ID {
		t.Fatalf("blocked order = %d, %d", list[0].TaskID, list[1].TaskID)
	}
	h := list[0]
	if h.ProjectID != p.ID || h.ProjectName != "Blocked Project" || h.ProjectColor != "#0f7a7a" {
		t.Fatalf("project enrichment = %+v", h)
	}
	if !h.Overdue || h.TaskDueDate != "2026-03-09" {
		t.Fatalf("blocked H overdue = %v due = %q", h.Overdue, h.TaskDueDate)
	}
	// Only open blockers count: done blocker of Blocked H is not listed.
	if len(h.Blockers) != 1 || h.Blockers[0].TaskID != blocker.ID || h.Blockers[0].Title != "Blocker" {
		t.Fatalf("blocked H blockers = %+v", h.Blockers)
	}
	if !h.Blockers[0].Overdue || h.Blockers[0].DueDate != "2026-03-05" {
		t.Fatalf("blocker overdue = %+v", h.Blockers[0])
	}
	a := list[1]
	if a.Overdue || a.TaskTitle != "Blocked A" || len(a.Blockers) != 1 {
		t.Fatalf("blocked A = %+v", a)
	}
	for _, bt := range list {
		if bt.TaskID == notBlocked.ID || bt.TaskID == blockedByDone.ID || bt.TaskID == blockedByCanceled.ID {
			t.Fatalf("unexpected blocked task: %+v", bt)
		}
	}

	// Completing the blocker unblocks dependents.
	if _, err := ts.CompleteTask(blocker.ID); err != nil {
		t.Fatal(err)
	}
	list, err = ts.ListBlockedTasks(today)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("blocked after completion = %+v", list)
	}

	// Invalid today is rejected; empty today is accepted.
	if _, err := ts.ListBlockedTasks("not-a-date"); err == nil {
		t.Fatal("expected invalid today error")
	}
	if _, err := ts.ListBlockedTasks(""); err != nil {
		t.Fatal(err)
	}
}
