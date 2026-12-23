package business

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// Budget is a spending limit for all expenses (CategoryID 0) or one category.
type Budget struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	CategoryID    int64   `json:"categoryId"`
	CategoryName  string  `json:"categoryName"`
	CategoryColor string  `json:"categoryColor"`
	Period        string  `json:"period"` // monthly | weekly | yearly
	Amount        float64 `json:"amount"`
	Enabled       bool    `json:"enabled"`
	CreatedAt     string  `json:"createdAt"`
	UpdatedAt     string  `json:"updatedAt"`
}

// BudgetInput is the editable payload for a budget. CategoryID 0 means an
// overall budget across all expense categories.
type BudgetInput struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	CategoryID int64   `json:"categoryId"`
	Period     string  `json:"period"`
	Amount     float64 `json:"amount"`
	Enabled    bool    `json:"enabled"`
}

// BudgetStatus is one enabled budget evaluated against spending in its period.
type BudgetStatus struct {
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
	PeriodStart   string  `json:"periodStart"`
	PeriodEnd     string  `json:"periodEnd"`
}

// BudgetSummary is the budget dashboard payload for one month.
type BudgetSummary struct {
	Month          string         `json:"month"` // YYYY-MM
	Currency       string         `json:"currency"`
	MonthStart     string         `json:"monthStart"`
	MonthEnd       string         `json:"monthEnd"`
	Budgets        []BudgetStatus `json:"budgets"`
	TotalBudgeted  float64        `json:"totalBudgeted"`
	TotalSpent     float64        `json:"totalSpent"`
	TotalRemaining float64        `json:"totalRemaining"`
	OverallPercent float64        `json:"overallPercent"`
	OverallStatus  string         `json:"overallStatus"`
	OkCount        int            `json:"okCount"`
	WarningCount   int            `json:"warningCount"`
	OverCount      int            `json:"overCount"`
	MonthExpenses  float64        `json:"monthExpenses"`
}

func (s *Service) currencyCode() string {
	if cur, ok, _ := s.db.GetSetting("currency"); ok && strings.TrimSpace(cur) != "" {
		return strings.ToUpper(strings.TrimSpace(cur))
	}
	return "USD"
}

const budgetSelect = `SELECT b.id, b.name, COALESCE(b.category_id, 0), COALESCE(cat.name, ''), COALESCE(cat.color, ''),
	b.period, b.amount, b.enabled, b.created_at, b.updated_at
	FROM budgets b LEFT JOIN money_categories cat ON cat.id = b.category_id`

func scanBudget(sc interface{ Scan(dest ...any) error }) (Budget, error) {
	var b Budget
	var enabled int
	err := sc.Scan(&b.ID, &b.Name, &b.CategoryID, &b.CategoryName, &b.CategoryColor,
		&b.Period, &b.Amount, &enabled, &b.CreatedAt, &b.UpdatedAt)
	b.Enabled = enabled != 0
	return b, err
}

func normalizeBudgetInput(in BudgetInput) (BudgetInput, error) {
	in.CategoryID = nonNegativeID(in.CategoryID)
	in.Period = strings.ToLower(strings.TrimSpace(in.Period))
	if in.Period == "" {
		in.Period = "monthly"
	}
	switch in.Period {
	case "monthly", "weekly", "yearly":
	default:
		return in, errors.New("budget period must be monthly, weekly or yearly")
	}
	if math.IsNaN(in.Amount) || math.IsInf(in.Amount, 0) || in.Amount <= 0 {
		return in, errors.New("budget amount must be more than zero")
	}
	in.Amount = round2(in.Amount)
	in.Name = strings.TrimSpace(in.Name)
	if utf8.RuneCountInString(in.Name) > maxName {
		return in, errors.New("budget name is too long")
	}
	return in, nil
}

func (s *Service) checkBudgetDuplicate(categoryID int64, period string, excludeID int64) error {
	var id int64
	var err error
	if categoryID > 0 {
		err = s.db.DB().QueryRow(
			`SELECT id FROM budgets WHERE category_id = ? AND period = ? AND id != ? LIMIT 1`,
			categoryID, period, excludeID,
		).Scan(&id)
	} else {
		err = s.db.DB().QueryRow(
			`SELECT id FROM budgets WHERE category_id IS NULL AND period = ? AND id != ? LIMIT 1`,
			period, excludeID,
		).Scan(&id)
	}
	if err == nil {
		return errors.New("a budget for this category and period already exists")
	}
	if err == sql.ErrNoRows {
		return nil
	}
	return err
}

