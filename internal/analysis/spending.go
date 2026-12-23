package analysis

import (
	"errors"
	"math"
	"sort"
	"strings"
	"time"
)

// ForecastBudget is one enabled budget evaluated for the current month.
type ForecastBudget struct {
	BudgetID      int64   `json:"budgetId"`
	Name          string  `json:"name"`
	CategoryID    int64   `json:"categoryId"`
	CategoryName  string  `json:"categoryName"`
	CategoryColor string  `json:"categoryColor"`
	Period        string  `json:"period"`
	Amount        float64 `json:"amount"`
	Spent         float64 `json:"spent"`
	Remaining     float64 `json:"remaining"`
	Percent       float64 `json:"percent"`
	Status        string  `json:"status"` // ok | warning | over
}

// ForecastBill is one upcoming recurring money occurrence in the next 30 days.
type ForecastBill struct {
	RuleID         int64   `json:"ruleId"`
	Name           string  `json:"name"`
	Kind           string  `json:"kind"` // income | expense
	Amount         float64 `json:"amount"`
	Frequency      string  `json:"frequency"`
	DueDate        string  `json:"dueDate"`
	DaysUntil      int     `json:"daysUntil"`
	IsSubscription bool    `json:"isSubscription"`
	CategoryName   string  `json:"categoryName"`
	CategoryColor  string  `json:"categoryColor"`
}

// SpendForecast is the budgets, pacing and recurring bills payload shown on the
// Analysis screen. It always reflects the current local month and bills due in
// the next 30 days, independent of the selected analysis range.
type SpendForecast struct {
	Month               string           `json:"month"`
	MonthStart          string           `json:"monthStart"`
	MonthEnd            string           `json:"monthEnd"`
	DaysInMonth         int              `json:"daysInMonth"`
	DaysElapsed         int              `json:"daysElapsed"`
	DaysLeft            int              `json:"daysLeft"`
	MonthToDateExpense  float64          `json:"monthToDateExpense"`
	DailyPace           float64          `json:"dailyPace"`
	ProjectedMonthEnd   float64          `json:"projectedMonthEnd"`
	Budgets             []ForecastBudget `json:"budgets"`
	TotalBudgeted       float64          `json:"totalBudgeted"`
	TotalSpent          float64          `json:"totalSpent"`
	TotalRemaining      float64          `json:"totalRemaining"`
	OverallPercent      float64          `json:"overallPercent"`
	OverallStatus       string           `json:"overallStatus"`
	UpcomingBillsTotal  float64          `json:"upcomingBillsTotal"`
	UpcomingBills       []ForecastBill   `json:"upcomingBills"`
	SubscriptionCount   int              `json:"subscriptionCount"`
	SubscriptionMonthly float64          `json:"subscriptionMonthly"`
	SubscriptionYearly  float64          `json:"subscriptionYearly"`
	NextRenewal         string           `json:"nextRenewal"`
	NextRenewalName     string           `json:"nextRenewalName"`
	NextRenewalDays     int              `json:"nextRenewalDays"`
}

func ignoreNoTable(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such table") || strings.Contains(msg, "no such column")
}

func addMonthsClampedForecast(date string, months int) (string, error) {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return "", errors.New("date must use YYYY-MM-DD")
	}
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	lastDay := time.Date(first.Year(), first.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if d > lastDay {
		d = lastDay
	}
	return time.Date(first.Year(), first.Month(), d, 0, 0, 0, 0, time.UTC).Format(dateLayout), nil
}

func advanceForecastDate(date, frequency string) (string, error) {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return "", errors.New("date must use YYYY-MM-DD")
	}
	switch frequency {
	case "weekly":
		return t.AddDate(0, 0, 7).Format(dateLayout), nil
	case "monthly":
		return addMonthsClampedForecast(date, 1)
	case "quarterly":
		return addMonthsClampedForecast(date, 3)
	case "yearly":
		return addMonthsClampedForecast(date, 12)
	default:
		return "", errors.New("frequency must be weekly, monthly, quarterly or yearly")
	}
}

