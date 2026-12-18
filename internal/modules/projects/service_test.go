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

func TestProjectCategoriesTagsCollaboratorsAndUpdates(t *testing.T) {
	ps, _ := newEnv(t)

	p1, err := ps.CreateProject(projects.ProjectInput{
		Name:     "Website rebuild",
		Category: "Client Work",
		Tags:     []string{"#web", "Design", "web", " "},
	})
	if err != nil {
		t.Fatal(err)
	}
	if p1.Category != "Client Work" {
		t.Fatalf("category = %q", p1.Category)
	}
	if len(p1.Tags) != 2 || p1.Tags[0] != "Design" || p1.Tags[1] != "web" {
		t.Fatalf("unexpected tags: %+v", p1.Tags)
	}
	p2, err := ps.CreateProject(projects.ProjectInput{Name: "Landing page", Category: "Marketing", Tags: []string{"web", "SEO"}})
	if err != nil {
		t.Fatal(err)
	}
	p3, err := ps.CreateProject(projects.ProjectInput{Name: "Internal tools", Tags: []string{"design"}})
	if err != nil {
		t.Fatal(err)
	}
	if p3.Category != "General" {
		t.Fatalf("default category = %q", p3.Category)
	}

	tags, err := ps.ListProjectTags("")
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, tg := range tags {
		counts[tg.Name] = tg.Count
	}
	if counts["web"] != 2 || counts["Design"] != 1 || counts["SEO"] != 1 {
		t.Fatalf("tag counts: %+v", tags)
	}
	searchTags, err := ps.ListProjectTags("se")
	if err != nil || len(searchTags) != 1 || searchTags[0].Name != "SEO" {
		t.Fatalf("searched tags: %+v, %v", searchTags, err)
	}
	related, err := ps.RelatedProjectTags("web")
	if err != nil {
		t.Fatal(err)
	}
	if len(related) != 2 {
		t.Fatalf("expected 2 related tags, got %+v", related)
	}
	relCounts := map[string]int{}
	for _, r := range related {
		relCounts[r.Name] = r.Count
	}
	if relCounts["Design"] != 1 || relCounts["SEO"] != 1 {
		t.Fatalf("related tag counts: %+v", related)
	}

	cats, err := ps.ListProjectCategories()
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 3 || cats[0] != "Client Work" || cats[1] != "General" || cats[2] != "Marketing" {
		t.Fatalf("categories: %+v", cats)
	}

	byCat, err := ps.ListProjects(projects.ProjectFilter{Status: "all", Category: "client work"})
	if err != nil || len(byCat) != 1 || byCat[0].ID != p1.ID {
		t.Fatalf("category filter: %+v, %v", byCat, err)
	}
	byTag, err := ps.ListProjects(projects.ProjectFilter{Status: "all", Tag: "#web"})
	if err != nil || len(byTag) != 2 {
		t.Fatalf("tag filter: %+v, %v", byTag, err)
	}
	bySearch, err := ps.ListProjects(projects.ProjectFilter{Status: "all", Search: "SEO"})
	if err != nil || len(bySearch) != 1 || bySearch[0].ID != p2.ID {
		t.Fatalf("tag search: %+v, %v", bySearch, err)
	}

	// Collaborators.
	if _, err := ps.CreateCollaborator(projects.CollaboratorInput{ProjectID: p1.ID, Name: " "}); err == nil {
		t.Fatal("expected empty collaborator name to fail")
	}
	collab, err := ps.CreateCollaborator(projects.CollaboratorInput{ProjectID: p1.ID, Name: "Maya Chen", Role: "Designer", Email: "maya@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if collab.ProjectID != p1.ID || collab.Role != "Designer" {
		t.Fatalf("collaborator: %+v", collab)
	}
	collab, err = ps.UpdateCollaborator(projects.CollaboratorInput{ID: collab.ID, Name: "Maya Chen", Role: "Lead designer", Email: "maya@example.com"})
	if err != nil || collab.Role != "Lead designer" {
		t.Fatalf("update collaborator: %+v, %v", collab, err)
	}
	list, err := ps.ListCollaborators(p1.ID)
	if err != nil || len(list) != 1 || list[0].ID != collab.ID {
		t.Fatalf("list collaborators: %+v, %v", list, err)
	}

	// Project updates.
	if _, err := ps.CreateProjectUpdate(projects.ProjectUpdateInput{ProjectID: p1.ID, Title: ""}); err == nil {
		t.Fatal("expected empty update title to fail")
	}
	if _, err := ps.CreateProjectUpdate(projects.ProjectUpdateInput{ProjectID: p1.ID, Title: "Bad kind", Kind: "nope"}); err == nil {
		t.Fatal("expected invalid update kind to fail")
	}
	upd1, err := ps.CreateProjectUpdate(projects.ProjectUpdateInput{ProjectID: p1.ID, Title: "Kickoff", BodyMD: "**Aligned** on scope.", Kind: "milestone", UpdateDate: "2026-01-10", Author: "Alex"})
	if err != nil {
		t.Fatal(err)
	}
	upd2, err := ps.CreateProjectUpdate(projects.ProjectUpdateInput{ProjectID: p1.ID, Title: "Risk noted", BodyMD: "Waiting on copy."})
	if err != nil {
		t.Fatal(err)
	}
	if upd2.Kind != "update" || upd2.UpdateDate == "" {
		t.Fatalf("defaults not applied: %+v", upd2)
	}
	upd1, err = ps.UpdateProjectUpdate(projects.ProjectUpdateInput{ID: upd1.ID, Title: "Kickoff complete", BodyMD: "Done.", Kind: "update", UpdateDate: "2026-01-11"})
	if err != nil || upd1.Title != "Kickoff complete" || upd1.Kind != "update" {
		t.Fatalf("update entry: %+v, %v", upd1, err)
	}
	updates, err := ps.ListProjectUpdates(p1.ID)
	if err != nil || len(updates) != 2 || updates[0].UpdateDate < updates[1].UpdateDate {
		t.Fatalf("updates order: %+v, %v", updates, err)
	}
	got, err := ps.GetProject(p1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.CollaboratorCount != 1 || got.UpdateCount != 2 {
		t.Fatalf("derived counts: %+v", got)
	}
	if err := ps.DeleteCollaborator(collab.ID); err != nil {
		t.Fatal(err)
	}
	if err := ps.DeleteProjectUpdate(upd2.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := ps.ListCollaborators(p1.ID); err != nil {
		t.Fatal(err)
	}

	// Updating a project keeps tags and category when supplied, and replacing
	// tags removes stale links.
	updated, err := ps.UpdateProject(projects.ProjectInput{ID: p1.ID, Name: p1.Name, Category: "Client Work", Tags: []string{"web"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Tags) != 1 || updated.Tags[0] != "web" {
		t.Fatalf("updated tags: %+v", updated.Tags)
	}

	// Deleting the project removes its tags, collaborators and updates.
	if err := ps.DeleteProject(p1.ID); err != nil {
		t.Fatal(err)
	}
	tags, _ = ps.ListProjectTags("")
	for _, tg := range tags {
		if tg.Name == "Design" {
			t.Fatalf("stale tag survived project delete: %+v", tags)
		}
	}
	if _, err := ps.ListCollaborators(p1.ID); err == nil {
		t.Fatal("expected collaborators of deleted project to be unavailable")
	}
}
