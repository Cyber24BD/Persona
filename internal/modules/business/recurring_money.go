package business

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"time"
)

// RecurringRule is a scheduled income or expense template (bills,
// subscriptions and repeating income).
type RecurringRule struct {
	ID               int64   `json:"id"`
	Name             string  `json:"name"`
	Kind             string  `json:"kind"` // income | expense
	Amount           float64 `json:"amount"`
	CategoryID       int64   `json:"categoryId"`
	CategoryName     string  `json:"categoryName"`
	CategoryColor    string  `json:"categoryColor"`
	ClientID         int64   `json:"clientId"`
	ClientName       string  `json:"clientName"`
	AccountLabel     string  `json:"accountLabel"`
	NotesMD          string  `json:"notesMd"`
	Frequency        string  `json:"frequency"` // weekly | monthly | quarterly | yearly
	NextDate         string  `json:"nextDate"`
	EndDate          string  `json:"endDate"`
	AutoPost         bool    `json:"autoPost"`
	IsSubscription   bool    `json:"isSubscription"`
	ReminderDays     int     `json:"reminderDays"`
	Active           bool    `json:"active"`
	LastPostedDate   string  `json:"lastPostedDate"`
	ReminderFiredFor string  `json:"reminderFiredFor"`
	CreatedAt        string  `json:"createdAt"`
	UpdatedAt        string  `json:"updatedAt"`
}

// SubscriptionPriceChange is one logged subscription price or frequency change
// (or the initial price snapshot when IsInitial is true).
type SubscriptionPriceChange struct {
	ID            int64   `json:"id"`
	RuleID        int64   `json:"ruleId"`
	RuleName      string  `json:"ruleName"`
	OldAmount     float64 `json:"oldAmount"`
	NewAmount     float64 `json:"newAmount"`
	ChangeAmount  float64 `json:"changeAmount"`
	OldFrequency  string  `json:"oldFrequency"`
	NewFrequency  string  `json:"newFrequency"`
	MonthlyDelta  float64 `json:"monthlyDelta"`
	ChangedAt     string  `json:"changedAt"`
	IsInitial     bool    `json:"isInitial"`
}

// RecurringRuleInput is the editable payload for a recurring money rule.
type RecurringRuleInput struct {
	ID             int64   `json:"id"`
	Name           string  `json:"name"`
	Kind           string  `json:"kind"`
	Amount         float64 `json:"amount"`
	CategoryID     int64   `json:"categoryId"`
	ClientID       int64   `json:"clientId"`
	AccountLabel   string  `json:"accountLabel"`
	NotesMD        string  `json:"notesMd"`
	Frequency      string  `json:"frequency"`
	NextDate       string  `json:"nextDate"`
	EndDate        string  `json:"endDate"`
	AutoPost       bool    `json:"autoPost"`
	IsSubscription bool    `json:"isSubscription"`
	ReminderDays   int     `json:"reminderDays"`
	Active         bool    `json:"active"`
}

// RecurringRuleFilter selects recurring rules for the list. Active is ""
// (all), "active" or "inactive".
type RecurringRuleFilter struct {
	Kind             string `json:"kind"`
	Active           string `json:"active"`
	SubscriptionOnly bool   `json:"subscriptionOnly"`
	Search           string `json:"search"`
}

const recurringRuleSelect = `SELECT r.id, r.name, r.kind, r.amount, COALESCE(r.category_id, 0), COALESCE(cat.name, ''),
	COALESCE(cat.color, ''), COALESCE(r.client_id, 0), COALESCE(cl.name, ''), r.account_label, r.notes_md,
	r.frequency, r.next_date, r.end_date, r.auto_post, r.is_subscription, r.reminder_days, r.active,
	r.last_posted_date, r.reminder_fired_for, r.created_at, r.updated_at
	FROM recurring_money_rules r
	LEFT JOIN money_categories cat ON cat.id = r.category_id
	LEFT JOIN clients cl ON cl.id = r.client_id`

func scanRecurringRule(sc interface{ Scan(dest ...any) error }) (RecurringRule, error) {
	var r RecurringRule
	var autoPost, isSub, active int
	err := sc.Scan(&r.ID, &r.Name, &r.Kind, &r.Amount, &r.CategoryID, &r.CategoryName,
		&r.CategoryColor, &r.ClientID, &r.ClientName, &r.AccountLabel, &r.NotesMD,
		&r.Frequency, &r.NextDate, &r.EndDate, &autoPost, &isSub, &r.ReminderDays, &active,
		&r.LastPostedDate, &r.ReminderFiredFor, &r.CreatedAt, &r.UpdatedAt)
	r.AutoPost = autoPost != 0
	r.IsSubscription = isSub != 0
	r.Active = active != 0
	return r, err
}

