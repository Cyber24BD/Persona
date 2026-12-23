package business

import (
	"testing"
	"time"
)

func TestBudgetMigrationV5RolloverThresholdAndPriceHistory(t *testing.T) {
	svc, _ := newTestService(t)
	db := svc.db.DB()
	for _, col := range []string{"rollover", "warning_pct", "alert_fired_period", "alert_fired_status"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('budgets') WHERE name = ?`, col).Scan(&n); err != nil || n != 1 {
			t.Fatalf("budgets.%s missing (n=%d err=%v)", col, n, err)
		}
	}
	for _, col := range []string{"id", "rule_id", "rule_name", "old_amount", "new_amount", "old_frequency", "new_frequency", "changed_at"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('subscription_price_history') WHERE name = ?`, col).Scan(&n); err != nil || n != 1 {
			t.Fatalf("subscription_price_history.%s missing (n=%d err=%v)", col, n, err)
		}
	}
	for _, idx := range []string{"idx_subscription_price_history_rule", "idx_subscription_price_history_changed"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, idx).Scan(&n); err != nil || n != 1 {
			t.Fatalf("index %s missing (n=%d err=%v)", idx, n, err)
		}
	}
}

func TestBudgetValidationRolloverAndWarningThreshold(t *testing.T) {
	svc, _ := newTestService(t)
	for _, warn := range []int{49, 100, -5} {
		if warn == -5 {
			// Non-positive values normalize to the default 80 for backwards compatibility.
			b, err := svc.CreateBudget(BudgetInput{Name: "Default warn", Amount: 100, Enabled: true, WarningPct: warn})
			if err != nil || b.WarningPct != 80 {
				t.Fatalf("negative warning should default to 80: %+v err=%v", b, err)
			}
			continue
		}
		if _, err := svc.CreateBudget(BudgetInput{Name: "Bad warn", Amount: 100, Enabled: true, WarningPct: warn}); err == nil {
			t.Fatalf("warning %d should be rejected", warn)
		}
	}
	b, err := svc.CreateBudget(BudgetInput{Name: "Custom", Period: "yearly", Amount: 200, Enabled: true, Rollover: true, WarningPct: 65})
	if err != nil {
		t.Fatal(err)
	}
	if !b.Rollover || b.WarningPct != 65 || b.Amount != 200 {
		t.Fatalf("saved budget fields wrong: %+v", b)
	}
	got, err := svc.GetBudget(b.ID)
	if err != nil || !got.Rollover || got.WarningPct != 65 {
		t.Fatalf("reloaded budget fields wrong: %+v err=%v", got, err)
	}
}