func forecastPercent(spent, limit float64) float64 {
	if limit <= 0 {
		return 0
	}
	return math.Round(spent/limit*1000) / 10
}

func forecastStatus(percent float64) string {
	switch {
	case percent > 100:
		return "over"
	case percent >= 80:
		return "warning"
	default:
		return "ok"
	}
}

func normalizedForecastSubscription(amount float64, frequency string) (monthly, yearly float64) {
	switch frequency {
	case "weekly":
		monthly = amount * 52 / 12
	case "quarterly":
		monthly = amount / 3
	case "yearly":
		monthly = amount / 12
	default:
		monthly = amount
	}
	return monthly, monthly * 12
}

func forecastDaysUntil(today, due string) int {
	a, err1 := time.Parse(dateLayout, today)
	b, err2 := time.Parse(dateLayout, due)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(b.Sub(a).Hours() / 24)
}

type forecastRule struct {
	id             int64
	name           string
	kind           string
	amount         float64
	categoryName   string
	categoryColor  string
	frequency      string
	nextDate       string
	endDate        string
	isSubscription bool
}

// spendForecast reads budgets, recurring_money_rules and money_entries
// directly (read-only) and builds the Analysis spend forecast. Missing tables
// degrade to empty defaults so older or partial schemas never break analysis.
func (s *Service) spendForecast(today string) (SpendForecast, error) {
	todayT, err := time.Parse(dateLayout, today)
	if err != nil {
		return SpendForecast{}, err
	}
	y, m, d := todayT.Date()
	month := today[:7]
	daysInMonth := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
	monthStart := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC).Format(dateLayout)
	monthEnd := time.Date(y, m, daysInMonth, 0, 0, 0, 0, time.UTC).Format(dateLayout)
	out := SpendForecast{
		Month:         month,
		MonthStart:    monthStart,
		MonthEnd:      monthEnd,
		DaysInMonth:   daysInMonth,
		DaysElapsed:   d,
		DaysLeft:      daysInMonth - d,
		Budgets:       []ForecastBudget{},
		UpcomingBills: []ForecastBill{},
	}

	// Month-to-date expenses and pace-based month-end projection.
	var mtd float64
	if err := s.db.DB().QueryRow(
		`SELECT COALESCE(SUM(amount), 0) FROM money_entries
		 WHERE kind = 'expense' AND date >= ? AND date <= ?`,
		monthStart, today,
	).Scan(&mtd); err != nil && !ignoreNoTable(err) {
		return SpendForecast{}, err
	}
	out.MonthToDateExpense = round2(mtd)
	if out.DaysElapsed > 0 {
		out.DailyPace = round2(out.MonthToDateExpense / float64(out.DaysElapsed))
	}
	out.ProjectedMonthEnd = round2(out.DailyPace * float64(daysInMonth))

	// Budgets for the current month. Expenses are aggregated once per distinct
	// period window (monthly/weekly/yearly) instead of one query per budget.
	type budgetRow struct {
		id                        int64
		name, categoryName, color string
		categoryID                int64
		period                    string
		amount                    float64
	}
	budgetRows := []budgetRow{}
	rows, err := s.db.DB().Query(
		`SELECT b.id, b.name, COALESCE(b.category_id, 0), COALESCE(cat.name, ''), COALESCE(cat.color, ''),
		        b.period, b.amount
		 FROM budgets b LEFT JOIN money_categories cat ON cat.id = b.category_id
		 WHERE b.enabled = 1
		 ORDER BY (b.category_id IS NULL) DESC, b.name COLLATE NOCASE, b.id`,
	)
	if err != nil && !ignoreNoTable(err) {
		return SpendForecast{}, err
	}
	if err == nil {
		for rows.Next() {
			var br budgetRow
			if err := rows.Scan(&br.id, &br.name, &br.categoryID, &br.categoryName, &br.color, &br.period, &br.amount); err != nil {
				_ = rows.Close()
				return SpendForecast{}, err
			}
			budgetRows = append(budgetRows, br)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return SpendForecast{}, err
		}
		_ = rows.Close()
	}
	type forecastWindowSpend struct {
		byCategory map[int64]float64
		total      float64
	}
	windowSpends := map[string]forecastWindowSpend{}
	windowSpend := func(start, end string) (forecastWindowSpend, error) {
		key := start + "|" + end
		if agg, ok := windowSpends[key]; ok {
			return agg, nil
		}
		agg := forecastWindowSpend{byCategory: map[int64]float64{}}
		spendRows, qerr := s.db.DB().Query(
			`SELECT COALESCE(category_id, 0), COALESCE(SUM(amount), 0) FROM money_entries
			 WHERE kind = 'expense' AND date >= ? AND date <= ?
			 GROUP BY COALESCE(category_id, 0)`,
			start, end,
		)
		if qerr != nil {
			if ignoreNoTable(qerr) {
				windowSpends[key] = agg
				return agg, nil
			}
			return forecastWindowSpend{}, qerr
		}
		var total float64
		for spendRows.Next() {
			var categoryID int64
			var amount float64
			if err := spendRows.Scan(&categoryID, &amount); err != nil {
				_ = spendRows.Close()
				return forecastWindowSpend{}, err
			}
			agg.byCategory[categoryID] = round2(amount)
			total += amount
		}
		if err := spendRows.Err(); err != nil {
			_ = spendRows.Close()
			return forecastWindowSpend{}, err
		}
		if err := spendRows.Close(); err != nil {
			return forecastWindowSpend{}, err
		}
		agg.total = round2(total)
		windowSpends[key] = agg
		return agg, nil
	}
	for _, br := range budgetRows {
		start, end := monthStart, monthEnd
		switch br.period {
		case "weekly":
			ws := weekStart(today)
			start, end = ws, addDays(ws, 6)
		case "yearly":
			year := today[:4]
			start, end = year+"-01-01", year+"-12-31"
		}
		agg, qerr := windowSpend(start, end)
		if qerr != nil {
			return SpendForecast{}, qerr
		}
		spent := agg.total
		if br.categoryID > 0 {
			spent = agg.byCategory[br.categoryID]
		}
		percent := forecastPercent(spent, br.amount)
		status := forecastStatus(percent)
		out.Budgets = append(out.Budgets, ForecastBudget{
			BudgetID:      br.id,
			Name:          br.name,
			CategoryID:    br.categoryID,
			CategoryName:  br.categoryName,
			CategoryColor: br.color,
			Period:        br.period,
			Amount:        br.amount,
			Spent:         spent,
			Remaining:     round2(br.amount - spent),
			Percent:       percent,
			Status:        status,
		})
		out.TotalBudgeted = round2(out.TotalBudgeted + br.amount)
		out.TotalSpent = round2(out.TotalSpent + spent)
	}
	out.TotalRemaining = round2(out.TotalBudgeted - out.TotalSpent)
	out.OverallPercent = forecastPercent(out.TotalSpent, out.TotalBudgeted)
	out.OverallStatus = forecastStatus(out.OverallPercent)

	// Active recurring rules: upcoming bills (today..today+30) and subscriptions.
	rules := []forecastRule{}
	ruleRows, err := s.db.DB().Query(
		`SELECT r.id, r.name, r.kind, r.amount, COALESCE(cat.name, ''), COALESCE(cat.color, ''),
		        r.frequency, r.next_date, r.end_date, r.is_subscription
		 FROM recurring_money_rules r
		 LEFT JOIN money_categories cat ON cat.id = r.category_id
		 WHERE r.active = 1
		 ORDER BY r.next_date, r.id`,
	)
	if err != nil && !ignoreNoTable(err) {
		return SpendForecast{}, err
	}
	if err == nil {
		for ruleRows.Next() {
			var r forecastRule
			var isSub int
			if err := ruleRows.Scan(&r.id, &r.name, &r.kind, &r.amount, &r.categoryName, &r.categoryColor,
				&r.frequency, &r.nextDate, &r.endDate, &isSub); err != nil {
				_ = ruleRows.Close()
				return SpendForecast{}, err
			}
			r.isSubscription = isSub != 0
			rules = append(rules, r)
		}
		if err := ruleRows.Err(); err != nil {
			_ = ruleRows.Close()
			return SpendForecast{}, err
		}
		_ = ruleRows.Close()
	}

	const maxOccurrences = 24
	const maxFastForward = 5000
	const billWindowDays = 30
	windowEnd := addDays(today, billWindowDays)
	// Compute each rule's next occurrence on/after today once and reuse it for
	// both upcoming bills and the subscription renewal summary.
	nextOccs := make([]string, len(rules))
	for i, rule := range rules {
		occ := strings.TrimSpace(rule.nextDate)
		if occ == "" {
			continue
		}
		if _, err := time.Parse(dateLayout, occ); err != nil {
			continue
		}
		if rule.endDate != "" && occ > rule.endDate {
			continue
		}
		valid := true
		for j := 0; occ < today && j < maxFastForward; j++ {
			next, err := advanceForecastDate(occ, rule.frequency)
			if err != nil {
				valid = false
				break
			}
			occ = next
			if rule.endDate != "" && occ > rule.endDate {
				valid = false
				break
			}
		}
		if !valid || occ == "" || occ < today {
			continue
		}
		nextOccs[i] = occ
		cur := occ
		for count := 0; count < maxOccurrences && cur <= windowEnd; count++ {
			if rule.endDate != "" && cur > rule.endDate {
				break
			}
			out.UpcomingBills = append(out.UpcomingBills, ForecastBill{
				RuleID:         rule.id,
				Name:           rule.name,
				Kind:           rule.kind,
				Amount:         rule.amount,
				Frequency:      rule.frequency,
				DueDate:        cur,
				DaysUntil:      forecastDaysUntil(today, cur),
				IsSubscription: rule.isSubscription,
				CategoryName:   rule.categoryName,
				CategoryColor:  rule.categoryColor,
			})
			if rule.kind == "expense" {
				out.UpcomingBillsTotal = round2(out.UpcomingBillsTotal + rule.amount)
			}
			next, err := advanceForecastDate(cur, rule.frequency)
			if err != nil {
				break
			}
			cur = next
		}
	}
	sort.SliceStable(out.UpcomingBills, func(i, j int) bool {
		if out.UpcomingBills[i].DueDate != out.UpcomingBills[j].DueDate {
			return out.UpcomingBills[i].DueDate < out.UpcomingBills[j].DueDate
		}
		ni, nj := strings.ToLower(out.UpcomingBills[i].Name), strings.ToLower(out.UpcomingBills[j].Name)
		if ni != nj {
			return ni < nj
		}
		return out.UpcomingBills[i].RuleID < out.UpcomingBills[j].RuleID
	})

	// Subscription summary.
	var monthlySum, yearlySum float64
	for i, rule := range rules {
		if !rule.isSubscription {
			continue
		}
		if rule.endDate != "" && rule.endDate < today {
			continue
		}
		monthly, yearly := normalizedForecastSubscription(rule.amount, rule.frequency)
		monthlySum += monthly
		yearlySum += yearly
		out.SubscriptionCount++
		occ := nextOccs[i]
		if occ == "" {
			continue
		}
		if rule.endDate != "" && occ > rule.endDate {
			continue
		}
		if out.NextRenewal == "" || occ < out.NextRenewal ||
			(occ == out.NextRenewal && strings.ToLower(rule.name) < strings.ToLower(out.NextRenewalName)) {
			out.NextRenewal = occ
			out.NextRenewalName = rule.name
			out.NextRenewalDays = forecastDaysUntil(today, occ)
		}
	}
	out.SubscriptionMonthly = round2(monthlySum)
	out.SubscriptionYearly = round2(yearlySum)
	return out, nil
}
