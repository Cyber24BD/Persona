package planner_test

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"persona/internal/modules"
	"persona/internal/modules/planner"
	"persona/internal/store"
)

type fakeTasks struct {
	tasks    map[int64]planner.TaskBrief
	done     map[int64]bool
	complete int
	reopen   int
}

func (f *fakeTasks) TaskBrief(id int64) (planner.TaskBrief, error) {
	if t, ok := f.tasks[id]; ok {
		return t, nil
	}
	return planner.TaskBrief{}, errors.New("not found")
}

func (f *fakeTasks) ListOpenTasks() ([]planner.TaskBrief, error) {
	out := []planner.TaskBrief{}
	for _, t := range f.tasks {
		if t.Status == "open" {
			out = append(out, t)
		}
	}
	return out, nil
}

func (f *fakeTasks) CompleteTask(id int64) error {
	f.complete++
	f.done[id] = true
	return nil
}

func (f *fakeTasks) UncompleteTask(id int64) error {
	f.reopen++
	f.done[id] = false
	return nil
}

func newPlanner(t *testing.T, withTasks bool) (*planner.Service, *fakeTasks) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	svc := planner.NewService(st)
	reg := modules.NewRegistry(planner.NewModule(svc))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	tasks := &fakeTasks{tasks: map[int64]planner.TaskBrief{}, done: map[int64]bool{}}
	if withTasks {
		tasks.tasks[7] = planner.TaskBrief{ID: 7, Title: "Write report", Status: "open", Priority: 2, ProjectName: "Work", ProjectColor: "#2856b8"}
		tasks.tasks[8] = planner.TaskBrief{ID: 8, Title: "Done task", Status: "done"}
		svc.SetTaskDirectory(tasks)
	}
	return svc, tasks
}

