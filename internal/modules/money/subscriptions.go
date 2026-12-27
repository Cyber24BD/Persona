package money

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const subSelect = `SELECT s.id, s.name, s.amount, s.currency, s.cycle, s.interval_count, s.custom_days, s.next_billing_date,
	s.start_date, s.end_date, s.cancel_by_date, s.reminder_days, s.auto_renew, s.auto_post, s.notify_before_end, s.status,
	COALESCE(s.wallet_id, 0), COALESCE(w.name, ''), COALESCE(s.category_id, 0), COALESCE(c.name, ''), COALESCE(c.color, ''), COALESCE(c.icon, ''),
	s.url, s.notes, s.color, s.icon, s.reminder_fired_for, s.cancelled_at, s.created_at, s.updated_at
	FROM finance_subscriptions s
	LEFT JOIN finance_wallets w ON w.id = s.wallet_id
	LEFT JOIN finance_categories c ON c.id = s.category_id`

// subscriptionRow wraps Subscription with local-only scheduling state.
type subscriptionRow struct {
	Subscription
	marker string
}

func scanSubscriptionRow(sc rowScanner) (subscriptionRow, error) {
	var sub Subscription
	var autoRenew, autoPost, notify int
	var marker string
	err := sc.Scan(&sub.ID, &sub.Name, &sub.Amount, &sub.Currency, &sub.Cycle, &sub.IntervalCount, &sub.CustomDays, &sub.NextBillingDate,
		&sub.StartDate, &sub.EndDate, &sub.CancelByDate, &sub.ReminderDays, &autoRenew, &autoPost, &notify, &sub.Status,
		&sub.WalletID, &sub.WalletName, &sub.CategoryID, &sub.CategoryName, &sub.CategoryColor, &sub.CategoryIcon,
		&sub.URL, &sub.Notes, &sub.Color, &sub.Icon, &marker, &sub.CancelledAt, &sub.CreatedAt, &sub.UpdatedAt)
	sub.AutoRenew = autoRenew != 0
	sub.AutoPost = autoPost != 0
	sub.NotifyBeforeEnd = notify != 0
	return subscriptionRow{Subscription: sub, marker: marker}, err
}

func addDaysDate(date string, days int) string {
	t, err := parseDay(date)
	if err != nil {
		return date
	}
	return formatDay(t.AddDate(0, 0, days))
}

func subscriptionCancelDeadline(sub Subscription) string {
	if sub.CancelByDate != "" {
		return sub.CancelByDate
	}
	if sub.NextBillingDate == "" {
		return ""
	}
	days := sub.ReminderDays
	if days < 0 {
		days = 0
	}
	return addDaysDate(sub.NextBillingDate, -days)
}

