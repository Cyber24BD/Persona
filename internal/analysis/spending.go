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
	BudgetID       int64   `json:"budgetId"`
	Name           string  `json:"name"`
	CategoryID     int64   `json:"categoryId"`
	CategoryName   string  `json:"categoryName"`
	CategoryColor  string  `json:"categoryColor"`
	Period         string  `json:"period"`
	Amount         float64 `json:"amount"`
	BaseAmount     float64 `json:"baseAmount"`
	RolloverAmount float64 `json:"rolloverAmount"`
	Rollover       bool    `json:"rollover"`
	WarningPct     int     `json:"warningPct"`
	Spent          float64 `json:"spent"`
	Remaining      float64 `json:"remaining"`
	Percent        float64 `json:"percent"`
	Status         string  `json:"status"` // ok | warning | over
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

// ForecastPriceChange is one subscription price/frequency change in the
// selected analysis range.
type ForecastPriceChange struct {
	ID           int64   `json:"id"`
	RuleID       int64   `json:"ruleId"`
	Name         string  `json:"name"`
	OldAmount    float64 `json:"oldAmount"`
	NewAmount    float64 `json:"newAmount"`
	ChangeAmount float64 `json:"changeAmount"`
	OldFrequency string  `json:"oldFrequency"`
	NewFrequency string  `json:"newFrequency"`
	MonthlyDelta float64 `json:"monthlyDelta"`
	ChangedAt    string  `json:"changedAt"`
}

// SpendForecast is the budgets, pacing and recurring bills payload shown on the
// Analysis screen. It always reflects the current local month and bills due in
// the next 30 days, independent of the selected analysis range. Subscription
// price changes are filtered to the selected analysis range.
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
	SubscriptionCount              int                    `json:"subscriptionCount"`
	SubscriptionMonthly            float64                `json:"subscriptionMonthly"`
	SubscriptionYearly             float64                `json:"subscriptionYearly"`
	NextRenewal                    string                 `json:"nextRenewal"`
	NextRenewalName                string                 `json:"nextRenewalName"`
	NextRenewalDays                int                    `json:"nextRenewalDays"`
	SubscriptionPriceChanges       []ForecastPriceChange  `json:"subscriptionPriceChanges"`
	SubscriptionPriceChangeCount   int                    `json:"subscriptionPriceChangeCount"`
	SubscriptionPriceMonthlyDelta  float64                `json:"subscriptionPriceMonthlyDelta"`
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

func forecastStatus(percent float64, warningPct int) string {
	if warningPct <= 0 {
		warningPct = 80
	}
	switch {
	case percent > 100:
		return "over"
	case percent >= float64(warningPct):
		return "warning"
	default:
		return "ok"
	}
}

func forecastCreatedDate(createdAt string) string {
	t, err := time.Parse(time.RFC3339, createdAt)
	if err != nil {
		if len(createdAt) >= 10 {
			return createdAt[:10]
		}
		return ""
	}
	return t.In(time.Local).Format(dateLayout)
}

