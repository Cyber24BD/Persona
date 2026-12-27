package money

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const recurringRuleSelect = `SELECT r.id, r.name, r.kind, r.amount, r.currency,
	COALESCE(r.wallet_id, 0), COALESCE(w.name, ''),
	COALESCE(r.category_id, 0), COALESCE(c.name, ''), COALESCE(c.color, ''), COALESCE(c.icon, ''),
	COALESCE(r.budget_id, 0), COALESCE(b.name, ''),
	r.frequency, r.interval_count, r.custom_days, r.start_date, r.next_date, r.end_date,
	r.auto_post, r.reminder_days, r.notify, r.active, r.notes, r.color, r.icon,
	r.reminder_fired_for, r.last_posted_date, r.created_at, r.updated_at
	FROM finance_recurring_rules r
	LEFT JOIN finance_wallets w ON w.id = r.wallet_id
	LEFT JOIN finance_categories c ON c.id = r.category_id
	LEFT JOIN finance_budgets b ON b.id = r.budget_id`

type recurringRow struct {
	RecurringRule
	marker string
}

func scanRecurringRow(sc rowScanner) (recurringRow, error) {
	var r RecurringRule
	var autoPost, notify, active int
	var marker string
	err := sc.Scan(&r.ID, &r.Name, &r.Kind, &r.Amount, &r.Currency,
		&r.WalletID, &r.WalletName, &r.CategoryID, &r.CategoryName, &r.CategoryColor, &r.CategoryIcon,
		&r.BudgetID, &r.BudgetName, &r.Frequency, &r.IntervalCount, &r.CustomDays,
		&r.StartDate, &r.NextDate, &r.EndDate, &autoPost, &r.ReminderDays, &notify, &active,
		&r.Notes, &r.Color, &r.Icon, &marker, &r.LastPostedDate, &r.CreatedAt, &r.UpdatedAt)
	r.AutoPost = autoPost != 0
	r.Notify = notify != 0
	r.Active = active != 0
	return recurringRow{RecurringRule: r, marker: marker}, err
}

func recurringMonthlyInCurrency(amount float64, frequency string, interval, customDays int) float64 {
	if interval <= 0 {
		interval = 1
	}
	switch frequency {
	case "daily":
		return amount * 365 / (float64(interval) * 12)
	case "weekly":
		return amount * 52 / (float64(interval) * 12)
	case "quarterly":
		return amount / (3 * float64(interval))
	case "semiannual":
		return amount / (6 * float64(interval))
	case "yearly":
		return amount / (12 * float64(interval))
	case "custom":
		if customDays <= 0 {
			customDays = 30
		}
		return amount * 365 / (float64(customDays*interval) * 12)
	default:
		return amount / float64(interval)
	}
}

func (s *Service) decorateRecurringRules(res *rateResolver, now time.Time, list []RecurringRule) {
	today := todayLocal(now)
	for i := range list {
		r := &list[i]
		r.DaysUntilDue = daysBetween(today, r.NextDate)
		r.MonthlyCurrency = res.round(r.Currency, recurringMonthlyInCurrency(r.Amount, r.Frequency, r.IntervalCount, r.CustomDays))
		monthlyBase := r.MonthlyCurrency
		if r.Currency != res.base {
			if converted, _, _, _, ok := res.convert(r.MonthlyCurrency, r.Currency, res.base); ok {
				monthlyBase = converted
			} else {
				monthlyBase = 0
			}
		}
		r.MonthlyBase = monthlyBase
		r.YearlyBase = res.round(res.base, monthlyBase*12)
	}
}

// GetRecurringRule returns one recurring income/expense rule.
func (s *Service) GetRecurringRule(id int64) (RecurringRule, error) {
	if id <= 0 {
		return RecurringRule{}, errors.New("recurring rule not found")
	}
	row, err := scanRecurringRow(s.db.DB().QueryRow(recurringRuleSelect+` WHERE r.id = ?`, id))
	if err == sql.ErrNoRows {
		return RecurringRule{}, errors.New("recurring rule not found")
	}
	if err != nil {
		return RecurringRule{}, err
	}
	res, err := s.newRateResolver()
	if err != nil {
		return RecurringRule{}, err
	}
	list := []RecurringRule{row.RecurringRule}
	s.decorateRecurringRules(res, s.now(), list)
	return list[0], nil
}

