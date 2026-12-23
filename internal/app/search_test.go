package app

import (
	"context"
	"encoding/json"
	"testing"

	"persona/internal/ai"
	"persona/internal/modules/business"
	"persona/internal/modules/goals"
	"persona/internal/modules/habits"
	"persona/internal/modules/journal"
	"persona/internal/modules/notes"
	"persona/internal/modules/projects"
	"persona/internal/modules/todos"
	"persona/internal/search"
)

func TestSearchAllAcrossWorkspace(t *testing.T) {
	rt := newClearRuntime(t)
	if _, err := rt.Projects.CreateProject(projects.ProjectInput{Name: "Website design system"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Todos.CreateTask(todos.TaskInput{Title: "Design landing page", Status: "open"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Journal.SaveEntry(journal.EntryInput{Date: "2026-12-23", Title: "Design reflection", Mood: 4}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Goals.CreateGoal(goals.GoalInput{Title: "Design goal"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Notes.CreateNote(notes.NoteInput{Title: "Design notes", BodyMD: "Notes about design"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Habits.CreateHabit(habits.HabitInput{Name: "Design practice", TargetType: "check"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Business.CreateClient(business.ClientInput{Name: "Acme Design Studio", Kind: "company"}); err != nil {
		t.Fatal(err)
	}

	hits, err := rt.SearchAll("design", 20)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, h := range hits {
		if h.Module == "" || h.Title == "" {
			t.Errorf("incomplete hit: %+v", h)
		}
		seen[h.Module] = true
	}
	for _, mod := range []string{"projects", "todos", "journal", "goals", "notes", "habits", "business"} {
		if !seen[mod] {
			t.Errorf("expected a %s hit, got %+v", mod, hits)
		}
	}

	// Blank query and limits.
	if empty, err := rt.SearchAll("   ", 20); err != nil || len(empty) != 0 {
		t.Fatalf("blank search = %+v, err = %v", empty, err)
	}
	limited, err := rt.SearchAll("design", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(limited) != 2 {
		t.Fatalf("limit 2 returned %d hits", len(limited))
	}
	if none, err := rt.SearchAll("zzzz-no-match", 20); err != nil || len(none) != 0 {
		t.Fatalf("no-match search = %+v, err = %v", none, err)
	}

	// Snippets are populated and module filtering narrows workspace results.
	if len(hits) > 0 && hits[0].Snippet == "" {
		t.Fatalf("expected a snippet on %+v", hits[0])
	}
	filtered, err := rt.SearchAllFiltered("design", "business", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered) != 1 || filtered[0].Module != "business" || filtered[0].Title != "Acme Design Studio" {
		t.Fatalf("business filter = %+v", filtered)
	}
	for _, mod := range []string{"projects", "todos", "journal", "goals", "notes", "habits"} {
		list, err := rt.SearchAllFiltered("design", mod, 20)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 1 || list[0].Module != mod {
			t.Errorf("module filter %s = %+v", mod, list)
		}
	}
}

func TestRegisterSearchTools(t *testing.T) {
	rt := newClearRuntime(t)
	if _, err := rt.Projects.CreateProject(projects.ProjectInput{Name: "Search tool project"}); err != nil {
		t.Fatal(err)
	}
	reg := ai.NewRegistry()
	registerSearchTools(reg, search.New(rt.Store))
	tool, ok := reg.Get("search_all")
	if !ok {
		t.Fatal("search_all tool was not registered")
	}
	if tool.Kind != ai.KindRead || tool.Module != "search" {
		t.Fatalf("unexpected tool metadata: %+v", tool)
	}
	res, err := tool.Handler(context.Background(), json.RawMessage(`{"query":"Search tool","module":"projects","limit":5}`))
	if err != nil {
		t.Fatal(err)
	}
	hits, ok := res.([]search.Hit)
	if !ok || len(hits) != 1 || hits[0].Module != "projects" || hits[0].Title != "Search tool project" {
		t.Fatalf("tool result = %#v", res)
	}
}
