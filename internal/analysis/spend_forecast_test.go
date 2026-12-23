package analysis

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func TestSpendForecastBudgetsBillsAndSubscriptions(t *testing.T) {
	svc, st, _, today := setup(t)
	now := nowRFC()
	todayT, err := time.Parse(dateLayout, today)
	if err != nil {
		t.Fatal(err)
	}
	day := func(offset int) string { return todayT.AddDate(0, 0, offset).Format(dateLayout) }
	exec := func(q string, args ...any) int64 {
		t.Helper()
		res, err := st.DB().Exec(q, args...)
		if err != nil {
			t.Fatalf("seed: %v\n%s", err, q)
		}
		id, _ := res.LastInsertId()
		return id
	}

	// setup already seeded a 300 expense today. Add a 100 Food expense today.
	foodID := exec(`INSERT INTO money_categories(name, color) VALUES('Food', '#157f52')`)
	exec(`INSERT INTO money_entries(date, kind, amount, category_id, created_at, updated_at) VALUES(?, 'expense', 100, ?, ?, ?)`,
		today, foodID, now, now)
	// Budgets: overall 500 (spent 400 -> 80% warning) and Food 80 (spent 100 -> over).
	exec(`INSERT INTO budgets(name, category_id, period, amount, enabled, created_at, updated_at) VALUES('Overall budget', NULL, 'monthly', 500, 1, ?, ?)`, now, now)
	exec(`INSERT INTO budgets(name, category_id, period, amount, enabled, created_at, updated_at) VALUES('Food', ?, 'monthly', 80, 1, ?, ?)`, foodID, now, now)
	// Disabled budget must be ignored.
	exec(`INSERT INTO budgets(name, category_id, period, amount, enabled, created_at, updated_at) VALUES('Disabled', ?, 'monthly', 10, 0, ?, ?)`, foodID, now, now)

	// Recurring rules: weekly expense sub 5 (days 2,9,16,23,30), monthly expense
	// sub 12 (day 10), monthly income salary 1000 (day 5), paused rule ignored.
	exec(`INSERT INTO recurring_money_rules(name, kind, amount, category_id, frequency, next_date, auto_post, is_subscription, reminder_days, active, created_at, updated_at)
		VALUES('Weekly sub', 'expense', 5, ?, 'weekly', ?, 1, 1, 2, 1, ?, ?)`, foodID, day(2), now, now)
	exec(`INSERT INTO recurring_money_rules(name, kind, amount, category_id, frequency, next_date, auto_post, is_subscription, reminder_days, active, created_at, updated_at)
		VALUES('Monthly sub', 'expense', 12, NULL, 'monthly', ?, 1, 1, 3, 1, ?, ?)`, day(10), now, now)
	exec(`INSERT INTO recurring_money_rules(name, kind, amount, category_id, frequency, next_date, auto_post, is_subscription, reminder_days, active, created_at, updated_at)
		VALUES('Salary', 'income', 1000, NULL, 'monthly', ?, 1, 0, 1, 1, ?, ?)`, day(5), now, now)
	exec(`INSERT INTO recurring_money_rules(name, kind, amount, category_id, frequency, next_date, auto_post, is_subscription, reminder_days, active, created_at, updated_at)
		VALUES('Paused sub', 'expense', 50, NULL, 'monthly', ?, 1, 1, 3, 0, ?, ?)`, day(1), now, now)

	a, err := svc.GetAnalysis("30d", "", "")
	if err != nil {
		t.Fatal(err)
	}
	f := a.SpendForecast
	if f.Month != today[:7] || f.MonthStart != today[:7]+"-01" {
		t.Fatalf("month header wrong: %+v", f)
	}
	y, m, d := todayT.Date()
	daysInMonth := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if f.DaysInMonth != daysInMonth || f.DaysElapsed != d || f.DaysLeft != daysInMonth-d {
		t.Fatalf("day counts wrong: %+v", f)
	}
	if f.MonthToDateExpense != 400 {
		t.Fatalf("month-to-date expense = %v want 400", f.MonthToDateExpense)
	}
	wantPace := round2(400 / float64(d))
	wantProjected := round2(wantPace * float64(daysInMonth))
	if f.DailyPace != wantPace || f.ProjectedMonthEnd != wantProjected {
		t.Fatalf("forecast pace wrong: daily=%v want %v projected=%v want %v", f.DailyPace, wantPace, f.ProjectedMonthEnd, wantProjected)
	}
	if len(f.Budgets) != 2 {
		t.Fatalf("enabled budgets = %d: %+v", len(f.Budgets), f.Budgets)
	}
	if f.Budgets[0].Name != "Overall budget" || f.Budgets[0].CategoryID != 0 || f.Budgets[0].Spent != 400 ||
		f.Budgets[0].Amount != 500 || f.Budgets[0].Percent != 80 || f.Budgets[0].Status != "warning" ||
		f.Budgets[0].Remaining != 100 {
		t.Fatalf("overall forecast budget wrong: %+v", f.Budgets[0])
	}
	if f.Budgets[1].Name != "Food" || f.Budgets[1].CategoryID != foodID || f.Budgets[1].CategoryName != "Food" ||
		f.Budgets[1].Spent != 100 || f.Budgets[1].Amount != 80 || f.Budgets[1].Percent != 125 ||
		f.Budgets[1].Status != "over" || f.Budgets[1].Remaining != -20 {
		t.Fatalf("food forecast budget wrong: %+v", f.Budgets[1])
	}
	if f.TotalBudgeted != 580 || f.TotalSpent != 500 || f.TotalRemaining != 80 || f.OverallPercent != 86.2 || f.OverallStatus != "warning" {
		t.Fatalf("budget totals wrong: %+v", f)
	}

	// Upcoming bills next 30 days: weekly 5 occurrences (25) + monthly sub (12)
	// + salary 1000; expense total only = 37.
	if len(f.UpcomingBills) != 7 {
		t.Fatalf("upcoming bills = %d: %+v", len(f.UpcomingBills), f.UpcomingBills)
	}
	for i := 1; i < len(f.UpcomingBills); i++ {
		if f.UpcomingBills[i-1].DueDate > f.UpcomingBills[i].DueDate {
			t.Fatalf("upcoming bills not sorted: %+v", f.UpcomingBills)
		}
	}
	if f.UpcomingBillsTotal != 37 {
		t.Fatalf("upcoming bills total = %v want 37", f.UpcomingBillsTotal)
	}
	foundWeekly := false
	for _, b := range f.UpcomingBills {
		if b.Name == "Weekly sub" && b.DueDate == day(2) {
			foundWeekly = true
			if b.RuleID <= 0 || b.Kind != "expense" || b.Amount != 5 || b.DaysUntil != 2 || !b.IsSubscription ||
				b.CategoryName != "Food" || b.CategoryColor != "#157f52" {
				t.Fatalf("weekly upcoming bill fields wrong: %+v", b)
			}
		}
	}
	if !foundWeekly {
		t.Fatalf("weekly upcoming bill missing: %+v", f.UpcomingBills)
	}
	// Subscriptions: weekly 5 -> 21.6667 + monthly 12 = 33.6667 -> 33.67;
	// yearly 260 + 144 = 404.
	if f.SubscriptionCount != 2 || math.Abs(f.SubscriptionMonthly-33.67) > 0.0001 || math.Abs(f.SubscriptionYearly-404) > 0.0001 {
		t.Fatalf("subscription summary wrong: %+v", f)
	}
	if f.NextRenewal != day(2) || f.NextRenewalName != "Weekly sub" || f.NextRenewalDays != 2 {
		t.Fatalf("next renewal wrong: %+v", f)
	}
	// Insights should mention subscriptions or budgets.
	joined := strings.Join(a.Insights, " | ")
	if !strings.Contains(joined, "subscription") && !strings.Contains(joined, "budget") && !strings.Contains(joined, "Budget") {
		t.Fatalf("expected spend insights, got: %s", joined)
	}
	// Other ranges still carry the same current-month forecast.
	week, err := svc.GetAnalysis("7d", "", "")
	if err != nil || week.SpendForecast.TotalBudgeted != 580 || week.SpendForecast.MonthToDateExpense != 400 {
		t.Fatalf("7d forecast mismatch: %+v err=%v", week.SpendForecast, err)
	}
}

