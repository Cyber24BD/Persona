package app

import (
	"testing"

	"persona/internal/modules/business"
)

func TestClearBusinessIncludesPriceHistoryAndBudgets(t *testing.T) {
	rt := newClearRuntime(t)
	if _, err := rt.Business.CreateBudget(business.BudgetInput{
		Name: "Clear budget", Amount: 100, Enabled: true, Rollover: true, WarningPct: 70,
	}); err != nil {
		t.Fatal(err)
	}
	rule, err := rt.Business.CreateRule(business.RecurringRuleInput{
		Name: "Clear sub", Kind: "expense", Amount: 10, Frequency: "monthly", NextDate: "2026-12-01",
		AutoPost: true, IsSubscription: true, Active: true, ReminderDays: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Business.UpdateRule(business.RecurringRuleInput{
		ID: rule.ID, Name: "Clear sub", Kind: "expense", Amount: 15, Frequency: "monthly",
		NextDate: "2026-12-01", AutoPost: true, IsSubscription: true, Active: true, ReminderDays: 3,
	}); err != nil {
		t.Fatal(err)
	}
	if hist, err := rt.Business.ListSubscriptionPriceHistory(0, 10); err != nil || len(hist) < 2 {
		t.Fatalf("price history not recorded: %+v err=%v", hist, err)
	}
	res, err := rt.ClearData([]string{"business"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Categories) != 1 || res.Categories[0] != "business" {
		t.Fatalf("clear result wrong: %+v", res)
	}
	db := rt.Store.DB()
	for _, table := range []string{"budgets", "recurring_money_rules", "subscription_price_history"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s rows after clear = %d err=%v", table, n, err)
		}
	}
}