// ListRecurringRules returns recurring rules, active and nearest due first.
func (s *Service) ListRecurringRules(filter RecurringRuleFilter) ([]RecurringRule, error) {
	where := []string{"1=1"}
	args := []any{}
	if kind := strings.ToLower(strings.TrimSpace(filter.Kind)); kind != "" && kind != "all" {
		if kind != "income" && kind != "expense" {
			return nil, errors.New("kind filter must be income, expense or empty")
		}
		where = append(where, "r.kind = ?")
		args = append(args, kind)
	}
	switch strings.ToLower(strings.TrimSpace(filter.Active)) {
	case "active", "true", "1":
		where = append(where, "r.active = 1")
	case "inactive", "paused", "false", "0":
		where = append(where, "r.active = 0")
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		like := "%" + escapeLike(q) + "%"
		where = append(where, `(r.name LIKE ? ESCAPE '\' OR r.notes LIKE ? ESCAPE '\' OR COALESCE(w.name, '') LIKE ? ESCAPE '\' OR COALESCE(c.name, '') LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like, like)
	}
	rows, err := s.db.DB().Query(recurringRuleSelect+" WHERE "+strings.Join(where, " AND ")+` ORDER BY r.active DESC, r.next_date, r.name COLLATE NOCASE, r.id`, args...)
	if err != nil {
		return nil, err
	}
	out := []RecurringRule{}
	for rows.Next() {
		row, err := scanRecurringRow(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, row.RecurringRule)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	res, err := s.newRateResolver()
	if err != nil {
		return nil, err
	}
	s.decorateRecurringRules(res, s.now(), out)
	return out, nil
}

func (s *Service) normalizeRecurringRuleInput(in RecurringRuleInput, now time.Time, res *rateResolver, isCreate bool) (RecurringRule, error) {
	var err error
	if in.Name, err = normName(in.Name, "rule name", maxName); err != nil {
		return RecurringRule{}, err
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = "expense"
	}
	if kind != "income" && kind != "expense" {
		return RecurringRule{}, errors.New("rule kind must be income or expense")
	}
	if !finite(in.Amount) || in.Amount <= 0 {
		return RecurringRule{}, errors.New("amount must be more than zero")
	}
	cur := strings.ToUpper(strings.TrimSpace(in.Currency))
	if cur == "" {
		cur = res.base
	}
	if !res.has(cur) {
		return RecurringRule{}, fmt.Errorf("currency %s does not exist", cur)
	}
	amount := res.round(cur, in.Amount)
	if amount <= 0 {
		return RecurringRule{}, errors.New("amount is too small for this currency")
	}
	freq := strings.ToLower(strings.TrimSpace(in.Frequency))
	if freq == "" {
		freq = "monthly"
	}
	switch freq {
	case "daily", "weekly", "monthly", "quarterly", "semiannual", "yearly", "custom":
	default:
		return RecurringRule{}, errors.New("frequency must be daily, weekly, monthly, quarterly, semiannual, yearly or custom")
	}
	interval := in.IntervalCount
	if interval <= 0 {
		interval = 1
	}
	if interval > 99 {
		return RecurringRule{}, errors.New("interval count must be between 1 and 99")
	}
	customDays := in.CustomDays
	if freq == "custom" {
		if customDays < 1 || customDays > 3660 {
			return RecurringRule{}, errors.New("custom frequency days must be between 1 and 3660")
		}
	} else if customDays < 0 {
		return RecurringRule{}, errors.New("custom frequency days cannot be negative")
	}
	startDate, err := normDate(in.StartDate, "start date", todayLocal(now))
	if err != nil {
		return RecurringRule{}, err
	}
	nextDate, err := normDate(in.NextDate, "next date", startDate)
	if err != nil {
		return RecurringRule{}, err
	}
	if nextDate < startDate {
		return RecurringRule{}, errors.New("next date must be on or after start date")
	}
	endDate, err := normOptionalDate(in.EndDate, "end date")
	if err != nil {
		return RecurringRule{}, err
	}
	if endDate != "" && endDate < nextDate {
		return RecurringRule{}, errors.New("end date must be on or after next date")
	}
	if in.ReminderDays < 0 || in.ReminderDays > 60 {
		return RecurringRule{}, errors.New("reminder days must be between 0 and 60")
	}
	walletID := positiveID(in.WalletID)
	if walletID > 0 {
		if _, err := s.GetWallet(walletID); err != nil {
			return RecurringRule{}, err
		}
	}
	catID := positiveID(in.CategoryID)
	if catID > 0 {
		cat, err := s.getCategoryRow(catID)
		if err != nil {
			return RecurringRule{}, err
		}
		if cat.Kind != "both" && cat.Kind != kind {
			return RecurringRule{}, fmt.Errorf("category %q is for %s, not %s", cat.Name, cat.Kind, kind)
		}
	}
	budgetID := positiveID(in.BudgetID)
	if budgetID > 0 {
		b, err := s.GetBudget(budgetID)
		if err != nil {
			return RecurringRule{}, err
		}
		if b.Kind != kind {
			return RecurringRule{}, fmt.Errorf("budget %q is for %s, not %s", b.Name, b.Kind, kind)
		}
	}
	notes, err := normText(in.Notes, maxNotes, "notes")
	if err != nil {
		return RecurringRule{}, err
	}
	icon, err := normText(in.Icon, 40, "icon")
	if err != nil {
		return RecurringRule{}, err
	}
	active := in.Active
	if isCreate {
		active = true
	}
	return RecurringRule{
		Name: in.Name, Kind: kind, Amount: amount, Currency: cur, WalletID: walletID, CategoryID: catID, BudgetID: budgetID,
		Frequency: freq, IntervalCount: interval, CustomDays: customDays, StartDate: startDate, NextDate: nextDate, EndDate: endDate,
		AutoPost: in.AutoPost, ReminderDays: in.ReminderDays, Notify: in.Notify, Active: active, Notes: notes,
		Color: cleanColor(in.Color, "#4f46e5"), Icon: icon,
	}, nil
}

// CreateRecurringRule adds a recurring income or expense rule. New rules start active.
func (s *Service) CreateRecurringRule(in RecurringRuleInput) (RecurringRule, error) {
	in.ID = 0
	in.Active = true
	res, err := s.newRateResolver()
	if err != nil {
		return RecurringRule{}, err
	}
	r, err := s.normalizeRecurringRuleInput(in, s.now(), res, true)
	if err != nil {
		return RecurringRule{}, err
	}
	now := nowRFC()
	exec, err := s.db.DB().Exec(`INSERT INTO finance_recurring_rules(name, kind, amount, currency, wallet_id, category_id, budget_id, frequency, interval_count, custom_days, start_date, next_date, end_date, auto_post, reminder_days, notify, active, notes, color, icon, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?, ?)`,
		r.Name, r.Kind, r.Amount, r.Currency, nullID(r.WalletID), nullID(r.CategoryID), nullID(r.BudgetID), r.Frequency, r.IntervalCount, r.CustomDays,
		r.StartDate, r.NextDate, r.EndDate, boolInt(r.AutoPost), r.ReminderDays, boolInt(r.Notify), r.Notes, r.Color, r.Icon, now, now)
	if err != nil {
		return RecurringRule{}, err
	}
	id, err := exec.LastInsertId()
	if err != nil {
		return RecurringRule{}, err
	}
	return s.GetRecurringRule(id)
}

// UpdateRecurringRule edits a rule. Editing resets the pending reminder marker.
func (s *Service) UpdateRecurringRule(in RecurringRuleInput) (RecurringRule, error) {
	if in.ID <= 0 {
		return RecurringRule{}, errors.New("recurring rule id is required")
	}
	existing, err := s.GetRecurringRule(in.ID)
	if err != nil {
		return RecurringRule{}, err
	}
	res, err := s.newRateResolver()
	if err != nil {
		return RecurringRule{}, err
	}
	r, err := s.normalizeRecurringRuleInput(in, s.now(), res, false)
	if err != nil {
		return RecurringRule{}, err
	}
	if _, err := s.db.DB().Exec(`UPDATE finance_recurring_rules SET name = ?, kind = ?, amount = ?, currency = ?, wallet_id = ?, category_id = ?, budget_id = ?, frequency = ?, interval_count = ?, custom_days = ?, start_date = ?, next_date = ?, end_date = ?, auto_post = ?, reminder_days = ?, notify = ?, active = ?, notes = ?, color = ?, icon = ?, reminder_fired_for = '', updated_at = ? WHERE id = ?`,
		r.Name, r.Kind, r.Amount, r.Currency, nullID(r.WalletID), nullID(r.CategoryID), nullID(r.BudgetID), r.Frequency, r.IntervalCount, r.CustomDays,
		r.StartDate, r.NextDate, r.EndDate, boolInt(r.AutoPost), r.ReminderDays, boolInt(r.Notify), boolInt(r.Active), r.Notes, r.Color, r.Icon, nowRFC(), in.ID); err != nil {
		return RecurringRule{}, err
	}
	_ = existing
	return s.GetRecurringRule(in.ID)
}

// SetRecurringRuleActive pauses or resumes a recurring rule.
func (s *Service) SetRecurringRuleActive(id int64, active bool) (RecurringRule, error) {
	if _, err := s.GetRecurringRule(id); err != nil {
		return RecurringRule{}, err
	}
	if _, err := s.db.DB().Exec(`UPDATE finance_recurring_rules SET active = ?, reminder_fired_for = '', updated_at = ? WHERE id = ?`, boolInt(active), nowRFC(), id); err != nil {
		return RecurringRule{}, err
	}
	return s.GetRecurringRule(id)
}

// DeleteRecurringRule removes a rule. Already posted transactions stay and lose the rule link.
func (s *Service) DeleteRecurringRule(id int64) error {
	if _, err := s.GetRecurringRule(id); err != nil {
		return err
	}
	_, err := s.db.DB().Exec(`DELETE FROM finance_recurring_rules WHERE id = ?`, id)
	return err
}

func advanceRecurringDate(date, frequency string, interval, customDays int) string {
	t, err := parseDay(date)
	if err != nil {
		return date
	}
	if interval <= 0 {
		interval = 1
	}
	switch frequency {
	case "daily":
		return formatDay(t.AddDate(0, 0, interval))
	case "weekly":
		return formatDay(t.AddDate(0, 0, 7*interval))
	case "quarterly":
		return formatDay(addMonthsClamped(t, 3*interval))
	case "semiannual":
		return formatDay(addMonthsClamped(t, 6*interval))
	case "yearly":
		return formatDay(addMonthsClamped(t, 12*interval))
	case "custom":
		if customDays <= 0 {
			customDays = 30
		}
		return formatDay(t.AddDate(0, 0, customDays*interval))
	default:
		return formatDay(addMonthsClamped(t, interval))
	}
}

func (s *Service) recurringRulePost(row recurringRow, txDate string, automatic bool) (Transaction, recurringRow, error) {
	rule := row.RecurringRule
	res, err := s.newRateResolver()
	if err != nil {
		return Transaction{}, row, err
	}
	var wallet Wallet
	if rule.WalletID > 0 {
		wallet, err = s.GetWallet(rule.WalletID)
	} else {
		wallet, err = s.defaultWalletRow()
		if err != nil {
			wallet, err = s.autoCreateDefaultWallet(res)
		}
	}
	if err != nil {
		return Transaction{}, row, err
	}
	amount := rule.Amount
	if rule.Currency != wallet.Currency {
		converted, _, _, _, ok := res.convert(rule.Amount, rule.Currency, wallet.Currency)
		if !ok {
			return Transaction{}, row, fmt.Errorf("no exchange rate from %s to %s for rule %q", rule.Currency, wallet.Currency, rule.Name)
		}
		amount = converted
	}
	note := rule.Notes
	if note == "" {
		if automatic {
			note = "Recurring rule (auto-posted)"
		} else {
			note = "Recurring rule"
		}
	}
	tx, err := s.CreateTransaction(TransactionInput{
		Kind: rule.Kind, Date: txDate, Amount: amount, Currency: wallet.Currency, WalletID: wallet.ID,
		CategoryID: rule.CategoryID, BudgetID: rule.BudgetID, Merchant: rule.Name, NotesMD: note,
	})
	if err != nil {
		return Transaction{}, row, err
	}
	if _, err := s.db.DB().Exec(`UPDATE finance_transactions SET recurring_rule_id = ? WHERE id = ?`, rule.ID, tx.ID); err != nil {
		_ = s.DeleteTransaction(tx.ID)
		return Transaction{}, row, err
	}
	next := advanceRecurringDate(rule.NextDate, rule.Frequency, rule.IntervalCount, rule.CustomDays)
	active := rule.Active
	if rule.EndDate != "" && next > rule.EndDate {
		active = false
	}
	if _, err := s.db.DB().Exec(`UPDATE finance_recurring_rules SET next_date = ?, active = ?, last_posted_date = ?, reminder_fired_for = '', updated_at = ? WHERE id = ?`,
		next, boolInt(active), rule.NextDate, nowRFC(), rule.ID); err != nil {
		_ = s.DeleteTransaction(tx.ID)
		return Transaction{}, row, err
	}
	updated, err := scanRecurringRow(s.db.DB().QueryRow(recurringRuleSelect+` WHERE r.id = ?`, rule.ID))
	if err != nil {
		return tx, row, err
	}
	_ = updated
	// Re-read through the decorated getter so callers get computed fields.
	full, err := s.GetRecurringRule(rule.ID)
	if err != nil {
		return Transaction{}, row, err
	}
	return tx, recurringRow{RecurringRule: full}, nil
}

// PostRecurringRule manually posts the next occurrence as a real transaction and
// advances the schedule. Optional date defaults to today (the ledger date);
// the rule's next date still advances from its scheduled date.
func (s *Service) PostRecurringRule(id int64, date string) (RecurringPostResult, error) {
	row, err := scanRecurringRow(s.db.DB().QueryRow(recurringRuleSelect+` WHERE r.id = ?`, id))
	if err == sql.ErrNoRows {
		return RecurringPostResult{}, errors.New("recurring rule not found")
	}
	if err != nil {
		return RecurringPostResult{}, err
	}
	txDate, err := normDate(date, "date", todayLocal(s.now()))
	if err != nil {
		return RecurringPostResult{}, err
	}
	tx, updated, err := s.recurringRulePost(row, txDate, false)
	if err != nil {
		return RecurringPostResult{}, err
	}
	return RecurringPostResult{Rule: updated.RecurringRule, Transaction: tx}, nil
}

// ProcessDueRecurringRulesAt auto-posts due active rules, bounded to 24
// occurrences per rule and 500 postings per run.
func (s *Service) ProcessDueRecurringRulesAt(now time.Time) (int, error) {
	today := todayLocal(now)
	rows, err := s.db.DB().Query(recurringRuleSelect+` WHERE r.active = 1 AND r.auto_post = 1 AND r.next_date <= ? ORDER BY r.next_date, r.id`, today)
	if err != nil {
		return 0, err
	}
	var due []recurringRow
	for rows.Next() {
		row, err := scanRecurringRow(rows)
		if err != nil {
			_ = rows.Close()
			return 0, err
		}
		due = append(due, row)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()
	posted := 0
	var firstErr error
	for _, row := range due {
		current := row
		for step := 0; step < 24 && posted < 500; step++ {
			if !current.Active || current.NextDate > today {
				break
			}
			if current.EndDate != "" && current.NextDate > current.EndDate {
				_, _ = s.db.DB().Exec(`UPDATE finance_recurring_rules SET active = 0, updated_at = ? WHERE id = ?`, nowRFC(), current.ID)
				break
			}
			tx, updated, err := s.recurringRulePost(current, current.NextDate, true)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				break
			}
			posted++
			_ = tx
			current = updated
			if !current.Active {
				break
			}
		}
	}
	return posted, firstErr
}

// CheckRecurringRuleRemindersAt fires one upcoming reminder per occurrence when
// an active rule with notify enabled reaches its reminder window.
func (s *Service) CheckRecurringRuleRemindersAt(now time.Time) ([]Reminder, error) {
	today := todayLocal(now)
	rows, err := s.db.DB().Query(recurringRuleSelect+` WHERE r.active = 1 AND r.notify = 1 AND r.reminder_days >= 0 AND r.next_date >= ? ORDER BY r.next_date, r.id`, today)
	if err != nil {
		return nil, err
	}
	var list []recurringRow
	for rows.Next() {
		row, err := scanRecurringRow(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		list = append(list, row)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	out := []Reminder{}
	for _, row := range list {
		rule := row.RecurringRule
		deadline := addDaysDate(rule.NextDate, -rule.ReminderDays)
		if today < deadline || today > rule.NextDate {
			continue
		}
		if row.marker == rule.NextDate {
			continue
		}
		res, err := s.db.DB().Exec(`UPDATE finance_recurring_rules SET reminder_fired_for = ? WHERE id = ? AND (reminder_fired_for <> ? OR reminder_fired_for IS NULL)`, rule.NextDate, rule.ID, rule.NextDate)
		if err != nil {
			return nil, err
		}
		affected, _ := res.RowsAffected()
		if affected == 0 {
			continue
		}
		label := "Upcoming expense"
		if rule.Kind == "income" {
			label = "Upcoming income"
		}
		title := fmt.Sprintf("%s: %s", label, rule.Name)
		msg := fmt.Sprintf("%s %s %s on %s.", rule.Name, trimNumber(rule.Amount), rule.Currency, rule.NextDate)
		if rule.AutoPost {
			msg += " Will auto-post."
		}
		out = append(out, Reminder{Kind: "recurring_due", EntityID: rule.ID, Title: title, Message: msg, DueDate: rule.NextDate})
	}
	return out, nil
}
