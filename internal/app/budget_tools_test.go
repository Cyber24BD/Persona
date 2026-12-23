package app

import (
	"context"
	"encoding/json"
	"testing"

	"persona/internal/ai"
	"persona/internal/modules/business"
)

func TestBudgetAndRecurringToolsDefaultsPartialUpdateAndUndo(t *testing.T) {
	rt := newClearRuntime(t)
	reg := ai.NewRegistry()
	registerBudgetTools(reg, rt.Business)

	createBudget, ok := reg.Get("budgets_create")
	if !ok || createBudget.Kind != ai.KindWrite || createBudget.Undo == nil {
		t.Fatalf("budgets_create tool missing or incomplete: %+v", createBudget)
	}
	res, err := createBudget.Handler(context.Background(), json.RawMessage(`{"amount":100}`))
	if err != nil {
		t.Fatal(err)
	}
	b, ok := res.(business.Budget)
	if !ok {
		t.Fatalf("unexpected budget result type %T", res)
	}
	if !b.Enabled || b.Period != "monthly" || b.Name != "Overall budget" || b.Amount != 100 {
		t.Fatalf("budget create defaults wrong: %+v", b)
	}
	if b.Rollover || b.WarningPct != 80 {
		t.Fatalf("budget rollover/warning defaults wrong: %+v", b)
	}
	afterBudget, _ := json.Marshal(b)
	if err := createBudget.Undo(context.Background(), nil, afterBudget); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Business.GetBudget(b.ID); err == nil {
		t.Fatal("undo of budgets_create did not delete the budget")
	}

	res, err = createBudget.Handler(context.Background(), json.RawMessage(`{"amount":50,"enabled":false}`))
	if err != nil {
		t.Fatal(err)
	}
	b2 := res.(business.Budget)
	if b2.Enabled {
		t.Fatalf("explicit enabled=false was ignored: %+v", b2)
	}

	updateBudget, _ := reg.Get("budgets_update")
	beforeRaw, err := updateBudget.Snapshot(context.Background(), json.RawMessage(`{"id":`+jsonNumber(b2.ID)+`}`))
	if err != nil {
		t.Fatal(err)
	}
	res, err = updateBudget.Handler(context.Background(), json.RawMessage(`{"id":`+jsonNumber(b2.ID)+`,"amount":150}`))
	if err != nil {
		t.Fatal(err)
	}
	upd := res.(business.Budget)
	if upd.Amount != 150 || upd.Name != "Overall budget" || upd.Enabled || upd.Period != "monthly" {
		t.Fatalf("partial budget update lost fields: %+v", upd)
	}
	afterRaw, _ := json.Marshal(upd)
	if err := updateBudget.Undo(context.Background(), beforeRaw, afterRaw); err != nil {
		t.Fatal(err)
	}
	restored, err := rt.Business.GetBudget(b2.ID)
	if err != nil || restored.Amount != 50 || restored.Enabled {
		t.Fatalf("budget undo did not restore previous state: %+v err=%v", restored, err)
	}

	createRule, ok := reg.Get("recurring_rules_create")
	if !ok || createRule.Kind != ai.KindWrite || createRule.Undo == nil {
		t.Fatalf("recurring_rules_create tool missing: %+v", createRule)
	}
	res, err = createRule.Handler(context.Background(), json.RawMessage(
		`{"name":"Rent","kind":"expense","amount":1200,"nextDate":"2026-12-01"}`))
	if err != nil {
		t.Fatal(err)
	}
	rule := res.(business.RecurringRule)
	if !rule.AutoPost || !rule.Active || rule.ReminderDays != 3 || rule.Frequency != "monthly" || rule.Amount != 1200 {
		t.Fatalf("recurring rule create defaults wrong: %+v", rule)
	}
	afterRule, _ := json.Marshal(rule)
	updateRule, _ := reg.Get("recurring_rules_update")
	beforeRule, err := updateRule.Snapshot(context.Background(), json.RawMessage(`{"id":`+jsonNumber(rule.ID)+`}`))
	if err != nil {
		t.Fatal(err)
	}
	res, err = updateRule.Handler(context.Background(), json.RawMessage(`{"id":`+jsonNumber(rule.ID)+`,"name":"Rent 2"}`))
	if err != nil {
		t.Fatal(err)
	}
	updRule := res.(business.RecurringRule)
	if updRule.Name != "Rent 2" || !updRule.AutoPost || !updRule.Active || updRule.ReminderDays != 3 ||
		updRule.Amount != 1200 || updRule.NextDate != "2026-12-01" {
		t.Fatalf("partial recurring rule update lost fields: %+v", updRule)
	}
	updAfter, _ := json.Marshal(updRule)
	if err := updateRule.Undo(context.Background(), beforeRule, updAfter); err != nil {
		t.Fatal(err)
	}
	restoredRule, err := rt.Business.GetRule(rule.ID)
	if err != nil || restoredRule.Name != "Rent" || !restoredRule.AutoPost || restoredRule.ReminderDays != 3 {
		t.Fatalf("rule undo did not restore previous state: %+v err=%v", restoredRule, err)
	}
	if err := createRule.Undo(context.Background(), nil, afterRule); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Business.GetRule(rule.ID); err == nil {
		t.Fatal("undo of recurring_rules_create did not delete the rule")
	}
}

func jsonNumber(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
