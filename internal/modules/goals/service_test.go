package goals_test

import (
	"path/filepath"
	"testing"

	"persona/internal/modules"
	"persona/internal/modules/goals"
	"persona/internal/store"
)

func newEnv(t *testing.T) *goals.Service {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	svc := goals.NewService(st)
	reg := modules.NewRegistry(goals.NewModule(svc))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestGoalCRUDAndValidation(t *testing.T) {
	svc := newEnv(t)
	if _, err := svc.CreateGoal(goals.GoalInput{Title: " "}); err == nil {
		t.Fatal("expected empty title error")
	}
	g, err := svc.CreateGoal(goals.GoalInput{
		Title: "Launch Persona 1.0", DescriptionMD: "Ship the full suite", Category: "Work",
		Period: "quarter", StartDate: "2026-10-01", TargetDate: "2026-12-31",
		Color: "#4f46e5", Progress: 20, Tags: []string{"#launch", "product", "LAUNCH"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if g.ID <= 0 || g.Status != "active" || g.Progress != 20 || len(g.Tags) != 2 || g.Category != "Work" {
		t.Fatalf("goal = %+v", g)
	}
	upd, err := svc.UpdateGoal(goals.GoalInput{
		ID: g.ID, Title: "Launch Persona 1.1", Category: "Work", Period: "year",
		StartDate: "2026-10-01", TargetDate: "2027-01-15", Status: "paused", Progress: 45, Color: "#157f52",
		Tags: []string{"launch"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if upd.Title != "Launch Persona 1.1" || upd.Status != "paused" || upd.Progress != 45 {
		t.Fatalf("updated = %+v", upd)
	}
	if _, err := svc.UpdateGoal(goals.GoalInput{ID: g.ID, Title: "X", TargetDate: "2026-01-01", StartDate: "2026-02-01"}); err == nil {
		t.Fatal("expected target-before-start error")
	}
	list, err := svc.ListGoals(goals.GoalFilter{Search: "Persona", Tag: "LAUNCH"})
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
	if err := svc.DeleteGoal(g.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetGoal(g.ID); err == nil {
		t.Fatal("goal should be deleted")
	}
}

func TestMilestonesDeriveProgressAndCompletion(t *testing.T) {
	svc := newEnv(t)
	g, err := svc.CreateGoal(goals.GoalInput{Title: "Learn Go", Category: "Growth", Progress: 10})
	if err != nil {
		t.Fatal(err)
	}
	m1, err := svc.AddMilestone(goals.MilestoneInput{GoalID: g.ID, Title: "Read docs", DueDate: "2026-12-24"})
	if err != nil {
		t.Fatal(err)
	}
	m2, err := svc.AddMilestone(goals.MilestoneInput{GoalID: g.ID, Title: "Build a CLI"})
	if err != nil {
		t.Fatal(err)
	}
	full, _ := svc.GetGoal(g.ID)
	if full.MilestoneTotal != 2 || full.MilestoneDone != 0 || full.Progress != 0 {
		t.Fatalf("with milestones progress should be derived: %+v", full)
	}
	m1, err = svc.UpdateMilestone(goals.MilestoneInput{ID: m1.ID, GoalID: g.ID, Title: m1.Title, Done: true, DueDate: m1.DueDate, Position: m1.Position})
	if err != nil {
		t.Fatal(err)
	}
	full, _ = svc.GetGoal(g.ID)
	if full.Progress != 50 || full.Status != "active" || full.MilestoneDone != 1 {
		t.Fatalf("after 1/2: %+v", full)
	}
	m2, err = svc.UpdateMilestone(goals.MilestoneInput{ID: m2.ID, GoalID: g.ID, Title: m2.Title, Done: true, Position: m2.Position})
	if err != nil {
		t.Fatal(err)
	}
	full, _ = svc.GetGoal(g.ID)
	if full.Progress != 100 || full.Status != "completed" {
		t.Fatalf("all done should complete goal: %+v", full)
	}
	if _, err := svc.UpdateMilestone(goals.MilestoneInput{ID: m2.ID, GoalID: g.ID, Title: m2.Title, Done: false, Position: m2.Position}); err != nil {
		t.Fatal(err)
	}
	full, _ = svc.GetGoal(g.ID)
	if full.Status != "active" || full.Progress != 50 {
		t.Fatalf("reopening milestone should reactivate goal: %+v", full)
	}
	if err := svc.DeleteMilestone(m2.ID); err != nil {
		t.Fatal(err)
	}
	full, _ = svc.GetGoal(g.ID)
	if full.MilestoneTotal != 1 || full.Progress != 100 || full.Status != "completed" {
		t.Fatalf("after delete: %+v", full)
	}
}

func TestGoalSummary(t *testing.T) {
	svc := newEnv(t)
	for _, in := range []goals.GoalInput{
		{Title: "Active soon", Category: "Work", TargetDate: "2026-12-30", Progress: 60},
		{Title: "Active overdue", Category: "Work", TargetDate: "2026-12-01", Progress: 40},
		{Title: "Paused", Status: "paused", Category: "Health", Progress: 20},
		{Title: "Done", Status: "completed", Category: "Health"},
		{Title: "Old", Status: "archived", Category: "Work"},
	} {
		if _, err := svc.CreateGoal(in); err != nil {
			t.Fatal(err)
		}
	}
	sum, err := svc.Summary("2026-12-23")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Total != 5 || sum.Active != 2 || sum.Completed != 1 || sum.Paused != 1 || sum.Archived != 1 {
		t.Fatalf("summary = %+v", sum)
	}
	if sum.DueSoon != 1 || sum.Overdue != 1 || sum.AverageProgress != 50 || len(sum.ByCategory) != 2 {
		t.Fatalf("summary details = %+v", sum)
	}
}
