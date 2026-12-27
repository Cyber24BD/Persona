package money

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const budgetSelect = `SELECT b.id, b.name, b.amount, b.currency, b.kind, COALESCE(b.category_id, 0), COALESCE(c.name, ''), COALESCE(c.color, ''), COALESCE(c.icon, ''),
	b.include_children, COALESCE(b.wallet_id, 0), COALESCE(w.name, ''), b.period, b.period_days, b.start_date, b.end_date,
	b.start_time, b.end_time, b.rollover, b.warning_pct, b.auto_show, b.color, b.icon, b.notes, b.enabled, b.created_at, b.updated_at
	FROM finance_budgets b
	LEFT JOIN finance_categories c ON c.id = b.category_id
	LEFT JOIN finance_wallets w ON w.id = b.wallet_id`

func scanBudget(sc rowScanner) (Budget, error) {
	var b Budget
	var include, rollover, autoShow, enabled int
	err := sc.Scan(&b.ID, &b.Name, &b.Amount, &b.Currency, &b.Kind, &b.CategoryID, &b.CategoryName, &b.CategoryColor, &b.CategoryIcon,
		&include, &b.WalletID, &b.WalletName, &b.Period, &b.PeriodDays, &b.StartDate, &b.EndDate,
		&b.StartTime, &b.EndTime, &rollover, &b.WarningPct, &autoShow, &b.Color, &b.Icon, &b.Notes, &enabled, &b.CreatedAt, &b.UpdatedAt)
	b.IncludeChildren = include != 0
	b.Rollover = rollover != 0
	b.AutoShow = autoShow != 0
	b.Enabled = enabled != 0
	return b, err
}

// GetBudget returns one budget definition.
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