func normalizeRuleInput(in RecurringRuleInput) (RecurringRuleInput, error) {
	var err error
	if in.Name, err = normName(in.Name, "rule name", maxName); err != nil {
		return in, err
	}
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	if in.Kind != "income" && in.Kind != "expense" {
		return in, errors.New("money kind must be income or expense")
	}
	if math.IsNaN(in.Amount) || math.IsInf(in.Amount, 0) || in.Amount <= 0 {
		return in, errors.New("amount must be more than zero")
	}
	in.Amount = round2(in.Amount)
	in.CategoryID = nonNegativeID(in.CategoryID)
	in.ClientID = nonNegativeID(in.ClientID)
	if in.AccountLabel, err = normText(in.AccountLabel, 120, "account"); err != nil {
		return in, err
	}
	if in.NotesMD, err = normText(in.NotesMD, maxNotes, "notes"); err != nil {
		return in, err
	}
	in.Frequency = strings.ToLower(strings.TrimSpace(in.Frequency))
	if in.Frequency == "" {
		in.Frequency = "monthly"
	}
	switch in.Frequency {
	case "weekly", "monthly", "quarterly", "yearly":
	default:
		return in, errors.New("frequency must be weekly, monthly, quarterly or yearly")
	}
	in.NextDate = strings.TrimSpace(in.NextDate)
	if in.NextDate == "" || !validDate(in.NextDate) {
		return in, errors.New("next date must use YYYY-MM-DD")
	}
	in.EndDate, err = normOptionalDate(in.EndDate, "end date")
	if err != nil {
		return in, err
	}
	if in.EndDate != "" && in.EndDate < in.NextDate {
		return in, errors.New("end date must be on or after next date")
	}
	if in.ReminderDays < 0 || in.ReminderDays > 60 {
		return in, errors.New("reminder days must be between 0 and 60")
	}
	return in, nil
}

func (s *Service) validateRuleLinks(in RecurringRuleInput) error {
	if in.CategoryID > 0 {
		if _, err := s.getCategory(in.CategoryID); err != nil {
			return err
		}
	}
	return s.checkClient(in.ClientID)
}