func TestPlannerCRUDAndStats(t *testing.T) {
	svc, _ := newPlanner(t, false)
	date := "2026-12-23"
	b, err := svc.CreateBlock(planner.BlockInput{Date: date, StartMin: 540, EndMin: 630, Title: "Deep work", Kind: "focus", NotesMD: "No notifications"})
	if err != nil {
		t.Fatal(err)
	}
	if b.ID <= 0 || b.Color == "" || b.Kind != "focus" || b.Done {
		t.Fatalf("unexpected block: %+v", b)
	}
	second, err := svc.CreateBlock(planner.BlockInput{Date: date, StartMin: 630, EndMin: 660, Title: "Break", Kind: "break"})
	if err != nil {
		t.Fatal(err)
	}
	// Touching edges do not overlap.
	day, err := svc.ListDay(date)
	if err != nil {
		t.Fatal(err)
	}
	if day.BlockCount != 2 || day.PlannedMin != 120 || day.FreeMin != 1320 || day.Earliest != 540 || day.Latest != 660 {
		t.Fatalf("unexpected day stats: %+v", day)
	}
	if day.Blocks[0].ID != b.ID || day.Blocks[1].ID != second.ID {
		t.Fatalf("blocks not sorted by start: %+v", day.Blocks)
	}
	// Defaults to today when date is empty.
	today, err := svc.ListDay("")
	if err != nil || len(today.Date) != 10 {
		t.Fatalf("today plan: %+v err=%v", today, err)
	}

	b.Done = true
	updated, err := svc.UpdateBlock(planner.BlockInput{
		ID: b.ID, Date: date, StartMin: 510, EndMin: 600, Title: "Deep work v2",
		NotesMD: "Updated", Kind: "focus", Color: b.Color, Done: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !updated.Done || updated.StartMin != 510 || updated.Title != "Deep work v2" {
		t.Fatalf("update failed: %+v", updated)
	}
	day, _ = svc.ListDay(date)
	if day.DoneCount != 1 || day.PlannedMin != 120 {
		t.Fatalf("stats after update: %+v", day)
	}

	// SetDone toggles back.
	reopened, err := svc.SetDone(b.ID, false)
	if err != nil || reopened.Done {
		t.Fatalf("reopen: %+v err=%v", reopened, err)
	}

	// Move to another day.
	moved, err := svc.UpdateBlock(planner.BlockInput{
		ID: second.ID, Date: "2026-12-24", StartMin: 1000, EndMin: 1030, Title: "Break",
		Kind: "break", Color: second.Color,
	})
	if err != nil || moved.Date != "2026-12-24" {
		t.Fatalf("move: %+v err=%v", moved, err)
	}
	day, _ = svc.ListDay(date)
	if day.BlockCount != 1 || day.PlannedMin != 90 {
		t.Fatalf("stats after move: %+v", day)
	}
	other, _ := svc.ListDay("2026-12-24")
	if other.BlockCount != 1 || other.PlannedMin != 30 {
		t.Fatalf("other day: %+v", other)
	}

	got, err := svc.GetBlock(b.ID)
	if err != nil || got.Title != "Deep work v2" {
		t.Fatalf("get: %+v err=%v", got, err)
	}
	if err := svc.DeleteBlock(b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetBlock(b.ID); err == nil {
		t.Fatal("deleted block still exists")
	}
	if err := svc.DeleteBlock(b.ID); err == nil {
		t.Fatal("double delete should fail")
	}
}

func TestPlannerOverlapAndValidation(t *testing.T) {
	svc, _ := newPlanner(t, false)
	date := "2026-12-23"
	first, err := svc.CreateBlock(planner.BlockInput{Date: date, StartMin: 540, EndMin: 600, Title: "First"})
	if err != nil {
		t.Fatal(err)
	}
	// Fully overlapping, partially overlapping and contained all fail.
	for _, span := range [][2]int{{550, 570}, {570, 630}, {500, 700}} {
		_, err := svc.CreateBlock(planner.BlockInput{Date: date, StartMin: span[0], EndMin: span[1], Title: "Clash"})
		if err == nil || !strings.Contains(err.Error(), "overlaps") || !strings.Contains(err.Error(), "First") {
			t.Fatalf("span %v: want overlap error, got %v", span, err)
		}
	}
	// Updating a block onto itself is allowed; onto another is rejected.
	if _, err := svc.UpdateBlock(planner.BlockInput{ID: first.ID, Date: date, StartMin: 540, EndMin: 600, Title: "First expanded"}); err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateBlock(planner.BlockInput{Date: "2026-12-24", StartMin: 540, EndMin: 600, Title: "Second"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateBlock(planner.BlockInput{ID: second.ID, Date: date, StartMin: 570, EndMin: 610, Title: "Second"}); err == nil {
		t.Fatal("moving onto an occupied slot should fail")
	}

	bad := []planner.BlockInput{
		{Date: "23-12-2026", StartMin: 10, EndMin: 20, Title: "Bad date"},
		{Date: date, StartMin: 600, EndMin: 600, Title: "Zero length"},
		{Date: date, StartMin: 700, EndMin: 703, Title: "Too short"},
		{Date: date, StartMin: 1440, EndMin: 1500, Title: "After midnight"},
		{Date: date, StartMin: 700, EndMin: 760, Color: "red", Title: "Bad color"},
		{Date: date, StartMin: 700, EndMin: 760, Title: strings.Repeat("x", 201)},
		{ID: 4, Date: date, StartMin: 700, EndMin: 760, Title: "New with id"},
	}
	for i, in := range bad {
		if _, err := svc.CreateBlock(in); err == nil {
			t.Fatalf("case %d should fail: %+v", i, in)
		}
	}
	// Missing updates fail clearly.
	if _, err := svc.UpdateBlock(planner.BlockInput{ID: 999, Date: date, StartMin: 10, EndMin: 20, Title: "Missing"}); err == nil {
		t.Fatal("update missing block should fail")
	}
	if _, err := svc.SetDone(999, true); err == nil {
		t.Fatal("set done on missing block should fail")
	}
	// Clamping edges.
	clamped, err := svc.CreateBlock(planner.BlockInput{Date: "2026-12-25", StartMin: -50, EndMin: 2000, Title: "Whole day", Kind: "unknown"})
	if err != nil {
		t.Fatal(err)
	}
	if clamped.StartMin != 0 || clamped.EndMin != 1440 || clamped.Kind != "block" {
		t.Fatalf("clamp failed: %+v", clamped)
	}
}

func TestPlannerTaskLinking(t *testing.T) {
	svc, tasks := newPlanner(t, true)
	date := "2026-12-23"
	// Blank title takes the linked task title.
	block, err := svc.CreateBlock(planner.BlockInput{Date: date, StartMin: 540, EndMin: 600, Kind: "task", TaskID: 7})
	if err != nil {
		t.Fatal(err)
	}
	if block.Title != "Write report" {
		t.Fatalf("title = %q", block.Title)
	}
	day, err := svc.ListDay(date)
	if err != nil {
		t.Fatal(err)
	}
	if day.TaskBlockCnt != 1 || day.Blocks[0].TaskProjectName != "Work" || day.Blocks[0].TaskProjectColor != "#2856b8" {
		t.Fatalf("task enrichment missing: %+v", day)
	}
	open, err := svc.ListOpenTasks()
	if err != nil || len(open) != 1 || open[0].ID != 7 {
		t.Fatalf("open tasks = %+v err=%v", open, err)
	}

	// Completing the block completes the linked task.
	done, err := svc.SetDone(block.ID, true)
	if err != nil || !done.Done {
		t.Fatalf("set done: %+v err=%v", done, err)
	}
	if tasks.complete != 1 || !tasks.done[7] {
		t.Fatalf("task not completed through directory: %+v", tasks)
	}
	if _, err := svc.SetDone(block.ID, false); err != nil {
		t.Fatal(err)
	}
	if tasks.reopen != 1 || tasks.done[7] {
		t.Fatalf("task not reopened through directory: %+v", tasks)
	}

	// Unknown task fails.
	if _, err := svc.CreateBlock(planner.BlockInput{Date: date, StartMin: 700, EndMin: 740, TaskID: 999}); err == nil {
		t.Fatal("unknown linked task should fail")
	}
	// Unlinking keeps the block text and does not touch task completion.
	unlinked, err := svc.UpdateBlock(planner.BlockInput{ID: block.ID, Date: date, StartMin: 540, EndMin: 600, Title: "Standalone", TaskID: 0})
	if err != nil || unlinked.TaskID != 0 {
		t.Fatalf("unlink: %+v err=%v", unlinked, err)
	}
	if tasks.complete != 1 || tasks.reopen != 1 {
		t.Fatalf("unlinking should not sync task state: %+v", tasks)
	}
	// Updating a linked block that is done syncs completion once when toggled.
	linked, err := svc.CreateBlock(planner.BlockInput{Date: "2026-12-24", StartMin: 540, EndMin: 600, TaskID: 7, Done: true})
	if err != nil {
		t.Fatal(err)
	}
	if tasks.complete != 2 {
		t.Fatalf("creating done linked block should complete task once: %+v", tasks)
	}
	if _, err := svc.SetDone(linked.ID, true); err != nil {
		t.Fatal(err)
	}
	if tasks.complete != 2 {
		t.Fatalf("idempotent done should not repeat completion: %+v", tasks)
	}
}
