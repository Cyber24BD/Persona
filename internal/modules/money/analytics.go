package money

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

func monthBounds(now time.Time) (string, string) {
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	last := first.AddDate(0, 1, -1)
	return first.Format(dateLayout), last.Format(dateLayout)
}

func dateRangeDays(from, to string) []string {
	start, err1 := parseDay(from)
	end, err2 := parseDay(to)
	if err1 != nil || err2 != nil || end.Before(start) {
		return nil
	}
	out := make([]string, 0, int(end.Sub(start).Hours()/24)+1)
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		out = append(out, formatDay(d))
	}
	return out
}

func isoWeekStart(date string) string {
	d, err := parseDay(date)
	if err != nil {
		return date
	}
	weekday := int(d.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	return formatDay(d.AddDate(0, 0, -(weekday - 1)))
}

func shortDateLabel(date string) string {
	d, err := parseDay(date)
	if err != nil {
		return date
	}
	return d.Format("Jan 2")
}

func bucketKeyFor(date, granularity string) string {
	switch granularity {
	case "week":
		return isoWeekStart(date)
	case "month":
		if len(date) >= 7 {
			return date[:7]
		}
		return date
	default:
		return date
	}
}

func bucketLabel(key, granularity string) string {
	switch granularity {
	case "week":
		return "Week of " + shortDateLabel(key)
	case "month":
		t, err := time.Parse("2006-01", key)
		if err == nil {
			return t.Format("Jan 2006")
		}
		return key
	default:
		return shortDateLabel(key)
	}
}

func moneyBrief(v float64, currency string) string {
	return trimNumber(v) + " " + currency
}

func (s *Service) rangeKindTotals(from, to string, kind string) (income, expense float64, err error) {
	q := `SELECT kind, COALESCE(SUM(base_amount), 0) FROM finance_transactions WHERE date >= ? AND date <= ?`
	args := []any{from, to}
	if kind == "income" || kind == "expense" {
		q += ` AND kind = ?`
		args = append(args, kind)
	}
	q += ` GROUP BY kind`
	rows, err := s.db.DB().Query(q, args...)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var sum float64
		if err := rows.Scan(&k, &sum); err != nil {
			return 0, 0, err
		}
		if k == "income" {
			income = sum
		} else {
			expense = sum
		}
	}
	return income, expense, rows.Err()
}

func (s *Service) dailyTotals(from, to string) (map[string]DailyPoint, error) {
	out := map[string]DailyPoint{}
	rows, err := s.db.DB().Query(`SELECT date, kind, COALESCE(SUM(base_amount), 0) FROM finance_transactions WHERE date >= ? AND date <= ? GROUP BY date, kind`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var date, kind string
		var sum float64
		if err := rows.Scan(&date, &kind, &sum); err != nil {
			return nil, err
		}
		p := out[date]
		p.Date = date
		if kind == "income" {
			p.Income = sum
		} else {
			p.Expense = sum
		}
		p.Net = p.Income - p.Expense
		out[date] = p
	}
	return out, rows.Err()
}

