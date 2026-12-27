package money

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const planSelect = `SELECT p.id, p.date, p.kind, p.title, p.amount, p.currency, COALESCE(p.wallet_id, 0), COALESCE(w.name, ''),
	COALESCE(p.category_id, 0), COALESCE(c.name, ''), COALESCE(c.color, ''), COALESCE(c.icon, ''), COALESCE(p.budget_id, 0), COALESCE(b.name, ''),
	p.notes, p.status, COALESCE(p.posted_transaction_id, 0), p.created_at, p.updated_at
	FROM finance_plan_items p
	LEFT JOIN finance_wallets w ON w.id = p.wallet_id
	LEFT JOIN finance_categories c ON c.id = p.category_id
	LEFT JOIN finance_budgets b ON b.id = p.budget_id`

func scanPlanItem(sc rowScanner) (PlanItem, error) {
	var p PlanItem
	err := sc.Scan(&p.ID, &p.Date, &p.Kind, &p.Title, &p.Amount, &p.Currency, &p.WalletID, &p.WalletName,
		&p.CategoryID, &p.CategoryName, &p.CategoryColor, &p.CategoryIcon, &p.BudgetID, &p.BudgetName,
		&p.Notes, &p.Status, &p.PostedTransactionID, &p.CreatedAt, &p.UpdatedAt)
	return p, err
}

// GetPlanItem returns one planned item.
func (s *Service) GetPlanItem(id int64) (PlanItem, error) {
	if id <= 0 {
		return PlanItem{}, errors.New("plan item not found")
	}
	p, err := scanPlanItem(s.db.DB().QueryRow(planSelect+` WHERE p.id = ?`, id))
	if err == sql.ErrNoRows {
		return PlanItem{}, errors.New("plan item not found")
	}
	return p, err
}

