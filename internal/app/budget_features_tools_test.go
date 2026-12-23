package app

import (
	"context"
	"encoding/json"
	"testing"

	"persona/internal/ai"
	"persona/internal/modules/business"
)

func TestBudgetToolsRolloverWarningAndPriceHistory(t *testing.T) {
	rt := newClearRuntime(t)
	reg := ai.NewRegistry()
	registerBudgetTools(reg, rt.Business)
	createBudget, ok := reg.Get("budgets_create")
	if !ok {
		t.Fatal("budgets_create missing")
	}
	res, err := createBudget.Handler(context.Background(), json.RawMessage(`{"amount":100,"rollover":true,"warningPct":65}`))
	if err != nil {
		t.Fatal(err)
	}
	b := res.(business.Budget)
	if !b.Rollover || b.WarningPct != 65 || !b.Enabled {
		t.Fatalf("budget create rollover/threshold wrong: %+v", b)
	}
	updateBudget, _ := reg.Get("budgets_update")
	if _, err := updateBudget.Handler(context.Background(), json.RawMessage(`{"id":`+jsonNumber(b.ID)+`,"rollover":false,"warningPct":70}`)); err != nil {
		t.Fatal(err)
	}
	got, err := rt.Business.GetBudget(b.ID)
	if err != nil || got.Rollover || got.WarningPct != 70 || got.Amount != 100 {
		t.Fatalf("budget rollover/threshold update wrong: %+v err=%v", got, err)
	}
	if _, err := updateBudget.Handler(context.Background(), json.RawMessage(`{"id":`+jsonNumber(b.ID)+`,"warningPct":100}`)); err == nil {
		t.Fatal("expected warningPct validation error")
	}

	rule, err := rt.Business.CreateRule(business.RecurringRuleInput{
		Name: "Tool sub", Kind: "expense", Amount: 10, Frequency: "monthly", NextDate: "2026-12-01",
		AutoPost: true, IsSubscription: true, Active: true, ReminderDays: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Business.UpdateRule(business.RecurringRuleInput{
		ID: rule.ID, Name: "Tool sub", Kind: "expense", Amount: 12, Frequency: "monthly",
		NextDate: "2026-12-01", AutoPost: true, IsSubscription: true, Active: true, ReminderDays: 3,
	}); err != nil {
		t.Fatal(err)
	}
	historyTool, ok := reg.Get("subscription_price_history_list")
	if !ok || historyTool.Kind != ai.KindRead {
		t.Fatalf("subscription_price_history_list missing: %+v", historyTool)
	}
	res, err = historyTool.Handler(context.Background(), json.RawMessage(`{"ruleId":`+jsonNumber(rule.ID)+`}`))
	if err != nil {
		t.Fatal(err)
	}
	hist, ok := res.([]business.SubscriptionPriceChange)
	if !ok || len(hist) != 2 || hist[0].OldAmount != 10 || hist[0].NewAmount != 12 || hist[0].ChangeAmount != 2 {
		t.Fatalf("price history tool result wrong: %T %+v", res, res)
	}
}