// ListRules returns recurring rules matching the filter.
func (s *Service) ListRules(filter RecurringRuleFilter) ([]RecurringRule, error) {
	where := []string{"1=1"}
	args := []any{}
	switch strings.ToLower(strings.TrimSpace(filter.Kind)) {
	case "income", "expense":
		where = append(where, "r.kind = ?")
		args = append(args, strings.ToLower(strings.TrimSpace(filter.Kind)))
	}
	switch strings.ToLower(strings.TrimSpace(filter.Active)) {
	case "active", "true", "1":
		where = append(where, "r.active = 1")
	case "inactive", "paused", "false", "0":
		where = append(where, "r.active = 0")
	}
	if filter.SubscriptionOnly {
		where = append(where, "r.is_subscription = 1")
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		like := "%" + escapeLikePattern(q) + "%"
		where = append(where, `(r.name LIKE ? ESCAPE '\' OR r.notes_md LIKE ? ESCAPE '\' OR r.account_label LIKE ? ESCAPE '\' OR COALESCE(cat.name, '') LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like, like)
	}
	rows, err := s.db.DB().Query(
		recurringRuleSelect+" WHERE "+strings.Join(where, " AND ")+
			` ORDER BY r.active DESC, CASE WHEN r.next_date = '' THEN 1 ELSE 0 END, r.next_date, r.name COLLATE NOCASE, r.id`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecurringRule{}
	for rows.Next() {
		r, err := scanRecurringRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetRule returns one recurring money rule.
func (s *Service) GetRule(id int64) (RecurringRule, error) {
	if id <= 0 {
		return RecurringRule{}, errors.New("recurring rule not found")
	}
	r, err := scanRecurringRule(s.db.DB().QueryRow(recurringRuleSelect+` WHERE r.id = ?`, id))
	if err == sql.ErrNoRows {
		return RecurringRule{}, errors.New("recurring rule not found")
	}
	return r, err
}

// CreateRule adds a recurring money rule.
func (s *Service) CreateRule(in RecurringRuleInput) (RecurringRule, error) {
	in.ID = 0
	in, err := normalizeRuleInput(in)
	if err != nil {
		return RecurringRule{}, err
	}
	if err := s.validateRuleLinks(in); err != nil {
		return RecurringRule{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return RecurringRule{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO recurring_money_rules(name, kind, amount, category_id, client_id, account_label, notes_md,
		 frequency, next_date, end_date, auto_post, is_subscription, reminder_days, active,
		 last_posted_date, reminder_fired_for, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', '', ?, ?)`,
		in.Name, in.Kind, in.Amount, nullID(in.CategoryID), nullID(in.ClientID), in.AccountLabel, in.NotesMD,
		in.Frequency, in.NextDate, in.EndDate, boolInt(in.AutoPost), boolInt(in.IsSubscription),
		in.ReminderDays, boolInt(in.Active), now, now,
	)
	if err != nil {
		return RecurringRule{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return RecurringRule{}, err
	}
	if err := storeLog(tx, "business_recurring_rules", id, "created", "Recurring rule created: "+in.Name); err != nil {
		return RecurringRule{}, err
	}
	if in.IsSubscription {
		if err := insertSubscriptionPriceHistory(tx, id, in.Name, 0, in.Amount, "", in.Frequency, now); err != nil {
			return RecurringRule{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return RecurringRule{}, err
	}
	return s.GetRule(id)
}

// UpdateRule edits a recurring money rule. Changing next date clears the
// reminder fire marker so the new occurrence can remind again.
func (s *Service) UpdateRule(in RecurringRuleInput) (RecurringRule, error) {
	if in.ID <= 0 {
		return RecurringRule{}, errors.New("rule is required")
	}
	cur, err := s.GetRule(in.ID)
	if err != nil {
		return RecurringRule{}, err
	}
	in, err = normalizeRuleInput(in)
	if err != nil {
		return RecurringRule{}, err
	}
	if err := s.validateRuleLinks(in); err != nil {
		return RecurringRule{}, err
	}
	firedFor := cur.ReminderFiredFor
	if in.NextDate != cur.NextDate {
		firedFor = ""
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return RecurringRule{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE recurring_money_rules SET name = ?, kind = ?, amount = ?, category_id = ?, client_id = ?,
		 account_label = ?, notes_md = ?, frequency = ?, next_date = ?, end_date = ?, auto_post = ?,
		 is_subscription = ?, reminder_days = ?, active = ?, reminder_fired_for = ?, updated_at = ?
		 WHERE id = ?`,
		in.Name, in.Kind, in.Amount, nullID(in.CategoryID), nullID(in.ClientID), in.AccountLabel, in.NotesMD,
		in.Frequency, in.NextDate, in.EndDate, boolInt(in.AutoPost), boolInt(in.IsSubscription),
		in.ReminderDays, boolInt(in.Active), firedFor, nowRFC(), in.ID,
	); err != nil {
		return RecurringRule{}, err
	}
	if err := storeLog(tx, "business_recurring_rules", in.ID, "updated", "Recurring rule updated: "+in.Name); err != nil {
		return RecurringRule{}, err
	}
	if in.IsSubscription && (!cur.IsSubscription || cur.Amount != in.Amount || cur.Frequency != in.Frequency) {
		oldAmount, oldFreq := 0.0, ""
		if cur.IsSubscription {
			oldAmount, oldFreq = cur.Amount, cur.Frequency
		}
		if err := insertSubscriptionPriceHistory(tx, in.ID, in.Name, oldAmount, in.Amount, oldFreq, in.Frequency, nowRFC()); err != nil {
			return RecurringRule{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return RecurringRule{}, err
	}
	return s.GetRule(in.ID)
}

func insertSubscriptionPriceHistory(tx *sql.Tx, ruleID int64, name string, oldAmount, newAmount float64, oldFreq, newFreq, changedAt string) error {
	_, err := tx.Exec(
		`INSERT INTO subscription_price_history(rule_id, rule_name, old_amount, new_amount, old_frequency, new_frequency, changed_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?)`,
		ruleID, name, round2(oldAmount), round2(newAmount), oldFreq, newFreq, changedAt,
	)
	return err
}

// ListSubscriptionPriceHistory returns logged price/frequency changes, newest
// first. ruleID 0 lists all rules. limit defaults to 50 (max 200).
func (s *Service) ListSubscriptionPriceHistory(ruleID int64, limit int) ([]SubscriptionPriceChange, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	where := "1=1"
	args := []any{}
	if ruleID > 0 {
		where = "h.rule_id = ?"
		args = append(args, ruleID)
	}
	args = append(args, limit)
	rows, err := s.db.DB().Query(
		`SELECT h.id, h.rule_id, COALESCE(r.name, h.rule_name), h.old_amount, h.new_amount,
		        h.old_frequency, h.new_frequency, h.changed_at
		 FROM subscription_price_history h
		 LEFT JOIN recurring_money_rules r ON r.id = h.rule_id
		 WHERE `+where+`
		 ORDER BY h.changed_at DESC, h.id DESC LIMIT ?`, args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SubscriptionPriceChange{}
	for rows.Next() {
		var c SubscriptionPriceChange
		if err := rows.Scan(&c.ID, &c.RuleID, &c.RuleName, &c.OldAmount, &c.NewAmount,
			&c.OldFrequency, &c.NewFrequency, &c.ChangedAt); err != nil {
			return nil, err
		}
		c.OldAmount = round2(c.OldAmount)
		c.NewAmount = round2(c.NewAmount)
		c.ChangeAmount = round2(c.NewAmount - c.OldAmount)
		c.IsInitial = c.OldAmount == 0 && strings.TrimSpace(c.OldFrequency) == ""
		oldMonthly, _ := normalizedSubscriptionCost(c.OldAmount, c.OldFrequency)
		newMonthly, _ := normalizedSubscriptionCost(c.NewAmount, c.NewFrequency)
		if c.IsInitial {
			c.MonthlyDelta = 0
		} else {
			c.MonthlyDelta = round2(newMonthly - oldMonthly)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteRule removes a recurring money rule. Money entries it already posted
// stay in the ledger with their recurring_rule_id.
func (s *Service) DeleteRule(id int64) error {
	r, err := s.GetRule(id)
	if err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM recurring_money_rules WHERE id = ?`, id); err != nil {
		return err
	}
	if err := storeLog(tx, "business_recurring_rules", id, "deleted", "Recurring rule deleted: "+r.Name); err != nil {
		return err
	}
	return tx.Commit()
}

// addMonthsClamped adds calendar months to a YYYY-MM-DD date, clamping the day
// to the last day of the target month (Jan 31 + 1 month = Feb 28/29).
func addMonthsClamped(date string, months int) (string, error) {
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

func advanceRuleDate(date, frequency string) (string, error) {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return "", errors.New("date must use YYYY-MM-DD")
	}
	switch frequency {
	case "weekly":
		return t.AddDate(0, 0, 7).Format(dateLayout), nil
	case "monthly":
		return addMonthsClamped(date, 1)
	case "quarterly":
		return addMonthsClamped(date, 3)
	case "yearly":
		return addMonthsClamped(date, 12)
	default:
		return "", errors.New("frequency must be weekly, monthly, quarterly or yearly")
	}
}

// GenerateRecurringMoney posts every due occurrence of active auto-post rules
// up to today, advancing each rule's next date and stopping at its end date.
// It is serialized by a mutex and idempotent across repeated calls; at most
// 240 occurrences per rule and 1000 total are posted per call.
func (s *Service) GenerateRecurringMoney(today string) (int, error) {
	s.recurringMu.Lock()
	defer s.recurringMu.Unlock()

	today = strings.TrimSpace(today)
	if today == "" {
		today = todayStr()
	}
	if !validDate(today) || today == "" {
		return 0, errors.New("today must use YYYY-MM-DD")
	}
	rows, err := s.db.DB().Query(
		`SELECT id FROM recurring_money_rules
		 WHERE active = 1 AND auto_post = 1 AND next_date != '' AND next_date <= ?
		 ORDER BY next_date, id`,
		today,
	)
	if err != nil {
		return 0, err
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()

	const maxPerRule = 240
	const maxTotal = 1000
	generated := 0
	for _, id := range ids {
		if generated >= maxTotal {
			break
		}
		rule, err := s.GetRule(id)
		if err != nil {
			continue
		}
		n, err := s.postRuleDue(rule, today, maxPerRule, maxTotal-generated)
		generated += n
		if err != nil {
			return generated, err
		}
	}
	return generated, nil
}

func (s *Service) postRuleDue(rule RecurringRule, today string, maxOccurrences, budget int) (int, error) {
	if budget <= 0 || rule.NextDate == "" || rule.NextDate > today {
		return 0, nil
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	occ := rule.NextDate
	finalNext := occ
	lastPosted := rule.LastPostedDate
	finalActive := rule.Active
	posted := 0
	changed := false

	for guard := 0; guard < maxOccurrences && posted < budget; guard++ {
		if occ == "" || occ > today {
			break
		}
		if rule.EndDate != "" && occ > rule.EndDate {
			finalActive = false
			changed = true
			break
		}
		in, err := normalizeMoneyInput(MoneyEntryInput{
			Date: occ, Kind: rule.Kind, Amount: rule.Amount,
			CategoryID: rule.CategoryID, ClientID: rule.ClientID,
			AccountLabel: rule.AccountLabel, NotesMD: rule.NotesMD,
			RecurringRuleID: rule.ID,
		})
		if err != nil {
			return 0, err
		}
		now := nowRFC()
		res, err := tx.Exec(
			`INSERT INTO money_entries(date, kind, amount, category_id, client_id, project_id, account_label, notes_md, recurring_rule_id, created_at, updated_at)
			 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			in.Date, in.Kind, in.Amount, nullID(in.CategoryID), nullID(in.ClientID), in.ProjectID,
			in.AccountLabel, in.NotesMD, rule.ID, now, now,
		)
		if err != nil {
			return 0, err
		}
		entryID, err := res.LastInsertId()
		if err != nil {
			return 0, err
		}
		if err := storeLog(tx, "business_money", entryID, "created", "Recurring money posted: "+rule.Name); err != nil {
			return 0, err
		}
		posted++
		lastPosted = occ
		changed = true
		next, err := advanceRuleDate(occ, rule.Frequency)
		if err != nil {
			return 0, err
		}
		finalNext = next
		if rule.EndDate != "" && next > rule.EndDate {
			finalActive = false
			break
		}
		occ = next
	}
	if !changed {
		return 0, nil
	}
	firedFor := rule.ReminderFiredFor
	if posted > 0 {
		firedFor = ""
	}
	if _, err := tx.Exec(
		`UPDATE recurring_money_rules SET next_date = ?, last_posted_date = ?, reminder_fired_for = ?, active = ?, updated_at = ? WHERE id = ?`,
		finalNext, lastPosted, firedFor, boolInt(finalActive), nowRFC(), rule.ID,
	); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return posted, nil
}

// --- Background bill scan ---

const billScanInterval = 60 * time.Second

func (s *Service) startBackground(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	s.bgMu.Lock()
	oldCancel := s.bgCancel
	oldDone := s.bgDone
	s.bgCancel = cancel
	s.bgDone = done
	s.bgMu.Unlock()
	if oldCancel != nil {
		oldCancel()
	}
	if oldDone != nil {
		select {
		case <-oldDone:
		case <-time.After(2 * time.Second):
		}
	}
	go func() {
		defer close(done)
		s.backgroundTick(time.Now())
		ticker := time.NewTicker(billScanInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				if ctx.Err() != nil {
					return
				}
				s.backgroundTick(now)
			}
		}
	}()
}

func (s *Service) stopBackground() {
	s.bgMu.Lock()
	cancel := s.bgCancel
	done := s.bgDone
	s.bgCancel = nil
	s.bgDone = nil
	s.bgMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	}
}

func (s *Service) backgroundTick(now time.Time) {
	s.billReminderMu.Lock()
	hook := s.billReminderHook
	s.billReminderMu.Unlock()
	// Match journal reminders: don't claim occurrences before the app wires
	// its delivery hook. Reminders run before auto-posting so a bill due today
	// with reminder_days=0 still notifies before its next_date advances.
	if hook != nil {
		if reminders, err := s.CheckBillRemindersAt(now); err == nil {
			for _, r := range reminders {
				hook(r)
			}
		}
	}
	_, _ = s.GenerateRecurringMoney(now.Format(dateLayout))
	s.budgetAlertMu.Lock()
	alertHook := s.budgetAlertHook
	s.budgetAlertMu.Unlock()
	if alertHook != nil {
		if alerts, err := s.CheckBudgetAlertsAt(now); err == nil {
			for _, a := range alerts {
				alertHook(a)
			}
		}
	}
}
