package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"persona/internal/ai"
	"persona/internal/modules/business"
	"persona/internal/modules/notes"
)

func TestClearDataBusinessAndNotesKeepsSearchIndexClean(t *testing.T) {
	rt := newClearRuntime(t)

	if _, err := rt.Business.CreateMoneyCategory(business.MoneyCategoryInput{Name: "Bills"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Business.CreateBudget(business.BudgetInput{Name: "ClearBudget", Amount: 100, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Business.CreateRule(business.RecurringRuleInput{
		Name: "ClearRule", Kind: "expense", Amount: 10, Frequency: "monthly", NextDate: "2026-12-01",
		ReminderDays: 2, Active: true, AutoPost: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Business.CreateClient(business.ClientInput{Name: "ClearSearchClient"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Notes.CreateNote(notes.NoteInput{Title: "ClearSearchNote", BodyMD: "ClearSearch body"}); err != nil {
		t.Fatal(err)
	}
	hits, err := rt.SearchAll("ClearSearch", 10)
	if err != nil || len(hits) != 2 {
		t.Fatalf("initial search = %+v err=%v", hits, err)
	}

	cats, err := rt.ClearCategories()
	if err != nil {
		t.Fatal(err)
	}
	foundAutomation := false
	for _, c := range cats {
		if c.Key == "ai_automations" {
			foundAutomation = true
		}
	}
	if !foundAutomation {
		t.Fatal("ClearCategories is missing the ai_automations category")
	}

	if _, err := rt.ClearData([]string{"business", "notes"}); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"budgets", "recurring_money_rules", "clients", "notes"} {
		if n := countTable(t, rt, table); n != 0 {
			t.Errorf("%s has %d rows after clear", table, n)
		}
	}
	hits, err = rt.SearchAll("ClearSearch", 10)
	if err != nil || len(hits) != 0 {
		t.Fatalf("search after clear = %+v err=%v", hits, err)
	}
	var docs int
	if err := rt.Store.DB().QueryRow(`SELECT COUNT(*) FROM search_docs WHERE module IN ('business_client', 'business_invoice', 'notes')`).Scan(&docs); err != nil || docs != 0 {
		t.Fatalf("stale search_docs rows = %d err=%v", docs, err)
	}
}

func TestClearDataAIAutomationsCancelsActiveRun(t *testing.T) {
	rt := newClearRuntime(t)
	started := make(chan struct{}, 1)
	unblock := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-unblock:
		}
	}))
	defer srv.Close()
	defer close(unblock)

	prov, err := rt.AI.CreateProvider(ai.ProviderInput{
		Name: "Slow provider", BaseURL: srv.URL + "/v1", DefaultModel: "auto", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	auto, err := rt.AI.SaveAutomation(ai.AutomationInput{
		Name: "Active automation", Prompt: "Summarize today.", ScheduleKind: "daily", TimeOfDay: "08:00",
		ProviderID: prov.ID, ApprovalPolicy: "read_only", DeliverNotification: true, DeliverToday: true, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := time.Now().UTC().Format(time.RFC3339)
	if _, err := rt.Store.DB().Exec(
		`INSERT INTO ai_automation_runs(automation_id, automation_name, trigger, status, output_md, error, tool_calls,
		 run_date, started_at, finished_at, acknowledged)
		 VALUES(?, 'Active automation', 'schedule', 'ok', 'old', '', 0, ?, ?, ?, 0)`,
		auto.ID, time.Now().Format("2006-01-02"), ts, ts,
	); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := rt.AI.RunAutomation(context.Background(), auto.ID, "manual")
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for automation provider request")
	}

	if _, err := rt.ClearData([]string{"ai_automations"}); err != nil {
		t.Fatalf("clear ai_automations: %v", err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("active run should have been cancelled by clear")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("active automation run was not stopped/waited before clear finished")
	}
	if n := countTable(t, rt, "ai_automations"); n != 0 {
		t.Fatalf("ai_automations rows = %d", n)
	}
	if n := countTable(t, rt, "ai_automation_runs"); n != 0 {
		t.Fatalf("ai_automation_runs rows = %d", n)
	}
}
