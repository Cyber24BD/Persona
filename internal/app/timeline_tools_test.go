package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"persona/internal/ai"
	"persona/internal/modules/projects"
	"persona/internal/modules/todos"
)

func rawArg(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTimelineToolsReadWriteUndoAndValidation(t *testing.T) {
	rt := newClearRuntime(t)
	reg := ai.NewRegistry()
	registerTimelineTools(reg, rt.Todos)

	for _, name := range []string{"project_timeline", "tasks_list_dependencies", "tasks_list_blocked"} {
		tool, ok := reg.Get(name)
		if !ok || tool.Kind != ai.KindRead {
			t.Fatalf("read tool %s missing or wrong kind: %+v", name, tool)
		}
	}
	timelineTool, _ := reg.Get("project_timeline")
	if timelineTool.Module != "projects" {
		t.Fatalf("project_timeline module = %q", timelineTool.Module)
	}
	addTool, ok := reg.Get("tasks_add_dependency")
	if !ok || addTool.Kind != ai.KindWrite || addTool.Undo == nil {
		t.Fatalf("tasks_add_dependency incomplete: %+v", addTool)
	}
	removeTool, ok := reg.Get("tasks_remove_dependency")
	if !ok || removeTool.Kind != ai.KindDelete || removeTool.Undo == nil || removeTool.Snapshot == nil {
		t.Fatalf("tasks_remove_dependency incomplete: %+v", removeTool)
	}
	setDatesTool, ok := reg.Get("tasks_set_dates")
	if !ok || setDatesTool.Kind != ai.KindWrite || setDatesTool.Undo == nil || setDatesTool.Snapshot == nil {
		t.Fatalf("tasks_set_dates incomplete: %+v", setDatesTool)
	}

	p, err := rt.Projects.CreateProject(projects.ProjectInput{Name: "Tool Timeline", StartDate: "2026-06-01", DueDate: "2026-06-20"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := rt.Todos.CreateTask(todos.TaskInput{Title: "A", ProjectID: p.ID, StartDate: "2026-06-01", DueDate: "2026-06-03"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := rt.Todos.CreateTask(todos.TaskInput{Title: "B", ProjectID: p.ID, StartDate: "2026-06-02", DueDate: "2026-06-05"})
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	// Add dependency A depends on B and undo it, then re-add via handler.
	res, err := addTool.Handler(ctx, rawArg(t, map[string]any{"taskId": a.ID, "dependsOnTaskId": b.ID}))
	if err != nil {
		t.Fatal(err)
	}
	dep, ok := res.(todos.TaskDependency)
	if !ok || dep.ID <= 0 || dep.TaskID != a.ID || dep.DependsOnTaskID != b.ID {
		t.Fatalf("add dependency result = %#v", res)
	}
	afterDep, _ := json.Marshal(dep)
	if err := addTool.Undo(ctx, nil, afterDep); err != nil {
		t.Fatal(err)
	}
	if left, err := rt.Todos.ListProjectDependencies(p.ID); err != nil || len(left) != 0 {
		t.Fatalf("undo add dependency left %+v, %v", left, err)
	}
	res, err = addTool.Handler(ctx, rawArg(t, map[string]any{"taskId": a.ID, "dependsOnTaskId": b.ID}))
	if err != nil {
		t.Fatal(err)
	}
	dep = res.(todos.TaskDependency)

	// Duplicate and cycle errors bubble up through the handler.
	if _, err := addTool.Handler(ctx, rawArg(t, map[string]any{"taskId": a.ID, "dependsOnTaskId": b.ID})); err == nil {
		t.Fatal("expected duplicate dependency error")
	}
	if _, err := addTool.Handler(ctx, rawArg(t, map[string]any{"taskId": b.ID, "dependsOnTaskId": a.ID})); err == nil || !strings.Contains(strings.ToLower(err.Error()), "circular") {
		t.Fatalf("expected circular dependency error, got %v", err)
	}

	// List dependencies through the read tool.
	listDepsTool, _ := reg.Get("tasks_list_dependencies")
	res, err = listDepsTool.Handler(ctx, rawArg(t, map[string]any{"taskId": a.ID}))
	if err != nil {
		t.Fatal(err)
	}
	deps, ok := res.(todos.TaskDependencies)
	if !ok || len(deps.BlockedBy) != 1 || deps.BlockedBy[0].DependsOnTitle != "B" || len(deps.Blocks) != 0 {
		t.Fatalf("list dependencies = %#v", res)
	}

	// Blocked list and timeline reads.
	blockedTool, _ := reg.Get("tasks_list_blocked")
	res, err = blockedTool.Handler(ctx, rawArg(t, map[string]any{"today": "2026-06-01"}))
	if err != nil {
		t.Fatal(err)
	}
	blocked, ok := res.([]todos.BlockedTask)
	if !ok || len(blocked) != 1 || blocked[0].TaskID != a.ID || len(blocked[0].Blockers) != 1 || blocked[0].Blockers[0].TaskID != b.ID {
		t.Fatalf("blocked list = %#v", res)
	}
	res, err = timelineTool.Handler(ctx, rawArg(t, map[string]any{"projectId": p.ID, "today": "2026-06-01"}))
	if err != nil {
		t.Fatal(err)
	}
	tl, ok := res.(todos.ProjectTimeline)
	if !ok || tl.ProjectID != p.ID || len(tl.Tasks) != 2 || len(tl.Dependencies) != 1 || len(tl.CriticalPath) != 2 {
		t.Fatalf("project timeline = %#v", res)
	}
	foundViolation := false
	for _, w := range tl.Warnings {
		if w.Kind == todos.WarningDependencyViolation && w.TaskID == a.ID {
			foundViolation = true
		}
	}
	if !foundViolation {
		t.Fatalf("expected dependency_violation warning: %+v", tl.Warnings)
	}
	// Missing projectId is rejected.
	if _, err := timelineTool.Handler(ctx, json.RawMessage(`{}`)); err == nil {
		t.Fatal("expected projectId required error")
	}

	// tasks_set_dates updates only the supplied dates and undo restores them.
	before, err := setDatesTool.Snapshot(ctx, rawArg(t, map[string]any{"id": a.ID}))
	if err != nil {
		t.Fatal(err)
	}
	res, err = setDatesTool.Handler(ctx, rawArg(t, map[string]any{"id": a.ID, "dueDate": "2026-06-08"}))
	if err != nil {
		t.Fatal(err)
	}
	upd, ok := res.(todos.Task)
	if !ok || upd.StartDate != "2026-06-01" || upd.DueDate != "2026-06-08" {
		t.Fatalf("set dates result = %#v", res)
	}
	if _, err := setDatesTool.Handler(ctx, rawArg(t, map[string]any{"id": a.ID, "startDate": "2026-06-09"})); err == nil {
		t.Fatal("expected start after due validation error")
	}
	after, _ := json.Marshal(upd)
	if err := setDatesTool.Undo(ctx, before, after); err != nil {
		t.Fatal(err)
	}
	restored, err := rt.Todos.GetTask(a.ID)
	if err != nil || restored.StartDate != "2026-06-01" || restored.DueDate != "2026-06-03" {
		t.Fatalf("restored dates = %+v, %v", restored, err)
	}

	// tasks_remove_dependency by pair snapshots the edge and undo re-adds it.
	snapArgs := rawArg(t, map[string]any{"taskId": a.ID, "dependsOnTaskId": b.ID})
	snap, err := removeTool.Snapshot(ctx, snapArgs)
	if err != nil {
		t.Fatal(err)
	}
	res, err = removeTool.Handler(ctx, snapArgs)
	if err != nil {
		t.Fatal(err)
	}
	deleted, ok := res.(map[string]any)
	if !ok || deleted["deleted"] != true {
		t.Fatalf("remove dependency result = %#v", res)
	}
	if left, _ := rt.Todos.ListTaskDependencies(a.ID); len(left.BlockedBy) != 0 {
		t.Fatalf("dependency not removed: %+v", left)
	}
	if err := removeTool.Undo(ctx, snap, nil); err != nil {
		t.Fatal(err)
	}
	restoredDeps, _ := rt.Todos.ListTaskDependencies(a.ID)
	if len(restoredDeps.BlockedBy) != 1 || restoredDeps.BlockedBy[0].TaskID != a.ID || restoredDeps.BlockedBy[0].DependsOnTaskID != b.ID {
		t.Fatalf("undo remove dependency did not restore edge: %+v", restoredDeps)
	}
	// Removing by edge id also works.
	res, err = removeTool.Handler(ctx, rawArg(t, map[string]any{"id": restoredDeps.BlockedBy[0].ID}))
	if err != nil {
		t.Fatal(err)
	}
	if left, _ := rt.Todos.ListTaskDependencies(a.ID); len(left.BlockedBy) != 0 {
		t.Fatalf("dependency not removed by id: %+v", left)
	}
	if _, err := removeTool.Handler(ctx, rawArg(t, map[string]any{"id": restoredDeps.BlockedBy[0].ID})); err == nil {
		t.Fatal("expected removing a missing dependency to error")
	}
	_ = dep
}
