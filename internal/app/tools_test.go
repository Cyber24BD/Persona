package app

import (
	"path/filepath"
	"testing"

	"persona/internal/ai"
	"persona/internal/capture"
	"persona/internal/modules"
	"persona/internal/modules/business"
	"persona/internal/modules/goals"
	"persona/internal/modules/habits"
	"persona/internal/modules/journal"
	"persona/internal/modules/notes"
	"persona/internal/modules/planner"
	"persona/internal/modules/projects"
	"persona/internal/modules/schedule"
	"persona/internal/modules/skills"
	"persona/internal/modules/todos"
	"persona/internal/modules/whiteboards"
	"persona/internal/secrets"
	"persona/internal/store"
)

func TestBuildToolsRegistersAllModules(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	p := projects.NewService(st)
	td := todos.NewService(st)
	hb := habits.NewService(st)
	jr := journal.NewService(st)
	gl := goals.NewService(st)
	nt := notes.NewService(st, dir)
	sk := skills.NewService(st, dir)
	sc := schedule.NewService(st)
	bz := business.NewService(st, dir)
	wbs := whiteboards.NewService(st)
	pl := planner.NewService(st)
	pl.SetTaskDirectory(plannerTaskDirectory{svc: td})
	reg := modules.NewRegistry(
		projects.NewModule(p), todos.NewModule(td), habits.NewModule(hb), journal.NewModule(jr), goals.NewModule(gl), notes.NewModule(nt),
		skills.NewModule(sk), schedule.NewModule(sc), business.NewModule(bz), whiteboards.NewModule(wbs), planner.NewModule(pl),
	)
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	cap := capture.NewService(td, hb, nt, sc, gl)
	aiSvc := ai.NewService(st, secrets.NewFallback(filepath.Join(dir, "tools-secrets.fallback")))
	tools := BuildTools(p, td, hb, nt, sk, sc, bz, wbs, cap, jr, gl, aiSvc, pl)
	list := tools.List()
	if len(list) < 40 {
		t.Fatalf("want at least 40 tools, got %d", len(list))
	}
	perModule := map[string]int{}
	kinds := map[string]int{}
	for _, tool := range list {
		perModule[tool.Module]++
		kinds[string(tool.Kind)]++
	}
	for _, m := range []string{"projects", "todos", "habits", "journal", "goals", "notes", "skills", "schedule", "business", "whiteboards", "planner", "capture", "ai"} {
		if perModule[m] == 0 {
			t.Errorf("module %s has no tools", m)
		}
	}
	if kinds["delete"] == 0 || kinds["write"] == 0 || kinds["read"] == 0 {
		t.Errorf("missing tool kinds: %v", kinds)
	}
	// Every delete tool must ask approval and have an undo path or explicit note.
	for _, tool := range list {
		if tool.Kind == "delete" && tool.Undo == nil {
			t.Errorf("delete tool %s has no undo", tool.Name)
		}
	}
}
