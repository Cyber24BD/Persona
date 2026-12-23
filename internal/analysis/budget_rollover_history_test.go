package analysis

import (
	"strings"
	"testing"
	"time"
)

func TestSpendForecastRolloverThresholdsAndSubscriptionPriceChanges(t *testing.T) {
	svc, st, _, today := setup(t)
	now := nowRFC()
	todayT, err := time.Parse(dateLayout, today)
	if err != nil {
		t.Fatal(err)
	}
	prevMonthFirst := time.Date(todayT.Year(), todayT.Month()-1, 1, 0, 0, 0, 0, time.UTC)
	twoPrevMonthFirst := time.Date(todayT.Year(), todayT.Month()-2, 1, 0, 0, 0, 0, time.UTC)
	exec := func(q string, args ...any) int64 {
		t.Helper()
		res, err := st.DB().Exec(q, args...)
		if err != nil {
			t.Fatalf("seed: %v\n%s", err, q)
		}
		id, _ := res.LastInsertId()
		return id
	}
	// Category-isolated budget that rolls over prior unspent: 100 + 40 = 140
	// effective, 85 spent this month = 60.7% -> warning at a custom 60% threshold.
	// October spent 60 leaves 40; November effectively had 140 and spent 100,
	// leaving 40 to roll into December.
	catID := exec(`INSERT INTO money_categories(name, color) VALUES('Rollover cat', '#2856b8')`)
	exec(`INSERT INTO budgets(name, category_id, period, amount, rollover, warning_pct, enabled, created_at, updated_at)
		VALUES('Rollover', ?, 'monthly', 100, 1, 60, 1, ?, ?)`, catID, twoPrevMonthFirst.Format(dateLayout)+"T00:00:00Z", now)
	exec(`INSERT INTO money_entries(date, kind, amount, category_id, created_at, updated_at) VALUES(?, 'expense', 60, ?, ?, ?)`,
		twoPrevMonthFirst.Format(dateLayout), catID, now, now)
	exec(`INSERT INTO money_entries(date, kind, amount, category_id, created_at, updated_at) VALUES(?, 'expense', 100, ?, ?, ?)`,
		prevMonthFirst.Format(dateLayout), catID, now, now)
	exec(`INSERT INTO money_entries(date, kind, amount, category_id, created_at, updated_at) VALUES(?, 'expense', 85, ?, ?, ?)`,
		today, catID, now, now)

	// Subscription price changes: two in the last 30 days, one outside the range.
	ruleID := exec(`INSERT INTO recurring_money_rules(name, kind, amount, frequency, next_date, auto_post, is_subscription,
		reminder_days, active, created_at, updated_at)
		VALUES('Streaming', 'expense', 25, 'monthly', ?, 1, 1, 3, 1, ?, ?)`, today, now, now)
	exec(`INSERT INTO subscription_price_history(rule_id, rule_name, old_amount, new_amount, old_frequency, new_frequency, changed_at)
		VALUES(?, 'Streaming', 0, 10, '', 'monthly', ?)`, ruleID, addDays(today, -60)+"T10:00:00Z")
	exec(`INSERT INTO subscription_price_history(rule_id, rule_name, old_amount, new_amount, old_frequency, new_frequency, changed_at)
		VALUES(?, 'Streaming', 10, 15, 'monthly', 'monthly', ?)`, ruleID, addDays(today, -1)+"T10:00:00Z")
	exec(`INSERT INTO subscription_price_history(rule_id, rule_name, old_amount, new_amount, old_frequency, new_frequency, changed_at)
		VALUES(?, 'Streaming', 15, 25, 'monthly', 'monthly', ?)`, ruleID, today+"T10:00:00Z")

	a, err := svc.GetAnalysis("30d", "", "")
	if err != nil {
		t.Fatal(err)
	}
	f := a.SpendForecast
	var found *ForecastBudget
	for i := range f.Budgets {
		if f.Budgets[i].CategoryID == catID {
			found = &f.Budgets[i]
		}
	}
	if found == nil {
		t.Fatalf("rollover budget missing: %+v", f.Budgets)
	}
	if found.BaseAmount != 100 || found.RolloverAmount != 40 || found.Amount != 140 || !found.Rollover || found.WarningPct != 60 {
		t.Fatalf("forecast rollover fields wrong: %+v", *found)
	}
	if found.Spent != 85 || found.Remaining != 55 || found.Percent != 60.7 || found.Status != "warning" {
		t.Fatalf("forecast rollover status wrong: %+v", *found)
	}
	if f.SubscriptionPriceChangeCount != 2 || len(f.SubscriptionPriceChanges) != 2 {
		t.Fatalf("price changes = %+v count=%d", f.SubscriptionPriceChanges, f.SubscriptionPriceChangeCount)
	}
	newest := f.SubscriptionPriceChanges[0]
	if newest.Name != "Streaming" || newest.OldAmount != 15 || newest.NewAmount != 25 || newest.ChangeAmount != 10 || newest.MonthlyDelta != 10 {
		t.Fatalf("newest price change wrong: %+v", newest)
	}
	if f.SubscriptionPriceMonthlyDelta != 15 {
		t.Fatalf("monthly delta = %v want 15", f.SubscriptionPriceMonthlyDelta)
	}
	foundInsight := false
	for _, ins := range a.Insights {
		if strings.Contains(strings.ToLower(ins), "price change") {
			foundInsight = true
		}
	}
	if !foundInsight {
		t.Fatalf("price change insight missing: %v", a.Insights)
	}
}
