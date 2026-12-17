package projects_test

import (
	"path/filepath"
	"testing"

	"persona/internal/modules"
	"persona/internal/modules/projects"
	"persona/internal/modules/todos"
	"persona/internal/store"
)

func newEnv(t *testing.T) (*projects.Service, *todos.Service) {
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
	return ps, ts
}

func TestProjectBoardColumnsAndDelete(t *testing.T) {
	ps, ts := newEnv(t)

	if _, err := ps.CreateProject(projects.ProjectInput{Name: "  "}); err == nil {
		t.Fatal("expected empty name to fail")
	}
	p, err := ps.CreateProject(projects.ProjectInput{Name: "Website", Color: "#0f7a7a", Icon: "rocket"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Website" || p.Color != "#0f7a7a" || p.Status != "active" {
		t.Fatalf("unexpected project: %+v", p)
	}
	boards, err := ps.ListBoards(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(boards) != 1 || len(boards[0].Columns) != 3 {
		t.Fatalf("expected 1 board with 3 columns, got %+v", boards)
	}
	if !boards[0].Columns[2].IsDone || boards[0].Columns[0].Name != "To Do" {
		t.Fatalf("unexpected default columns: %+v", boards[0].Columns)
	}

	// Add a column and rename it.
	col, err := ps.CreateColumn(boards[0].ID, "Review", 2)
	if err != nil {
		t.Fatal(err)
	}
	if col.Position != 3 || col.WIPLimit != 2 {
		t.Fatalf("unexpected column: %+v", col)
	}
	col, err = ps.UpdateColumn(projects.ColumnInput{ID: col.ID, Name: "QA", WIPLimit: 3, IsDone: false})
	if err != nil || col.Name != "QA" || col.WIPLimit != 3 {
		t.Fatalf("update column: %+v, %v", col, err)
	}

	// Reorder columns.
	b, _ := ps.GetBoard(boards[0].ID)
	ids := []int64{b.Columns[3].ID, b.Columns[0].ID, b.Columns[1].ID, b.Columns[2].ID}
	if err := ps.ReorderColumns(b.ID, ids); err != nil {
		t.Fatal(err)
	}
	b, _ = ps.GetBoard(b.ID)
	for i, want := range ids {
		if b.Columns[i].ID != want {
			t.Fatalf("column order at %d = %d, want %d", i, b.Columns[i].ID, want)
		}
	}

	// Add a card to the Review/QA column, then delete the column: card moves.
	card, err := ts.CreateTask(todos.TaskInput{Title: "Check copy", ColumnID: col.ID})
	if err != nil {
		t.Fatal(err)
	}
	if card.ProjectID != p.ID || card.BoardID != b.ID {
		t.Fatalf("card placement: %+v", card)
	}
	if err := ps.DeleteColumn(col.ID); err != nil {
		t.Fatal(err)
	}
	moved, err := ts.GetTask(card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if moved.ColumnID == col.ID || moved.ColumnID == 0 {
		t.Fatalf("card did not move after column delete: %+v", moved)
	}

	// Delete the last column must fail.
	b, _ = ps.GetBoard(b.ID)
	for len(b.Columns) > 1 {
		if err := ps.DeleteColumn(b.Columns[len(b.Columns)-1].ID); err != nil {
			t.Fatal(err)
		}
		b, _ = ps.GetBoard(b.ID)
	}
	if err := ps.DeleteColumn(b.Columns[0].ID); err == nil {
		t.Fatal("expected last column delete to fail")
	}

	// Second board; deleting the first board moves cards and keeps the last board.
	second, err := ps.CreateBoard(p.ID, "Sprint 2")
	if err != nil {
		t.Fatal(err)
	}
	if err := ps.DeleteBoard(b.ID); err != nil {
		t.Fatal(err)
	}
	boards, _ = ps.ListBoards(p.ID)
	if len(boards) != 1 || boards[0].ID != second.ID {
		t.Fatalf("expected only second board, got %+v", boards)
	}
	if err := ps.DeleteBoard(second.ID); err == nil {
		t.Fatal("expected last board delete to fail")
	}
	moved, _ = ts.GetTask(card.ID)
	if moved.BoardID != second.ID {
		t.Fatalf("card board = %d, want %d", moved.BoardID, second.ID)
	}

	// Archive and restore.
	if _, err := ps.SetProjectStatus(p.ID, "archived"); err != nil {
		t.Fatal(err)
	}
	list, _ := ps.ListProjects(projects.ProjectFilter{Status: ""})
	if len(list) != 0 {
		t.Fatalf("archived project should be hidden by default: %+v", list)
	}
	all, _ := ps.ListProjects(projects.ProjectFilter{Status: "all"})
	if len(all) != 1 {
		t.Fatalf("all filter should include archived: %+v", all)
	}
	if _, err := ps.SetProjectStatus(p.ID, "active"); err != nil {
		t.Fatal(err)
	}

	// Delete project removes its cards.
	if err := ps.DeleteProject(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.GetTask(card.ID); err == nil {
		t.Fatal("expected cards to be deleted with the project")
	}
	if _, err := ps.GetProject(p.ID); err == nil {
		t.Fatal("expected project to be gone")
	}
}