// OverviewAt builds the Money home dashboard as of a supplied time.
func (s *Service) OverviewAt(now time.Time) (Overview, error) {
	res, err := s.newRateResolver()
	if err != nil {
		return Overview{}, err
	}
	out := Overview{BaseCurrency: res.base, Wallets: []Wallet{}, ActiveBudgets: []BudgetStatus{}, UpcomingSubscriptions: []Subscription{}, RecentTransactions: []Transaction{}, TopCategories: []CategoryAmount{}, Daily: []DailyPoint{}}
	wallets, err := s.ListWallets(false)
	if err != nil {
		return out, err
	}
	out.Wallets = wallets
	out.WalletCount = len(wallets)
	for _, w := range wallets {
		if w.IncludeInTotal {
			out.NetWorth += w.BalanceBase
		}
	}
	out.NetWorth = res.round(res.base, out.NetWorth)
	settings, err := s.GetSettings()
	if err != nil {
		return out, err
	}
	out.LastRateSyncAt = settings.LastRateSyncAt

	today := todayLocal(now)
	monthStart, monthEnd := monthBounds(now)
	out.MonthIncome, out.MonthExpense, err = s.rangeKindTotals(monthStart, monthEnd, "")
	if err != nil {
		return out, err
	}
	out.MonthIncome = res.round(res.base, out.MonthIncome)
	out.MonthExpense = res.round(res.base, out.MonthExpense)
	out.MonthNet = res.round(res.base, out.MonthIncome-out.MonthExpense)
	out.TodayIncome, out.TodayExpense, err = s.rangeKindTotals(today, today, "")
	if err != nil {
		return out, err
	}
	out.TodayIncome = res.round(res.base, out.TodayIncome)
	out.TodayExpense = res.round(res.base, out.TodayExpense)

	if budgets, err := s.BudgetStatusesAt(now); err == nil {
		for _, b := range budgets {
			if b.Status == "over" || b.Status == "warning" || b.Status == "reached" {
				out.BudgetAlertCount++
			}
			if b.Status == "over" {
				out.OverBudgetCount++
			}
			if b.AutoShow && (b.ActiveNow || (b.Upcoming && daysBetween(today, b.WindowStart) <= 1)) {
				if len(out.ActiveBudgets) < 8 {
					out.ActiveBudgets = append(out.ActiveBudgets, b)
				}
			}
		}
	}
	subs, err := s.ListSubscriptions(SubscriptionFilter{})
	if err != nil {
		return out, err
	}
	for _, sub := range subs {
		if sub.Status != "active" {
			continue
		}
		out.SubscriptionMonthly += sub.MonthlyBase
		if sub.DaysUntilRenewal >= 0 && len(out.UpcomingSubscriptions) < 5 {
			out.UpcomingSubscriptions = append(out.UpcomingSubscriptions, sub)
		}
	}
	out.SubscriptionMonthly = res.round(res.base, out.SubscriptionMonthly)

	page, err := s.ListTransactions(TransactionFilter{Limit: 6})
	if err != nil {
		return out, err
	}
	out.RecentTransactions = page.Items
	out.TransactionCount = page.Total

	// 30-day daily series.
	start30, _ := parseDay(today)
	daily, err := s.dailyTotals(formatDay(start30.AddDate(0, 0, -29)), today)
	if err != nil {
		return out, err
	}
	for i := 29; i >= 0; i-- {
		date := formatDay(start30.AddDate(0, 0, -i))
		p := daily[date]
		p.Date = date
		p.Income = res.round(res.base, p.Income)
		p.Expense = res.round(res.base, p.Expense)
		p.Net = res.round(res.base, p.Income-p.Expense)
		out.Daily = append(out.Daily, p)
	}

	if cats, err := s.categorySpend(res, monthStart, monthEnd, "expense", 0, true, 0, 0, ""); err == nil {
		total := 0.0
		for _, c := range cats {
			total += c.Amount
		}
		for i, c := range cats {
			if i >= 6 {
				break
			}
			out.TopCategories = append(out.TopCategories, CategoryAmount{CategoryID: c.CategoryID, Name: c.Name, Color: c.Color, Amount: c.Amount, Count: c.Count, SharePct: c.SharePct})
		}
		_ = total
	}

	if plan, err := s.GetPlan(today, 7, res.base); err == nil {
		out.PlanNext7Expense = plan.ProjectedExpense
		out.PlanNext7Income = plan.ProjectedIncome
	}
	return out, nil
}

// Overview is the zero-argument Wails-friendly alias for OverviewAt(time.Now()).
func (s *Service) Overview() (Overview, error) { return s.OverviewAt(s.now()) }