// ListBudgets returns all budgets, overall budgets first then by name.
func (s *Service) ListBudgets() ([]Budget, error) {
	rows, err := s.db.DB().Query(budgetSelect + ` ORDER BY (b.category_id IS NULL) DESC, b.name COLLATE NOCASE, b.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Budget{}
	for rows.Next() {
		b, err := scanBudget(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// GetBudget returns one budget.
func (s *Service) GetBudget(id int64) (Budget, error) {
	if id <= 0 {
		return Budget{}, errors.New("budget not found")
	}
	b, err := scanBudget(s.db.DB().QueryRow(budgetSelect+` WHERE b.id = ?`, id))
	if err == sql.ErrNoRows {
		return Budget{}, errors.New("budget not found")
	}
	return b, err
}

// CreateBudget adds a spending limit. An empty name defaults to the category
// name or "Overall budget".
func (s *Service) CreateBudget(in BudgetInput) (Budget, error) {
	in.ID = 0
	in, err := normalizeBudgetInput(in)
	if err != nil {
		return Budget{}, err
	}
	catName := ""
	if in.CategoryID > 0 {
		cat, err := s.getCategory(in.CategoryID)
		if err != nil {
			return Budget{}, err
		}
		catName = cat.Name
	}
	if in.Name == "" {
		if catName != "" {
			in.Name = catName
		} else {
			in.Name = "Overall budget"
		}
	}
	if err := s.checkBudgetDuplicate(in.CategoryID, in.Period, 0); err != nil {
		return Budget{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Budget{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO budgets(name, category_id, period, amount, enabled, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?)`,
		in.Name, nullID(in.CategoryID), in.Period, in.Amount, boolInt(in.Enabled), now, now,
	)
	if err != nil {
		return Budget{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Budget{}, err
	}
	if err := storeLog(tx, "business_budgets", id, "created", "Budget created: "+in.Name); err != nil {
		return Budget{}, err
	}
	if err := tx.Commit(); err != nil {
		return Budget{}, err
	}
	return s.GetBudget(id)
}

// UpdateBudget edits a budget.
func (s *Service) UpdateBudget(in BudgetInput) (Budget, error) {
	if in.ID <= 0 {
		return Budget{}, errors.New("budget is required")
	}
	if _, err := s.GetBudget(in.ID); err != nil {
		return Budget{}, err
	}
	in, err := normalizeBudgetInput(in)
	if err != nil {
		return Budget{}, err
	}
	catName := ""
	if in.CategoryID > 0 {
		cat, err := s.getCategory(in.CategoryID)
		if err != nil {
			return Budget{}, err
		}
		catName = cat.Name
	}
	if in.Name == "" {
		if catName != "" {
			in.Name = catName
		} else {
			in.Name = "Overall budget"
		}
	}
	if err := s.checkBudgetDuplicate(in.CategoryID, in.Period, in.ID); err != nil {
		return Budget{}, err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Budget{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE budgets SET name = ?, category_id = ?, period = ?, amount = ?, enabled = ?, updated_at = ? WHERE id = ?`,
		in.Name, nullID(in.CategoryID), in.Period, in.Amount, boolInt(in.Enabled), nowRFC(), in.ID,
	); err != nil {
		return Budget{}, err
	}
	if err := storeLog(tx, "business_budgets", in.ID, "updated", "Budget updated: "+in.Name); err != nil {
		return Budget{}, err
	}
	if err := tx.Commit(); err != nil {
		return Budget{}, err
	}
	return s.GetBudget(in.ID)
}

// DeleteBudget removes a budget. Money entries are not affected.
func (s *Service) DeleteBudget(id int64) error {
	b, err := s.GetBudget(id)
	if err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM budgets WHERE id = ?`, id); err != nil {
		return err
	}
	if err := storeLog(tx, "business_budgets", id, "deleted", "Budget deleted: "+b.Name); err != nil {
		return err
	}
	return tx.Commit()
}

// budgetPeriodWindow returns the inclusive date window a budget covers for the
// selected month. Monthly budgets cover the calendar month; yearly budgets
// cover the calendar year of that month. Weekly budgets cover the Monday to
// Sunday week containing today when the selected month is the current local
// month, otherwise the last day of the selected month.
func budgetPeriodWindow(period, month string, now time.Time) (string, string, error) {
	first, err := time.Parse("2006-01", month)
	if err != nil {
		return "", "", errors.New("month must use YYYY-MM")
	}
	y, m := first.Year(), first.Month()
	monthStart := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	monthEnd := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC)
	switch period {
	case "monthly":
		return monthStart.Format(dateLayout), monthEnd.Format(dateLayout), nil
	case "weekly":
		ref := monthEnd
		if month == now.Format("2006-01") {
			ref = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		}
		offset := (int(ref.Weekday()) + 6) % 7
		weekStart := ref.AddDate(0, 0, -offset)
		return weekStart.Format(dateLayout), weekStart.AddDate(0, 0, 6).Format(dateLayout), nil
	case "yearly":
		return time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC).Format(dateLayout),
			time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC).Format(dateLayout), nil
	default:
		return "", "", errors.New("budget period must be monthly, weekly or yearly")
	}
}

func budgetPercent(spent, limit float64) float64 {
	if limit <= 0 {
		return 0
	}
	return math.Round(spent/limit*1000) / 10
}