func previousForecastWindow(period, start string) (string, string, error) {
	t, err := time.Parse(dateLayout, start)
	if err != nil {
		return "", "", errors.New("date must use YYYY-MM-DD")
	}
	switch period {
	case "monthly":
		prev := time.Date(t.Year(), t.Month()-1, 1, 0, 0, 0, 0, time.UTC)
		end := time.Date(t.Year(), t.Month(), 0, 0, 0, 0, 0, time.UTC)
		return prev.Format(dateLayout), end.Format(dateLayout), nil
	case "weekly":
		return t.AddDate(0, 0, -7).Format(dateLayout), t.AddDate(0, 0, -1).Format(dateLayout), nil
	case "yearly":
		y := t.Year() - 1
		return time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC).Format(dateLayout),
			time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC).Format(dateLayout), nil
	default:
		return "", "", errors.New("budget period must be monthly, weekly or yearly")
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
func (s *Service) spendForecast(today, rangeFrom, rangeTo string) (SpendForecast, error) {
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
		Month:                    month,
		MonthStart:               monthStart,
		MonthEnd:                 monthEnd,
		DaysInMonth:              daysInMonth,
		DaysElapsed:              d,
		DaysLeft:                 daysInMonth - d,
		Budgets:                  []ForecastBudget{},
		UpcomingBills:            []ForecastBill{},
		SubscriptionPriceChanges: []ForecastPriceChange{},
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
		rollover                  bool
		warningPct                int
		createdAt                 string
	}
	budgetRows := []budgetRow{}
	rows, err := s.db.DB().Query(
		`SELECT b.id, b.name, COALESCE(b.category_id, 0), COALESCE(cat.name, ''), COALESCE(cat.color, ''),
		        b.period, b.amount, b.rollover, b.warning_pct, b.created_at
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
			var rollover int
			if err := rows.Scan(&br.id, &br.name, &br.categoryID, &br.categoryName, &br.color, &br.period, &br.amount,
				&rollover, &br.warningPct, &br.createdAt); err != nil {
				_ = rows.Close()
				return SpendForecast{}, err
			}
			br.rollover = rollover != 0
			if br.warningPct <= 0 {
				br.warningPct = 80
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
	budgetSpend := func(br budgetRow, start, end string) (float64, error) {
		agg, qerr := windowSpend(start, end)
		if qerr != nil {
			return 0, qerr
		}
		if br.categoryID > 0 {
			return round2(agg.byCategory[br.categoryID]), nil
		}
		return agg.total, nil
	}
	const rolloverMaxPeriods = 24
	rolloverFor := func(br budgetRow, start string) (float64, error) {
		if !br.rollover {
			return 0, nil
		}
		createdDate := forecastCreatedDate(br.createdAt)
		if createdDate == "" || createdDate >= start {
			return 0, nil
		}
		var carryFor func(cursor string, remaining int) (float64, error)
		carryFor = func(cursor string, remaining int) (float64, error) {
			if remaining <= 0 {
				return 0, nil
			}
			prevStart, prevEnd, perr := previousForecastWindow(br.period, cursor)
			if perr != nil {
				return 0, perr
			}
			if prevEnd < createdDate {
				return 0, nil
			}
			prevCarry, cerr := carryFor(prevStart, remaining-1)
			if cerr != nil {
				return 0, cerr
			}
			prevSpent, serr := budgetSpend(br, prevStart, prevEnd)
			if serr != nil {
				return 0, serr
			}
			unspent := round2(br.amount + prevCarry - prevSpent)
			if unspent <= 0 {
				return 0, nil
			}
			return unspent, nil
		}
		carry, cerr := carryFor(start, rolloverMaxPeriods)
		if cerr != nil {
			return 0, cerr
		}
		return round2(carry), nil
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
		spent, qerr := budgetSpend(br, start, end)
		if qerr != nil {
			return SpendForecast{}, qerr
		}
		rolloverAmount, qerr := rolloverFor(br, start)
		if qerr != nil {
			return SpendForecast{}, qerr
		}
		effectiveLimit := round2(br.amount + rolloverAmount)
		percent := forecastPercent(spent, effectiveLimit)
		status := forecastStatus(percent, br.warningPct)
		out.Budgets = append(out.Budgets, ForecastBudget{
			BudgetID:       br.id,
			Name:           br.name,
			CategoryID:     br.categoryID,
			CategoryName:   br.categoryName,
			CategoryColor:  br.color,
			Period:         br.period,
			Amount:         effectiveLimit,
			BaseAmount:     br.amount,
			RolloverAmount: rolloverAmount,
			Rollover:       br.rollover,
			WarningPct:     br.warningPct,
			Spent:          spent,
			Remaining:      round2(effectiveLimit - spent),
			Percent:        percent,
			Status:         status,
		})
		out.TotalBudgeted = round2(out.TotalBudgeted + effectiveLimit)
		out.TotalSpent = round2(out.TotalSpent + spent)
	}
	out.TotalRemaining = round2(out.TotalBudgeted - out.TotalSpent)
	out.OverallPercent = forecastPercent(out.TotalSpent, out.TotalBudgeted)
	out.OverallStatus = forecastStatus(out.OverallPercent, 80)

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

	// Subscription price changes inside the selected analysis range (newest first).
	if rangeFrom != "" && rangeTo != "" {
		changeRows, cerr := s.db.DB().Query(
			`SELECT h.id, h.rule_id, COALESCE(r.name, h.rule_name), h.old_amount, h.new_amount,
			        h.old_frequency, h.new_frequency, h.changed_at
			 FROM subscription_price_history h
			 LEFT JOIN recurring_money_rules r ON r.id = h.rule_id
			 WHERE substr(h.changed_at, 1, 10) BETWEEN ? AND ?
			   AND (h.old_amount > 0 OR h.old_frequency != '')
			 ORDER BY h.changed_at DESC, h.id DESC LIMIT 100`,
			rangeFrom, rangeTo,
		)
		if cerr != nil && !ignoreNoTable(cerr) {
			return SpendForecast{}, cerr
		}
		if cerr == nil {
			for changeRows.Next() {
				var c ForecastPriceChange
				if err := changeRows.Scan(&c.ID, &c.RuleID, &c.Name, &c.OldAmount, &c.NewAmount,
					&c.OldFrequency, &c.NewFrequency, &c.ChangedAt); err != nil {
					_ = changeRows.Close()
					return SpendForecast{}, err
				}
				c.OldAmount = round2(c.OldAmount)
				c.NewAmount = round2(c.NewAmount)
				c.ChangeAmount = round2(c.NewAmount - c.OldAmount)
				oldMonthly, _ := normalizedForecastSubscription(c.OldAmount, c.OldFrequency)
				newMonthly, _ := normalizedForecastSubscription(c.NewAmount, c.NewFrequency)
				c.MonthlyDelta = round2(newMonthly - oldMonthly)
				out.SubscriptionPriceChanges = append(out.SubscriptionPriceChanges, c)
				out.SubscriptionPriceChangeCount++
				out.SubscriptionPriceMonthlyDelta = round2(out.SubscriptionPriceMonthlyDelta + c.MonthlyDelta)
			}
			if err := changeRows.Err(); err != nil {
				_ = changeRows.Close()
				return SpendForecast{}, err
			}
			_ = changeRows.Close()
		}
	}
	return out, nil
}