func TestBudgetRolloverChainsAndDeficitReset(t *testing.T) {
	svc, _ := newTestService(t)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	b, err := svc.CreateBudget(BudgetInput{Name: "Rollover", Period: "monthly", Amount: 100, Enabled: true, Rollover: true, WarningPct: 60})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.DB().Exec(`UPDATE budgets SET created_at = ? WHERE id = ?`, "2026-10-01T00:00:00Z", b.ID); err != nil {
		t.Fatal(err)
	}
	// Oct: 60 spent -> 40 carry. Nov: effective 140, 100 spent -> 40 carry. Dec: effective 140.
	for _, e := range []struct {
		date   string
		amount float64
	}{{"2026-10-05", 60}, {"2026-11-05", 100}, {"2026-12-05", 85}} {
		if _, err := svc.CreateMoneyEntry(MoneyEntryInput{Date: e.date, Kind: "expense", Amount: e.amount}); err != nil {
			t.Fatal(err)
		}
	}
	sum, err := svc.budgetStatusAt("2026-12", now)
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Budgets) != 1 {
		t.Fatalf("budgets = %d", len(sum.Budgets))
	}
	st := sum.Budgets[0]
	if st.BaseAmount != 100 || st.RolloverAmount != 40 || st.Amount != 140 {
		t.Fatalf("rollover amounts wrong: %+v", st)
	}
	if st.Spent != 85 || st.Remaining != 55 || st.Percent != 60.7 || st.Status != "warning" {
		t.Fatalf("rollover status wrong: %+v", st)
	}
	// A higher threshold makes 60.7% ok.
	if _, err := svc.UpdateBudget(BudgetInput{ID: b.ID, Name: "Rollover", Period: "monthly", Amount: 100, Enabled: true, Rollover: true, WarningPct: 80}); err != nil {
		t.Fatal(err)
	}
	sum, err = svc.budgetStatusAt("2026-12", now)
	if err != nil || sum.Budgets[0].Status != "ok" {
		t.Fatalf("threshold 80 should be ok: %+v err=%v", sum.Budgets, err)
	}
	// Deficit in October resets carry into November, while November's own
	// unspent budget rolls into December.
	cat, err := svc.CreateMoneyCategory(MoneyCategoryInput{Name: "Deficit cat", Color: "#2856b8"})
	if err != nil {
		t.Fatal(err)
	}
	b3, err := svc.CreateBudget(BudgetInput{Name: "Deficit cat", CategoryID: cat.ID, Period: "monthly", Amount: 100, Enabled: true, Rollover: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.DB().Exec(`UPDATE budgets SET created_at = ? WHERE id = ?`, "2026-10-01T00:00:00Z", b3.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateMoneyEntry(MoneyEntryInput{Date: "2026-10-07", Kind: "expense", Amount: 120, CategoryID: cat.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateMoneyEntry(MoneyEntryInput{Date: "2026-11-07", Kind: "expense", Amount: 20, CategoryID: cat.ID}); err != nil {
		t.Fatal(err)
	}
	// October overspend resets the carry into November to zero.
	sum, err = svc.budgetStatusAt("2026-11", now)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range sum.Budgets {
		if st.BudgetID == b3.ID && (st.RolloverAmount != 0 || st.Amount != 100) {
			t.Fatalf("deficit should reset rollover: %+v", st)
		}
	}
	// November then leaves 80 unspent, which rolls into December.
	sum, err = svc.budgetStatusAt("2026-12", now)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range sum.Budgets {
		if st.BudgetID == b3.ID && (st.RolloverAmount != 80 || st.Amount != 180) {
			t.Fatalf("post-deficit rollover wrong: %+v", st)
		}
	}
}

func TestBudgetAlertsOncePerPeriodEscalationAndHook(t *testing.T) {
	svc, _ := newTestService(t)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	b, err := svc.CreateBudget(BudgetInput{Name: "Groceries", Period: "monthly", Amount: 100, Enabled: true, WarningPct: 80})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateMoneyEntry(MoneyEntryInput{Date: "2026-12-02", Kind: "expense", Amount: 85}); err != nil {
		t.Fatal(err)
	}
	// No hook wired: backgroundTick must not claim alerts yet.
	svc.backgroundTick(now)
	alerts, err := svc.CheckBudgetAlertsAt(now)
	if err != nil {
		t.Fatal(err)
	}
	if len(alerts) != 1 || alerts[0].Status != "warning" || alerts[0].BudgetID != b.ID {
		t.Fatalf("warning alert wrong: %+v", alerts)
	}
	if again, err := svc.CheckBudgetAlertsAt(now); err != nil || len(again) != 0 {
		t.Fatalf("alert should fire once per period: %+v err=%v", again, err)
	}
	// Escalate to over: fires once more in the same period.
	if _, err := svc.CreateMoneyEntry(MoneyEntryInput{Date: "2026-12-03", Kind: "expense", Amount: 25}); err != nil {
		t.Fatal(err)
	}
	over, err := svc.CheckBudgetAlertsAt(now)
	if err != nil || len(over) != 1 || over[0].Status != "over" {
		t.Fatalf("over alert wrong: %+v err=%v", over, err)
	}
	if again, _ := svc.CheckBudgetAlertsAt(now); len(again) != 0 {
		t.Fatalf("over alert duplicated: %+v", again)
	}
	// Editing the budget resets the marker so alerts can fire again.
	if _, err := svc.UpdateBudget(BudgetInput{ID: b.ID, Name: "Groceries", Period: "monthly", Amount: 100, Enabled: true, WarningPct: 80}); err != nil {
		t.Fatal(err)
	}
	again, err := svc.CheckBudgetAlertsAt(now)
	if err != nil || len(again) != 1 || again[0].Status != "over" {
		t.Fatalf("alert should refire after budget edit: %+v err=%v", again, err)
	}
	// Next period with no spending has no alert; add hook and verify background delivery.
	svc.SetBudgetAlertHook(func(a BudgetAlert) {})
	next := time.Date(2027, 1, 5, 12, 0, 0, 0, time.UTC)
	if _, err := svc.CreateMoneyEntry(MoneyEntryInput{Date: "2027-01-02", Kind: "expense", Amount: 90}); err != nil {
		t.Fatal(err)
	}
	var got []BudgetAlert
	svc.SetBudgetAlertHook(func(a BudgetAlert) { got = append(got, a) })
	svc.backgroundTick(next)
	if len(got) != 1 || got[0].BudgetID != b.ID || got[0].Status != "warning" {
		t.Fatalf("background alert hook wrong: %+v", got)
	}
}

func TestSubscriptionPriceHistoryRecordedAndCascades(t *testing.T) {
	svc, _ := newTestService(t)
	rule, err := svc.CreateRule(RecurringRuleInput{
		Name: "Streaming", Kind: "expense", Amount: 10, Frequency: "monthly", NextDate: "2026-12-01",
		AutoPost: true, IsSubscription: true, Active: true, ReminderDays: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	hist, err := svc.ListSubscriptionPriceHistory(rule.ID, 10)
	if err != nil || len(hist) != 1 || !hist[0].IsInitial || hist[0].NewAmount != 10 {
		t.Fatalf("initial history wrong: %+v err=%v", hist, err)
	}
	// Amount change logs a real change row.
	updated, err := svc.UpdateRule(RecurringRuleInput{
		ID: rule.ID, Name: "Streaming", Kind: "expense", Amount: 15, Frequency: "monthly",
		NextDate: "2026-12-01", AutoPost: true, IsSubscription: true, Active: true, ReminderDays: 3,
	})
	if err != nil || updated.Amount != 15 {
		t.Fatalf("update amount: %+v err=%v", updated, err)
	}
	hist, _ = svc.ListSubscriptionPriceHistory(rule.ID, 10)
	if len(hist) != 2 || hist[0].IsInitial || hist[0].OldAmount != 10 || hist[0].NewAmount != 15 || hist[0].ChangeAmount != 5 || hist[0].MonthlyDelta != 5 {
		t.Fatalf("amount change history wrong: %+v", hist)
	}
	// Name-only change and next-date change do not add price history.
	if _, err := svc.UpdateRule(RecurringRuleInput{
		ID: rule.ID, Name: "Streaming Plus", Kind: "expense", Amount: 15, Frequency: "monthly",
		NextDate: "2026-12-15", AutoPost: true, IsSubscription: true, Active: true, ReminderDays: 3,
	}); err != nil {
		t.Fatal(err)
	}
	if hist, _ = svc.ListSubscriptionPriceHistory(rule.ID, 10); len(hist) != 2 {
		t.Fatalf("name/date change should not log price history: %d", len(hist))
	}
	// Frequency change logs old/new frequency and normalized monthly delta.
	if _, err := svc.UpdateRule(RecurringRuleInput{
		ID: rule.ID, Name: "Streaming Plus", Kind: "expense", Amount: 15, Frequency: "yearly",
		NextDate: "2026-12-15", AutoPost: true, IsSubscription: true, Active: true, ReminderDays: 3,
	}); err != nil {
		t.Fatal(err)
	}
	hist, _ = svc.ListSubscriptionPriceHistory(rule.ID, 10)
	if len(hist) != 3 || hist[0].NewFrequency != "yearly" || hist[0].OldFrequency != "monthly" || hist[0].MonthlyDelta != -13.75 {
		t.Fatalf("frequency change history wrong: %+v", hist)
	}
	// Non-subscription rule logs nothing; converting it to a subscription logs initial.
	plain, err := svc.CreateRule(RecurringRuleInput{
		Name: "Rent", Kind: "expense", Amount: 1200, Frequency: "monthly", NextDate: "2026-12-01",
		AutoPost: true, IsSubscription: false, Active: true, ReminderDays: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if hist, _ = svc.ListSubscriptionPriceHistory(plain.ID, 10); len(hist) != 0 {
		t.Fatalf("non-subscription should not log history: %+v", hist)
	}
	if _, err := svc.UpdateRule(RecurringRuleInput{
		ID: plain.ID, Name: "Rent", Kind: "expense", Amount: 1200, Frequency: "monthly",
		NextDate: "2026-12-01", AutoPost: true, IsSubscription: true, Active: true, ReminderDays: 3,
	}); err != nil {
		t.Fatal(err)
	}
	if hist, _ = svc.ListSubscriptionPriceHistory(plain.ID, 10); len(hist) != 1 || !hist[0].IsInitial {
		t.Fatalf("conversion to subscription should log initial: %+v", hist)
	}
	// All-rule listing combines; deleting rule cascades history.
	all, err := svc.ListSubscriptionPriceHistory(0, 10)
	if err != nil || len(all) < 4 {
		t.Fatalf("all history wrong: %+v err=%v", all, err)
	}
	if err := svc.DeleteRule(rule.ID); err != nil {
		t.Fatal(err)
	}
	if hist, _ = svc.ListSubscriptionPriceHistory(rule.ID, 10); len(hist) != 0 {
		t.Fatalf("deleted rule history not cascaded: %+v", hist)
	}
}
