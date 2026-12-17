package todos_test

import (
	"path/filepath"
	"testing"
	"time"

	"persona/internal/modules"
	"persona/internal/modules/projects"
	"persona/internal/modules/todos"
	"persona/internal/store"
)

func newEnv(t *testing.T) (*todos.Service, *projects.Service) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	ps := projects.NewService(st)
	ts := todos.NewService(st)
	ts.SetProjectDirectory(ps)
	ps.SetCardStore(ts)
	reg := modules.NewRegistry(projects.NewModule(ps), todos.NewModule(ts))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	return ts, ps
}

func TestStandaloneTodosViewsRepeatAndTags(t *testing.T) {
	ts, _ := newEnv(t)
	today := time.Now().Format("2006-01-02")
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")

	if _, err := ts.CreateTask(todos.TaskInput{Title: ""}); err == nil {
		t.Fatal("expected empty title to fail")
	}

	dueToday, err := ts.CreateTask(todos.TaskInput{Title: "Pay bills", DueDate: today, Priority: 3, Tags: []string{"Money", "money", " Home "}})
	if err != nil {
		t.Fatal(err)
	}
	if len(dueToday.Tags) != 2 {
		t.Fatalf("tags = %v", dueToday.Tags)
	}
	overdue, err := ts.CreateTask(todos.TaskInput{Title: "Call bank", DueDate: yesterday})
	if err != nil {
		t.Fatal(err)
	}
	upcoming, err := ts.CreateTask(todos.TaskInput{Title: "Dentist", DueDate: tomorrow})
	if err != nil {
		t.Fatal(err)
	}
	inbox, err := ts.CreateTask(todos.TaskInput{Title: "Read docs"})
	if err != nil {
		t.Fatal(err)
	}

	todayList, _ := ts.ListTasks(todos.TaskFilter{View: "today", Today: today})
	if len(todayList) != 2 {
		t.Fatalf("today view = %d tasks, want 2", len(todayList))
	}
	if todayList[0].ID != overdue.ID && todayList[0].ID != dueToday.ID {
		t.Fatalf("unexpected today order: %+v", todayList)
	}
	upcomingList, _ := ts.ListTasks(todos.TaskFilter{View: "upcoming", Today: today})
	if len(upcomingList) != 1 || upcomingList[0].ID != upcoming.ID {
		t.Fatalf("upcoming view = %+v", upcomingList)
	}
	inboxList, _ := ts.ListTasks(todos.TaskFilter{View: "inbox", Today: today})
	if len(inboxList) != 1 || inboxList[0].ID != inbox.ID {
		t.Fatalf("inbox view = %+v", inboxList)
	}
	allList, _ := ts.ListTasks(todos.TaskFilter{View: "all", Today: today})
	if len(allList) != 4 {
		t.Fatalf("all view = %d, want 4", len(allList))
	}
	searchList, _ := ts.ListTasks(todos.TaskFilter{View: "all", Search: "bank"})
	if len(searchList) != 1 || searchList[0].ID != overdue.ID {
		t.Fatalf("search view = %+v", searchList)
	}
	tagList, _ := ts.ListTasks(todos.TaskFilter{View: "all", Tag: "Money"})
	if len(tagList) != 1 || tagList[0].ID != dueToday.ID {
		t.Fatalf("tag filter = %+v", tagList)
	}

	counts, err := ts.TodayCounts(today)
	if err != nil {
		t.Fatal(err)
	}
	if counts.DueToday != 1 || counts.Overdue != 1 || counts.Open != 4 || counts.CompletedToday != 0 {
		t.Fatalf("counts = %+v", counts)
	}

	// Complete a repeating task: next occurrence is created open with next date.
	repeat, err := ts.CreateTask(todos.TaskInput{Title: "Weekly review", DueDate: today, RepeatRule: "weekly", Tags: []string{"Work"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.AddChecklistItem(repeat.ID, "Review inbox"); err != nil {
		t.Fatal(err)
	}
	done, err := ts.CompleteTask(repeat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != "done" || done.CompletedAt == "" {
		t.Fatalf("completed task = %+v", done)
	}
	nextList, _ := ts.ListTasks(todos.TaskFilter{View: "all"})
	var next *todos.Task
	for i := range nextList {
		if nextList[i].Title == "Weekly review" && nextList[i].Status == "open" {
			next = &nextList[i]
			if next.ID == repeat.ID {
				t.Fatal("repeating task did not create a new occurrence")
			}
		}
	}
	if next == nil {
		t.Fatal("next occurrence not found")
	}
	if next.DueDate != tomorrow && next.DueDate != time.Now().AddDate(0, 0, 7).Format("2006-01-02") {
		t.Fatalf("next due date = %q", next.DueDate)
	}
	wantNext := time.Now().AddDate(0, 0, 7).Format("2006-01-02")
	if next.DueDate != wantNext {
		t.Fatalf("next due date = %q, want %q", next.DueDate, wantNext)
	}
	nextDetail, _ := ts.GetTask(next.ID)
	if len(nextDetail.Checklist) != 1 || nextDetail.Checklist[0].Done {
		t.Fatalf("next checklist = %+v", nextDetail.Checklist)
	}
	if len(nextDetail.Tags) != 1 || nextDetail.Tags[0] != "Work" {
		t.Fatalf("next tags = %v", nextDetail.Tags)
	}

	// Uncomplete and clear completed.
	reopened, err := ts.UncompleteTask(repeat.ID)
	if err != nil || reopened.Status != "open" || reopened.CompletedAt != "" {
		t.Fatalf("reopen = %+v, %v", reopened, err)
	}
	if _, err := ts.CompleteTask(repeat.ID); err != nil {
		t.Fatal(err)
	}
	completed, _ := ts.ListTasks(todos.TaskFilter{View: "completed"})
	if len(completed) != 1 {
		t.Fatalf("completed view = %d, want 1", len(completed))
	}
	n, err := ts.ClearCompleted()
	if err != nil || n != 1 {
		t.Fatalf("clear completed = %d, %v", n, err)
	}
	completed, _ = ts.ListTasks(todos.TaskFilter{View: "completed"})
	if len(completed) != 0 {
		t.Fatalf("completed after clear = %d", len(completed))
	}
}

func TestProjectCardsMoveCompleteChecklistComments(t *testing.T) {
	ts, ps := newEnv(t)
	p, err := ps.CreateProject(projects.ProjectInput{Name: "Launch"})
	if err != nil {
		t.Fatal(err)
	}
	boards, _ := ps.ListBoards(p.ID)
	board := boards[0]
	todoCol, doingCol, doneCol := board.Columns[0], board.Columns[1], board.Columns[2]

	a, err := ts.CreateTask(todos.TaskInput{Title: "Card A", ProjectID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	if a.ColumnID != todoCol.ID || a.BoardID != board.ID || a.ProjectName != "Launch" || a.ProjectColor == "" {
		t.Fatalf("card placement: %+v", a)
	}
	b, err := ts.CreateTask(todos.TaskInput{Title: "Card B", ColumnID: todoCol.ID})
	if err != nil {
		t.Fatal(err)
	}
	if b.ProjectID != p.ID {
		t.Fatalf("card from column should carry project: %+v", b)
	}
	if b.Position <= a.Position {
		t.Fatalf("card B position %d should be after card A %d", b.Position, a.Position)
	}

	// Move Card A to Doing at index 0.
	moved, err := ts.MoveTask(a.ID, doingCol.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if moved.ColumnID != doingCol.ID || moved.Status != "open" {
		t.Fatalf("moved card: %+v", moved)
	}
	// Move Card B into Doing above Card A.
	if _, err := ts.MoveTask(b.ID, doingCol.ID, 0); err != nil {
		t.Fatal(err)
	}
	doingCards, _ := ts.ListTasks(todos.TaskFilter{View: "board", BoardID: board.ID, ColumnID: doingCol.ID})
	if len(doingCards) != 2 || doingCards[0].ID != b.ID || doingCards[1].ID != a.ID {
		t.Fatalf("doing order: %+v", doingCards)
	}

	// Move Card A into Done column at index 0 -> done.
	done, err := ts.MoveTask(a.ID, doneCol.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != "done" || done.CompletedAt == "" {
		t.Fatalf("card in done column: %+v", done)
	}
	// Complete Card B from Doing -> moves to Done column.
	completedB, err := ts.CompleteTask(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if completedB.Status != "done" || completedB.ColumnID != doneCol.ID {
		t.Fatalf("completed card B: %+v", completedB)
	}
	// Uncomplete Card B -> moves back to first column.
	reopenedB, err := ts.UncompleteTask(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reopenedB.Status != "open" || reopenedB.ColumnID != todoCol.ID {
		t.Fatalf("reopened card B: %+v", reopenedB)
	}
	// Move Card A out of Done -> open again.
	movedA, err := ts.MoveTask(a.ID, doingCol.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if movedA.Status != "open" || movedA.CompletedAt != "" {
		t.Fatalf("card moved out of done: %+v", movedA)
	}

	// Stats: total 2, open 2, done 0.
	stats, _ := ts.ProjectStats()
	st := stats[p.ID]
	if st.Total != 2 || st.Open != 2 || st.Done != 0 {
		t.Fatalf("project stats = %+v", st)
	}
	if _, err := ts.CompleteTask(a.ID); err != nil {
		t.Fatal(err)
	}
	stats, _ = ts.ProjectStats()
	st = stats[p.ID]
	if st.Total != 2 || st.Done != 1 || st.Open != 1 {
		t.Fatalf("project stats after complete = %+v", st)
	}

	// Checklist.
	item, err := ts.AddChecklistItem(a.ID, "Write copy")
	if err != nil {
		t.Fatal(err)
	}
	item, err = ts.UpdateChecklistItem(todos.ChecklistItem{ID: item.ID, Title: "Write copy", Done: true})
	if err != nil || !item.Done {
		t.Fatalf("checklist update = %+v, %v", item, err)
	}
	detail, _ := ts.GetTask(a.ID)
	if detail.ChecklistTotal != 1 || detail.ChecklistDone != 1 {
		t.Fatalf("checklist counts: %+v", detail)
	}
	if err := ts.DeleteChecklistItem(item.ID); err != nil {
		t.Fatal(err)
	}

	// Comments.
	c, err := ts.AddComment(a.ID, "Looks good")
	if err != nil {
		t.Fatal(err)
	}
	detail, _ = ts.GetTask(a.ID)
	if detail.CommentCount != 1 || len(detail.Comments) != 1 {
		t.Fatalf("comments: %+v", detail.Comments)
	}
	if err := ts.DeleteComment(c.ID); err != nil {
		t.Fatal(err)
	}

	// Update task: change title, tags, priority and detach from project.
	upd, err := ts.UpdateTask(todos.TaskInput{ID: b.ID, Title: "Card B edited", DescriptionMD: "Notes", ProjectID: 0, ColumnID: 0, Priority: 4, Tags: []string{"Urgent"}, RepeatRule: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if upd.Title != "Card B edited" || upd.ProjectID != 0 || upd.ColumnID != 0 || upd.Priority != 4 || len(upd.Tags) != 1 {
		t.Fatalf("updated task: %+v", upd)
	}
	if _, err := ts.UpdateTask(todos.TaskInput{ID: b.ID, Title: "Card B edited", ColumnID: 99999}); err == nil {
		t.Fatal("expected bad column to fail")
	}

	// Delete task removes it.
	if err := ts.DeleteTask(b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.GetTask(b.ID); err == nil {
		t.Fatal("expected deleted task to be gone")
	}
}