func TestSpendForecastManyBudgetsAcrossPeriods(t *testing.T) {
	svc, st, _, today := setup(t)
	now := nowRFC()
	exec := func(q string, args ...any) int64 {
		t.Helper()
		res, err := st.DB().Exec(q, args...)
		if err != nil {
			t.Fatalf("seed: %v\n%s", err, q)
		}
		id, _ := res.LastInsertId()
		return id
	}
	// Setup seeds a 300 expense today with no category. Add 30 category budgets
	// across monthly/weekly/yearly periods with one expense each today.
	for i := 0; i < 30; i++ {
		catID := exec(`INSERT INTO money_categories(name, color) VALUES(?, '#157f52')`, fmt.Sprintf("Cat %02d", i))
		amount := float64(5 + i)
		exec(`INSERT INTO money_entries(date, kind, amount, category_id, created_at, updated_at) VALUES(?, 'expense', ?, ?, ?, ?)`,
			today, amount, catID, now, now)
		period := []string{"monthly", "weekly", "yearly"}[i%3]
		exec(`INSERT INTO budgets(name, category_id, period, amount, enabled, created_at, updated_at) VALUES(?, ?, ?, ?, 1, ?, ?)`,
			fmt.Sprintf("Budget %02d", i), catID, period, 100.0, now, now)
	}
	start := time.Now()
	a, err := svc.GetAnalysis("30d", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("analysis with 30 budgets took too long: %v", elapsed)
	}
	f := a.SpendForecast
	if len(f.Budgets) != 30 {
		t.Fatalf("budgets = %d, want 30", len(f.Budgets))
	}
	// Weekly window may include other (none) entries; each category has exactly
	// one expense today so every budget must see its own amount regardless of period.
	for i, b := range f.Budgets {
		want := float64(5 + i)
		if b.Spent != want {
			t.Fatalf("budget %d (%s) spent=%v, want %v", i, b.Period, b.Spent, want)
		}
	}
	// Month-to-date expense includes the seeded 300 plus all 30 category entries.
	wantMTD := 300.0
	for i := 0; i < 30; i++ {
		wantMTD += float64(5 + i)
	}
	if f.MonthToDateExpense != wantMTD {
		t.Fatalf("month-to-date = %v, want %v", f.MonthToDateExpense, wantMTD)
	}
	// The weekly window containing today may extend outside this month; verify
	// totals equal the sum of per-budget spends.
	var sumSpent float64
	for _, b := range f.Budgets {
		sumSpent += b.Spent
	}
	if math.Abs(f.TotalSpent-sumSpent) > 0.001 {
		t.Fatalf("total spent = %v, want %v", f.TotalSpent, sumSpent)
	}
}