func subscriptionMonthlyInCurrency(amount float64, cycle string, interval, customDays int) float64 {
	if interval <= 0 {
		interval = 1
	}
	switch cycle {
	case "weekly":
		return amount * 52 / (12 * float64(interval))
	case "monthly":
		return amount / float64(interval)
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

func (s *Service) decorateSubscriptions(res *rateResolver, now time.Time, list []Subscription) {
	today := todayLocal(now)
	for i := range list {
		sub := &list[i]
		sub.CancelDeadline = subscriptionCancelDeadline(*sub)
		sub.DaysUntilRenewal = daysBetween(today, sub.NextBillingDate)
		sub.DaysUntilCancel = daysBetween(today, sub.CancelDeadline)
		sub.MonthlyCurrency = res.round(sub.Currency, subscriptionMonthlyInCurrency(sub.Amount, sub.Cycle, sub.IntervalCount, sub.CustomDays))
		monthlyBase := sub.MonthlyCurrency
		if sub.Currency != res.base {
			if converted, _, _, _, ok := res.convert(sub.MonthlyCurrency, sub.Currency, res.base); ok {
				monthlyBase = converted
			} else {
				monthlyBase = 0
			}
		}
		sub.MonthlyBase = monthlyBase
		sub.YearlyBase = res.round(res.base, monthlyBase*12)
	}
}

// GetSubscription returns one subscription with deadline and normalized cost fields.
func (s *Service) GetSubscription(id int64) (Subscription, error) {
	if id <= 0 {
		return Subscription{}, errors.New("subscription not found")
	}
	row, err := scanSubscriptionRow(s.db.DB().QueryRow(subSelect+` WHERE s.id = ?`, id))
	if err == sql.ErrNoRows {
		return Subscription{}, errors.New("subscription not found")
	}
	if err != nil {
		return Subscription{}, err
	}
	res, err := s.newRateResolver()
	if err != nil {
		return Subscription{}, err
	}
	list := []Subscription{row.Subscription}
	s.decorateSubscriptions(res, s.now(), list)
	return list[0], nil
}

// ListSubscriptions returns subscriptions filtered by status and search text.
func (s *Service) ListSubscriptions(filter SubscriptionFilter) ([]Subscription, error) {
	where := []string{"1=1"}
	args := []any{}
	if status := strings.ToLower(strings.TrimSpace(filter.Status)); status != "" && status != "all" {
		if status != "active" && status != "paused" && status != "cancelled" && status != "ended" {
			return nil, errors.New("status filter must be active, paused, cancelled, ended or empty")
		}
		where = append(where, "s.status = ?")
		args = append(args, status)
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		like := "%" + escapeLike(q) + "%"
		where = append(where, `(s.name LIKE ? ESCAPE '\' OR s.notes LIKE ? ESCAPE '\' OR s.url LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like)
	}
	rows, err := s.db.DB().Query(subSelect+" WHERE "+strings.Join(where, " AND ")+` ORDER BY CASE s.status WHEN 'active' THEN 0 WHEN 'paused' THEN 1 WHEN 'cancelled' THEN 2 ELSE 3 END, s.next_billing_date, s.name COLLATE NOCASE, s.id`, args...)
	if err != nil {
		return nil, err
	}
	out := []Subscription{}
	for rows.Next() {
		row, err := scanSubscriptionRow(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, row.Subscription)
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
	s.decorateSubscriptions(res, s.now(), out)
	return out, nil
}

func (s *Service) normalizeSubscriptionInput(in SubscriptionInput, now time.Time, res *rateResolver) (Subscription, error) {
	var err error
	if in.Name, err = normName(in.Name, "subscription name", maxName); err != nil {
		return Subscription{}, err
	}
	if !finite(in.Amount) || in.Amount <= 0 {
		return Subscription{}, errors.New("subscription amount must be more than zero")
	}
	cur := strings.ToUpper(strings.TrimSpace(in.Currency))
	if cur == "" {
		cur = res.base
	}
	if !res.has(cur) {
		return Subscription{}, fmt.Errorf("currency %s does not exist", cur)
	}
	amount := res.round(cur, in.Amount)
	if amount <= 0 {
		return Subscription{}, errors.New("subscription amount is too small for this currency")
	}
	cycle := strings.ToLower(strings.TrimSpace(in.Cycle))
	if cycle == "" {
		cycle = "monthly"
	}
	switch cycle {
	case "weekly", "monthly", "quarterly", "semiannual", "yearly", "custom":
	default:
		return Subscription{}, errors.New("cycle must be weekly, monthly, quarterly, semiannual, yearly or custom")
	}
	interval := in.IntervalCount
	if interval <= 0 {
		interval = 1
	}
	if interval > 99 {
		return Subscription{}, errors.New("interval count must be between 1 and 99")
	}
	customDays := in.CustomDays
	if cycle == "custom" {
		if customDays < 1 || customDays > 3660 {
			return Subscription{}, errors.New("custom cycle days must be between 1 and 3660")
		}
	} else if customDays < 0 {
		return Subscription{}, errors.New("custom cycle days cannot be negative")
	}
	startDate, err := normDate(in.StartDate, "start date", todayLocal(now))
	if err != nil {
		return Subscription{}, err
	}
	nextBilling, err := normDate(in.NextBillingDate, "next billing date", startDate)
	if err != nil {
		return Subscription{}, err
	}
	endDate, err := normOptionalDate(in.EndDate, "end date")
	if err != nil {
		return Subscription{}, err
	}
	if endDate != "" && endDate < startDate {
		return Subscription{}, errors.New("end date must be on or after start date")
	}
	cancelBy, err := normOptionalDate(in.CancelByDate, "cancel by date")
	if err != nil {
		return Subscription{}, err
	}
	if in.ReminderDays < 0 || in.ReminderDays > 60 {
		return Subscription{}, errors.New("reminder days must be between 0 and 60")
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if status == "" {
		status = "active"
	}
	if status != "active" && status != "paused" && status != "cancelled" && status != "ended" {
		return Subscription{}, errors.New("status must be active, paused, cancelled or ended")
	}
	walletID := positiveID(in.WalletID)
	if walletID > 0 {
		if _, err := s.GetWallet(walletID); err != nil {
			return Subscription{}, err
		}
	}
	catID := positiveID(in.CategoryID)
	if catID > 0 {
		cat, err := s.getCategoryRow(catID)
		if err != nil {
			return Subscription{}, err
		}
		if cat.Kind != "expense" && cat.Kind != "both" {
			return Subscription{}, fmt.Errorf("category %q is not an expense category", cat.Name)
		}
	}
	urlText, err := normText(in.URL, maxURL, "url")
	if err != nil {
		return Subscription{}, err
	}
	notes, err := normText(in.Notes, maxNotes, "notes")
	if err != nil {
		return Subscription{}, err
	}
	icon, err := normText(in.Icon, 40, "subscription icon")
	if err != nil {
		return Subscription{}, err
	}
	return Subscription{
		Name: in.Name, Amount: amount, Currency: cur, Cycle: cycle, IntervalCount: interval, CustomDays: customDays,
		NextBillingDate: nextBilling, StartDate: startDate, EndDate: endDate, CancelByDate: cancelBy,
		ReminderDays: in.ReminderDays, AutoRenew: in.AutoRenew, AutoPost: in.AutoPost, NotifyBeforeEnd: in.NotifyBeforeEnd,
		Status: status, WalletID: walletID, CategoryID: catID, URL: urlText, Notes: notes,
		Color: cleanColor(in.Color, "#0f7a7a"), Icon: icon,
	}, nil
}

func (s *Service) logSubscriptionHistory(subID, id int64, kind string, oldAmount, newAmount float64, oldCycle, newCycle, message string) error {
	_, err := s.db.DB().Exec(`INSERT INTO finance_subscription_history(subscription_id, kind, old_amount, new_amount, old_cycle, new_cycle, message, created_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		subID, kind, oldAmount, newAmount, oldCycle, newCycle, message, nowRFC())
	return err
}

// CreateSubscription adds a tracked subscription and starts its history.
func (s *Service) CreateSubscription(in SubscriptionInput) (Subscription, error) {
	in.ID = 0
	in.Status = "active"
	res, err := s.newRateResolver()
	if err != nil {
		return Subscription{}, err
	}
	sub, err := s.normalizeSubscriptionInput(in, s.now(), res)
	if err != nil {
		return Subscription{}, err
	}
	now := nowRFC()
	exec, err := s.db.DB().Exec(`INSERT INTO finance_subscriptions(name, amount, currency, cycle, interval_count, custom_days, next_billing_date, start_date, end_date, cancel_by_date, reminder_days, auto_renew, auto_post, notify_before_end, status, wallet_id, category_id, url, notes, color, icon, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'active', ?, ?, ?, ?, ?, ?, ?, ?)`,
		sub.Name, sub.Amount, sub.Currency, sub.Cycle, sub.IntervalCount, sub.CustomDays, sub.NextBillingDate, sub.StartDate, sub.EndDate, sub.CancelByDate,
		sub.ReminderDays, boolInt(sub.AutoRenew), boolInt(sub.AutoPost), boolInt(sub.NotifyBeforeEnd), nullID(sub.WalletID), nullID(sub.CategoryID),
		sub.URL, sub.Notes, sub.Color, sub.Icon, now, now)
	if err != nil {
		return Subscription{}, err
	}
	id, err := exec.LastInsertId()
	if err != nil {
		return Subscription{}, err
	}
	_ = s.logSubscriptionHistory(id, id, "created", 0, sub.Amount, "", sub.Cycle, "Subscription added")
	return s.GetSubscription(id)
}

// UpdateSubscription edits a subscription and logs price/cycle/status changes.
func (s *Service) UpdateSubscription(in SubscriptionInput) (Subscription, error) {
	if in.ID <= 0 {
		return Subscription{}, errors.New("subscription id is required")
	}
	existing, err := s.GetSubscription(in.ID)
	if err != nil {
		return Subscription{}, err
	}
	res, err := s.newRateResolver()
	if err != nil {
		return Subscription{}, err
	}
	sub, err := s.normalizeSubscriptionInput(in, s.now(), res)
	if err != nil {
		return Subscription{}, err
	}
	cancelledAt := existing.CancelledAt
	if sub.Status == "cancelled" {
		if existing.Status != "cancelled" || cancelledAt == "" {
			cancelledAt = nowRFC()
		}
	} else {
		cancelledAt = ""
	}
	if _, err := s.db.DB().Exec(`UPDATE finance_subscriptions SET name = ?, amount = ?, currency = ?, cycle = ?, interval_count = ?, custom_days = ?, next_billing_date = ?, start_date = ?, end_date = ?, cancel_by_date = ?, reminder_days = ?, auto_renew = ?, auto_post = ?, notify_before_end = ?, status = ?, wallet_id = ?, category_id = ?, url = ?, notes = ?, color = ?, icon = ?, reminder_fired_for = '', cancelled_at = ?, updated_at = ? WHERE id = ?`,
		sub.Name, sub.Amount, sub.Currency, sub.Cycle, sub.IntervalCount, sub.CustomDays, sub.NextBillingDate, sub.StartDate, sub.EndDate, sub.CancelByDate,
		sub.ReminderDays, boolInt(sub.AutoRenew), boolInt(sub.AutoPost), boolInt(sub.NotifyBeforeEnd), sub.Status, nullID(sub.WalletID), nullID(sub.CategoryID),
		sub.URL, sub.Notes, sub.Color, sub.Icon, cancelledAt, nowRFC(), in.ID); err != nil {
		return Subscription{}, err
	}
	if existing.Amount != sub.Amount || existing.Currency != sub.Currency || existing.Cycle != sub.Cycle || existing.IntervalCount != sub.IntervalCount || existing.CustomDays != sub.CustomDays {
		msg := fmt.Sprintf("Plan changed: %s %s (%s) to %s %s (%s)", trimNumber(existing.Amount), existing.Currency, subCycleLabel(existing.Cycle, existing.IntervalCount, existing.CustomDays), trimNumber(sub.Amount), sub.Currency, subCycleLabel(sub.Cycle, sub.IntervalCount, sub.CustomDays))
		_ = s.logSubscriptionHistory(in.ID, in.ID, "price_change", existing.Amount, sub.Amount, existing.Cycle, sub.Cycle, msg)
	}
	if existing.Status != sub.Status {
		_ = s.logSubscriptionHistory(in.ID, in.ID, "status", existing.Amount, sub.Amount, existing.Cycle, sub.Cycle, fmt.Sprintf("Status changed from %s to %s", existing.Status, sub.Status))
	}
	return s.GetSubscription(in.ID)
}

func subCycleLabel(cycle string, interval, customDays int) string {
	if interval <= 0 {
		interval = 1
	}
	switch cycle {
	case "custom":
		return fmt.Sprintf("every %d days", customDays*interval)
	default:
		if interval == 1 {
			return cycle
		}
		return fmt.Sprintf("%s x%d", cycle, interval)
	}
}

// DeleteSubscription removes a subscription and its history. Transactions
// already posted from charges stay in the ledger.
func (s *Service) DeleteSubscription(id int64) error {
	if _, err := s.GetSubscription(id); err != nil {
		return err
	}
	_, err := s.db.DB().Exec(`DELETE FROM finance_subscriptions WHERE id = ?`, id)
	return err
}

// SetSubscriptionStatus pauses, resumes, cancels or ends a subscription.
func (s *Service) SetSubscriptionStatus(id int64, status, reason string) (Subscription, error) {
	existing, err := s.GetSubscription(id)
	if err != nil {
		return Subscription{}, err
	}
	status = strings.ToLower(strings.TrimSpace(status))
	if status != "active" && status != "paused" && status != "cancelled" && status != "ended" {
		return Subscription{}, errors.New("status must be active, paused, cancelled or ended")
	}
	if existing.Status == status {
		return existing, nil
	}
	cancelledAt := existing.CancelledAt
	if status == "cancelled" {
		cancelledAt = nowRFC()
	} else {
		cancelledAt = ""
	}
	msg := fmt.Sprintf("Status changed from %s to %s", existing.Status, status)
	if r := strings.TrimSpace(reason); r != "" {
		msg += ": " + r
	}
	if _, err := s.db.DB().Exec(`UPDATE finance_subscriptions SET status = ?, cancelled_at = ?, reminder_fired_for = '', updated_at = ? WHERE id = ?`, status, cancelledAt, nowRFC(), id); err != nil {
		return Subscription{}, err
	}
	_ = s.logSubscriptionHistory(id, id, "status", existing.Amount, existing.Amount, existing.Cycle, existing.Cycle, msg)
	return s.GetSubscription(id)
}

// CancelSubscription marks a subscription cancelled so it never charges again
// and its cancellation reminders stop.
func (s *Service) CancelSubscription(id int64, reason string) (Subscription, error) {
	sub, err := s.SetSubscriptionStatus(id, "cancelled", reason)
	if err != nil {
		return Subscription{}, err
	}
	return sub, nil
}

// ListSubscriptionHistory returns price/cycle/status history newest first.
func (s *Service) ListSubscriptionHistory(subscriptionID int64, limit int) ([]SubscriptionHistory, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	where := "1=1"
	args := []any{}
	if subscriptionID > 0 {
		where = "subscription_id = ?"
		args = append(args, subscriptionID)
	}
	rows, err := s.db.DB().Query(`SELECT id, subscription_id, kind, old_amount, new_amount, old_cycle, new_cycle, message, created_at FROM finance_subscription_history WHERE `+where+` ORDER BY id DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SubscriptionHistory{}
	for rows.Next() {
		var h SubscriptionHistory
		if err := rows.Scan(&h.ID, &h.SubscriptionID, &h.Kind, &h.OldAmount, &h.NewAmount, &h.OldCycle, &h.NewCycle, &h.Message, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// SubscriptionSummary totals active plans in the base currency.
func (s *Service) SubscriptionSummary() (SubscriptionSummary, error) {
	list, err := s.ListSubscriptions(SubscriptionFilter{})
	if err != nil {
		return SubscriptionSummary{}, err
	}
	res, err := s.newRateResolver()
	if err != nil {
		return SubscriptionSummary{}, err
	}
	out := SubscriptionSummary{BaseCurrency: res.base}
	today := todayLocal(s.now())
	for i := range list {
		sub := list[i]
		switch sub.Status {
		case "active":
			out.ActiveCount++
			out.MonthlyBase += sub.MonthlyBase
			out.YearlyBase += sub.YearlyBase
			if out.NextRenewal == nil || sub.NextBillingDate < out.NextRenewal.NextBillingDate {
				copy := sub
				out.NextRenewal = &copy
			}
			if sub.NotifyBeforeEnd && sub.CancelDeadline != "" && sub.CancelDeadline >= today && daysBetween(today, sub.CancelDeadline) <= 7 {
				out.CancelDueSoon++
			}
		case "paused":
			out.PausedCount++
		case "cancelled":
			out.CancelledCount++
		case "ended":
			out.EndedCount++
		}
	}
	out.MonthlyBase = res.round(res.base, out.MonthlyBase)
	out.YearlyBase = res.round(res.base, out.YearlyBase)
	return out, nil
}

func advanceSubscriptionDate(date, cycle string, interval, customDays int) string {
	t, err := parseDay(date)
	if err != nil {
		return date
	}
	if interval <= 0 {
		interval = 1
	}
	switch cycle {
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

func (s *Service) subscriptionChargeTx(sub subscriptionRow, chargeDate string, automatic bool) (Transaction, string, string, error) {
	res, err := s.newRateResolver()
	if err != nil {
		return Transaction{}, "", "", err
	}
	var wallet Wallet
	if sub.WalletID > 0 {
		wallet, err = s.GetWallet(sub.WalletID)
	} else {
		wallet, err = s.defaultWalletRow()
		if err != nil {
			wallet, err = s.autoCreateDefaultWallet(res)
		}
	}
	if err != nil {
		return Transaction{}, "", "", err
	}
	amount := sub.Amount
	if sub.Currency != wallet.Currency {
		converted, _, _, _, ok := res.convert(sub.Amount, sub.Currency, wallet.Currency)
		if !ok {
			return Transaction{}, "", "", fmt.Errorf("no exchange rate from %s to %s for subscription %q", sub.Currency, wallet.Currency, sub.Name)
		}
		amount = converted
	}
	note := "Subscription charge"
	if automatic {
		note = "Subscription auto charge"
	}
	catID := sub.CategoryID
	if catID == 0 {
		// Default to the seeded Subscriptions category when available.
		if idx, ierr := s.loadCategoryIndex(true); ierr == nil {
			for id, c := range idx.byID {
				if strings.EqualFold(c.Name, "Subscriptions") && c.Kind == "expense" {
					catID = id
					break
				}
			}
		}
	}
	tx, err := s.CreateTransaction(TransactionInput{
		Kind: "expense", Date: chargeDate, Amount: amount, Currency: wallet.Currency, WalletID: wallet.ID,
		CategoryID: catID, Merchant: sub.Name, NotesMD: note,
	})
	if err != nil {
		return Transaction{}, "", "", err
	}
	next := advanceSubscriptionDate(sub.NextBillingDate, sub.Cycle, sub.IntervalCount, sub.CustomDays)
	status := sub.Status
	if sub.EndDate != "" && next > sub.EndDate {
		next = sub.EndDate
		status = "ended"
	}
	if _, err := s.db.DB().Exec(`UPDATE finance_subscriptions SET next_billing_date = ?, status = ?, reminder_fired_for = '', updated_at = ? WHERE id = ?`, next, status, nowRFC(), sub.ID); err != nil {
		_ = s.DeleteTransaction(tx.ID)
		return Transaction{}, "", "", err
	}
	_ = s.logSubscriptionHistory(sub.ID, sub.ID, "charged", sub.Amount, sub.Amount, sub.Cycle, sub.Cycle, fmt.Sprintf("Charged %s %s for %s", trimNumber(sub.Amount), sub.Currency, chargeDate))
	return tx, next, status, nil
}

// PostSubscriptionCharge manually logs the next charge and advances the cycle.
func (s *Service) PostSubscriptionCharge(id int64, date string) (SubscriptionChargeResult, error) {
	row, err := scanSubscriptionRow(s.db.DB().QueryRow(subSelect+` WHERE s.id = ?`, id))
	if err == sql.ErrNoRows {
		return SubscriptionChargeResult{}, errors.New("subscription not found")
	}
	if err != nil {
		return SubscriptionChargeResult{}, err
	}
	if row.Status != "active" {
		return SubscriptionChargeResult{}, errors.New("only active subscriptions can be charged")
	}
	chargeDate, err := normDate(date, "date", todayLocal(s.now()))
	if err != nil {
		return SubscriptionChargeResult{}, err
	}
	tx, _, _, err := s.subscriptionChargeTx(row, chargeDate, false)
	if err != nil {
		return SubscriptionChargeResult{}, err
	}
	sub, err := s.GetSubscription(id)
	if err != nil {
		return SubscriptionChargeResult{}, err
	}
	return SubscriptionChargeResult{Subscription: sub, Transaction: tx}, nil
}

// ProcessDueSubscriptionsAt auto-posts all active subscriptions with autoPost
// whose next billing date is due, advancing each cycle with a bounded catch-up.
func (s *Service) ProcessDueSubscriptionsAt(now time.Time) (int, error) {
	today := todayLocal(now)
	rows, err := s.db.DB().Query(subSelect+` WHERE s.status = 'active' AND s.auto_post = 1 AND s.next_billing_date <= ? ORDER BY s.next_billing_date, s.id`, today)
	if err != nil {
		return 0, err
	}
	var due []subscriptionRow
	for rows.Next() {
		row, err := scanSubscriptionRow(rows)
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
			if current.Status != "active" || current.NextBillingDate > today {
				break
			}
			if current.EndDate != "" && current.NextBillingDate > current.EndDate {
				_, _ = s.db.DB().Exec(`UPDATE finance_subscriptions SET status = 'ended', updated_at = ? WHERE id = ?`, nowRFC(), current.ID)
				break
			}
			tx, next, status, err := s.subscriptionChargeTx(current, current.NextBillingDate, true)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				break
			}
			posted++
			_ = tx
			current.NextBillingDate = next
			current.Status = status
			if status != "active" {
				break
			}
		}
	}
	return posted, firstErr
}

// CheckSubscriptionRemindersAt emits one cancellation/renewal warning per cycle
// when an active subscription reaches its cancel deadline.
func (s *Service) CheckSubscriptionRemindersAt(now time.Time) ([]Reminder, error) {
	today := todayLocal(now)
	rows, err := s.db.DB().Query(subSelect + ` WHERE s.status = 'active' AND s.notify_before_end = 1`)
	if err != nil {
		return nil, err
	}
	var list []subscriptionRow
	for rows.Next() {
		row, err := scanSubscriptionRow(rows)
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
		sub := row.Subscription
		deadline := subscriptionCancelDeadline(sub)
		if deadline == "" || today < deadline || today > sub.NextBillingDate {
			continue
		}
		key := sub.NextBillingDate + "|" + deadline
		if row.marker == key {
			continue
		}
		res, err := s.db.DB().Exec(`UPDATE finance_subscriptions SET reminder_fired_for = ? WHERE id = ? AND (reminder_fired_for <> ? OR reminder_fired_for IS NULL)`, key, sub.ID, key)
		if err != nil {
			return nil, err
		}
		affected, _ := res.RowsAffected()
		if affected == 0 {
			continue
		}
		msg := fmt.Sprintf("%s renews %s for %s %s. Cancel by %s.", sub.Name, sub.NextBillingDate, trimNumber(sub.Amount), sub.Currency, deadline)
		if sub.CancelByDate != "" {
			msg = fmt.Sprintf("%s ends/cancels by %s before renewal on %s (%s %s).", sub.Name, deadline, sub.NextBillingDate, trimNumber(sub.Amount), sub.Currency)
		}
		out = append(out, Reminder{Kind: "subscription_cancel", EntityID: sub.ID, Title: "Cancel " + sub.Name + " by " + deadline, Message: msg, DueDate: deadline})
	}
	return out, nil
}

var _ = time.Now