// ListBudgets returns every budget definition, enabled first.
func (s *Service) ListBudgets() ([]Budget, error) {
	rows, err := s.db.DB().Query(budgetSelect + ` ORDER BY b.enabled DESC, b.start_date DESC, b.name COLLATE NOCASE, b.id`)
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

func (s *Service) normalizeBudgetInput(in BudgetInput, now time.Time, res *rateResolver, isCreate bool) (Budget, error) {
	var err error
	if in.Name, err = normName(in.Name, "budget name", maxName); err != nil {
		return Budget{}, err
	}
	if !finite(in.Amount) || in.Amount <= 0 {
		return Budget{}, errors.New("budget amount must be more than zero")
	}
	cur := strings.ToUpper(strings.TrimSpace(in.Currency))
	if cur == "" {
		cur = res.base
	}
	if !res.has(cur) {
		return Budget{}, fmt.Errorf("currency %s does not exist", cur)
	}
	amount := res.round(cur, in.Amount)
	if amount <= 0 {
		return Budget{}, errors.New("budget amount is too small for this currency")
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = "expense"
	}
	if kind != "expense" && kind != "income" {
		return Budget{}, errors.New("budget kind must be expense or income")
	}
	period := strings.ToLower(strings.TrimSpace(in.Period))
	if period == "" {
		period = "monthly"
	}
	switch period {
	case "once", "daily", "weekly", "monthly", "yearly", "custom":
	default:
		return Budget{}, errors.New("budget period must be once, daily, weekly, monthly, yearly or custom")
	}
	periodDays := in.PeriodDays
	if period == "custom" {
		if periodDays < 1 || periodDays > 366 {
			return Budget{}, errors.New("custom period days must be between 1 and 366")
		}
	} else if periodDays < 0 {
		periodDays = 0
	}
	startDate, err := normDate(in.StartDate, "start date", todayLocal(now))
	if err != nil {
		return Budget{}, err
	}
	endDate, err := normOptionalDate(in.EndDate, "end date")
	if err != nil {
		return Budget{}, err
	}
	if period == "once" && endDate == "" {
		endDate = startDate
	}
	if endDate != "" && endDate < startDate {
		return Budget{}, errors.New("end date must be on or after start date")
	}
	startTime, err := normOptionalTime(in.StartTime, "start time")
	if err != nil {
		return Budget{}, err
	}
	endTime, err := normOptionalTime(in.EndTime, "end time")
	if err != nil {
		return Budget{}, err
	}
	if startTime != "" && endTime != "" && startTime == endTime {
		return Budget{}, errors.New("start time and end time cannot be the same")
	}
	warning := in.WarningPct
	if warning == 0 {
		warning = 80
	}
	if warning < 1 || warning > 100 {
		return Budget{}, errors.New("warning percent must be between 1 and 100")
	}
	catID := positiveID(in.CategoryID)
	if catID > 0 {
		cat, err := s.getCategoryRow(catID)
		if err != nil {
			return Budget{}, err
		}
		if !kindCompatible(cat.Kind, kind) && cat.Kind != "both" {
			return Budget{}, fmt.Errorf("category %q is for %s, not %s", cat.Name, cat.Kind, kind)
		}
	}
	walletID := positiveID(in.WalletID)
	if walletID > 0 {
		if _, err := s.GetWallet(walletID); err != nil {
			return Budget{}, err
		}
	}
	notes, err := normText(in.Notes, maxNotes, "notes")
	if err != nil {
		return Budget{}, err
	}
	icon, err := normText(in.Icon, 40, "budget icon")
	if err != nil {
		return Budget{}, err
	}
	color := cleanColor(in.Color, "#4f46e5")
	enabled := in.Enabled
	if isCreate {
		enabled = true
	}
	return Budget{
		Name: in.Name, Amount: amount, Currency: cur, Kind: kind, CategoryID: catID, IncludeChildren: in.IncludeChildren,
		WalletID: walletID, Period: period, PeriodDays: periodDays, StartDate: startDate, EndDate: endDate,
		StartTime: startTime, EndTime: endTime, Rollover: in.Rollover, WarningPct: warning, AutoShow: in.AutoShow,
		Color: color, Icon: icon, Notes: notes, Enabled: enabled,
	}, nil
}

// CreateBudget adds a flexible budget or one-off event envelope.
func (s *Service) CreateBudget(in BudgetInput) (Budget, error) {
	in.ID = 0
	res, err := s.newRateResolver()
	if err != nil {
		return Budget{}, err
	}
	b, err := s.normalizeBudgetInput(in, s.now(), res, true)
	if err != nil {
		return Budget{}, err
	}
	now := nowRFC()
	exec, err := s.db.DB().Exec(`INSERT INTO finance_budgets(name, amount, currency, kind, category_id, include_children, wallet_id, period, period_days, start_date, end_date, start_time, end_time, rollover, warning_pct, auto_show, color, icon, notes, enabled, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		b.Name, b.Amount, b.Currency, b.Kind, nullID(b.CategoryID), boolInt(b.IncludeChildren), nullID(b.WalletID), b.Period, b.PeriodDays,
		b.StartDate, b.EndDate, b.StartTime, b.EndTime, boolInt(b.Rollover), b.WarningPct, boolInt(b.AutoShow), b.Color, b.Icon, b.Notes, boolInt(b.Enabled), now, now)
	if err != nil {
		return Budget{}, err
	}
	id, err := exec.LastInsertId()
	if err != nil {
		return Budget{}, err
	}
	return s.GetBudget(id)
}

// UpdateBudget edits a budget. Editing resets its device-local alert markers so
// the next threshold or display window can notify again.
func (s *Service) UpdateBudget(in BudgetInput) (Budget, error) {
	if in.ID <= 0 {
		return Budget{}, errors.New("budget id is required")
	}
	if _, err := s.GetBudget(in.ID); err != nil {
		return Budget{}, err
	}
	res, err := s.newRateResolver()
	if err != nil {
		return Budget{}, err
	}
	b, err := s.normalizeBudgetInput(in, s.now(), res, false)
	if err != nil {
		return Budget{}, err
	}
	if _, err := s.db.DB().Exec(`UPDATE finance_budgets SET name = ?, amount = ?, currency = ?, kind = ?, category_id = ?, include_children = ?, wallet_id = ?, period = ?, period_days = ?, start_date = ?, end_date = ?, start_time = ?, end_time = ?, rollover = ?, warning_pct = ?, auto_show = ?, color = ?, icon = ?, notes = ?, enabled = ?, show_fired_key = '', alert_fired_key = '', updated_at = ? WHERE id = ?`,
		b.Name, b.Amount, b.Currency, b.Kind, nullID(b.CategoryID), boolInt(b.IncludeChildren), nullID(b.WalletID), b.Period, b.PeriodDays,
		b.StartDate, b.EndDate, b.StartTime, b.EndTime, boolInt(b.Rollover), b.WarningPct, boolInt(b.AutoShow), b.Color, b.Icon, b.Notes, boolInt(b.Enabled), nowRFC(), in.ID); err != nil {
		return Budget{}, err
	}
	return s.GetBudget(in.ID)
}

// DeleteBudget removes a budget. Transactions and planned items stay and lose
// their explicit budget link.
func (s *Service) DeleteBudget(id int64) error {
	if _, err := s.GetBudget(id); err != nil {
		return err
	}
	_, err := s.db.DB().Exec(`DELETE FROM finance_budgets WHERE id = ?`, id)
	return err
}

// --- Window math ---

type budgetWindowInfo struct {
	Start     string
	End       string
	Index     int
	Scheduled bool
	Ended     bool
	ActiveNow bool
	Upcoming  bool
}

func parseDay(v string) (time.Time, error) {
	return time.Parse(dateLayout, v)
}

func formatDay(t time.Time) string { return t.Format(dateLayout) }

func daysBetween(from, to string) int {
	a, err1 := parseDay(from)
	b, err2 := parseDay(to)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(b.Sub(a).Hours() / 24)
}

func lastDayOfMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// addMonthsClamped adds calendar months while clamping the day to the target
// month's last day (Jan 31 + 1 month = Feb 28, not Mar 3).
func addMonthsClamped(anchor time.Time, months int) time.Time {
	total := int(anchor.Month()-1) + months
	year := anchor.Year() + total/12
	month := time.Month(total%12 + 1)
	if total < 0 && total%12 != 0 {
		year--
		month = time.Month(((total%12)+12)%12 + 1)
	}
	day := anchor.Day()
	if max := lastDayOfMonth(year, month); day > max {
		day = max
	}
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func budgetOccurrenceStart(anchor time.Time, period string, periodDays, index int) time.Time {
	switch period {
	case "daily":
		return anchor.AddDate(0, 0, index)
	case "weekly":
		return anchor.AddDate(0, 0, 7*index)
	case "monthly":
		return addMonthsClamped(anchor, index)
	case "yearly":
		return addMonthsClamped(anchor, 12*index)
	case "custom":
		return anchor.AddDate(0, 0, periodDays*index)
	default:
		return anchor
	}
}

func addMinutesClock(clock string, minutes int) string {
	t, err := time.Parse("15:04", clock)
	if err != nil {
		return clock
	}
	t = t.Add(time.Duration(minutes) * time.Minute)
	return t.Format("15:04")
}

func clockInRange(nowClock, start, end string) bool {
	if start == "" && end == "" {
		return true
	}
	if start == "" {
		return nowClock <= end
	}
	if end == "" {
		return nowClock >= start
	}
	if start <= end {
		return nowClock >= start && nowClock <= end
	}
	// Overnight window (for example 21:00 to 02:00).
	return nowClock >= start || nowClock <= end
}

func budgetWindowAt(b Budget, now time.Time) (budgetWindowInfo, error) {
	nowDate := todayLocal(now)
	nowClock := now.Format(timeLayout)
	anchor, err := parseDay(b.StartDate)
	if err != nil {
		return budgetWindowInfo{}, fmt.Errorf("budget %q has an invalid start date", b.Name)
	}
	info := budgetWindowInfo{}
	if b.Period == "once" {
		end := b.EndDate
		if end == "" {
			end = b.StartDate
		}
		info.Index = 0
		info.Start = b.StartDate
		info.End = end
	} else {
		target := nowDate
		endDate := b.EndDate
		if endDate != "" && target > endDate {
			target = endDate
			info.Ended = true
		}
		found := false
		for idx := 0; idx < 30001; idx++ {
			start := formatDay(budgetOccurrenceStart(anchor, b.Period, b.PeriodDays, idx))
			next := formatDay(budgetOccurrenceStart(anchor, b.Period, b.PeriodDays, idx+1))
			nextDay, _ := parseDay(next)
			windowEnd := formatDay(nextDay.AddDate(0, 0, -1))
			if endDate != "" && windowEnd > endDate {
				windowEnd = endDate
			}
			info.Index = idx
			info.Start = start
			info.End = windowEnd
			if target < start {
				info.Scheduled = true
				found = true
				break
			}
			if target <= windowEnd {
				found = true
				break
			}
			if endDate != "" && start >= endDate {
				found = true
				info.Ended = true
				break
			}
		}
		if !found {
			return budgetWindowInfo{}, fmt.Errorf("budget %q window could not be resolved", b.Name)
		}
	}
	if b.EndDate != "" && nowDate > b.EndDate {
		info.Ended = true
	}
	if b.Period == "once" && nowDate > info.End {
		info.Ended = true
	}
	dateMatches := nowDate >= info.Start && nowDate <= info.End && !info.Scheduled
	info.ActiveNow = dateMatches && clockInRange(nowClock, b.StartTime, b.EndTime)
	startDay, _ := parseDay(info.Start)
	if nowDate < info.Start {
		info.Upcoming = true
	} else if nowDate == info.Start && b.StartTime != "" && nowClock < b.StartTime && info.ActiveNow == false {
		info.Upcoming = true
	} else if nowDate < formatDay(startDay) {
		info.Upcoming = true
	}
	if dateMatches && !info.ActiveNow && b.StartTime != "" && nowClock < b.StartTime {
		info.Upcoming = true
	}
	return info, nil
}

func (s *Service) budgetWindowSpend(b Budget, start, end string, idx *categoryIndex, res *rateResolver) (float64, int, error) {
	// Base -> budget currency conversion (all stored base snapshots are in base).
	baseToBudget := 1.0
	if b.Currency != res.base {
		rate, _, _, ok := res.find(res.base, b.Currency)
		if !ok {
			return 0, 0, fmt.Errorf("no exchange rate from %s to %s for budget %q", res.base, b.Currency, b.Name)
		}
		baseToBudget = rate
	}
	where := []string{"t.kind = ?", "t.date >= ?", "t.date <= ?"}
	args := []any{b.Currency, baseToBudget, b.Kind, start, end, b.ID}
	// The placeholder order follows the SQL text: currency, baseToBudget, kind, start, end, id.
	fallback := []string{"t.budget_id IS NULL"}
	if b.WalletID > 0 {
		fallback = append(fallback, "t.wallet_id = ?")
		args = append(args, b.WalletID)
	}
	if b.CategoryID > 0 {
		ids := []int64{b.CategoryID}
		if b.IncludeChildren && idx != nil {
			ids = idx.descendants(b.CategoryID, true)
			if len(ids) == 0 {
				ids = []int64{b.CategoryID}
			}
		}
		fallback = append(fallback, "t.category_id IN ("+placeholders(len(ids))+")")
		for _, id := range ids {
			args = append(args, id)
		}
	}
	whereSQL := strings.Join(where, " AND ") + " AND (t.budget_id = ? OR (" + strings.Join(fallback, " AND ") + "))"
	query := `SELECT COALESCE(SUM(CASE WHEN t.currency = ? THEN t.amount ELSE t.base_amount * ? END), 0), COUNT(*) FROM finance_transactions t WHERE ` + whereSQL
	var total float64
	var count int
	if err := s.db.DB().QueryRow(query, args...).Scan(&total, &count); err != nil {
		return 0, 0, err
	}
	return res.round(b.Currency, total), count, nil
}

func (s *Service) budgetStatusFor(b Budget, now time.Time, idx *categoryIndex, res *rateResolver) (BudgetStatus, error) {
	st := BudgetStatus{Budget: b, Status: "active"}
	win, err := budgetWindowAt(b, now)
	if err != nil {
		return st, err
	}
	st.WindowStart, st.WindowEnd = win.Start, win.End
	st.WindowStartTime, st.WindowEndTime = b.StartTime, b.EndTime
	st.ActiveNow, st.Upcoming, st.Ended = win.ActiveNow, win.Upcoming, win.Ended
	spent, count, err := s.budgetWindowSpend(b, win.Start, win.End, idx, res)
	if err != nil {
		return st, err
	}
	rollover := 0.0
	if b.Rollover && b.Kind == "expense" && b.Period != "once" && win.Index > 0 {
		carry := 0.0
		anchor, _ := parseDay(b.StartDate)
		for j := win.Index - 1; j >= 0 && win.Index-1-j < 24; j-- {
			start := formatDay(budgetOccurrenceStart(anchor, b.Period, b.PeriodDays, j))
			next := formatDay(budgetOccurrenceStart(anchor, b.Period, b.PeriodDays, j+1))
			nextDay, _ := parseDay(next)
			end := formatDay(nextDay.AddDate(0, 0, -1))
			if b.EndDate != "" && end > b.EndDate {
				end = b.EndDate
			}
			prevSpent, _, err := s.budgetWindowSpend(b, start, end, idx, res)
			if err != nil {
				return st, err
			}
			carry = b.Amount + carry - prevSpent
			if carry < 0 {
				carry = 0
			}
			carry = res.round(b.Currency, carry)
		}
		rollover = carry
	}
	effective := res.round(b.Currency, b.Amount+rollover)
	if effective < 0 {
		effective = 0
	}
	st.EffectiveAmount = effective
	st.RolloverAmount = rollover
	st.Spent = spent
	st.Remaining = res.round(b.Currency, effective-spent)
	st.TransactionCount = count
	if effective > 0 {
		st.Percent = roundTo(spent/effective*100, 2)
	}
	st.Over = b.Kind == "expense" && spent > effective
	if win.End >= todayLocal(now) {
		st.DaysLeft = daysBetween(todayLocal(now), win.End)
	}
	switch {
	case !b.Enabled:
		st.Status = "disabled"
	case win.Scheduled:
		st.Status = "scheduled"
	case b.Kind == "income":
		if spent >= effective {
			st.Status = "reached"
		} else if st.Percent >= float64(b.WarningPct) {
			st.Status = "ahead"
		} else if st.Ended {
			st.Status = "ended"
		} else {
			st.Status = "active"
		}
	case st.Over:
		st.Status = "over"
	case st.Percent >= float64(b.WarningPct):
		st.Status = "warning"
	case st.Ended:
		st.Status = "ended"
	default:
		st.Status = "active"
	}
	return st, nil
}

// GetBudgetStatus computes one budget's current window, spend, rollover and
// over/under state as of now.
func (s *Service) GetBudgetStatus(id int64) (BudgetStatus, error) {
	return s.GetBudgetStatusAt(id, s.now())
}

// GetBudgetStatusAt is the deterministic variant used by tests.
func (s *Service) GetBudgetStatusAt(id int64, now time.Time) (BudgetStatus, error) {
	b, err := s.GetBudget(id)
	if err != nil {
		return BudgetStatus{}, err
	}
	idx, err := s.loadCategoryIndex(true)
	if err != nil {
		return BudgetStatus{}, err
	}
	res, err := s.newRateResolver()
	if err != nil {
		return BudgetStatus{}, err
	}
	return s.budgetStatusFor(b, now, idx, res)
}

// BudgetStatuses returns live status for every enabled budget.
func (s *Service) BudgetStatuses() ([]BudgetStatus, error) {
	return s.BudgetStatusesAt(s.now())
}

// BudgetStatusesAt computes all enabled budgets as of a supplied time.
func (s *Service) BudgetStatusesAt(now time.Time) ([]BudgetStatus, error) {
	budgets, err := s.ListBudgets()
	if err != nil {
		return nil, err
	}
	idx, err := s.loadCategoryIndex(true)
	if err != nil {
		return nil, err
	}
	res, err := s.newRateResolver()
	if err != nil {
		return nil, err
	}
	out := []BudgetStatus{}
	for _, b := range budgets {
		if !b.Enabled {
			continue
		}
		st, err := s.budgetStatusFor(b, now, idx, res)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	// Active and upcoming envelopes first, then most urgent, then by name.
	statusRank := func(st BudgetStatus) int {
		switch {
		case st.ActiveNow && (st.Status == "over" || st.Over):
			return 0
		case st.ActiveNow:
			return 1
		case st.Upcoming:
			return 2
		case st.Status == "over":
			return 3
		case st.Status == "warning":
			return 4
		case st.Ended:
			return 6
		default:
			return 5
		}
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && statusRank(out[j]) < statusRank(out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

// QuickLogBudgetSpend records an actual income/expense against an envelope in
// one step. It accepts over-budget amounts and flags the budget over; amounts
// below the budget simply leave a positive remaining balance. The amount is
// entered in the budget currency and converted into the wallet currency when
// the two differ.
func (s *Service) QuickLogBudgetSpend(budgetID int64, amount float64, walletID int64, merchant, notes, date string) (BudgetSpendResult, error) {
	b, err := s.GetBudget(budgetID)
	if err != nil {
		return BudgetSpendResult{}, err
	}
	if !finite(amount) || amount <= 0 {
		return BudgetSpendResult{}, errors.New("amount must be more than zero")
	}
	res, err := s.newRateResolver()
	if err != nil {
		return BudgetSpendResult{}, err
	}
	var wallet Wallet
	switch {
	case walletID > 0:
		wallet, err = s.GetWallet(walletID)
	case b.WalletID > 0:
		wallet, err = s.GetWallet(b.WalletID)
	default:
		wallet, err = s.defaultWalletRow()
		if err != nil {
			wallet, err = s.autoCreateDefaultWallet(res)
		}
	}
	if err != nil {
		return BudgetSpendResult{}, err
	}
	txAmount := amount
	if b.Currency != wallet.Currency {
		converted, _, _, _, ok := res.convert(amount, b.Currency, wallet.Currency)
		if !ok {
			return BudgetSpendResult{}, fmt.Errorf("no exchange rate from %s to %s", b.Currency, wallet.Currency)
		}
		txAmount = converted
	}
	merchant = strings.TrimSpace(merchant)
	if merchant == "" {
		merchant = b.Name
	}
	date, err = normDate(date, "date", todayLocal(s.now()))
	if err != nil {
		return BudgetSpendResult{}, err
	}
	tx, err := s.CreateTransaction(TransactionInput{
		Kind: b.Kind, Date: date, Amount: txAmount, Currency: wallet.Currency, WalletID: wallet.ID,
		CategoryID: b.CategoryID, BudgetID: b.ID, Merchant: merchant, NotesMD: notes,
	})
	if err != nil {
		return BudgetSpendResult{}, err
	}
	st, err := s.GetBudgetStatus(b.ID)
	if err != nil {
		return BudgetSpendResult{}, err
	}
	return BudgetSpendResult{Transaction: tx, Budget: st}, nil
}

// CheckBudgetRemindersAt fires a once-per-window reminder when an auto-show
// budget is currently inside its display window (for example Dinner at night).
func (s *Service) CheckBudgetRemindersAt(now time.Time) ([]Reminder, error) {
	budgets, err := s.ListBudgets()
	if err != nil {
		return nil, err
	}
	out := []Reminder{}
	nowDate := todayLocal(now)
	for _, b := range budgets {
		if !b.Enabled || !b.AutoShow || b.StartTime == "" {
			continue
		}
		win, err := budgetWindowAt(b, now)
		if err != nil {
			continue
		}
		if !win.ActiveNow || nowDate < win.Start || nowDate > win.End {
			continue
		}
		key := win.Start + "|" + b.StartTime
		var n int
		if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM finance_budgets WHERE id = ? AND show_fired_key = ?`, b.ID, key).Scan(&n); err != nil {
			return nil, err
		}
		if n > 0 {
			continue
		}
		res, err := s.db.DB().Exec(`UPDATE finance_budgets SET show_fired_key = ? WHERE id = ? AND show_fired_key <> ?`, key, b.ID, key)
		if err != nil {
			return nil, err
		}
		affected, _ := res.RowsAffected()
		if affected == 0 {
			continue
		}
		msg := fmt.Sprintf("%s is active now: %s %s budget", b.Name, trimNumber(b.Amount), b.Currency)
		if b.WalletName != "" {
			msg += " on " + b.WalletName
		}
		out = append(out, Reminder{Kind: "budget_active", EntityID: b.ID, Title: b.Name, Message: msg, DueDate: nowDate, DueTime: b.StartTime})
	}
	return out, nil
}

func trimNumber(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	if s == "" || s == "-" {
		return "0"
	}
	return s
}