func TestSpendForecastEmptyAndMissingTables(t *testing.T) {
	svc, st, _, _ := setup(t)
	// Empty budget/rule tables still produce non-nil slices.
	a, err := svc.GetAnalysis("30d", "", "")
	if err != nil {
		t.Fatal(err)
	}
	f := a.SpendForecast
	if f.Budgets == nil || f.UpcomingBills == nil || len(f.Budgets) != 0 || len(f.UpcomingBills) != 0 {
		t.Fatalf("empty forecast slices not initialized: %+v", f)
	}
	if f.SubscriptionCount != 0 || f.UpcomingBillsTotal != 0 || f.TotalBudgeted != 0 || f.OverallStatus != "ok" {
		t.Fatalf("empty forecast values wrong: %+v", f)
	}
	if f.MonthToDateExpense != 300 {
		t.Fatalf("seeded month-to-date expense = %v want 300", f.MonthToDateExpense)
	}

	// Older/partial schemas without the new tables degrade gracefully.
	if _, err := st.DB().Exec(`DROP TABLE budgets`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`DROP TABLE recurring_money_rules`); err != nil {
		t.Fatal(err)
	}
	a2, err := svc.GetAnalysis("30d", "", "")
	if err != nil {
		t.Fatalf("analysis failed without budget tables: %v", err)
	}
	f2 := a2.SpendForecast
	if f2.Budgets == nil || f2.UpcomingBills == nil || len(f2.Budgets) != 0 || len(f2.UpcomingBills) != 0 ||
		f2.SubscriptionCount != 0 || f2.UpcomingBillsTotal != 0 || f2.TotalBudgeted != 0 {
		t.Fatalf("missing-table forecast wrong: %+v", f2)
	}
	if f2.MonthToDateExpense != 300 {
		t.Fatalf("missing-table month-to-date expense = %v", f2.MonthToDateExpense)
	}
}