// categorySpend builds the hierarchical category breakdown for one kind in a
// date range, returning amounts in base currency. categoryID selects a custom
// drill-down root; includeChildren expands its subtree. budgetID optionally
// restricts to transactions explicitly linked to one budget.
func (s *Service) categorySpend(res *rateResolver, from, to, kind string, walletID int64, includeChildren bool, categoryID, budgetID int64, _ string) ([]CategorySpend, error) {
	idx, err := s.loadCategoryIndex(true)
	if err != nil {
		return nil, err
	}
	where := []string{"t.date >= ?", "t.date <= ?"}
	args := []any{from, to}
	if kind == "income" || kind == "expense" {
		where = append(where, "t.kind = ?")
		args = append(args, kind)
	}
	if walletID > 0 {
		where = append(where, "t.wallet_id = ?")
		args = append(args, walletID)
	}
	if budgetID > 0 {
		where = append(where, "t.budget_id = ?")
		args = append(args, budgetID)
	}
	rows, err := s.db.DB().Query(`SELECT COALESCE(t.category_id, 0), COALESCE(SUM(t.base_amount), 0), COUNT(*) FROM finance_transactions t WHERE `+strings.Join(where, " AND ")+` GROUP BY t.category_id`, args...)
	if err != nil {
		return nil, err
	}
	type ownStat struct {
		amount float64
		count  int
	}
	own := map[int64]ownStat{}
	for rows.Next() {
		var id int64
		var amount float64
		var count int
		if err := rows.Scan(&id, &amount, &count); err != nil {
			_ = rows.Close()
			return nil, err
		}
		own[id] = ownStat{amount: amount, count: count}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	var build func(id int64, depth int, forced bool) CategorySpend
	build = func(id int64, depth int, forced bool) CategorySpend {
		node := CategorySpend{CategoryID: id, ParentID: 0, Depth: depth, Children: []CategorySpend{}}
		if c, ok := idx.byID[id]; ok {
			node.Name, node.Path, node.Color, node.Kind, node.ParentID = c.Name, c.Path, c.Color, c.Kind, c.ParentID
		} else if id == 0 {
			node.Name, node.Path, node.Color = "Uncategorized", "Uncategorized", "#94a3b8"
		} else {
			node.Name = "Deleted category"
		}
		st := own[id]
		node.OwnAmount = res.round(res.base, st.amount)
		node.Amount = node.OwnAmount
		node.Count = st.count
		if id != 0 && (forced || depth < 12) {
			for _, childID := range idx.children[id] {
				child := build(childID, depth+1, false)
				if child.Amount > 0 || forced {
					node.Children = append(node.Children, child)
					node.Amount = res.round(res.base, node.Amount+child.Amount)
					node.Count += child.Count
				}
			}
		}
		node.Average = 0
		if node.Count > 0 {
			node.Average = res.round(res.base, node.Amount/float64(node.Count))
		}
		node.HasChildren = len(node.Children) > 0
		return node
	}
	roots := []CategorySpend{}
	if categoryID > 0 {
		if _, ok := idx.byID[categoryID]; ok {
			root := build(categoryID, 0, true)
			// Expand the subtree only when requested; otherwise show the category
			// itself with its own transactions only.
			if !includeChildren {
				st := own[categoryID]
				root.OwnAmount = res.round(res.base, st.amount)
				root.Amount = root.OwnAmount
				root.Count = st.count
				root.Children = []CategorySpend{}
				root.HasChildren = false
			}
			root.Depth = 0
			root.ParentID = 0
			roots = append(roots, root)
		}
	} else {
		for _, id := range idx.children[0] {
			node := build(id, 0, false)
			if node.Amount > 0 {
				roots = append(roots, node)
			}
		}
		if st, ok := own[0]; ok && st.amount > 0 {
			uncat := build(0, 0, false)
			roots = append(roots, uncat)
		}
	}
	sortCategoryNodes(roots)
	// Share of the top-level total, propagated to children.
	total := 0.0
	for _, n := range roots {
		total += n.Amount
	}
	if total <= 0 {
		total = 1
	}
	var setShare func(n *CategorySpend)
	setShare = func(n *CategorySpend) {
		n.SharePct = n.Amount / total * 100
		for i := range n.Children {
			setShare(&n.Children[i])
		}
	}
	for i := range roots {
		setShare(&roots[i])
	}
	return roots, nil
}

func sortCategoryNodes(nodes []CategorySpend) {
	sort.SliceStable(nodes, func(i, j int) bool {
		if nodes[i].Amount != nodes[j].Amount {
			return nodes[i].Amount > nodes[j].Amount
		}
		return nodes[i].Name < nodes[j].Name
	})
	for i := range nodes {
		sortCategoryNodes(nodes[i].Children)
	}
}

func analysisDefaults(filter AnalysisFilter, now time.Time) (AnalysisFilter, error) {
	today := todayLocal(now)
	if filter.From == "" && filter.To == "" {
		start, _ := parseDay(today)
		filter.From = formatDay(start.AddDate(0, 0, -29))
		filter.To = today
	} else {
		var err error
		filter.From, err = normOptionalDate(filter.From, "from date")
		if err != nil {
			return filter, err
		}
		filter.To, err = normOptionalDate(filter.To, "to date")
		if err != nil {
			return filter, err
		}
		if filter.From == "" {
			filter.From = today
		}
		if filter.To == "" {
			filter.To = today
		}
	}
	if filter.From > filter.To {
		return filter, errors.New("from date must be on or before to date")
	}
	rangeDays := daysBetween(filter.From, filter.To) + 1
	if rangeDays > 3660 {
		return filter, errors.New("analysis range is limited to 10 years (3660 days)")
	}
	filter.Granularity = strings.ToLower(strings.TrimSpace(filter.Granularity))
	if filter.Granularity == "" {
		switch {
		case rangeDays <= 62:
			filter.Granularity = "day"
		case rangeDays <= 366:
			filter.Granularity = "week"
		default:
			filter.Granularity = "month"
		}
	}
	switch filter.Granularity {
	case "day", "week", "month":
	default:
		return filter, errors.New("granularity must be day, week or month")
	}
	filter.Kind = strings.ToLower(strings.TrimSpace(filter.Kind))
	if filter.Kind == "all" {
		filter.Kind = ""
	}
	if filter.Kind != "" && filter.Kind != "income" && filter.Kind != "expense" {
		return filter, errors.New("kind must be expense, income or empty")
	}
	filter.CategoryID = positiveID(filter.CategoryID)
	filter.WalletID = positiveID(filter.WalletID)
	filter.BudgetID = positiveID(filter.BudgetID)
	return filter, nil
}

// GetAnalysis returns cached deep analysis for the requested range/filter.
func (s *Service) GetAnalysis(filter AnalysisFilter) (Analysis, error) {
	now := s.now()
	norm, err := analysisDefaults(filter, now)
	if err != nil {
		return Analysis{}, err
	}
	keyBytes, _ := json.Marshal([]any{norm, todayLocal(now)})
	key := string(keyBytes)
	version := s.db.DataVersion()
	s.analysisMu.Lock()
	if s.analysisCache != nil && s.analysisVersion == version && s.analysisKey == key {
		cached := *s.analysisCache
		s.analysisMu.Unlock()
		return cached, nil
	}
	s.analysisMu.Unlock()
	result, err := s.analyze(norm, now)
	if err != nil {
		return Analysis{}, err
	}
	s.analysisMu.Lock()
	s.analysisCache = &result
	s.analysisVersion = version
	s.analysisKey = key
	s.analysisMu.Unlock()
	return result, nil
}

// AnalysisAt is the deterministic, uncached analysis variant used by tests.
func (s *Service) AnalysisAt(filter AnalysisFilter, now time.Time) (Analysis, error) {
	norm, err := analysisDefaults(filter, now)
	if err != nil {
		return Analysis{}, err
	}
	return s.analyze(norm, now)
}

func (s *Service) analyze(filter AnalysisFilter, now time.Time) (Analysis, error) {
	res, err := s.newRateResolver()
	if err != nil {
		return Analysis{}, err
	}
	display := strings.ToUpper(strings.TrimSpace(filter.Currency))
	if display == "" {
		display = res.base
	}
	if !res.has(display) {
		return Analysis{}, fmt.Errorf("currency %s does not exist", display)
	}
	baseToDisplay := 1.0
	if display != res.base {
		rate, _, _, ok := res.find(res.base, display)
		if !ok {
			return Analysis{}, fmt.Errorf("no exchange rate from %s to %s", res.base, display)
		}
		baseToDisplay = rate
	}
	toDisplay := func(base float64) float64 { return res.round(display, base*baseToDisplay) }

	out := Analysis{
		From: filter.From, To: filter.To, Granularity: filter.Granularity, Currency: display, BaseCurrency: res.base,
		Series: []AnalysisPoint{}, Categories: []CategorySpend{}, Merchants: []MerchantSpend{}, WalletFlows: []WalletFlow{},
		Weekdays: []WeekdaySpend{}, Heatmap: []HeatCell{}, Insights: []Insight{}, DailyAverageSeries: []float64{},
	}
	idx, err := s.loadCategoryIndex(true)
	if err != nil {
		return out, err
	}
	where := []string{"t.date >= ?", "t.date <= ?"}
	args := []any{filter.From, filter.To}
	if filter.Kind != "" {
		where = append(where, "t.kind = ?")
		args = append(args, filter.Kind)
	}
	if filter.WalletID > 0 {
		where = append(where, "t.wallet_id = ?")
		args = append(args, filter.WalletID)
	}
	if filter.BudgetID > 0 {
		where = append(where, "t.budget_id = ?")
		args = append(args, filter.BudgetID)
	}
	if filter.CategoryID > 0 {
		if filter.IncludeSubcategories {
			ids := idx.descendants(filter.CategoryID, true)
			if len(ids) == 0 {
				ids = []int64{filter.CategoryID}
			}
			where = append(where, "t.category_id IN ("+placeholders(len(ids))+")")
			for _, id := range ids {
				args = append(args, id)
			}
		} else {
			where = append(where, "t.category_id = ?")
			args = append(args, filter.CategoryID)
		}
	}
	whereSQL := strings.Join(where, " AND ")

	// Daily aggregates.
	rows, err := s.db.DB().Query(`SELECT t.date, t.kind, COALESCE(SUM(t.base_amount), 0), COUNT(*) FROM finance_transactions t WHERE `+whereSQL+` GROUP BY t.date, t.kind ORDER BY t.date`, args...)
	if err != nil {
		return out, err
	}
	type dayStat struct {
		income, expense float64
		incomeCount     int
		expenseCount    int
	}
	days := map[string]dayStat{}
	for rows.Next() {
		var date, kind string
		var sum float64
		var count int
		if err := rows.Scan(&date, &kind, &sum, &count); err != nil {
			_ = rows.Close()
			return out, err
		}
		st := days[date]
		if kind == "income" {
			st.income += sum
			st.incomeCount += count
			out.Income += sum
			out.TransactionCount += count
		} else {
			st.expense += sum
			st.expenseCount += count
			out.Expense += sum
			out.TransactionCount += count
			out.ExpenseCount += count
		}
		days[date] = st
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return out, err
	}
	_ = rows.Close()
	if filter.Kind == "income" {
		out.Expense = 0
		out.ExpenseCount = 0
	}
	out.Income = toDisplay(out.Income)
	out.Expense = toDisplay(out.Expense)
	out.Net = res.round(display, out.Income-out.Expense)
	if out.Income > 0 {
		out.SavingsRate = out.Net / out.Income * 100
	}
	if out.ExpenseCount > 0 {
		out.AverageExpense = out.Expense / float64(out.ExpenseCount)
	}
	rangeDays := daysBetween(filter.From, filter.To) + 1
	if rangeDays > 0 {
		out.AverageDailySpend = out.Expense / float64(rangeDays)
	}

	// Series by bucket.
	type bucket struct {
		income, expense float64
		count           int
		days            int
		key             string
	}
	buckets := map[string]*bucket{}
	dates := dateRangeDays(filter.From, filter.To)
	for _, date := range dates {
		k := bucketKeyFor(date, filter.Granularity)
		b, ok := buckets[k]
		if !ok {
			b = &bucket{key: k}
			buckets[k] = b
		}
		b.days++
		st := days[date]
		b.income += st.income
		b.expense += st.expense
		b.count += st.incomeCount + st.expenseCount
	}
	keys := make([]string, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	cumulative := 0.0
	for _, k := range keys {
		b := buckets[k]
		income := toDisplay(b.income)
		expense := toDisplay(b.expense)
		net := res.round(display, income-expense)
		cumulative = res.round(display, cumulative+net)
		out.Series = append(out.Series, AnalysisPoint{Key: k, Label: bucketLabel(k, filter.Granularity), Income: income, Expense: expense, Net: net, Cumulative: cumulative, Count: b.count})
		avg := 0.0
		if b.days > 0 {
			avg = expense / float64(b.days)
		}
		out.DailyAverageSeries = append(out.DailyAverageSeries, avg)
	}

	// Previous equal-length window for deltas.
	fromDay, _ := parseDay(filter.From)
	prevTo := formatDay(fromDay.AddDate(0, 0, -1))
	prevFrom := formatDay(fromDay.AddDate(0, 0, -rangeDays))
	prevInc, prevExp, err := s.rangeKindTotals(prevFrom, prevTo, filter.Kind)
	if err != nil {
		return out, err
	}
	out.PreviousIncome = toDisplay(prevInc)
	out.PreviousExpense = toDisplay(prevExp)
	out.IncomeChangePct = percentChange(out.Income, out.PreviousIncome)
	out.ExpenseChangePct = percentChange(out.Expense, out.PreviousExpense)

	// Categories (unfiltered by category: build the tree, then select root if needed).
	catRoot, err := s.categorySpend(res, filter.From, filter.To, filter.Kind, filter.WalletID, filter.IncludeSubcategories, filter.CategoryID, filter.BudgetID, display)
	if err != nil {
		return out, err
	}
	out.Categories = make([]CategorySpend, 0, len(catRoot))
	for _, n := range catRoot {
		out.Categories = append(out.Categories, scaleTree(n, baseToDisplay, display, res))
	}
	sortCategoryNodes(out.Categories)
	if len(out.Categories) > 0 {
		out.TopCategoryName = out.Categories[0].Name
		out.TopCategoryAmount = out.Categories[0].Amount
		if filter.CategoryID > 0 {
			copy := out.Categories[0]
			out.FilteredCategory = &copy
		}
	}

	// Top merchants.
	merchantWhere := []string{"t.date >= ?", "t.date <= ?", "TRIM(t.merchant) <> ''"}
	merchantArgs := []any{filter.From, filter.To}
	if filter.Kind != "" {
		merchantWhere = append(merchantWhere, "t.kind = ?")
		merchantArgs = append(merchantArgs, filter.Kind)
	}
	if filter.WalletID > 0 {
		merchantWhere = append(merchantWhere, "t.wallet_id = ?")
		merchantArgs = append(merchantArgs, filter.WalletID)
	}
	if filter.BudgetID > 0 {
		merchantWhere = append(merchantWhere, "t.budget_id = ?")
		merchantArgs = append(merchantArgs, filter.BudgetID)
	}
	if filter.CategoryID > 0 {
		if filter.IncludeSubcategories {
			ids := idx.descendants(filter.CategoryID, true)
			if len(ids) == 0 {
				ids = []int64{filter.CategoryID}
			}
			merchantWhere = append(merchantWhere, "t.category_id IN ("+placeholders(len(ids))+")")
			for _, id := range ids {
				merchantArgs = append(merchantArgs, id)
			}
		} else {
			merchantWhere = append(merchantWhere, "t.category_id = ?")
			merchantArgs = append(merchantArgs, filter.CategoryID)
		}
	}
	merchantRows, err := s.db.DB().Query(`SELECT TRIM(t.merchant), COALESCE(SUM(t.base_amount), 0), COUNT(*) FROM finance_transactions t WHERE `+strings.Join(merchantWhere, " AND ")+` GROUP BY TRIM(t.merchant) ORDER BY SUM(t.base_amount) DESC LIMIT 8`, merchantArgs...)
	if err != nil {
		return out, err
	}
	merchantTotal := 0.0
	for merchantRows.Next() {
		var name string
		var amount float64
		var count int
		if err := merchantRows.Scan(&name, &amount, &count); err != nil {
			_ = merchantRows.Close()
			return out, err
		}
		merchantTotal += amount
		out.Merchants = append(out.Merchants, MerchantSpend{Name: name, Amount: toDisplay(amount), Count: count})
	}
	if err := merchantRows.Err(); err != nil {
		_ = merchantRows.Close()
		return out, err
	}
	_ = merchantRows.Close()
	for i := range out.Merchants {
		out.Merchants[i].SharePct = 0
		if merchantTotal > 0 {
			out.Merchants[i].SharePct = out.Merchants[i].Amount / toDisplay(merchantTotal) * 100
		}
		if i == 0 {
			out.TopMerchantName = out.Merchants[i].Name
		}
	}

	// Wallet flows in the same window/filters.
	flowWhere := []string{"t.date >= ?", "t.date <= ?"}
	flowArgs := []any{filter.From, filter.To}
	if filter.Kind != "" {
		flowWhere = append(flowWhere, "t.kind = ?")
		flowArgs = append(flowArgs, filter.Kind)
	}
	if filter.CategoryID > 0 {
		if filter.IncludeSubcategories {
			ids := idx.descendants(filter.CategoryID, true)
			if len(ids) == 0 {
				ids = []int64{filter.CategoryID}
			}
			flowWhere = append(flowWhere, "t.category_id IN ("+placeholders(len(ids))+")")
			for _, id := range ids {
				flowArgs = append(flowArgs, id)
			}
		} else {
			flowWhere = append(flowWhere, "t.category_id = ?")
			flowArgs = append(flowArgs, filter.CategoryID)
		}
	}
	if filter.BudgetID > 0 {
		flowWhere = append(flowWhere, "t.budget_id = ?")
		flowArgs = append(flowArgs, filter.BudgetID)
	}
	flowRows, err := s.db.DB().Query(`SELECT t.wallet_id, t.kind, COALESCE(SUM(t.base_amount), 0), COUNT(*) FROM finance_transactions t WHERE `+strings.Join(flowWhere, " AND ")+` GROUP BY t.wallet_id, t.kind`, flowArgs...)
	if err != nil {
		return out, err
	}
	type flowStat struct {
		income, expense float64
		count           int
	}
	flowMap := map[int64]flowStat{}
	for flowRows.Next() {
		var id int64
		var kind string
		var amount float64
		var count int
		if err := flowRows.Scan(&id, &kind, &amount, &count); err != nil {
			_ = flowRows.Close()
			return out, err
		}
		st := flowMap[id]
		if kind == "income" {
			st.income += amount
		} else {
			st.expense += amount
		}
		st.count += count
		flowMap[id] = st
	}
	if err := flowRows.Err(); err != nil {
		_ = flowRows.Close()
		return out, err
	}
	_ = flowRows.Close()
	wallets, err := s.ListWallets(false)
	if err != nil {
		return out, err
	}
	for _, w := range wallets {
		if filter.WalletID > 0 && w.ID != filter.WalletID {
			continue
		}
		st := flowMap[w.ID]
		if st.income == 0 && st.expense == 0 && len(wallets) > 8 {
			continue
		}
		income := toDisplay(st.income)
		expense := toDisplay(st.expense)
		out.WalletFlows = append(out.WalletFlows, WalletFlow{WalletID: w.ID, Name: w.Name, Color: w.Color, Currency: w.Currency, Balance: w.Balance, BalanceBase: w.BalanceBase, Income: income, Expense: expense, Net: res.round(display, income-expense), Count: st.count})
	}
	sort.SliceStable(out.WalletFlows, func(i, j int) bool {
		return out.WalletFlows[i].Expense > out.WalletFlows[j].Expense
	})

	// Weekdays (spending; income if the user explicitly analyzes income).
	weekLabels := []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	wdAmount := make([]float64, 7)
	wdCount := make([]int, 7)
	wdOccurrences := make([]int, 7)
	for _, date := range dates {
		d, err := parseDay(date)
		if err != nil {
			continue
		}
		wd := int(d.Weekday())
		if wd == 0 {
			wd = 7
		}
		wd--
		wdOccurrences[wd]++
		st := days[date]
		if filter.Kind == "income" {
			wdAmount[wd] += st.income
			wdCount[wd] += st.incomeCount
		} else {
			wdAmount[wd] += st.expense
			wdCount[wd] += st.expenseCount
		}
	}
	for i := 0; i < 7; i++ {
		amount := toDisplay(wdAmount[i])
		avg := 0.0
		if wdOccurrences[i] > 0 {
			avg = amount / float64(wdOccurrences[i])
		}
		out.Weekdays = append(out.Weekdays, WeekdaySpend{Weekday: i, Label: weekLabels[i], Amount: amount, Count: wdCount[i], Average: avg})
	}

	// Heatmap: last 366 days of the selected range (or the whole range if shorter).
	heatStart := filter.From
	if d, err := parseDay(filter.To); err == nil {
		candidate := formatDay(d.AddDate(0, 0, -365))
		if candidate > heatStart {
			heatStart = candidate
		}
	}
	heatDates := dateRangeDays(heatStart, filter.To)
	maxHeat := 0.0
	heatAmounts := make([]float64, len(heatDates))
	for i, date := range heatDates {
		st := days[date]
		v := st.expense
		if filter.Kind == "income" {
			v = st.income
		}
		heatAmounts[i] = v
		if v > maxHeat {
			maxHeat = v
		}
	}
	for i, date := range heatDates {
		level := 0
		if heatAmounts[i] > 0 && maxHeat > 0 {
			level = int(math.Ceil(heatAmounts[i] / maxHeat * 4))
			if level < 1 {
				level = 1
			}
			if level > 4 {
				level = 4
			}
		}
		st := days[date]
		cnt := st.expenseCount
		if filter.Kind == "income" {
			cnt = st.incomeCount
		}
		out.Heatmap = append(out.Heatmap, HeatCell{Date: date, Amount: toDisplay(heatAmounts[i]), Count: cnt, Level: level})
	}

	// Largest expense.
	if filter.Kind != "income" {
		page, err := s.ListTransactions(TransactionFilter{
			Kind: "expense", From: filter.From, To: filter.To, WalletID: filter.WalletID,
			CategoryID: filter.CategoryID, IncludeSubcategories: filter.IncludeSubcategories,
			BudgetID: filter.BudgetID, Sort: "amount_desc", Limit: 1,
		})
		if err == nil && len(page.Items) > 0 {
			tx := page.Items[0]
			out.LargestExpense = &tx
		}
	}

	// Data-backed insights.
	if len(out.Categories) > 0 {
		top := out.Categories[0]
		out.Insights = append(out.Insights, Insight{Kind: "category", Title: "Biggest category", Detail: fmt.Sprintf("%s accounts for %.0f%% of this window (%s).", top.Name, top.SharePct, moneyBrief(top.Amount, display)), Value: top.Amount, Tone: "info"})
	}
	if out.PreviousExpense > 0 && filter.Kind != "income" {
		tone := "good"
		word := "less"
		if out.ExpenseChangePct > 0 {
			tone = "warn"
			word = "more"
		}
		out.Insights = append(out.Insights, Insight{Kind: "trend", Title: "Spending trend", Detail: fmt.Sprintf("%.1f%% %s than the previous %d days.", math.Abs(out.ExpenseChangePct), word, rangeDays), Value: out.ExpenseChangePct, Tone: tone})
	}
	noSpend := 0
	for _, date := range dates {
		st := days[date]
		v := st.expense
		if filter.Kind == "income" {
			v = st.income
		}
		if v == 0 {
			noSpend++
		}
	}
	if noSpend > 0 && len(dates) > 0 {
		tone := "info"
		if noSpend >= len(dates)/3 && noSpend >= 2 {
			tone = "good"
		}
		out.Insights = append(out.Insights, Insight{Kind: "no_spend", Title: "No-spend days", Detail: fmt.Sprintf("%d of %d days had no %s activity.", noSpend, len(dates), map[bool]string{true: "income", false: "expense"}[filter.Kind == "income"]), Value: float64(noSpend), Tone: tone})
	}
	if out.TopMerchantName != "" && len(out.Merchants) > 0 {
		out.Insights = append(out.Insights, Insight{Kind: "merchant", Title: "Top merchant", Detail: fmt.Sprintf("%s leads with %s across %d transactions.", out.TopMerchantName, moneyBrief(out.Merchants[0].Amount, display), out.Merchants[0].Count), Value: out.Merchants[0].Amount, Tone: "info"})
	}
	if out.Income > 0 {
		tone := "good"
		if out.SavingsRate < 10 {
			tone = "warn"
		}
		if out.SavingsRate < 0 {
			tone = "bad"
		}
		out.Insights = append(out.Insights, Insight{Kind: "savings", Title: "Savings rate", Detail: fmt.Sprintf("You kept %.1f%% of income in this window (%s net).", out.SavingsRate, moneyBrief(out.Net, display)), Value: out.SavingsRate, Tone: tone})
	}
	if statuses, err := s.BudgetStatusesAt(now); err == nil {
		over, warning := 0, 0
		for _, b := range statuses {
			if b.Status == "over" {
				over++
			} else if b.Status == "warning" {
				warning++
			}
		}
		if over > 0 {
			out.Insights = append(out.Insights, Insight{Kind: "budget", Title: "Over budget", Detail: fmt.Sprintf("%d budget%s exceeded the limit right now.", over, map[bool]string{true: "", false: "s"}[over == 1]), Value: float64(over), Tone: "bad"})
		} else if warning > 0 {
			out.Insights = append(out.Insights, Insight{Kind: "budget", Title: "Budget watch", Detail: fmt.Sprintf("%d budget%s near the warning threshold.", warning, map[bool]string{true: "", false: "s"}[warning == 1]), Value: float64(warning), Tone: "warn"})
		}
	}
	if len(out.Insights) > 6 {
		out.Insights = out.Insights[:6]
	}
	return out, nil
}

func percentChange(current, previous float64) float64 {
	if previous == 0 {
		if current > 0 {
			return 100
		}
		return 0
	}
	return (current - previous) / previous * 100
}

// scaleTree converts a whole category tree in base currency into display currency.
func scaleTree(n CategorySpend, rate float64, display string, res *rateResolver) CategorySpend {
	n.OwnAmount = res.round(display, n.OwnAmount*rate)
	n.Amount = res.round(display, n.Amount*rate)
	if n.Count > 0 {
		n.Average = res.round(display, n.Amount/float64(n.Count))
	}
	for i := range n.Children {
		n.Children[i] = scaleTree(n.Children[i], rate, display, res)
	}
	if n.Children == nil {
		n.Children = []CategorySpend{}
	}
	return n
}

var (
	_ = sql.ErrNoRows
	_ = sort.SliceStable
)