func budgetStatusFor(percent float64) string {
	switch {
	case percent > 100:
		return "over"
	case percent >= 80:
		return "warning"
	default:
		return "ok"
	}
}

type budgetWindowSpend struct {
	byCategory map[int64]float64
	total      float64
}

// budgetWindowSpend aggregates expense totals for one date window in a single
// query grouped by category. Budget dashboards often evaluate several budgets
// sharing the same monthly/weekly/yearly window on the single SQLite
// connection; this avoids one query per budget.
func (s *Service) budgetWindowSpend(start, end string) (budgetWindowSpend, error) {
	rows, err := s.db.DB().Query(
		`SELECT COALESCE(category_id, 0), COALESCE(SUM(amount), 0) FROM money_entries
		 WHERE kind = 'expense' AND date >= ? AND date <= ?
		 GROUP BY COALESCE(category_id, 0)`,
		start, end,
	)
	if err != nil {
		return budgetWindowSpend{}, err
	}
	out := budgetWindowSpend{byCategory: map[int64]float64{}}
	var total float64
	for rows.Next() {
		var categoryID int64
		var amount float64
		if err := rows.Scan(&categoryID, &amount); err != nil {
			_ = rows.Close()
			return budgetWindowSpend{}, err
		}
		out.byCategory[categoryID] = round2(amount)
		total += amount
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return budgetWindowSpend{}, err
	}
	if err := rows.Close(); err != nil {
		return budgetWindowSpend{}, err
	}
	out.total = round2(total)
	return out, nil
}

// BudgetStatus evaluates every enabled budget for a month ("YYYY-MM", empty
// means the current local month) and returns per-budget progress plus totals.
func (s *Service) BudgetStatus(month string) (BudgetSummary, error) {
	now := time.Now()
	month = strings.TrimSpace(month)
	if month == "" {
		month = now.Format("2006-01")
	}
	if parsed, err := time.Parse("2006-01", month); err != nil || parsed.Format("2006-01") != month {
		return BudgetSummary{}, errors.New("month must use YYYY-MM")
	}
	first, _ := time.Parse("2006-01", month)
	y, m := first.Year(), first.Month()
	monthStartT := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	monthEndT := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC)
	out := BudgetSummary{
		Month:      month,
		Currency:   s.currencyCode(),
		MonthStart: monthStartT.Format(dateLayout),
		MonthEnd:   monthEndT.Format(dateLayout),
		Budgets:    []BudgetStatus{},
	}
	budgets, err := s.ListBudgets()
	if err != nil {
		return BudgetSummary{}, err
	}
	windows := map[string]budgetWindowSpend{}
	windowSpend := func(start, end string) (budgetWindowSpend, error) {
		key := start + "|" + end
		if agg, ok := windows[key]; ok {
			return agg, nil
		}
		agg, err := s.budgetWindowSpend(start, end)
		if err != nil {
			return budgetWindowSpend{}, err
		}
		windows[key] = agg
		return agg, nil
	}
	for _, b := range budgets {
		if !b.Enabled {
			continue
		}
		start, end, err := budgetPeriodWindow(b.Period, month, now)
		if err != nil {
			return BudgetSummary{}, err
		}
		agg, err := windowSpend(start, end)
		if err != nil {
			return BudgetSummary{}, err
		}
		spent := agg.total
		if b.CategoryID > 0 {
			spent = agg.byCategory[b.CategoryID]
		}
		percent := budgetPercent(spent, b.Amount)
		status := budgetStatusFor(percent)
		st := BudgetStatus{
			BudgetID:      b.ID,
			Name:          b.Name,
			CategoryID:    b.CategoryID,
			CategoryName:  b.CategoryName,
			CategoryColor: b.CategoryColor,
			Period:        b.Period,
			Amount:        b.Amount,
			Spent:         spent,
			Remaining:     round2(b.Amount - spent),
			Percent:       percent,
			Status:        status,
			PeriodStart:   start,
			PeriodEnd:     end,
		}
		out.Budgets = append(out.Budgets, st)
		out.TotalBudgeted = round2(out.TotalBudgeted + b.Amount)
		out.TotalSpent = round2(out.TotalSpent + spent)
		switch status {
		case "over":
			out.OverCount++
		case "warning":
			out.WarningCount++
		default:
			out.OkCount++
		}
	}
	out.TotalRemaining = round2(out.TotalBudgeted - out.TotalSpent)
	out.OverallPercent = budgetPercent(out.TotalSpent, out.TotalBudgeted)
	out.OverallStatus = budgetStatusFor(out.OverallPercent)
	monthAgg, err := windowSpend(out.MonthStart, out.MonthEnd)
	if err != nil {
		return BudgetSummary{}, fmt.Errorf("month expenses: %w", err)
	}
	out.MonthExpenses = monthAgg.total
	return out, nil
}
