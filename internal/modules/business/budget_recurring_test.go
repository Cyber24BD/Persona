package business

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func TestBudgetMigrationSchema(t *testing.T) {
	svc, _ := newTestService(t)
	db := svc.db.DB()
	for _, table := range []string{"budgets", "recurring_money_rules"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&n); err != nil || n != 1 {
			t.Fatalf("table %s missing (n=%d err=%v)", table, n, err)
		}
	}
	for _, idx := range []string{
		"idx_budgets_category", "idx_budgets_category_period",
		"idx_recurring_money_rules_active_next", "idx_recurring_money_rules_active_auto_next", "idx_recurring_money_rules_active_sub",
		"idx_money_entries_recurring_rule", "idx_money_entries_kind_date_category",
	} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, idx).Scan(&n); err != nil || n != 1 {
			t.Fatalf("index %s missing (n=%d err=%v)", idx, n, err)
		}
	}
	// money_entries gained recurring_rule_id with default 0.
	var hasCol int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('money_entries') WHERE name = 'recurring_rule_id'`).Scan(&hasCol); err != nil || hasCol != 1 {
		t.Fatalf("recurring_rule_id column missing (n=%d err=%v)", hasCol, err)
	}
	// Required columns exist with expected names.
	checkCols := map[string][]string{
		"budgets": {"id", "name", "category_id", "period", "amount", "enabled", "created_at", "updated_at"},
		"recurring_money_rules": {
			"id", "name", "kind", "amount", "category_id", "client_id", "account_label", "notes_md",
			"frequency", "next_date", "end_date", "auto_post", "is_subscription", "reminder_days", "active",
			"last_posted_date", "reminder_fired_for", "created_at", "updated_at",
		},
	}
	for table, cols := range checkCols {
		for _, col := range cols {
			var n int
			if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, table, col).Scan(&n); err != nil || n != 1 {
				t.Fatalf("%s.%s missing (n=%d err=%v)", table, col, n, err)
			}
		}
	}
}

func TestBudgetsCRUDValidationAndDuplicate(t *testing.T) {
	svc, _ := newTestService(t)
	food, err := svc.CreateMoneyCategory(MoneyCategoryInput{Name: "Food", Color: "#157f52"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateBudget(BudgetInput{Name: "Bad", Period: "daily", Amount: 10, Enabled: true}); err == nil {
		t.Fatal("expected invalid period error")
	}
	if _, err := svc.CreateBudget(BudgetInput{Name: "Bad", Amount: 0, Enabled: true}); err == nil {
		t.Fatal("expected zero amount error")
	}
	if _, err := svc.CreateBudget(BudgetInput{Name: "Bad", CategoryID: 99999, Amount: 10, Enabled: true}); err == nil {
		t.Fatal("expected missing category error")
	}
	if _, err := svc.CreateBudget(BudgetInput{Name: strings.Repeat("x", 201), Amount: 10, Enabled: true}); err == nil {
		t.Fatal("expected long name error")
	}

	overall, err := svc.CreateBudget(BudgetInput{Amount: 300, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if overall.Name != "Overall budget" || overall.CategoryID != 0 || overall.Period != "monthly" || overall.Amount != 300 || !overall.Enabled {
		t.Fatalf("unexpected overall budget: %+v", overall)
	}
	foodBudget, err := svc.CreateBudget(BudgetInput{CategoryID: food.ID, Amount: 100, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if foodBudget.Name != "Food" || foodBudget.CategoryID != food.ID || foodBudget.CategoryName != "Food" || foodBudget.CategoryColor != "#157f52" {
		t.Fatalf("unexpected category budget: %+v", foodBudget)
	}
	if _, err := svc.CreateBudget(BudgetInput{CategoryID: food.ID, Amount: 50, Period: "monthly", Enabled: true}); err == nil {
		t.Fatal("expected duplicate category+period error")
	}
	if _, err := svc.CreateBudget(BudgetInput{Amount: 50, Period: "monthly", Enabled: true}); err == nil {
		t.Fatal("expected duplicate overall+period error")
	}
	weekly, err := svc.CreateBudget(BudgetInput{CategoryID: food.ID, Amount: 25, Period: "weekly", Enabled: true})
	if err != nil {
		t.Fatalf("weekly budget for same category should be allowed: %v", err)
	}
	list, err := svc.ListBudgets()
	if err != nil || len(list) != 3 {
		t.Fatalf("list budgets = %d err=%v", len(list), err)
	}
	if list[0].CategoryID != 0 || list[0].ID != overall.ID {
		t.Fatalf("overall budget should sort first: %+v", list[0])
	}
	got, err := svc.GetBudget(foodBudget.ID)
	if err != nil || got.ID != foodBudget.ID {
		t.Fatalf("get budget failed: %+v (%v)", got, err)
	}
	upd, err := svc.UpdateBudget(BudgetInput{ID: foodBudget.ID, Name: "Groceries", CategoryID: food.ID, Period: "monthly", Amount: 150, Enabled: false})
	if err != nil {
		t.Fatal(err)
	}
	if upd.Name != "Groceries" || upd.Amount != 150 || upd.Enabled {
		t.Fatalf("update budget failed: %+v", upd)
	}
	if _, err := svc.UpdateBudget(BudgetInput{ID: foodBudget.ID, CategoryID: 0, Period: "monthly", Amount: 10, Enabled: true}); err == nil {
		t.Fatal("expected duplicate on update")
	}
	if err := svc.DeleteBudget(weekly.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetBudget(weekly.ID); err == nil {
		t.Fatal("expected deleted budget missing")
	}
	if err := svc.DeleteBudget(99999); err == nil {
		t.Fatal("expected missing budget delete error")
	}
}

func TestBudgetStatusOkWarningOverOverallAndCategory(t *testing.T) {
	svc, _ := newTestService(t)
	food, _ := svc.CreateMoneyCategory(MoneyCategoryInput{Name: "Food"})
	travel, _ := svc.CreateMoneyCategory(MoneyCategoryInput{Name: "Travel"})
	transport, _ := svc.CreateMoneyCategory(MoneyCategoryInput{Name: "Transport"})
	client, _ := svc.CreateClient(ClientInput{Name: "Acme"})

	// December 2026 spending: 85 + 120 + 10 = 215 expenses.
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := svc.CreateMoneyEntry(MoneyEntryInput{Date: "2026-12-05", Kind: "expense", Amount: 85, CategoryID: food.ID})
	must(err)
	_, err = svc.CreateMoneyEntry(MoneyEntryInput{Date: "2026-12-06", Kind: "expense", Amount: 120, CategoryID: travel.ID})
	must(err)
	_, err = svc.CreateMoneyEntry(MoneyEntryInput{Date: "2026-12-07", Kind: "expense", Amount: 10, CategoryID: transport.ID, ClientID: client.ID})
	must(err)
	_, err = svc.CreateMoneyEntry(MoneyEntryInput{Date: "2026-12-08", Kind: "income", Amount: 500, CategoryID: food.ID})
	must(err)
	// Other month expenses must not count for December.
	_, err = svc.CreateMoneyEntry(MoneyEntryInput{Date: "2026-11-30", Kind: "expense", Amount: 999, CategoryID: food.ID})
	must(err)
	_, err = svc.CreateMoneyEntry(MoneyEntryInput{Date: "2027-01-01", Kind: "expense", Amount: 999, CategoryID: food.ID})
	must(err)

	bFood, err := svc.CreateBudget(BudgetInput{CategoryID: food.ID, Period: "monthly", Amount: 100, Enabled: true})
	must(err)
	bTravel, err := svc.CreateBudget(BudgetInput{CategoryID: travel.ID, Period: "monthly", Amount: 100, Enabled: true})
	must(err)
	bTransport, err := svc.CreateBudget(BudgetInput{CategoryID: transport.ID, Period: "monthly", Amount: 100, Enabled: true})
	must(err)
	// Disabled budget must be excluded from status.
	_, err = svc.CreateBudget(BudgetInput{CategoryID: transport.ID, Period: "yearly", Amount: 1000, Enabled: false})
	must(err)

	sum, err := svc.BudgetStatus("2026-12")
	must(err)
	if sum.Month != "2026-12" || sum.Currency != "USD" || sum.MonthStart != "2026-12-01" || sum.MonthEnd != "2026-12-31" {
		t.Fatalf("unexpected summary header: %+v", sum)
	}
	if len(sum.Budgets) != 3 {
		t.Fatalf("want 3 enabled budgets, got %d: %+v", len(sum.Budgets), sum.Budgets)
	}
	byID := map[int64]BudgetStatus{}
	for _, b := range sum.Budgets {
		byID[b.BudgetID] = b
	}
	fb := byID[bFood.ID]
	if fb.Spent != 85 || fb.Percent != 85 || fb.Status != "warning" || fb.Remaining != 15 || fb.PeriodStart != "2026-12-01" || fb.PeriodEnd != "2026-12-31" {
		t.Fatalf("food status wrong: %+v", fb)
	}
	tb := byID[bTravel.ID]
	if tb.Spent != 120 || tb.Percent != 120 || tb.Status != "over" || tb.Remaining != -20 {
		t.Fatalf("travel status wrong: %+v", tb)
	}
	tr := byID[bTransport.ID]
	if tr.Spent != 10 || tr.Percent != 10 || tr.Status != "ok" || tr.Remaining != 90 {
		t.Fatalf("transport status wrong: %+v", tr)
	}
	if sum.TotalBudgeted != 300 || sum.TotalSpent != 215 || sum.TotalRemaining != 85 || sum.OverallPercent != 71.7 || sum.OverallStatus != "ok" {
		t.Fatalf("totals wrong: %+v", sum)
	}
	if sum.OkCount != 1 || sum.WarningCount != 1 || sum.OverCount != 1 || sum.MonthExpenses != 215 {
		t.Fatalf("counts/month expenses wrong: %+v", sum)
	}
	// Boundary: exactly 100% is warning, not over.
	_, err = svc.UpdateBudget(BudgetInput{ID: bTravel.ID, Name: "Travel", CategoryID: travel.ID, Period: "monthly", Amount: 120, Enabled: true})
	must(err)
	// Wait: 120/120 = 100 -> warning.
	sum, err = svc.BudgetStatus("2026-12")
	must(err)
	byID = map[int64]BudgetStatus{}
	for _, b := range sum.Budgets {
		byID[b.BudgetID] = b
	}
	if st := byID[bTravel.ID]; st.Percent != 100 || st.Status != "warning" {
		t.Fatalf("exactly 100%% should be warning: %+v", st)
	}

	// Overall budget counts every expense, including uncategorized ones.
	_, err = svc.CreateMoneyEntry(MoneyEntryInput{Date: "2026-12-09", Kind: "expense", Amount: 25})
	must(err)
	overall, err := svc.CreateBudget(BudgetInput{Amount: 200, Period: "monthly", Enabled: true})
	must(err)
	sum, err = svc.BudgetStatus("2026-12")
	must(err)
	foundOverall := false
	for _, b := range sum.Budgets {
		if b.BudgetID == overall.ID {
			foundOverall = true
			if b.CategoryID != 0 || b.Spent != 240 || b.Percent != 120 || b.Status != "over" || b.Remaining != -40 {
				t.Fatalf("overall status wrong: %+v", b)
			}
		}
	}
	if !foundOverall {
		t.Fatal("overall budget missing from status")
	}

	// Empty month defaults to the current local month; bad month rejected.
	current, err := svc.BudgetStatus("")
	if err != nil || current.Month != time.Now().Format("2006-01") {
		t.Fatalf("default month wrong: %+v err=%v", current, err)
	}
	if _, err := svc.BudgetStatus("2026-13"); err == nil {
		t.Fatal("expected invalid month error")
	}
	if _, err := svc.BudgetStatus("2026-1"); err == nil {
		t.Fatal("expected invalid month format error")
	}

	// Weekly and yearly windows: a weekly budget for March 2025 uses the week
	// containing 2025-03-31 (Monday) and a yearly budget uses all of 2025.
	_, err = svc.CreateMoneyEntry(MoneyEntryInput{Date: "2025-03-31", Kind: "expense", Amount: 40, CategoryID: food.ID})
	must(err)
	_, err = svc.CreateMoneyEntry(MoneyEntryInput{Date: "2025-03-30", Kind: "expense", Amount: 999, CategoryID: food.ID})
	must(err)
	_, err = svc.CreateMoneyEntry(MoneyEntryInput{Date: "2025-12-31", Kind: "expense", Amount: 60, CategoryID: food.ID})
	must(err)
	bWeek, err := svc.CreateBudget(BudgetInput{CategoryID: food.ID, Period: "weekly", Amount: 100, Enabled: true})
	must(err)
	bYear, err := svc.CreateBudget(BudgetInput{CategoryID: food.ID, Period: "yearly", Amount: 1000, Enabled: true})
	must(err)
	sum, err = svc.BudgetStatus("2025-03")
	must(err)
	for _, b := range sum.Budgets {
		if b.BudgetID == bWeek.ID {
			if b.PeriodStart != "2025-03-31" || b.PeriodEnd != "2025-04-06" || b.Spent != 40 {
				t.Fatalf("weekly window wrong: %+v", b)
			}
		}
		if b.BudgetID == bYear.ID {
			if b.PeriodStart != "2025-01-01" || b.PeriodEnd != "2025-12-31" || b.Spent != 1099 {
				t.Fatalf("yearly window wrong: %+v", b)
			}
		}
	}
}

func TestRecurringRuleCRUDAndValidation(t *testing.T) {
	svc, _ := newTestService(t)
	food, _ := svc.CreateMoneyCategory(MoneyCategoryInput{Name: "Food"})
	client, _ := svc.CreateClient(ClientInput{Name: "Acme"})

	invalid := []RecurringRuleInput{
		{Name: "", Kind: "expense", Amount: 10, Frequency: "monthly", NextDate: "2026-01-01"},
		{Name: "X", Kind: "gift", Amount: 10, Frequency: "monthly", NextDate: "2026-01-01"},
		{Name: "X", Kind: "expense", Amount: 0, Frequency: "monthly", NextDate: "2026-01-01"},
		{Name: "X", Kind: "expense", Amount: -5, Frequency: "monthly", NextDate: "2026-01-01"},
		{Name: "X", Kind: "expense", Amount: 10, Frequency: "hourly", NextDate: "2026-01-01"},
		{Name: "X", Kind: "expense", Amount: 10, Frequency: "monthly", NextDate: ""},
		{Name: "X", Kind: "expense", Amount: 10, Frequency: "monthly", NextDate: "2026-13-01"},
		{Name: "X", Kind: "expense", Amount: 10, Frequency: "monthly", NextDate: "2026-02-01", EndDate: "2026-01-15"},
		{Name: "X", Kind: "expense", Amount: 10, Frequency: "monthly", NextDate: "2026-02-01", ReminderDays: -1},
		{Name: "X", Kind: "expense", Amount: 10, Frequency: "monthly", NextDate: "2026-02-01", ReminderDays: 61},
		{Name: "X", Kind: "expense", Amount: 10, Frequency: "monthly", NextDate: "2026-02-01", CategoryID: 99999},
		{Name: "X", Kind: "expense", Amount: 10, Frequency: "monthly", NextDate: "2026-02-01", ClientID: 99999},
	}
	for i, in := range invalid {
		if _, err := svc.CreateRule(in); err == nil {
			t.Fatalf("case %d: expected validation error for %+v", i, in)
		}
	}

	rule, err := svc.CreateRule(RecurringRuleInput{
		Name: "Rent", Kind: "expense", Amount: 1200.555, CategoryID: food.ID, ClientID: client.ID,
		AccountLabel: "Bank", NotesMD: "Monthly rent", Frequency: "monthly", NextDate: "2026-02-01",
		EndDate: "2026-12-01", AutoPost: true, IsSubscription: false, ReminderDays: 5, Active: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rule.Amount != 1200.56 || rule.CategoryName != "Food" || rule.ClientName != "Acme" || rule.Frequency != "monthly" ||
		rule.NextDate != "2026-02-01" || rule.EndDate != "2026-12-01" || !rule.AutoPost || !rule.Active ||
		rule.ReminderDays != 5 || rule.LastPostedDate != "" || rule.ReminderFiredFor != "" {
		t.Fatalf("unexpected rule: %+v", rule)
	}
	// Frequency defaults to monthly.
	def, err := svc.CreateRule(RecurringRuleInput{Name: "Default freq", Kind: "expense", Amount: 5, Frequency: "", NextDate: "2026-03-01", Active: true, AutoPost: false})
	if err != nil || def.Frequency != "monthly" {
		t.Fatalf("frequency default failed: %+v (%v)", def, err)
	}
	// Active toggle and edits.
	upd, err := svc.UpdateRule(RecurringRuleInput{
		ID: rule.ID, Name: "Rent v2", Kind: "expense", Amount: 1300, CategoryID: food.ID, ClientID: client.ID,
		AccountLabel: "Bank 2", NotesMD: "Updated", Frequency: "quarterly", NextDate: "2026-03-01",
		EndDate: "2026-12-01", AutoPost: false, IsSubscription: true, ReminderDays: 0, Active: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if upd.Name != "Rent v2" || upd.Amount != 1300 || upd.Frequency != "quarterly" || upd.NextDate != "2026-03-01" ||
		upd.AutoPost || !upd.IsSubscription || upd.ReminderDays != 0 || upd.Active {
		t.Fatalf("update rule failed: %+v", upd)
	}
	// Pause/resume via a full input update.
	resumed, err := svc.UpdateRule(RecurringRuleInput{
		ID: upd.ID, Name: upd.Name, Kind: upd.Kind, Amount: upd.Amount, CategoryID: upd.CategoryID, ClientID: upd.ClientID,
		AccountLabel: upd.AccountLabel, NotesMD: upd.NotesMD, Frequency: upd.Frequency, NextDate: upd.NextDate,
		EndDate: upd.EndDate, AutoPost: upd.AutoPost, IsSubscription: upd.IsSubscription, ReminderDays: upd.ReminderDays, Active: true,
	})
	if err != nil || !resumed.Active {
		t.Fatalf("resume failed: %+v (%v)", resumed, err)
	}
	// Filters.
	all, err := svc.ListRules(RecurringRuleFilter{})
	if err != nil || len(all) != 2 {
		t.Fatalf("list all rules = %d err=%v", len(all), err)
	}
	inactiveList, err := svc.ListRules(RecurringRuleFilter{Active: "inactive"})
	if err != nil || len(inactiveList) != 0 {
		t.Fatalf("inactive filter = %+v err=%v", inactiveList, err)
	}
	activeSubs, err := svc.ListRules(RecurringRuleFilter{Active: "active", SubscriptionOnly: true, Kind: "expense"})
	if err != nil || len(activeSubs) != 1 || activeSubs[0].ID != rule.ID {
		t.Fatalf("subscription filter = %+v err=%v", activeSubs, err)
	}
	if err := svc.DeleteRule(def.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetRule(def.ID); err == nil {
		t.Fatal("expected deleted rule missing")
	}
	if err := svc.DeleteRule(99999); err == nil {
		t.Fatal("expected missing rule delete error")
	}
}

func TestAddMonthsClampedAndAdvanceRuleDate(t *testing.T) {
	cases := []struct {
		date, freq, want string
	}{
		{"2026-01-31", "monthly", "2026-02-28"},
		{"2024-01-31", "monthly", "2024-02-29"},
		{"2026-01-31", "quarterly", "2026-04-30"},
		{"2024-02-29", "yearly", "2025-02-28"},
		{"2026-12-31", "yearly", "2027-12-31"},
		{"2026-12-28", "weekly", "2027-01-04"},
	}
	for _, c := range cases {
		got, err := advanceRuleDate(c.date, c.freq)
		if err != nil || got != c.want {
			t.Fatalf("advance(%s,%s) = %q err=%v, want %q", c.date, c.freq, got, err, c.want)
		}
	}
}

func TestGenerateRecurringMoneyFrequencies(t *testing.T) {
	cases := []struct {
		name     string
		freq     string
		next     string
		today    string
		want     []string
		wantNext string
	}{
		{"weekly", "weekly", "2026-01-01", "2026-01-15", []string{"2026-01-01", "2026-01-08", "2026-01-15"}, "2026-01-22"},
		{"monthly clamp", "monthly", "2026-01-31", "2026-01-31", []string{"2026-01-31"}, "2026-02-28"},
		{"quarterly clamp", "quarterly", "2025-11-30", "2026-01-31", []string{"2025-11-30"}, "2026-02-28"},
		{"yearly leap", "yearly", "2024-02-29", "2025-03-01", []string{"2024-02-29", "2025-02-28"}, "2026-02-28"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			cat, _ := svc.CreateMoneyCategory(MoneyCategoryInput{Name: "Bills"})
			client, _ := svc.CreateClient(ClientInput{Name: "Acme"})
			rule, err := svc.CreateRule(RecurringRuleInput{
				Name: tc.name, Kind: "expense", Amount: 49.99, CategoryID: cat.ID, ClientID: client.ID,
				AccountLabel: "Card", NotesMD: "Auto", Frequency: tc.freq, NextDate: tc.next,
				AutoPost: true, ReminderDays: 3, Active: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			n, err := svc.GenerateRecurringMoney(tc.today)
			if err != nil {
				t.Fatal(err)
			}
			if n != len(tc.want) {
				t.Fatalf("generated %d, want %d", n, len(tc.want))
			}
			entries, err := svc.ListMoneyEntries(MoneyFilter{Search: "Auto"})
			if err != nil || len(entries) != len(tc.want) {
				t.Fatalf("entries = %d err=%v", len(entries), err)
			}
			gotDates := map[string]MoneyEntry{}
			for _, e := range entries {
				if e.RecurringRuleID != rule.ID || e.Kind != "expense" || e.Amount != 49.99 || e.CategoryID != cat.ID ||
					e.ClientID != client.ID || e.CategoryName != "Bills" || e.AccountLabel != "Card" || e.NotesMD != "Auto" {
					t.Fatalf("posted entry fields wrong: %+v", e)
				}
				gotDates[e.Date] = e
			}
			for _, d := range tc.want {
				if _, ok := gotDates[d]; !ok {
					t.Fatalf("missing occurrence %s in %+v", d, tc.want)
				}
			}
			after, err := svc.GetRule(rule.ID)
			if err != nil {
				t.Fatal(err)
			}
			if after.NextDate != tc.wantNext {
				t.Fatalf("next date = %q, want %q", after.NextDate, tc.wantNext)
			}
			if after.LastPostedDate != tc.want[len(tc.want)-1] {
				t.Fatalf("last posted = %q, want %q", after.LastPostedDate, tc.want[len(tc.want)-1])
			}
			if after.ReminderFiredFor != "" {
				t.Fatalf("reminder marker should be cleared after advancing: %q", after.ReminderFiredFor)
			}
			// Idempotent: nothing more due at the same date.
			again, err := svc.GenerateRecurringMoney(tc.today)
			if err != nil || again != 0 {
				t.Fatalf("second run generated %d err=%v", again, err)
			}
		})
	}
}

func TestGenerateRecurringMoneyEndDateCapAndInactive(t *testing.T) {
	svc, _ := newTestService(t)
	// Weekly through an end date; posts occurrences up to the end then deactivates.
	ended, err := svc.CreateRule(RecurringRuleInput{
		Name: "Ended", Kind: "expense", Amount: 10, Frequency: "weekly", NextDate: "2026-02-01",
		EndDate: "2026-02-10", AutoPost: true, Active: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Inactive or non-auto-post rules are skipped.
	_, err = svc.CreateRule(RecurringRuleInput{Name: "Paused", Kind: "expense", Amount: 10, Frequency: "weekly", NextDate: "2026-01-01", AutoPost: true, Active: false})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.CreateRule(RecurringRuleInput{Name: "Manual", Kind: "expense", Amount: 10, Frequency: "weekly", NextDate: "2026-01-01", AutoPost: false, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	n, err := svc.GenerateRecurringMoney("2026-03-01")
	if err != nil || n != 2 {
		t.Fatalf("ended run = %d err=%v, want 2", n, err)
	}
	after, err := svc.GetRule(ended.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Active || after.LastPostedDate != "2026-02-08" || after.NextDate != "2026-02-15" {
		t.Fatalf("ended rule state wrong: %+v", after)
	}
	entries, err := svc.ListMoneyEntries(MoneyFilter{})
	if err != nil {
		t.Fatal(err)
	}
	dates := []string{}
	for _, e := range entries {
		dates = append(dates, e.Date)
	}
	if len(dates) != 2 || entries[0].RecurringRuleID != ended.ID || entries[1].RecurringRuleID != ended.ID {
		t.Fatalf("ended entries wrong: %+v", entries)
	}
	if more, err := svc.GenerateRecurringMoney("2026-12-31"); err != nil || more != 0 {
		t.Fatalf("ended rule posted again: %d err=%v", more, err)
	}

	// Catch-up cap: weekly since 2020 is capped at 240 occurrences per call.
	capped, err := svc.CreateRule(RecurringRuleInput{
		Name: "Capped", Kind: "expense", Amount: 1, Frequency: "weekly", NextDate: "2020-01-01",
		AutoPost: true, Active: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	n, err = svc.GenerateRecurringMoney("2026-01-01")
	if err != nil || n != 240 {
		t.Fatalf("cap run = %d err=%v, want 240", n, err)
	}
	cappedAfter, err := svc.GetRule(capped.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantNext := "2020-01-01"
	for i := 0; i < 240; i++ {
		wantNext, _ = advanceRuleDate(wantNext, "weekly")
	}
	if cappedAfter.NextDate != wantNext || cappedAfter.NextDate > "2026-01-01" || !cappedAfter.Active {
		t.Fatalf("cap next date wrong: %+v want %s", cappedAfter, wantNext)
	}
	// A second call continues catch-up from the advanced date.
	n2, err := svc.GenerateRecurringMoney("2026-01-01")
	if err != nil || n2 == 0 || n2 > 240 {
		t.Fatalf("second cap run = %d err=%v", n2, err)
	}
}

func TestRecurringRuleIDOnMoneyEntry(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetDirectory(stubDirectory{})
	e, err := svc.CreateMoneyEntry(MoneyEntryInput{
		Date: "2026-05-01", Kind: "expense", Amount: 12.5, AccountLabel: "Cash", NotesMD: "Linked", RecurringRuleID: 77,
	})
	if err != nil {
		t.Fatal(err)
	}
	if e.RecurringRuleID != 77 {
		t.Fatalf("recurring rule id on entry = %d", e.RecurringRuleID)
	}
	got, err := svc.GetMoneyEntry(e.ID)
	if err != nil || got.RecurringRuleID != 77 {
		t.Fatalf("get entry recurring rule id = %+v err=%v", got, err)
	}
	list, err := svc.ListMoneyEntries(MoneyFilter{})
	if err != nil || len(list) != 1 || list[0].RecurringRuleID != 77 {
		t.Fatalf("list entry recurring rule id = %+v err=%v", list, err)
	}
	// Editing without specifying the rule preserves the link.
	upd, err := svc.UpdateMoneyEntry(MoneyEntryInput{ID: e.ID, Date: "2026-05-02", Kind: "expense", Amount: 13, AccountLabel: "Cash", NotesMD: "Updated"})
	if err != nil || upd.RecurringRuleID != 77 || upd.Amount != 13 {
		t.Fatalf("update lost recurring link: %+v err=%v", upd, err)
	}
}

func TestUpcomingBillsAndSubscriptionSummary(t *testing.T) {
	svc, _ := newTestService(t)
	todayT := time.Now()
	day := func(offset int) string { return todayT.AddDate(0, 0, offset).Format(dateLayout) }
	cat, _ := svc.CreateMoneyCategory(MoneyCategoryInput{Name: "Bills", Color: "#2856b8"})

	must := func(r RecurringRule, err error) RecurringRule {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	weekly := must(svc.CreateRule(RecurringRuleInput{
		Name: "Weekly sub", Kind: "expense", Amount: 5, CategoryID: cat.ID, Frequency: "weekly",
		NextDate: day(1), EndDate: day(20), AutoPost: true, IsSubscription: true, ReminderDays: 2, Active: true,
	}))
	monthly := must(svc.CreateRule(RecurringRuleInput{
		Name: "Monthly sub", Kind: "expense", Amount: 12, CategoryID: cat.ID, Frequency: "monthly",
		NextDate: day(10), AutoPost: true, IsSubscription: true, ReminderDays: 3, Active: true,
	}))
	quarterly := must(svc.CreateRule(RecurringRuleInput{
		Name: "Quarterly sub", Kind: "expense", Amount: 60, Frequency: "quarterly", NextDate: day(5), Active: true, IsSubscription: true, ReminderDays: 3,
	}))
	yearlySub := must(svc.CreateRule(RecurringRuleInput{
		Name: "Yearly sub", Kind: "expense", Amount: 120, Frequency: "yearly", NextDate: day(15), Active: true, IsSubscription: true, ReminderDays: 3,
	}))
	must(svc.CreateRule(RecurringRuleInput{
		Name: "Salary", Kind: "income", Amount: 1000, Frequency: "monthly", NextDate: day(3), AutoPost: true, Active: true, ReminderDays: 1,
	}))
	must(svc.CreateRule(RecurringRuleInput{
		Name: "Paused sub", Kind: "expense", Amount: 50, Frequency: "monthly", NextDate: day(2), Active: false, IsSubscription: true, ReminderDays: 3,
	}))

	upcoming, err := svc.UpcomingBills(30)
	if err != nil {
		t.Fatal(err)
	}
	// Weekly occurs on days 1,8,15 (end date day 20 cuts day 22); monthly 10,
	// quarterly 5, yearly 15, salary 3. Paused is excluded.
	if len(upcoming) != 7 {
		t.Fatalf("upcoming len = %d: %+v", len(upcoming), upcoming)
	}
	for i := 1; i < len(upcoming); i++ {
		if upcoming[i-1].DueDate > upcoming[i].DueDate {
			t.Fatalf("upcoming not sorted by due date: %+v", upcoming)
		}
		if upcoming[i-1].DueDate == upcoming[i].DueDate && strings.ToLower(upcoming[i-1].Name) > strings.ToLower(upcoming[i].Name) {
			t.Fatalf("upcoming not sorted by name: %+v", upcoming)
		}
	}
	byDueName := map[string]UpcomingBill{}
	for _, u := range upcoming {
		byDueName[u.DueDate+"|"+u.Name] = u
	}
	uw, ok := byDueName[day(1)+"|Weekly sub"]
	if !ok {
		t.Fatalf("weekly occurrence missing: %+v", upcoming)
	}
	if uw.RuleID != weekly.ID || uw.Kind != "expense" || uw.Amount != 5 || uw.Frequency != "weekly" ||
		uw.DaysUntil != 1 || uw.CategoryName != "Bills" || uw.CategoryColor != "#2856b8" ||
		!uw.IsSubscription || !uw.AutoPost || uw.ReminderDays != 2 {
		t.Fatalf("upcoming bill fields wrong: %+v", uw)
	}
	if _, ok := byDueName[day(8)+"|Weekly sub"]; !ok {
		t.Fatal("weekly occurrence day 8 missing")
	}
	if _, ok := byDueName[day(15)+"|Weekly sub"]; !ok {
		t.Fatal("weekly occurrence day 15 missing")
	}
	if _, ok := byDueName[day(22)+"|Weekly sub"]; ok {
		t.Fatal("weekly occurrence past end date should be skipped")
	}
	if u, ok := byDueName[day(3)+"|Salary"]; !ok || u.Kind != "income" || u.RuleID == 0 {
		t.Fatalf("salary occurrence missing/wrong: %+v", u)
	}
	if _, ok := byDueName[day(5)+"|Quarterly sub"]; !ok || quarterly.ID == 0 {
		t.Fatal("quarterly occurrence missing")
	}
	// Default window and narrow window.
	allDefault, err := svc.UpcomingBills(0)
	if err != nil || len(allDefault) < len(upcoming) {
		t.Fatalf("default days wrong: %d err=%v", len(allDefault), err)
	}
	narrow, err := svc.UpcomingBills(1)
	if err != nil || len(narrow) != 1 || narrow[0].DueDate != day(1) {
		t.Fatalf("narrow window wrong: %+v err=%v", narrow, err)
	}
	clamped, err := svc.UpcomingBills(9999)
	if err != nil || len(clamped) == 0 {
		t.Fatalf("clamped window wrong: %d err=%v", len(clamped), err)
	}

	subs, err := svc.SubscriptionSummary()
	if err != nil {
		t.Fatal(err)
	}
	if subs.Currency != "USD" || subs.Count != 4 || len(subs.Items) != 4 {
		t.Fatalf("subscription summary counts wrong: %+v", subs)
	}
	// monthly: 5*52/12 + 12 + 60/3 + 120/12 = 21.6667 + 12 + 20 + 10 = 63.6667 -> 63.67
	// yearly: 260 + 144 + 240 + 120 = 764
	if math.Abs(subs.MonthlyTotal-63.67) > 0.0001 || math.Abs(subs.YearlyTotal-764) > 0.0001 {
		t.Fatalf("subscription totals wrong: %+v", subs)
	}
	if subs.NextRenewal != day(1) || subs.NextRenewalName != "Weekly sub" || subs.NextRenewalDays != 1 || subs.NextRenewalAmount != 5 {
		t.Fatalf("next renewal wrong: %+v", subs)
	}
	for _, it := range subs.Items {
		switch it.RuleID {
		case weekly.ID:
			if it.MonthlyCost != 21.67 || it.YearlyCost != 260 || it.Frequency != "weekly" || it.Amount != 5 {
				t.Fatalf("weekly subscription item wrong: %+v", it)
			}
		case monthly.ID:
			if it.MonthlyCost != 12 || it.YearlyCost != 144 {
				t.Fatalf("monthly subscription item wrong: %+v", it)
			}
		case quarterly.ID:
			if it.MonthlyCost != 20 || it.YearlyCost != 240 {
				t.Fatalf("quarterly subscription item wrong: %+v", it)
			}
		case yearlySub.ID:
			if it.MonthlyCost != 10 || it.YearlyCost != 120 {
				t.Fatalf("yearly subscription item wrong: %+v", it)
			}
		default:
			t.Fatalf("unexpected subscription item: %+v", it)
		}
	}
}

func TestBillRemindersOncePerOccurrenceAndReset(t *testing.T) {
	svc, _ := newTestService(t)
	now := time.Now()
	today := now.Format(dateLayout)
	// Weekly rule due today with a 7-day reminder window: fires today, posts
	// and advances to +7, then fires again for the new occurrence.
	rule, err := svc.CreateRule(RecurringRuleInput{
		Name: "Weekly bill", Kind: "expense", Amount: 20, Frequency: "weekly", NextDate: today,
		AutoPost: true, IsSubscription: true, ReminderDays: 7, Active: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Rule outside its reminder window must not fire.
	_, err = svc.CreateRule(RecurringRuleInput{
		Name: "Later bill", Kind: "expense", Amount: 30, Frequency: "monthly",
		NextDate: now.AddDate(0, 0, 20).Format(dateLayout), AutoPost: true, ReminderDays: 3, Active: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	rems, err := svc.CheckBillRemindersAt(now)
	if err != nil {
		t.Fatal(err)
	}
	if len(rems) != 1 || rems[0].RuleID != rule.ID || rems[0].Name != "Weekly bill" || rems[0].DaysUntil != 0 ||
		rems[0].DueDate != today || rems[0].Amount != 20 || !rems[0].IsSubscription || rems[0].ReminderDays != 7 ||
		!strings.Contains(rems[0].Message, "due today") {
		t.Fatalf("first reminder wrong: %+v", rems)
	}
	// Fires only once per occurrence.
	again, err := svc.CheckBillRemindersAt(now)
	if err != nil || len(again) != 0 {
		t.Fatalf("reminder repeated: %+v err=%v", again, err)
	}
	after, _ := svc.GetRule(rule.ID)
	if after.ReminderFiredFor != today {
		t.Fatalf("reminder_fired_for = %q want %q", after.ReminderFiredFor, today)
	}
	// Posting advances next_date and clears the marker.
	n, err := svc.GenerateRecurringMoney(today)
	if err != nil || n != 1 {
		t.Fatalf("generate = %d err=%v", n, err)
	}
	advanced, _ := svc.GetRule(rule.ID)
	if advanced.NextDate != now.AddDate(0, 0, 7).Format(dateLayout) || advanced.ReminderFiredFor != "" {
		t.Fatalf("advance/reminder reset failed: %+v", advanced)
	}
	next, err := svc.CheckBillRemindersAt(now)
	if err != nil || len(next) != 1 || next[0].RuleID != rule.ID || next[0].DaysUntil != 7 || next[0].DueDate != advanced.NextDate {
		t.Fatalf("next occurrence reminder wrong: %+v err=%v", next, err)
	}
	if oneMore, err := svc.CheckBillRemindersAt(now); err != nil || len(oneMore) != 0 {
		t.Fatalf("next reminder repeated: %+v err=%v", oneMore, err)
	}
	final, _ := svc.GetRule(rule.ID)
	if final.ReminderFiredFor != advanced.NextDate {
		t.Fatalf("final fired marker = %q want %q", final.ReminderFiredFor, advanced.NextDate)
	}
	// Deterministic ordering across rules: same due date sorts by name.
	_, _ = svc.UpdateRule(RecurringRuleInput{
		ID: rule.ID, Name: "Weekly bill", Kind: "expense", Amount: 20, Frequency: "weekly",
		NextDate: today, AutoPost: true, IsSubscription: true, ReminderDays: 7, Active: true,
	})
	_, _ = svc.CreateRule(RecurringRuleInput{
		Name: "Alpha bill", Kind: "expense", Amount: 5, Frequency: "weekly", NextDate: today,
		AutoPost: true, ReminderDays: 0, Active: true,
	})
	ordered, err := svc.CheckBillRemindersAt(now)
	if err != nil || len(ordered) != 2 || ordered[0].Name != "Alpha bill" || ordered[1].Name != "Weekly bill" {
		t.Fatalf("reminder ordering wrong: %+v err=%v", ordered, err)
	}
}

func TestBillReminderHookAndBackgroundLifecycle(t *testing.T) {
	svc, _ := newTestService(t)
	now := time.Now()
	nextDate := now.AddDate(0, 0, 1).Format(dateLayout)
	if _, err := svc.CreateRule(RecurringRuleInput{
		Name: "Soon bill", Kind: "expense", Amount: 15, Frequency: "monthly", NextDate: nextDate,
		AutoPost: false, ReminderDays: 2, Active: true,
	}); err != nil {
		t.Fatal(err)
	}
	// With no hook wired, the background tick must not claim the reminder.
	svc.backgroundTick(now)
	rules, err := svc.ListRules(RecurringRuleFilter{})
	if err != nil || len(rules) != 1 || rules[0].ReminderFiredFor != "" {
		t.Fatalf("nil hook claimed reminder: %+v err=%v", rules, err)
	}
	fired := []BillReminder{}
	svc.SetBillReminderHook(func(r BillReminder) { fired = append(fired, r) })
	svc.backgroundTick(now)
	if len(fired) != 1 || fired[0].Name != "Soon bill" || fired[0].DaysUntil != 1 {
		t.Fatalf("hook reminders = %+v", fired)
	}
	svc.backgroundTick(now)
	if len(fired) != 1 {
		t.Fatalf("hook fired more than once: %+v", fired)
	}

	// Start/Stop cancel cleanly.
	ctx, cancel := context.WithCancel(context.Background())
	svc.startBackground(ctx)
	svc.stopBackground()
	cancel()
	// Restart replaces the previous cancel and stops cleanly again.
	svc.startBackground(context.Background())
	svc.stopBackground()
}

func TestBudgetAndRuleListsReleaseConnection(t *testing.T) {
	svc, _ := newTestService(t)
	now := time.Now().Format(dateLayout)
	if _, err := svc.CreateBudget(BudgetInput{Name: "A", Amount: 100, Period: "monthly", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateRule(RecurringRuleInput{
		Name: "Rule", Kind: "expense", Amount: 5, Frequency: "weekly", NextDate: now,
		AutoPost: true, Active: true, ReminderDays: 3,
	}); err != nil {
		t.Fatal(err)
	}
	// These iterate rows and then must leave the single SQLite connection free
	// for immediate writes.
	if _, err := svc.ListBudgets(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BudgetStatus(""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ListRules(RecurringRuleFilter{}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpcomingBills(30); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SubscriptionSummary(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CheckBillRemindersAt(time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateBudget(BudgetInput{Name: "B", Amount: 200, Period: "yearly", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateBudget(BudgetInput{ID: 1, Name: "A2", Amount: 150, Period: "monthly", Enabled: true}); err != nil {
		t.Fatal(err)
	}
}

func TestBudgetStatusManyBudgetsAggregatesCorrectly(t *testing.T) {
	svc, _ := newTestService(t)
	today := time.Now().Format(dateLayout)
	if _, err := svc.CreateBudget(BudgetInput{Name: "Overall", Amount: 1000, Period: "monthly", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	const n = 40
	var totalExpenses float64
	expected := map[int64]float64{}
	for i := 0; i < n; i++ {
		cat, err := svc.CreateMoneyCategory(MoneyCategoryInput{Name: fmt.Sprintf("Cat %02d", i), Color: "#157f52"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.CreateBudget(BudgetInput{Name: cat.Name, CategoryID: cat.ID, Amount: 50, Period: "monthly", Enabled: true}); err != nil {
			t.Fatal(err)
		}
		amount := float64(10 + i)
		if _, err := svc.CreateMoneyEntry(MoneyEntryInput{
			Date: today, Kind: "expense", Amount: amount, CategoryID: cat.ID,
		}); err != nil {
			t.Fatal(err)
		}
		totalExpenses += amount
		expected[cat.ID] = amount
	}
	start := time.Now()
	summary, err := svc.BudgetStatus("")
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("BudgetStatus for %d budgets took too long: %v", n+1, elapsed)
	}
	if len(summary.Budgets) != n+1 {
		t.Fatalf("enabled budgets = %d, want %d", len(summary.Budgets), n+1)
	}
	if summary.MonthExpenses != totalExpenses {
		t.Fatalf("month expenses = %v, want %v", summary.MonthExpenses, totalExpenses)
	}
	// Overall budget spent = all expenses; each category budget spent its own entry.
	if summary.Budgets[0].Name != "Overall" || summary.Budgets[0].Spent != totalExpenses {
		t.Fatalf("overall budget status wrong: %+v (total %v)", summary.Budgets[0], totalExpenses)
	}
	for _, b := range summary.Budgets[1:] {
		want, ok := expected[b.CategoryID]
		if !ok || b.Spent != want {
			t.Fatalf("category budget %+v spent=%v, want category %d spend %v", b, b.Spent, b.CategoryID, want)
		}
	}
	var wantTotalSpent float64 = totalExpenses
	for _, b := range summary.Budgets[1:] {
		wantTotalSpent += b.Spent
	}
	if math.Abs(summary.TotalSpent-wantTotalSpent) > 0.001 {
		t.Fatalf("total spent = %v, want %v", summary.TotalSpent, wantTotalSpent)
	}
	// Connection is free for a follow-up write after the aggregate reads.
	if _, err := svc.CreateBudget(BudgetInput{Name: "Extra", Amount: 10, Period: "yearly", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	svc.stopBackground()
}