// ListPlanItems returns planned items in a date range (inclusive).
func (s *Service) ListPlanItems(from, to string) ([]PlanItem, error) {
	from, err := normOptionalDate(from, "from date")
	if err != nil {
		return nil, err
	}
	to, err = normOptionalDate(to, "to date")
	if err != nil {
		return nil, err
	}
	where := []string{"1=1"}
	args := []any{}
	if from != "" {
		where = append(where, "p.date >= ?")
		args = append(args, from)
	}
	if to != "" {
		where = append(where, "p.date <= ?")
		args = append(args, to)
	}
	rows, err := s.db.DB().Query(planSelect+" WHERE "+strings.Join(where, " AND ")+` ORDER BY p.date, p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlanItem{}
	for rows.Next() {
		p, err := scanPlanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) normalizePlanItemInput(in PlanItemInput, now time.Time, res *rateResolver) (PlanItem, error) {
	var err error
	date, err := normDate(in.Date, "date", todayLocal(now))
	if err != nil {
		return PlanItem{}, err
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = "expense"
	}
	if kind != "income" && kind != "expense" {
		return PlanItem{}, errors.New("plan kind must be income or expense")
	}
	title, err := normName(in.Title, "title", maxName)
	if err != nil {
		return PlanItem{}, err
	}
	if !finite(in.Amount) || in.Amount <= 0 {
		return PlanItem{}, errors.New("amount must be more than zero")
	}
	walletID := positiveID(in.WalletID)
	var walletCurrency string
	if walletID > 0 {
		w, err := s.GetWallet(walletID)
		if err != nil {
			return PlanItem{}, err
		}
		walletCurrency = w.Currency
	}
	cur := strings.ToUpper(strings.TrimSpace(in.Currency))
	if cur == "" {
		if walletCurrency != "" {
			cur = walletCurrency
		} else {
			cur = res.base
		}
	}
	if !res.has(cur) {
		return PlanItem{}, fmt.Errorf("currency %s does not exist", cur)
	}
	amount := res.round(cur, in.Amount)
	if amount <= 0 {
		return PlanItem{}, errors.New("amount is too small for this currency")
	}
	catID := positiveID(in.CategoryID)
	if catID > 0 {
		cat, err := s.getCategoryRow(catID)
		if err != nil {
			return PlanItem{}, err
		}
		if !kindCompatible(cat.Kind, kind) && cat.Kind != "both" {
			return PlanItem{}, fmt.Errorf("category %q is for %s, not %s", cat.Name, cat.Kind, kind)
		}
	}
	budgetID := positiveID(in.BudgetID)
	if budgetID > 0 {
		b, err := s.GetBudget(budgetID)
		if err != nil {
			return PlanItem{}, err
		}
		if b.Kind != kind {
			return PlanItem{}, fmt.Errorf("budget %q is for %s, not %s", b.Name, b.Kind, kind)
		}
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if status == "" {
		status = "planned"
	}
	if status != "planned" && status != "done" && status != "skipped" {
		return PlanItem{}, errors.New("plan status must be planned, done or skipped")
	}
	notes, err := normText(in.Notes, maxNotes, "notes")
	if err != nil {
		return PlanItem{}, err
	}
	return PlanItem{
		Date: date, Kind: kind, Title: title, Amount: amount, Currency: cur,
		WalletID: walletID, CategoryID: catID, BudgetID: budgetID, Notes: notes, Status: status,
	}, nil
}

// CreatePlanItem adds a planned income or expense to the flexible plan.
func (s *Service) CreatePlanItem(in PlanItemInput) (PlanItem, error) {
	in.ID = 0
	in.Status = "planned"
	res, err := s.newRateResolver()
	if err != nil {
		return PlanItem{}, err
	}
	item, err := s.normalizePlanItemInput(in, s.now(), res)
	if err != nil {
		return PlanItem{}, err
	}
	now := nowRFC()
	exec, err := s.db.DB().Exec(`INSERT INTO finance_plan_items(date, kind, title, amount, currency, wallet_id, category_id, budget_id, notes, status, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, 'planned', ?, ?)`,
		item.Date, item.Kind, item.Title, item.Amount, item.Currency, nullID(item.WalletID), nullID(item.CategoryID), nullID(item.BudgetID), item.Notes, now, now)
	if err != nil {
		return PlanItem{}, err
	}
	id, err := exec.LastInsertId()
	if err != nil {
		return PlanItem{}, err
	}
	return s.GetPlanItem(id)
}

// UpdatePlanItem edits a planned item. Setting status "done" posts it to the
// ledger (idempotently); "skipped" keeps it visible but excludes it from the
// cash-flow projection.
func (s *Service) UpdatePlanItem(in PlanItemInput) (PlanItem, error) {
	if in.ID <= 0 {
		return PlanItem{}, errors.New("plan item id is required")
	}
	existing, err := s.GetPlanItem(in.ID)
	if err != nil {
		return PlanItem{}, err
	}
	res, err := s.newRateResolver()
	if err != nil {
		return PlanItem{}, err
	}
	item, err := s.normalizePlanItemInput(in, s.now(), res)
	if err != nil {
		return PlanItem{}, err
	}
	postAfter := false
	status := item.Status
	if existing.PostedTransactionID > 0 {
		// Posted items stay done; the linked transaction owns the actual ledger row.
		status = "done"
	} else if status == "done" {
		status = "planned"
		postAfter = true
	}
	if _, err := s.db.DB().Exec(`UPDATE finance_plan_items SET date = ?, kind = ?, title = ?, amount = ?, currency = ?, wallet_id = ?, category_id = ?, budget_id = ?, notes = ?, status = ?, updated_at = ? WHERE id = ?`,
		item.Date, item.Kind, item.Title, item.Amount, item.Currency, nullID(item.WalletID), nullID(item.CategoryID), nullID(item.BudgetID), item.Notes, status, nowRFC(), in.ID); err != nil {
		return PlanItem{}, err
	}
	if postAfter {
		if _, err := s.PostPlanItem(PlanPostInput{ID: in.ID}); err != nil {
			return PlanItem{}, err
		}
	}
	return s.GetPlanItem(in.ID)
}

// DeletePlanItem removes a plan line. An already-posted transaction stays.
func (s *Service) DeletePlanItem(id int64) error {
	if _, err := s.GetPlanItem(id); err != nil {
		return err
	}
	_, err := s.db.DB().Exec(`DELETE FROM finance_plan_items WHERE id = ?`, id)
	return err
}

// ClearPlanItems deletes planned (not posted) lines in an inclusive date range.
func (s *Service) ClearPlanItems(from, to string) (int, error) {
	from, err := normOptionalDate(from, "from date")
	if err != nil {
		return 0, err
	}
	to, err = normOptionalDate(to, "to date")
	if err != nil {
		return 0, err
	}
	where := []string{"posted_transaction_id IS NULL", "status <> 'done'"}
	args := []any{}
	if from != "" {
		where = append(where, "date >= ?")
		args = append(args, from)
	}
	if to != "" {
		where = append(where, "date <= ?")
		args = append(args, to)
	}
	res, err := s.db.DB().Exec(`DELETE FROM finance_plan_items WHERE `+strings.Join(where, " AND "), args...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// PostPlanItem turns a planned line into a real income/expense transaction. The
// optional input can override the actual amount (in the plan item's currency),
// wallet and posting date. Posting is idempotent.
func (s *Service) PostPlanItem(in PlanPostInput) (PlanPostResult, error) {
	if in.ID <= 0 {
		return PlanPostResult{}, errors.New("plan item id is required")
	}
	item, err := s.GetPlanItem(in.ID)
	if err != nil {
		return PlanPostResult{}, err
	}
	if item.PostedTransactionID > 0 {
		tx, err := s.GetTransaction(item.PostedTransactionID)
		if err == nil {
			return PlanPostResult{Item: item, Transaction: tx}, nil
		}
	}
	res, err := s.newRateResolver()
	if err != nil {
		return PlanPostResult{}, err
	}
	walletID := in.WalletID
	if walletID <= 0 {
		walletID = item.WalletID
	}
	var wallet Wallet
	switch {
	case walletID > 0:
		wallet, err = s.GetWallet(walletID)
	default:
		wallet, err = s.defaultWalletRow()
		if err != nil {
			wallet, err = s.autoCreateDefaultWallet(res)
		}
	}
	if err != nil {
		return PlanPostResult{}, err
	}
	amount := item.Amount
	if in.ActualAmount > 0 {
		if !finite(in.ActualAmount) {
			return PlanPostResult{}, errors.New("actual amount must be a finite number")
		}
		amount = in.ActualAmount
	}
	if item.Currency != wallet.Currency {
		converted, _, _, _, ok := res.convert(amount, item.Currency, wallet.Currency)
		if !ok {
			return PlanPostResult{}, fmt.Errorf("no exchange rate from %s to %s", item.Currency, wallet.Currency)
		}
		amount = converted
	}
	date, err := normDate(in.Date, "date", item.Date)
	if err != nil {
		return PlanPostResult{}, err
	}
	tx, err := s.CreateTransaction(TransactionInput{
		Kind: item.Kind, Date: date, Amount: amount, Currency: wallet.Currency, WalletID: wallet.ID,
		CategoryID: item.CategoryID, BudgetID: item.BudgetID, Merchant: item.Title, NotesMD: item.Notes,
	})
	if err != nil {
		return PlanPostResult{}, err
	}
	if _, err := s.db.DB().Exec(`UPDATE finance_plan_items SET status = 'done', posted_transaction_id = ?, updated_at = ? WHERE id = ?`, tx.ID, nowRFC(), item.ID); err != nil {
		_ = s.DeleteTransaction(tx.ID)
		return PlanPostResult{}, err
	}
	updated, err := s.GetPlanItem(item.ID)
	if err != nil {
		return PlanPostResult{}, err
	}
	return PlanPostResult{Item: updated, Transaction: tx}, nil
}

// GetPlan projects the next N days of cash flow from the current wallet total,
// planned income/expenses, upcoming subscription renewals and budget windows.
func (s *Service) GetPlan(start string, days int, currency string) (PlanResult, error) {
	res, err := s.newRateResolver()
	if err != nil {
		return PlanResult{}, err
	}
	if days <= 0 {
		days = 14
	}
	if days > 180 {
		days = 180
	}
	startDate, err := normDate(start, "start date", todayLocal(s.now()))
	if err != nil {
		return PlanResult{}, err
	}
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if cur == "" {
		cur = res.base
	}
	if !res.has(cur) {
		return PlanResult{}, fmt.Errorf("currency %s does not exist", cur)
	}
	startDay, _ := parseDay(startDate)
	endDate := formatDay(startDay.AddDate(0, 0, days-1))

	// Starting balance: every active wallet included in total, converted to the
	// requested plan display currency.
	wallets, err := s.ListWallets(false)
	if err != nil {
		return PlanResult{}, err
	}
	starting := 0.0
	for _, w := range wallets {
		if !w.IncludeInTotal {
			continue
		}
		converted, _, _, _, ok := res.convert(w.Balance, w.Currency, cur)
		if !ok {
			return PlanResult{}, fmt.Errorf("no exchange rate from %s to %s", w.Currency, cur)
		}
		starting += converted
	}
	starting = res.round(cur, starting)

	items, err := s.ListPlanItems(startDate, endDate)
	if err != nil {
		return PlanResult{}, err
	}
	itemsByDate := map[string][]PlanItem{}
	for _, it := range items {
		itemsByDate[it.Date] = append(itemsByDate[it.Date], it)
	}

	// Upcoming subscription renewals inside the window.
	subs, err := s.ListSubscriptions(SubscriptionFilter{Status: "active"})
	if err != nil {
		return PlanResult{}, err
	}
	subsByDate := map[string][]PlanAutoItem{}
	for _, sub := range subs {
		if sub.NextBillingDate < startDate || sub.NextBillingDate > endDate {
			continue
		}
		converted, _, _, _, ok := res.convert(sub.Amount, sub.Currency, cur)
		if !ok {
			return PlanResult{}, fmt.Errorf("no exchange rate from %s to %s", sub.Currency, cur)
		}
		affects := true
		if sub.EndDate != "" && sub.NextBillingDate > sub.EndDate {
			affects = false
		}
		note := "Subscription renewal"
		if sub.Status == "active" && sub.AutoPost {
			note = "Subscription renewal (auto-posted)"
		}
		subsByDate[sub.NextBillingDate] = append(subsByDate[sub.NextBillingDate], PlanAutoItem{
			Kind: "subscription", SourceID: sub.ID, Title: sub.Name, Amount: res.round(cur, converted),
			Currency: cur, Date: sub.NextBillingDate, AffectsBalance: affects, Note: note,
		})
	}

	// Upcoming recurring income/expense occurrences inside the window. These are
	// projected alongside subscription renewals and can be posted automatically
	// or manually from the Recurring tab.
	rules, err := s.ListRecurringRules(RecurringRuleFilter{Active: "active"})
	if err != nil {
		return PlanResult{}, err
	}
	for _, rule := range rules {
		converted, _, _, _, ok := res.convert(rule.Amount, rule.Currency, cur)
		if !ok {
			return PlanResult{}, fmt.Errorf("no exchange rate from %s to %s", rule.Currency, cur)
		}
		date := rule.NextDate
		for guard := 0; guard < 400 && date != "" && date <= endDate; guard++ {
			if rule.EndDate != "" && date > rule.EndDate {
				break
			}
			if date >= startDate {
				kind := "recurring_expense"
				note := "Recurring expense"
				if rule.Kind == "income" {
					kind = "recurring_income"
					note = "Recurring income"
				}
				if rule.AutoPost {
					note += " (auto-posted)"
				}
				subsByDate[date] = append(subsByDate[date], PlanAutoItem{
					Kind: kind, SourceID: rule.ID, Title: rule.Name, Amount: res.round(cur, converted),
					Currency: cur, Date: date, AffectsBalance: true, Note: note,
				})
			}
			next := advanceRecurringDate(date, rule.Frequency, rule.IntervalCount, rule.CustomDays)
			if next <= date {
				break
			}
			date = next
		}
	}

	budgets, err := s.ListBudgets()
	if err != nil {
		return PlanResult{}, err
	}
	budgetsByDate := map[string][]PlanAutoItem{}
	for _, b := range budgets {
		if !b.Enabled || !b.AutoShow {
			continue
		}
		for offset := 0; offset < days; offset++ {
			day := formatDay(startDay.AddDate(0, 0, offset))
			noon, _ := parseDay(day)
			noon = noon.Add(12 * time.Hour)
			win, werr := budgetWindowAt(b, noon)
			if werr != nil {
				continue
			}
			if win.Start == day && !win.Ended {
				budgetsByDate[day] = append(budgetsByDate[day], PlanAutoItem{
					Kind: "budget", SourceID: b.ID, Title: b.Name, Amount: b.Amount, Currency: b.Currency,
					Date: day, AffectsBalance: false, Note: "Budget window opens",
				})
			}
		}
	}

	out := PlanResult{Start: startDate, Days: days, Currency: cur, BaseCurrency: res.base, StartingBalance: starting}
	running := starting
	lowest := starting
	lowestDate := startDate
	totalIncome, totalExpense := 0.0, 0.0
	itemCount := 0
	for offset := 0; offset < days; offset++ {
		day := formatDay(startDay.AddDate(0, 0, offset))
		dayItems := itemsByDate[day]
		if dayItems == nil {
			dayItems = []PlanItem{}
		}
		auto := append([]PlanAutoItem(nil), subsByDate[day]...)
		auto = append(auto, budgetsByDate[day]...)
		if auto == nil {
			auto = []PlanAutoItem{}
		}
		inc, exp := 0.0, 0.0
		for _, it := range dayItems {
			if it.Status != "planned" {
				continue
			}
			converted, _, _, _, ok := res.convert(it.Amount, it.Currency, cur)
			if !ok {
				return PlanResult{}, fmt.Errorf("no exchange rate from %s to %s", it.Currency, cur)
			}
			if it.Kind == "income" {
				inc += converted
			} else {
				exp += converted
			}
		}
		for _, ev := range subsByDate[day] {
			if !ev.AffectsBalance {
				continue
			}
			if ev.Kind == "recurring_income" {
				inc += ev.Amount
			} else {
				exp += ev.Amount
			}
		}
		inc = res.round(cur, inc)
		exp = res.round(cur, exp)
		closing := res.round(cur, running+inc-exp)
		pd := PlanDay{Date: day, Opening: running, ProjectedIncome: inc, ProjectedExpense: exp, Closing: closing, Items: dayItems, AutoItems: auto}
		out.DaysList = append(out.DaysList, pd)
		running = closing
		totalIncome += inc
		totalExpense += exp
		itemCount += len(dayItems)
		if closing < lowest {
			lowest = closing
			lowestDate = day
		}
	}
	out.ProjectedIncome = res.round(cur, totalIncome)
	out.ProjectedExpense = res.round(cur, totalExpense)
	out.EndingBalance = running
	out.LowestBalance = lowest
	out.LowestDate = lowestDate
	out.Deficit = lowest < 0
	out.ItemCount = itemCount
	return out, nil
}
