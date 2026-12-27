package money

import (
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

type rawRate struct {
	Base, Quote, Source string
	Rate                float64
}

func buildResolverFromData(base string, currencies map[string]Currency, rates []rawRate) *rateResolver {
	r := &rateResolver{edges: map[string][]rateEdge{}, currencies: currencies, base: strings.ToUpper(strings.TrimSpace(base))}
	for _, rate := range rates {
		if rate.Rate <= 0 || !finite(rate.Rate) || rate.Base == rate.Quote || rate.Base == "" || rate.Quote == "" {
			continue
		}
		manual := rate.Source == "manual"
		r.addEdge(rate.Base, rate.Quote, rate.Rate, rate.Source, manual)
		r.addEdge(rate.Quote, rate.Base, 1/rate.Rate, rate.Source, manual)
	}
	for code := range r.edges {
		list := r.edges[code]
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].manual != list[j].manual {
				return list[i].manual
			}
			return false
		})
		r.edges[code] = list
	}
	return r
}

func exportResolverFromFile(file ExportFile, base string) *rateResolver {
	currencies := map[string]Currency{}
	for _, c := range file.Currencies {
		code := strings.ToUpper(strings.TrimSpace(c.Code))
		if code != "" {
			currencies[code] = Currency{Code: code, Name: c.Name, Symbol: c.Symbol, Decimals: clampDecimals(c.Decimals)}
		}
	}
	rates := make([]rawRate, 0, len(file.Rates))
	for _, r := range file.Rates {
		rates = append(rates, rawRate{Base: strings.ToUpper(r.BaseCode), Quote: strings.ToUpper(r.QuoteCode), Source: r.Source, Rate: r.Rate})
	}
	return buildResolverFromData(base, currencies, rates)
}

// BuildExport collects the complete portable money dataset.
func (s *Service) BuildExport() (ExportFile, error) {
	settings, err := s.GetSettings()
	if err != nil {
		return ExportFile{}, err
	}
	out := ExportFile{Format: "persona-money", Version: 1, ExportedAt: nowRFC(), Settings: ExportSettings{BaseCurrency: settings.BaseCurrency, AutoRatesEnabled: settings.AutoRatesEnabled}}
	currencies, err := s.ListCurrencies()
	if err != nil {
		return out, err
	}
	for _, c := range currencies {
		out.Currencies = append(out.Currencies, Currency{Code: c.Code, Name: c.Name, Symbol: c.Symbol, Decimals: c.Decimals, IsBase: c.IsBase, BaseRate: c.BaseRate, RateSource: c.RateSource, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt})
	}
	rates, err := s.ListRates()
	if err != nil {
		return out, err
	}
	out.Rates = append(out.Rates, rates...)
	wallets, err := s.ListWallets(true)
	if err != nil {
		return out, err
	}
	for _, w := range wallets {
		out.Wallets = append(out.Wallets, ExportWallet{ID: w.ID, Name: w.Name, Kind: w.Kind, Currency: w.Currency, OpeningBalance: w.OpeningBalance, Institution: w.Institution, Color: w.Color, Icon: w.Icon, IncludeInTotal: w.IncludeInTotal, Archived: w.Archived, Notes: w.Notes, SortOrder: w.SortOrder, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt})
	}
	categories, err := s.ListCategories(true)
	if err != nil {
		return out, err
	}
	for _, c := range categories {
		out.Categories = append(out.Categories, ExportCategory{ID: c.ID, Name: c.Name, Kind: c.Kind, ParentID: c.ParentID, Color: c.Color, Icon: c.Icon, SortOrder: c.SortOrder, Archived: c.Archived, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt})
	}
	budgets, err := s.ListBudgets()
	if err != nil {
		return out, err
	}
	for _, b := range budgets {
		out.Budgets = append(out.Budgets, ExportBudget{ID: b.ID, Name: b.Name, Amount: b.Amount, Currency: b.Currency, Kind: b.Kind, CategoryID: b.CategoryID, IncludeChildren: b.IncludeChildren, WalletID: b.WalletID, Period: b.Period, PeriodDays: b.PeriodDays, StartDate: b.StartDate, EndDate: b.EndDate, StartTime: b.StartTime, EndTime: b.EndTime, Rollover: b.Rollover, WarningPct: b.WarningPct, AutoShow: b.AutoShow, Color: b.Color, Icon: b.Icon, Notes: b.Notes, Enabled: b.Enabled, CreatedAt: b.CreatedAt, UpdatedAt: b.UpdatedAt})
	}
	subs, err := s.ListSubscriptions(SubscriptionFilter{})
	if err != nil {
		return out, err
	}
	for _, sub := range subs {
		out.Subscriptions = append(out.Subscriptions, ExportSubscription{ID: sub.ID, Name: sub.Name, Amount: sub.Amount, Currency: sub.Currency, Cycle: sub.Cycle, IntervalCount: sub.IntervalCount, CustomDays: sub.CustomDays, NextBillingDate: sub.NextBillingDate, StartDate: sub.StartDate, EndDate: sub.EndDate, CancelByDate: sub.CancelByDate, ReminderDays: sub.ReminderDays, AutoRenew: sub.AutoRenew, AutoPost: sub.AutoPost, NotifyBeforeEnd: sub.NotifyBeforeEnd, Status: sub.Status, WalletID: sub.WalletID, CategoryID: sub.CategoryID, URL: sub.URL, Notes: sub.Notes, Color: sub.Color, Icon: sub.Icon, CancelledAt: sub.CancelledAt, CreatedAt: sub.CreatedAt, UpdatedAt: sub.UpdatedAt})
	}
	hist, err := s.allSubscriptionHistory()
	if err != nil {
		return out, err
	}
	out.SubscriptionHistory = hist
	rules, err := s.ListRecurringRules(RecurringRuleFilter{})
	if err != nil {
		return out, err
	}
	for _, r := range rules {
		out.RecurringRules = append(out.RecurringRules, ExportRecurringRule{ID: r.ID, Name: r.Name, Kind: r.Kind, Amount: r.Amount, Currency: r.Currency, WalletID: r.WalletID, CategoryID: r.CategoryID, BudgetID: r.BudgetID, Frequency: r.Frequency, IntervalCount: r.IntervalCount, CustomDays: r.CustomDays, StartDate: r.StartDate, NextDate: r.NextDate, EndDate: r.EndDate, AutoPost: r.AutoPost, ReminderDays: r.ReminderDays, Notify: r.Notify, Active: r.Active, Notes: r.Notes, Color: r.Color, Icon: r.Icon, LastPostedDate: r.LastPostedDate, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt})
	}
	txs, err := s.allTransactions(TransactionFilter{Sort: "date_asc"})
	if err != nil {
		return out, err
	}
	for _, t := range txs {
		out.Transactions = append(out.Transactions, ExportTransaction{ID: t.ID, Kind: t.Kind, Date: t.Date, Amount: t.Amount, Currency: t.Currency, WalletID: t.WalletID, CategoryID: t.CategoryID, BudgetID: t.BudgetID, Merchant: t.Merchant, NotesMD: t.NotesMD, ImportHash: t.ImportHash, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt})
	}
	transfers, err := s.allTransfers()
	if err != nil {
		return out, err
	}
	for _, tr := range transfers {
		out.Transfers = append(out.Transfers, ExportTransfer{ID: tr.ID, Date: tr.Date, FromWalletID: tr.FromWalletID, ToWalletID: tr.ToWalletID, FromAmount: tr.FromAmount, ToAmount: tr.ToAmount, Fee: tr.Fee, Notes: tr.Notes, CreatedAt: tr.CreatedAt, UpdatedAt: tr.UpdatedAt})
	}
	items, err := s.ListPlanItems("", "")
	if err != nil {
		return out, err
	}
	for _, it := range items {
		out.PlanItems = append(out.PlanItems, ExportPlanItem{ID: it.ID, Date: it.Date, Kind: it.Kind, Title: it.Title, Amount: it.Amount, Currency: it.Currency, WalletID: it.WalletID, CategoryID: it.CategoryID, BudgetID: it.BudgetID, Notes: it.Notes, Status: it.Status, PostedTransactionID: it.PostedTransactionID, CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt})
	}
	return out, nil
}

func (s *Service) allSubscriptionHistory() ([]SubscriptionHistory, error) {
	rows, err := s.db.DB().Query(`SELECT id, subscription_id, kind, old_amount, new_amount, old_cycle, new_cycle, message, created_at FROM finance_subscription_history ORDER BY id`)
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

func (s *Service) allTransfers() ([]Transfer, error) {
	rows, err := s.db.DB().Query(transferSelect + ` ORDER BY t.date, t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Transfer{}
	for rows.Next() {
		t, err := scanTransfer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ExportJSONBytes returns the complete money dataset as indented JSON.
func (s *Service) ExportJSONBytes() ([]byte, error) {
	file, err := s.BuildExport()
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(file, "", "  ")
}

// ExportTransactionsCSV returns RFC 4180 CSV with a UTF-8 BOM for spreadsheet apps.
func (s *Service) ExportTransactionsCSV(filter TransactionFilter) (string, int, error) {
	items, err := s.allTransactions(filter)
	if err != nil {
		return "", 0, err
	}
	settings, err := s.GetSettings()
	if err != nil {
		return "", 0, err
	}
	var b strings.Builder
	b.WriteString("\uFEFF")
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"date", "kind", "amount", "currency", "base_amount", "base_currency", "wallet", "category", "category_path", "budget", "merchant", "notes"})
	for _, t := range items {
		_ = w.Write([]string{
			t.Date, t.Kind, fmt.Sprintf("%.2f", t.Amount), t.Currency, fmt.Sprintf("%.2f", t.BaseAmount), settings.BaseCurrency,
			t.WalletName, t.CategoryName, t.CategoryPath, t.BudgetName, t.Merchant, t.NotesMD,
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", 0, err
	}
	return b.String(), len(items), nil
}

func addImportMessage(res *ImportResult, format string, args ...any) {
	if len(res.Messages) >= 30 {
		return
	}
	res.Messages = append(res.Messages, fmt.Sprintf(format, args...))
}

func validImportMode(mode string) string {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "replace" || m == "overwrite" || m == "restore" {
		return "replace"
	}
	return "merge"
}

// ImportJSON imports a previous ExportFile in replace mode (wipe and restore
// preserving IDs) or merge mode (natural-key mapping, duplicate-safe for
// transactions and transfers). The default is merge; a full backup restore
// should pass "replace".
func (s *Service) ImportJSON(raw, mode string) (ImportResult, error) {
	mode = validImportMode(mode)
	res := ImportResult{Mode: mode, Messages: []string{}}
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "\uFEFF")
	if raw == "" {
		return res, errors.New("import data is empty")
	}
	var file ExportFile
	if err := json.Unmarshal([]byte(raw), &file); err != nil {
		return res, fmt.Errorf("invalid money JSON: %v", err)
	}
	if file.Format != "" && file.Format != "persona-money" {
		return res, errors.New("this is not a Persona money export")
	}
	if file.Version > 1 {
		return res, fmt.Errorf("money export version %d is newer than this app supports", file.Version)
	}
	if mode == "replace" {
		if err := s.importReplace(file, &res); err != nil {
			return res, err
		}
		return res, nil
	}
	if err := s.importMerge(file, &res); err != nil {
		return res, err
	}
	return res, nil
}

func validExportTimestamp(v string) string {
	if strings.TrimSpace(v) == "" {
		return nowRFC()
	}
	if _, err := time.Parse(time.RFC3339, v); err != nil {
		return nowRFC()
	}
	return v
}

func (s *Service) importReplace(file ExportFile, res *ImportResult) error {
	base := strings.ToUpper(strings.TrimSpace(file.Settings.BaseCurrency))
	if base == "" {
		base = "USD"
	}
	// Ensure the base currency exists in the import data.
	hasBase := false
	for _, c := range file.Currencies {
		if strings.EqualFold(c.Code, base) {
			hasBase = true
			break
		}
	}
	if !hasBase {
		file.Currencies = append(file.Currencies, Currency{Code: base, Name: base, Symbol: base, Decimals: 2})
	}
	resolver := exportResolverFromFile(file, base)
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, table := range []string{"finance_subscription_history", "finance_plan_items", "finance_transfers", "finance_transactions", "finance_recurring_rules", "finance_subscriptions", "finance_budgets", "finance_categories", "finance_wallets", "finance_rates", "finance_currencies"} {
		if _, err := tx.Exec(`DELETE FROM ` + table); err != nil {
			return fmt.Errorf("clear %s: %w", table, err)
		}
	}
	if _, err := tx.Exec(`DELETE FROM activity_log WHERE entity_module = 'money'`); err != nil {
		return err
	}
	for _, c := range file.Currencies {
		code, err := normalizeCurrencyCode(c.Code)
		if err != nil {
			res.Failed++
			addImportMessage(res, "currency skipped: %v", err)
			continue
		}
		if !resolver.has(code) {
			resolver.currencies[code] = Currency{Code: code, Name: c.Name, Symbol: c.Symbol, Decimals: c.Decimals}
		}
		if c.Name == "" {
			c.Name = code
		}
		if c.Symbol == "" {
			c.Symbol = code
		}
		dec := c.Decimals
		if dec < 0 || dec > 4 {
			dec = 2
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO finance_currencies(code, name, symbol, decimals, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`,
			code, c.Name, c.Symbol, dec, validExportTimestamp(c.CreatedAt), validExportTimestamp(c.UpdatedAt)); err != nil {
			return err
		}
		res.Created++
	}
	for _, r := range file.Rates {
		bc := strings.ToUpper(strings.TrimSpace(r.BaseCode))
		qc := strings.ToUpper(strings.TrimSpace(r.QuoteCode))
		if bc == qc || r.Rate <= 0 || !finite(r.Rate) {
			res.Failed++
			addImportMessage(res, "rate %s/%s skipped: invalid", r.BaseCode, r.QuoteCode)
			continue
		}
		source := "auto"
		if r.Source == "manual" {
			source = "manual"
		}
		if _, err := tx.Exec(`INSERT INTO finance_rates(base_code, quote_code, rate, source, fetched_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`,
			bc, qc, r.Rate, source, strings.TrimSpace(r.FetchedAt), validExportTimestamp(r.UpdatedAt)); err != nil {
			res.Failed++
			addImportMessage(res, "rate %s/%s skipped (currency missing?)", bc, qc)
			continue
		}
		res.Created++
	}
	// Settings are written now; resolver uses the imported base.
	if _, err := tx.Exec(`INSERT INTO settings(key, value) VALUES('money_base_currency', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, base); err != nil {
		return err
	}
	autoRates := boolSetting(file.Settings.AutoRatesEnabled)
	if _, err := tx.Exec(`INSERT INTO settings(key, value) VALUES('money_auto_rates', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, autoRates); err != nil {
		return err
	}
	for _, key := range []string{settingLastRateSyncAt, settingLastRateStatus, settingLastRateError} {
		if _, err := tx.Exec(`INSERT INTO settings(key, value) VALUES(?, '') ON CONFLICT(key) DO UPDATE SET value = ''`, key); err != nil {
			return err
		}
	}
	for _, w := range file.Wallets {
		if w.Name == "" || !resolver.has(strings.ToUpper(w.Currency)) {
			res.Failed++
			addImportMessage(res, "wallet %q skipped: missing name or currency", w.Name)
			continue
		}
		if _, err := tx.Exec(`INSERT INTO finance_wallets(id, name, kind, currency, opening_balance, institution, color, icon, include_in_total, archived, notes, sort_order, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			w.ID, w.Name, defaultString(w.Kind, "cash"), strings.ToUpper(w.Currency), w.OpeningBalance, w.Institution, cleanColor(w.Color, "#4f46e5"), w.Icon, boolInt(w.IncludeInTotal), boolInt(w.Archived), w.Notes, w.SortOrder, validExportTimestamp(w.CreatedAt), validExportTimestamp(w.UpdatedAt)); err != nil {
			res.Failed++
			addImportMessage(res, "wallet %q skipped: %v", w.Name, err)
			continue
		}
		res.Created++
	}
	// Categories parent-first.
	pending := append([]ExportCategory(nil), file.Categories...)
	inserted := map[int64]bool{}
	for pass := 0; pass < len(pending)+1 && len(pending) > 0; pass++ {
		next := make([]ExportCategory, 0, len(pending))
		progress := false
		for _, c := range pending {
			if c.ParentID != 0 && !inserted[c.ParentID] {
				next = append(next, c)
				continue
			}
			if c.Name == "" {
				res.Failed++
				addImportMessage(res, "category with id %d skipped: missing name", c.ID)
				continue
			}
			var parent any
			if c.ParentID > 0 && inserted[c.ParentID] {
				parent = c.ParentID
			}
			kind := strings.ToLower(c.Kind)
			if kind != "expense" && kind != "income" && kind != "both" {
				kind = "expense"
			}
			if _, err := tx.Exec(`INSERT INTO finance_categories(id, name, kind, parent_id, color, icon, sort_order, archived, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				c.ID, c.Name, kind, parent, cleanColor(c.Color, "#64748b"), c.Icon, c.SortOrder, boolInt(c.Archived), validExportTimestamp(c.CreatedAt), validExportTimestamp(c.UpdatedAt)); err != nil {
				res.Failed++
				addImportMessage(res, "category %q skipped: %v", c.Name, err)
				continue
			}
			inserted[c.ID] = true
			res.Created++
			progress = true
		}
		pending = next
		if !progress {
			break
		}
	}
	if len(pending) > 0 {
		res.Failed += len(pending)
		addImportMessage(res, "%d categories skipped: unresolved parent or cycle", len(pending))
	}
	validBudget := map[int64]bool{}
	for _, b := range file.Budgets {
		if b.Name == "" || b.Amount <= 0 || !resolver.has(strings.ToUpper(b.Currency)) {
			res.Failed++
			addImportMessage(res, "budget %q skipped: invalid amount or currency", b.Name)
			continue
		}
		catID := int64(0)
		if b.CategoryID > 0 && inserted[b.CategoryID] {
			catID = b.CategoryID
		}
		walletID := int64(0)
		if b.WalletID > 0 {
			var n int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM finance_wallets WHERE id = ?`, b.WalletID).Scan(&n); err == nil && n > 0 {
				walletID = b.WalletID
			}
		}
		if _, err := tx.Exec(`INSERT INTO finance_budgets(id, name, amount, currency, kind, category_id, include_children, wallet_id, period, period_days, start_date, end_date, start_time, end_time, rollover, warning_pct, auto_show, color, icon, notes, enabled, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			b.ID, b.Name, b.Amount, strings.ToUpper(b.Currency), defaultString(b.Kind, "expense"), nullID(catID), boolInt(b.IncludeChildren), nullID(walletID), defaultString(b.Period, "monthly"), b.PeriodDays, b.StartDate, b.EndDate, b.StartTime, b.EndTime, boolInt(b.Rollover), clampWarning(b.WarningPct), boolInt(b.AutoShow), cleanColor(b.Color, "#4f46e5"), b.Icon, b.Notes, boolInt(b.Enabled), validExportTimestamp(b.CreatedAt), validExportTimestamp(b.UpdatedAt)); err != nil {
			res.Failed++
			addImportMessage(res, "budget %q skipped: %v", b.Name, err)
			continue
		}
		validBudget[b.ID] = true
		res.Created++
	}
	validSub := map[int64]bool{}
	for _, sub := range file.Subscriptions {
		if sub.Name == "" || sub.Amount <= 0 || !resolver.has(strings.ToUpper(sub.Currency)) {
			res.Failed++
			addImportMessage(res, "subscription %q skipped: invalid amount or currency", sub.Name)
			continue
		}
		catID := int64(0)
		if sub.CategoryID > 0 && inserted[sub.CategoryID] {
			catID = sub.CategoryID
		}
		walletID := int64(0)
		if sub.WalletID > 0 {
			var n int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM finance_wallets WHERE id = ?`, sub.WalletID).Scan(&n); err == nil && n > 0 {
				walletID = sub.WalletID
			}
		}
		status := sub.Status
		if status != "active" && status != "paused" && status != "cancelled" && status != "ended" {
			status = "active"
		}
		if _, err := tx.Exec(`INSERT INTO finance_subscriptions(id, name, amount, currency, cycle, interval_count, custom_days, next_billing_date, start_date, end_date, cancel_by_date, reminder_days, auto_renew, auto_post, notify_before_end, status, wallet_id, category_id, url, notes, color, icon, cancelled_at, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			sub.ID, sub.Name, sub.Amount, strings.ToUpper(sub.Currency), defaultString(sub.Cycle, "monthly"), maxInt(sub.IntervalCount, 1), sub.CustomDays, sub.NextBillingDate, sub.StartDate, sub.EndDate, sub.CancelByDate, sub.ReminderDays, boolInt(sub.AutoRenew), boolInt(sub.AutoPost), boolInt(sub.NotifyBeforeEnd), status, nullID(walletID), nullID(catID), sub.URL, sub.Notes, cleanColor(sub.Color, "#0f7a7a"), sub.Icon, sub.CancelledAt, validExportTimestamp(sub.CreatedAt), validExportTimestamp(sub.UpdatedAt)); err != nil {
			res.Failed++
			addImportMessage(res, "subscription %q skipped: %v", sub.Name, err)
			continue
		}
		validSub[sub.ID] = true
		res.Created++
	}
	for _, h := range file.SubscriptionHistory {
		if !validSub[h.SubscriptionID] {
			res.Skipped++
			continue
		}
		if _, err := tx.Exec(`INSERT INTO finance_subscription_history(id, subscription_id, kind, old_amount, new_amount, old_cycle, new_cycle, message, created_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			h.ID, h.SubscriptionID, defaultString(h.Kind, "updated"), h.OldAmount, h.NewAmount, h.OldCycle, h.NewCycle, h.Message, validExportTimestamp(h.CreatedAt)); err != nil {
			res.Skipped++
		} else {
			res.Created++
		}
	}
	validRule := map[int64]bool{}
	walletExists := map[int64]bool{}
	for _, w := range file.Wallets {
		if w.ID > 0 {
			walletExists[w.ID] = true
		}
	}
	for _, r := range file.RecurringRules {
		cur := strings.ToUpper(strings.TrimSpace(r.Currency))
		if r.Name == "" || r.Amount <= 0 || !validDate(r.StartDate) || !validDate(r.NextDate) || !resolver.has(cur) {
			res.Failed++
			addImportMessage(res, "recurring rule %q skipped: invalid data", r.Name)
			continue
		}
		freq := r.Frequency
		if freq != "daily" && freq != "weekly" && freq != "monthly" && freq != "quarterly" && freq != "semiannual" && freq != "yearly" && freq != "custom" {
			freq = "monthly"
		}
		kind := r.Kind
		if kind != "income" && kind != "expense" {
			kind = "expense"
		}
		walletID := int64(0)
		if r.WalletID > 0 && walletExists[r.WalletID] {
			walletID = r.WalletID
		}
		catID := int64(0)
		if r.CategoryID > 0 && inserted[r.CategoryID] {
			catID = r.CategoryID
		}
		budgetID := int64(0)
		if r.BudgetID > 0 && validBudget[r.BudgetID] {
			budgetID = r.BudgetID
		}
		if _, err := tx.Exec(`INSERT INTO finance_recurring_rules(id, name, kind, amount, currency, wallet_id, category_id, budget_id, frequency, interval_count, custom_days, start_date, next_date, end_date, auto_post, reminder_days, notify, active, notes, color, icon, last_posted_date, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.ID, r.Name, kind, r.Amount, cur, nullID(walletID), nullID(catID), nullID(budgetID), freq, maxInt(r.IntervalCount, 1), r.CustomDays, r.StartDate, r.NextDate, r.EndDate, boolInt(r.AutoPost), r.ReminderDays, boolInt(r.Notify), boolInt(r.Active), r.Notes, cleanColor(r.Color, "#4f46e5"), r.Icon, r.LastPostedDate, validExportTimestamp(r.CreatedAt), validExportTimestamp(r.UpdatedAt)); err != nil {
			res.Failed++
			addImportMessage(res, "recurring rule %q skipped: %v", r.Name, err)
			continue
		}
		validRule[r.ID] = true
		res.Created++
	}
	_ = validRule
	txMap := map[int64]int64{}
	for _, t := range file.Transactions {
		kind := strings.ToLower(t.Kind)
		cur := strings.ToUpper(strings.TrimSpace(t.Currency))
		if (kind != "income" && kind != "expense") || !validDate(t.Date) || t.Amount <= 0 || !resolver.has(cur) {
			res.Failed++
			addImportMessage(res, "transaction #%d skipped: invalid data", t.ID)
			continue
		}
		var walletN int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM finance_wallets WHERE id = ?`, t.WalletID).Scan(&walletN); err != nil || walletN == 0 {
			res.Failed++
			addImportMessage(res, "transaction #%d skipped: wallet missing", t.ID)
			continue
		}
		baseAmount, baseRate, _, _, ok := resolver.convert(t.Amount, cur, base)
		if !ok {
			res.Failed++
			addImportMessage(res, "transaction #%d skipped: no rate %s to %s", t.ID, cur, base)
			continue
		}
		var catID, budgetID int64
		if t.CategoryID > 0 && inserted[t.CategoryID] {
			catID = t.CategoryID
		}
		if t.BudgetID > 0 && validBudget[t.BudgetID] {
			budgetID = t.BudgetID
		}
		created := validExportTimestamp(t.CreatedAt)
		updated := validExportTimestamp(t.UpdatedAt)
		tr := Transaction{ID: t.ID, Kind: kind, Date: t.Date, Amount: t.Amount, Currency: cur, BaseAmount: baseAmount, BaseRate: baseRate, WalletID: t.WalletID, CategoryID: catID, BudgetID: budgetID, Merchant: t.Merchant, NotesMD: t.NotesMD}
		hash := strings.TrimSpace(t.ImportHash)
		if hash == "" {
			hash = importDedupeHash(t.Date, kind, t.Amount, cur, t.WalletID, t.Merchant, t.NotesMD)
		}
		id, err := insertTransactionTxWithID(tx, t.ID, tr, hash, created, updated)
		if err != nil {
			res.Failed++
			addImportMessage(res, "transaction #%d skipped: %v", t.ID, err)
			continue
		}
		txMap[t.ID] = id
		res.Created++
	}
	for _, tr := range file.Transfers {
		if !validDate(tr.Date) || tr.FromAmount <= 0 || tr.ToAmount <= 0 || tr.FromWalletID == tr.ToWalletID {
			res.Failed++
			addImportMessage(res, "transfer #%d skipped: invalid data", tr.ID)
			continue
		}
		var fromCur, toCur string
		if err := tx.QueryRow(`SELECT currency FROM finance_wallets WHERE id = ?`, tr.FromWalletID).Scan(&fromCur); err != nil {
			res.Failed++
			addImportMessage(res, "transfer #%d skipped: source wallet missing", tr.ID)
			continue
		}
		if err := tx.QueryRow(`SELECT currency FROM finance_wallets WHERE id = ?`, tr.ToWalletID).Scan(&toCur); err != nil {
			res.Failed++
			addImportMessage(res, "transfer #%d skipped: destination wallet missing", tr.ID)
			continue
		}
		if _, err := tx.Exec(`INSERT INTO finance_transfers(id, date, from_wallet_id, to_wallet_id, from_amount, to_amount, fee, from_currency, to_currency, notes, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			tr.ID, tr.Date, tr.FromWalletID, tr.ToWalletID, tr.FromAmount, tr.ToAmount, tr.Fee, fromCur, toCur, tr.Notes, validExportTimestamp(tr.CreatedAt), validExportTimestamp(tr.UpdatedAt)); err != nil {
			res.Failed++
			addImportMessage(res, "transfer #%d skipped: %v", tr.ID, err)
			continue
		}
		res.Created++
	}
	for _, it := range file.PlanItems {
		kind := it.Kind
		if kind != "income" && kind != "expense" {
			res.Failed++
			addImportMessage(res, "plan item %q skipped: invalid kind", it.Title)
			continue
		}
		cur := strings.ToUpper(strings.TrimSpace(it.Currency))
		if it.Title == "" || it.Amount <= 0 || !validDate(it.Date) || !resolver.has(cur) {
			res.Failed++
			addImportMessage(res, "plan item %q skipped: invalid data", it.Title)
			continue
		}
		walletID := int64(0)
		if it.WalletID > 0 {
			var n int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM finance_wallets WHERE id = ?`, it.WalletID).Scan(&n); err == nil && n > 0 {
				walletID = it.WalletID
			}
		}
		catID := int64(0)
		if it.CategoryID > 0 && inserted[it.CategoryID] {
			catID = it.CategoryID
		}
		budgetID := int64(0)
		if it.BudgetID > 0 && validBudget[it.BudgetID] {
			budgetID = it.BudgetID
		}
		var posted any
		status := it.Status
		if status != "done" && status != "skipped" {
			status = "planned"
		}
		if it.PostedTransactionID > 0 {
			if localID, ok := txMap[it.PostedTransactionID]; ok {
				posted = localID
				status = "done"
			} else if status == "done" {
				status = "planned"
			}
		}
		if _, err := tx.Exec(`INSERT INTO finance_plan_items(id, date, kind, title, amount, currency, wallet_id, category_id, budget_id, notes, status, posted_transaction_id, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			it.ID, it.Date, kind, it.Title, it.Amount, cur, nullID(walletID), nullID(catID), nullID(budgetID), it.Notes, status, posted, validExportTimestamp(it.CreatedAt), validExportTimestamp(it.UpdatedAt)); err != nil {
			res.Failed++
			addImportMessage(res, "plan item %q skipped: %v", it.Title, err)
			continue
		}
		res.Created++
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

func defaultString(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func maxInt(v, fallback int) int {
	if v <= 0 {
		return fallback
	}
	return v
}

func clampWarning(v int) int {
	if v < 1 || v > 100 {
		return 80
	}
	return v
}

func insertTransactionTxWithID(tx *sql.Tx, id int64, t Transaction, importHash, createdAt, updatedAt string) (int64, error) {
	res, err := tx.Exec(`INSERT INTO finance_transactions(id, kind, date, amount, currency, base_amount, base_rate, wallet_id, category_id, budget_id, merchant, notes_md, import_hash, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, t.Kind, t.Date, t.Amount, t.Currency, t.BaseAmount, t.BaseRate, t.WalletID, nullID(t.CategoryID), nullID(t.BudgetID), t.Merchant, t.NotesMD, importHash, createdAt, updatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// importMerge merges a file into existing data using natural keys for
// categories, wallets, budgets and subscriptions, and duplicate-safe hashes for
// transactions. Local base currency and settings stay unchanged.
func (s *Service) importMerge(file ExportFile, res *ImportResult) error {
	base := s.baseCurrency()
	// Build a resolver from local + imported rates.
	currencies := map[string]Currency{}
	localCurrencies, err := s.currencyMap()
	if err != nil {
		return err
	}
	for code, c := range localCurrencies {
		currencies[code] = c
	}
	for _, c := range file.Currencies {
		code, err := normalizeCurrencyCode(c.Code)
		if err == nil {
			if _, ok := currencies[code]; !ok {
				currencies[code] = Currency{Code: code, Name: defaultString(c.Name, code), Symbol: defaultString(c.Symbol, code), Decimals: c.Decimals}
			}
		}
	}
	localRates, err := s.ListRates()
	if err != nil {
		return err
	}
	rateMap := map[string]rawRate{}
	for _, r := range localRates {
		rateMap[r.BaseCode+"|"+r.QuoteCode] = rawRate{Base: r.BaseCode, Quote: r.QuoteCode, Source: r.Source, Rate: r.Rate}
	}
	for _, r := range file.Rates {
		key := strings.ToUpper(r.BaseCode) + "|" + strings.ToUpper(r.QuoteCode)
		existing, exists := rateMap[key]
		if !exists || (existing.Source != "manual" && r.Source == "manual") || r.Source == "manual" {
			if r.Rate > 0 && finite(r.Rate) {
				rateMap[key] = rawRate{Base: strings.ToUpper(r.BaseCode), Quote: strings.ToUpper(r.QuoteCode), Source: defaultString(r.Source, "auto"), Rate: r.Rate}
			}
		}
	}
	rates := make([]rawRate, 0, len(rateMap))
	for _, r := range rateMap {
		rates = append(rates, r)
	}
	resolver := buildResolverFromData(base, currencies, rates)
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := nowRFC()
	for _, c := range file.Currencies {
		code, err := normalizeCurrencyCode(c.Code)
		if err != nil {
			res.Failed++
			continue
		}
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM finance_currencies WHERE code = ?`, code).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			res.Skipped++
			continue
		}
		if _, err := tx.Exec(`INSERT INTO finance_currencies(code, name, symbol, decimals, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`,
			code, defaultString(c.Name, code), defaultString(c.Symbol, code), clampDecimals(c.Decimals), now, now); err != nil {
			return err
		}
		resolver.currencies[code] = Currency{Code: code, Name: defaultString(c.Name, code), Symbol: defaultString(c.Symbol, code), Decimals: clampDecimals(c.Decimals)}
		res.Created++
	}
	for _, r := range file.Rates {
		bc := strings.ToUpper(strings.TrimSpace(r.BaseCode))
		qc := strings.ToUpper(strings.TrimSpace(r.QuoteCode))
		if bc == qc || r.Rate <= 0 || !finite(r.Rate) || !resolver.has(bc) || !resolver.has(qc) {
			res.Skipped++
			continue
		}
		source := "auto"
		if r.Source == "manual" {
			source = "manual"
		}
		var id int64
		var existingSource string
		err := tx.QueryRow(`SELECT id, source FROM finance_rates WHERE base_code = ? AND quote_code = ?`, bc, qc).Scan(&id, &existingSource)
		switch {
		case err == sql.ErrNoRows:
			if _, err := tx.Exec(`INSERT INTO finance_rates(base_code, quote_code, rate, source, fetched_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`, bc, qc, r.Rate, source, r.FetchedAt, now); err != nil {
				return err
			}
			res.Created++
		case err != nil:
			return err
		case existingSource == "manual" && source != "manual":
			res.Skipped++
		default:
			if _, err := tx.Exec(`UPDATE finance_rates SET rate = ?, source = ?, fetched_at = ?, updated_at = ? WHERE id = ?`, r.Rate, source, r.FetchedAt, now, id); err != nil {
				return err
			}
			res.Updated++
		}
	}
	// Wallets by lower(name)+currency.
	walletMap := map[int64]int64{}
	for _, w := range file.Wallets {
		cur := strings.ToUpper(strings.TrimSpace(w.Currency))
		if w.Name == "" || !resolver.has(cur) {
			res.Failed++
			continue
		}
		var localID int64
		err := tx.QueryRow(`SELECT id FROM finance_wallets WHERE LOWER(name) = LOWER(?) AND currency = ? ORDER BY id LIMIT 1`, w.Name, cur).Scan(&localID)
		if err == nil {
			walletMap[w.ID] = localID
			res.Skipped++
			continue
		}
		if err != sql.ErrNoRows {
			return err
		}
		exec, err := tx.Exec(`INSERT INTO finance_wallets(name, kind, currency, opening_balance, institution, color, icon, include_in_total, archived, notes, sort_order, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			w.Name, defaultString(w.Kind, "cash"), cur, w.OpeningBalance, w.Institution, cleanColor(w.Color, "#4f46e5"), w.Icon, boolInt(w.IncludeInTotal), boolInt(w.Archived), w.Notes, w.SortOrder, now, now)
		if err != nil {
			return err
		}
		localID, _ = exec.LastInsertId()
		walletMap[w.ID] = localID
		res.Created++
	}
	// Categories by lower(name)+kind+parent mapping, parent-first passes.
	catMap := map[int64]int64{}
	pending := append([]ExportCategory(nil), file.Categories...)
	for pass := 0; pass < len(pending)+1 && len(pending) > 0; pass++ {
		next := make([]ExportCategory, 0, len(pending))
		progress := false
		for _, c := range pending {
			if c.ParentID != 0 {
				if _, ok := catMap[c.ParentID]; !ok {
					next = append(next, c)
					continue
				}
			}
			if c.Name == "" {
				res.Failed++
				continue
			}
			var localParent int64
			if c.ParentID != 0 {
				localParent = catMap[c.ParentID]
			}
			kind := c.Kind
			if kind != "expense" && kind != "income" && kind != "both" {
				kind = "expense"
			}
			var localID int64
			var err error
			if localParent > 0 {
				err = tx.QueryRow(`SELECT id FROM finance_categories WHERE LOWER(name) = LOWER(?) AND kind = ? AND parent_id = ? ORDER BY id LIMIT 1`, c.Name, kind, localParent).Scan(&localID)
			} else {
				err = tx.QueryRow(`SELECT id FROM finance_categories WHERE LOWER(name) = LOWER(?) AND kind = ? AND parent_id IS NULL ORDER BY id LIMIT 1`, c.Name, kind).Scan(&localID)
			}
			if err == nil {
				catMap[c.ID] = localID
				res.Skipped++
				progress = true
				continue
			}
			if err != sql.ErrNoRows {
				return err
			}
			exec, err := tx.Exec(`INSERT INTO finance_categories(name, kind, parent_id, color, icon, sort_order, archived, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				c.Name, kind, nullID(localParent), cleanColor(c.Color, "#64748b"), c.Icon, c.SortOrder, boolInt(c.Archived), now, now)
			if err != nil {
				return err
			}
			localID, _ = exec.LastInsertId()
			catMap[c.ID] = localID
			res.Created++
			progress = true
		}
		pending = next
		if !progress {
			break
		}
	}
	// Budgets by lower(name)+start_date+period+kind.
	budgetMap := map[int64]int64{}
	for _, b := range file.Budgets {
		cur := strings.ToUpper(strings.TrimSpace(b.Currency))
		if b.Name == "" || b.Amount <= 0 || !resolver.has(cur) || !validDate(b.StartDate) {
			res.Skipped++
			continue
		}
		var localID int64
		err := tx.QueryRow(`SELECT id FROM finance_budgets WHERE LOWER(name) = LOWER(?) AND start_date = ? AND period = ? AND kind = ? ORDER BY id LIMIT 1`, b.Name, b.StartDate, defaultString(b.Period, "monthly"), defaultString(b.Kind, "expense")).Scan(&localID)
		if err == nil {
			budgetMap[b.ID] = localID
			res.Skipped++
			continue
		}
		if err != sql.ErrNoRows {
			return err
		}
		var catID, walletID int64
		if c, ok := catMap[b.CategoryID]; ok {
			catID = c
		}
		if w, ok := walletMap[b.WalletID]; ok {
			walletID = w
		}
		exec, err := tx.Exec(`INSERT INTO finance_budgets(name, amount, currency, kind, category_id, include_children, wallet_id, period, period_days, start_date, end_date, start_time, end_time, rollover, warning_pct, auto_show, color, icon, notes, enabled, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			b.Name, b.Amount, cur, defaultString(b.Kind, "expense"), nullID(catID), boolInt(b.IncludeChildren), nullID(walletID), defaultString(b.Period, "monthly"), b.PeriodDays, b.StartDate, b.EndDate, b.StartTime, b.EndTime, boolInt(b.Rollover), clampWarning(b.WarningPct), boolInt(b.AutoShow), cleanColor(b.Color, "#4f46e5"), b.Icon, b.Notes, boolInt(b.Enabled), now, now)
		if err != nil {
			return err
		}
		localID, _ = exec.LastInsertId()
		budgetMap[b.ID] = localID
		res.Created++
	}
	// Subscriptions by lower(name)+start_date+cycle.
	subMap := map[int64]int64{}
	newSubs := map[int64]bool{}
	for _, sub := range file.Subscriptions {
		cur := strings.ToUpper(strings.TrimSpace(sub.Currency))
		if sub.Name == "" || sub.Amount <= 0 || !resolver.has(cur) || !validDate(sub.NextBillingDate) {
			res.Skipped++
			continue
		}
		var localID int64
		err := tx.QueryRow(`SELECT id FROM finance_subscriptions WHERE LOWER(name) = LOWER(?) AND start_date = ? AND cycle = ? ORDER BY id LIMIT 1`, sub.Name, sub.StartDate, defaultString(sub.Cycle, "monthly")).Scan(&localID)
		if err == nil {
			subMap[sub.ID] = localID
			res.Skipped++
			continue
		}
		if err != sql.ErrNoRows {
			return err
		}
		var catID, walletID int64
		if c, ok := catMap[sub.CategoryID]; ok {
			catID = c
		}
		if w, ok := walletMap[sub.WalletID]; ok {
			walletID = w
		}
		status := sub.Status
		if status != "active" && status != "paused" && status != "cancelled" && status != "ended" {
			status = "active"
		}
		exec, err := tx.Exec(`INSERT INTO finance_subscriptions(name, amount, currency, cycle, interval_count, custom_days, next_billing_date, start_date, end_date, cancel_by_date, reminder_days, auto_renew, auto_post, notify_before_end, status, wallet_id, category_id, url, notes, color, icon, cancelled_at, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			sub.Name, sub.Amount, cur, defaultString(sub.Cycle, "monthly"), maxInt(sub.IntervalCount, 1), sub.CustomDays, sub.NextBillingDate, sub.StartDate, sub.EndDate, sub.CancelByDate, sub.ReminderDays, boolInt(sub.AutoRenew), boolInt(sub.AutoPost), boolInt(sub.NotifyBeforeEnd), status, nullID(walletID), nullID(catID), sub.URL, sub.Notes, cleanColor(sub.Color, "#0f7a7a"), sub.Icon, sub.CancelledAt, now, now)
		if err != nil {
			return err
		}
		localID, _ = exec.LastInsertId()
		subMap[sub.ID] = localID
		newSubs[sub.ID] = true
		res.Created++
	}
	for _, h := range file.SubscriptionHistory {
		if !newSubs[h.SubscriptionID] {
			continue
		}
		localSub := subMap[h.SubscriptionID]
		if _, err := tx.Exec(`INSERT INTO finance_subscription_history(subscription_id, kind, old_amount, new_amount, old_cycle, new_cycle, message, created_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
			localSub, defaultString(h.Kind, "updated"), h.OldAmount, h.NewAmount, h.OldCycle, h.NewCycle, h.Message, validExportTimestamp(h.CreatedAt)); err != nil {
			res.Skipped++
		}
	}
	// Recurring rules by lower(name)+start_date+frequency.
	for _, r := range file.RecurringRules {
		cur := strings.ToUpper(strings.TrimSpace(r.Currency))
		freq := r.Frequency
		if freq != "daily" && freq != "weekly" && freq != "monthly" && freq != "quarterly" && freq != "semiannual" && freq != "yearly" && freq != "custom" {
			freq = "monthly"
		}
		if r.Name == "" || r.Amount <= 0 || !resolver.has(cur) || !validDate(r.StartDate) || !validDate(r.NextDate) {
			res.Skipped++
			continue
		}
		var existingID int64
		err := tx.QueryRow(`SELECT id FROM finance_recurring_rules WHERE LOWER(name) = LOWER(?) AND start_date = ? AND frequency = ? ORDER BY id LIMIT 1`, r.Name, r.StartDate, freq).Scan(&existingID)
		if err == nil {
			res.Skipped++
			continue
		}
		if err != sql.ErrNoRows {
			return err
		}
		var walletID, catID, budgetID int64
		if w, ok := walletMap[r.WalletID]; ok {
			walletID = w
		}
		if c, ok := catMap[r.CategoryID]; ok {
			catID = c
		}
		if b, ok := budgetMap[r.BudgetID]; ok {
			budgetID = b
		}
		kind := r.Kind
		if kind != "income" && kind != "expense" {
			kind = "expense"
		}
		if _, err := tx.Exec(`INSERT INTO finance_recurring_rules(name, kind, amount, currency, wallet_id, category_id, budget_id, frequency, interval_count, custom_days, start_date, next_date, end_date, auto_post, reminder_days, notify, active, notes, color, icon, last_posted_date, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.Name, kind, r.Amount, cur, nullID(walletID), nullID(catID), nullID(budgetID), freq, maxInt(r.IntervalCount, 1), r.CustomDays, r.StartDate, r.NextDate, r.EndDate, boolInt(r.AutoPost), r.ReminderDays, boolInt(r.Notify), boolInt(r.Active), r.Notes, cleanColor(r.Color, "#4f46e5"), r.Icon, r.LastPostedDate, now, now); err != nil {
			return err
		}
		res.Created++
	}
	// Existing transaction hashes for dedupe.
	hashes := map[string]bool{}
	hrows, err := tx.Query(`SELECT import_hash FROM finance_transactions WHERE import_hash <> ''`)
	if err != nil {
		return err
	}
	for hrows.Next() {
		var h string
		if err := hrows.Scan(&h); err != nil {
			_ = hrows.Close()
			return err
		}
		hashes[h] = true
	}
	if err := hrows.Err(); err != nil {
		_ = hrows.Close()
		return err
	}
	_ = hrows.Close()
	txMap := map[int64]int64{}
	for _, t := range file.Transactions {
		kind := strings.ToLower(t.Kind)
		cur := strings.ToUpper(strings.TrimSpace(t.Currency))
		walletID, ok := walletMap[t.WalletID]
		if !ok || (kind != "income" && kind != "expense") || !validDate(t.Date) || t.Amount <= 0 || !resolver.has(cur) {
			res.Skipped++
			continue
		}
		var catID, budgetID int64
		if c, ok := catMap[t.CategoryID]; ok {
			catID = c
		}
		if b, ok := budgetMap[t.BudgetID]; ok {
			budgetID = b
		}
		hash := strings.TrimSpace(t.ImportHash)
		if hash == "" {
			hash = importDedupeHash(t.Date, kind, t.Amount, cur, walletID, t.Merchant, t.NotesMD)
		}
		if hashes[hash] {
			res.Skipped++
			// Map to an existing transaction id when possible so plan links survive.
			var existingID int64
			if err := tx.QueryRow(`SELECT id FROM finance_transactions WHERE import_hash = ? ORDER BY id LIMIT 1`, hash).Scan(&existingID); err == nil {
				txMap[t.ID] = existingID
			}
			continue
		}
		baseAmount, baseRate, _, _, ok := resolver.convert(t.Amount, cur, base)
		if !ok {
			res.Skipped++
			continue
		}
		tr := Transaction{Kind: kind, Date: t.Date, Amount: t.Amount, Currency: cur, BaseAmount: baseAmount, BaseRate: baseRate, WalletID: walletID, CategoryID: catID, BudgetID: budgetID, Merchant: t.Merchant, NotesMD: t.NotesMD}
		id, err := insertTransactionTx(tx, tr, hash, now, now)
		if err != nil {
			res.Failed++
			addImportMessage(res, "transaction %q skipped: %v", t.Merchant, err)
			continue
		}
		hashes[hash] = true
		txMap[t.ID] = id
		res.Created++
	}
	for _, tr := range file.Transfers {
		fromID, ok1 := walletMap[tr.FromWalletID]
		toID, ok2 := walletMap[tr.ToWalletID]
		if !ok1 || !ok2 || fromID == toID || tr.FromAmount <= 0 || tr.ToAmount <= 0 || !validDate(tr.Date) {
			res.Skipped++
			continue
		}
		var fromCur, toCur string
		if err := tx.QueryRow(`SELECT currency FROM finance_wallets WHERE id = ?`, fromID).Scan(&fromCur); err != nil {
			res.Skipped++
			continue
		}
		if err := tx.QueryRow(`SELECT currency FROM finance_wallets WHERE id = ?`, toID).Scan(&toCur); err != nil {
			res.Skipped++
			continue
		}
		var duplicate int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM finance_transfers WHERE date = ? AND from_wallet_id = ? AND to_wallet_id = ? AND ABS(from_amount - ?) < 0.0001 AND ABS(to_amount - ?) < 0.0001 AND notes = ?`, tr.Date, fromID, toID, tr.FromAmount, tr.ToAmount, tr.Notes).Scan(&duplicate); err != nil {
			return err
		}
		if duplicate > 0 {
			res.Skipped++
			continue
		}
		if _, err := tx.Exec(`INSERT INTO finance_transfers(date, from_wallet_id, to_wallet_id, from_amount, to_amount, fee, from_currency, to_currency, notes, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			tr.Date, fromID, toID, tr.FromAmount, tr.ToAmount, tr.Fee, fromCur, toCur, tr.Notes, now, now); err != nil {
			res.Failed++
			continue
		}
		res.Created++
	}
	for _, it := range file.PlanItems {
		cur := strings.ToUpper(strings.TrimSpace(it.Currency))
		walletID := int64(0)
		if w, ok := walletMap[it.WalletID]; ok {
			walletID = w
		}
		var catID, budgetID int64
		if c, ok := catMap[it.CategoryID]; ok {
			catID = c
		}
		if b, ok := budgetMap[it.BudgetID]; ok {
			budgetID = b
		}
		if it.Title == "" || it.Amount <= 0 || !validDate(it.Date) || !resolver.has(cur) || (it.Kind != "income" && it.Kind != "expense") {
			res.Skipped++
			continue
		}
		status := it.Status
		if status != "done" && status != "skipped" {
			status = "planned"
		}
		var posted any
		if localPosted, ok := txMap[it.PostedTransactionID]; ok {
			posted = localPosted
			status = "done"
		} else if status == "done" {
			status = "planned"
		}
		var duplicate int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM finance_plan_items WHERE date = ? AND title = ? AND ABS(amount - ?) < 0.0001 AND currency = ? AND status = ?`, it.Date, it.Title, it.Amount, cur, status).Scan(&duplicate); err != nil {
			return err
		}
		if duplicate > 0 {
			res.Skipped++
			continue
		}
		if _, err := tx.Exec(`INSERT INTO finance_plan_items(date, kind, title, amount, currency, wallet_id, category_id, budget_id, notes, status, posted_transaction_id, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			it.Date, it.Kind, it.Title, it.Amount, cur, nullID(walletID), nullID(catID), nullID(budgetID), it.Notes, status, posted, now, now); err != nil {
			res.Failed++
			continue
		}
		res.Created++
	}
	return tx.Commit()
}

func clampDecimals(v int) int {
	if v < 0 || v > 4 {
		return 2
	}
	return v
}

// ImportTransactionsCSV imports a flexible transactions CSV. Recognized
// headers: date, kind/type, amount, currency, wallet/account, category,
// subcategory, merchant/payee/description, notes and budget. Missing wallets
// and categories are created automatically; duplicate rows are skipped.
func (s *Service) ImportTransactionsCSV(raw, defaultWallet string) (ImportResult, error) {
	res := &ImportResult{Mode: "csv", Messages: []string{}}
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "\uFEFF")
	if raw == "" {
		return *res, errors.New("CSV data is empty")
	}
	reader := csv.NewReader(strings.NewReader(raw))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	reader.TrimLeadingSpace = true
	header, err := reader.Read()
	if err != nil {
		return *res, fmt.Errorf("read CSV header: %v", err)
	}
	col := map[string]int{}
	aliases := map[string]string{
		"date": "date", "posted": "date", "day": "date",
		"kind": "kind", "type": "kind", "direction": "kind",
		"amount": "amount", "value": "amount", "total": "amount",
		"currency": "currency", "cur": "currency",
		"base_amount": "base_amount", "baseamount": "base_amount",
		"base_currency": "base_currency", "basecurrency": "base_currency",
		"wallet": "wallet", "account": "wallet", "walletname": "wallet", "wallet_name": "wallet",
		"category": "category", "cat": "category",
		"subcategory": "subcategory", "sub_category": "subcategory", "sub": "subcategory",
		"merchant": "merchant", "payee": "merchant", "description": "merchant", "title": "merchant", "vendor": "merchant",
		"notes": "notes", "note": "notes", "memo": "notes",
		"budget": "budget", "envelope": "budget",
	}
	for i, h := range header {
		key := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(h, " ", "")))
		if canonical, ok := aliases[key]; ok {
			if _, exists := col[canonical]; !exists {
				col[canonical] = i
			}
		}
	}
	if _, ok := col["date"]; !ok {
		return *res, errors.New("CSV needs a date column")
	}
	if _, ok := col["amount"]; !ok {
		return *res, errors.New("CSV needs an amount column")
	}
	cell := func(row []string, name string) string {
		idx, ok := col[name]
		if !ok || idx < 0 || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}
	resolver, err := s.newRateResolver()
	if err != nil {
		return *res, err
	}
	base := resolver.base
	walletByName := map[string]Wallet{}
	wallets, err := s.ListWallets(true)
	if err != nil {
		return *res, err
	}
	for _, w := range wallets {
		walletByName[strings.ToLower(w.Name)] = w
	}
	catByName := map[string]int64{}
	idx, err := s.loadCategoryIndex(true)
	if err != nil {
		return *res, err
	}
	for id, c := range idx.byID {
		key := strings.ToLower(c.Name) + "|" + c.Kind + "|" + strconv.FormatInt(c.ParentID, 10)
		catByName[key] = id
		rootKey := strings.ToLower(c.Name) + "|" + strings.ToLower(c.Kind) + "|0"
		if _, exists := catByName[rootKey]; !exists {
			catByName[rootKey] = id
		}
	}
	budgets, err := s.listBudgetsByLowerName()
	if err != nil {
		return *res, err
	}
	existingHashes := map[string]bool{}
	hrows, err := s.db.DB().Query(`SELECT import_hash FROM finance_transactions WHERE import_hash <> ''`)
	if err != nil {
		return *res, err
	}
	for hrows.Next() {
		var h string
		if err := hrows.Scan(&h); err != nil {
			_ = hrows.Close()
			return *res, err
		}
		existingHashes[h] = true
	}
	if err := hrows.Err(); err != nil {
		_ = hrows.Close()
		return *res, err
	}
	_ = hrows.Close()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return *res, err
	}
	defer func() { _ = tx.Rollback() }()
	now := nowRFC()
	lineNo := 1
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		lineNo++
		if err != nil {
			res.Failed++
			addImportMessage(res, "line %d: %v", lineNo, err)
			continue
		}
		if len(row) == 0 || (len(row) == 1 && strings.TrimSpace(row[0]) == "") {
			continue
		}
		dateRaw := cell(row, "date")
		date := dateRaw
		if !validDate(date) {
			// Accept a few common spreadsheet date formats.
			date = normalizeCSVDate(dateRaw)
		}
		if !validDate(date) {
			res.Failed++
			addImportMessage(res, "line %d: invalid date %q (use YYYY-MM-DD)", lineNo, dateRaw)
			continue
		}
		kind := normalizeCSVKind(cell(row, "kind"))
		if kind == "" {
			res.Failed++
			addImportMessage(res, "line %d: kind must be income or expense", lineNo)
			continue
		}
		amountRaw := strings.TrimSpace(cell(row, "amount"))
		amount, err := parseCSVAmount(amountRaw)
		if err != nil || amount <= 0 {
			res.Failed++
			addImportMessage(res, "line %d: invalid amount %q", lineNo, amountRaw)
			continue
		}
		rowCur := strings.ToUpper(cell(row, "currency"))
		if rowCur == "" {
			rowCur = base
		}
		if !resolver.has(rowCur) {
			// Auto-create unknown currency codes from CSV so nothing is silently dropped.
			if code, cerr := normalizeCurrencyCode(rowCur); cerr == nil {
				if _, ierr := tx.Exec(`INSERT INTO finance_currencies(code, name, symbol, decimals, created_at, updated_at) VALUES(?, ?, ?, 2, ?, ?)`, code, code, code, now, now); ierr == nil {
					resolver.currencies[code] = Currency{Code: code, Name: code, Symbol: code, Decimals: 2}
				}
			}
		}
		if !resolver.has(rowCur) {
			res.Failed++
			addImportMessage(res, "line %d: unknown currency %q", lineNo, rowCur)
			continue
		}
		walletName := cell(row, "wallet")
		if walletName == "" {
			walletName = strings.TrimSpace(defaultWallet)
		}
		if walletName == "" {
			walletName = "Cash"
		}
		wallet, ok := walletByName[strings.ToLower(walletName)]
		if !ok {
			exec, ierr := tx.Exec(`INSERT INTO finance_wallets(name, kind, currency, opening_balance, color, include_in_total, archived, sort_order, created_at, updated_at) VALUES(?, 'cash', ?, 0, '#4f46e5', 1, 0, 0, ?, ?)`, walletName, rowCur, now, now)
			if ierr != nil {
				res.Failed++
				addImportMessage(res, "line %d: could not create wallet: %v", lineNo, ierr)
				continue
			}
			wid, _ := exec.LastInsertId()
			wallet = Wallet{ID: wid, Name: walletName, Kind: "cash", Currency: rowCur, Color: "#4f46e5", IncludeInTotal: true}
			walletByName[strings.ToLower(walletName)] = wallet
		}
		// Prefer live rates, but exported base_amount/base_currency columns are a
		// reliable fallback when the importing database has no rates yet.
		rowBaseAmount := 0.0
		if rawBase := cell(row, "base_amount"); rawBase != "" && strings.EqualFold(cell(row, "base_currency"), base) {
			if parsed, perr := parseCSVAmount(rawBase); perr == nil && parsed > 0 {
				rowBaseAmount = parsed
			}
		}
		txAmount := amount
		if wallet.Currency != rowCur {
			if converted, _, _, _, ok := resolver.convert(amount, rowCur, wallet.Currency); ok {
				txAmount = converted
			} else if rowBaseAmount > 0 {
				rateFromBase, _, _, okBase := resolver.find(base, wallet.Currency)
				if !okBase {
					res.Failed++
					addImportMessage(res, "line %d: no rate from %s to wallet currency %s", lineNo, rowCur, wallet.Currency)
					continue
				}
				txAmount = resolver.round(wallet.Currency, rowBaseAmount*rateFromBase)
			} else {
				res.Failed++
				addImportMessage(res, "line %d: no rate from %s to wallet currency %s", lineNo, rowCur, wallet.Currency)
				continue
			}
		}
		baseAmount, baseRate, _, _, ok := resolver.convert(txAmount, wallet.Currency, base)
		if !ok {
			if rowBaseAmount > 0 && wallet.Currency == rowCur {
				baseAmount = resolver.round(base, rowBaseAmount)
				baseRate = baseAmount / txAmount
				ok = true
			}
		}
		if !ok {
			res.Failed++
			addImportMessage(res, "line %d: no rate from %s to %s", lineNo, wallet.Currency, base)
			continue
		}
		// Category / subcategory resolution and creation.
		catLabel := cell(row, "category")
		subLabel := cell(row, "subcategory")
		if catLabel != "" && subLabel == "" && (strings.Contains(catLabel, ">") || strings.Contains(catLabel, " / ")) {
			parts := strings.Split(strings.ReplaceAll(catLabel, ">", "/"), "/")
			clean := []string{}
			for _, part := range parts {
				if p := strings.TrimSpace(part); p != "" {
					clean = append(clean, p)
				}
			}
			if len(clean) > 0 {
				catLabel = clean[0]
				if len(clean) > 1 {
					subLabel = clean[len(clean)-1]
				}
			}
		}
		var catID int64
		if catLabel != "" {
			parentID, err := s.ensureCategoryTx(tx, catByName, catLabel, kind, 0)
			if err != nil {
				res.Failed++
				addImportMessage(res, "line %d: category %q: %v", lineNo, catLabel, err)
				continue
			}
			catID = parentID
			if subLabel != "" {
				childID, err := s.ensureCategoryTx(tx, catByName, subLabel, kind, parentID)
				if err != nil {
					res.Failed++
					addImportMessage(res, "line %d: subcategory %q: %v", lineNo, subLabel, err)
					continue
				}
				catID = childID
			}
		}
		var budgetID int64
		if bName := cell(row, "budget"); bName != "" {
			if id, ok := budgets[strings.ToLower(bName)]; ok {
				budgetID = id
			} else {
				addImportMessage(res, "line %d: budget %q not found; imported without budget link", lineNo, bName)
			}
		}
		merchant := cell(row, "merchant")
		notes := cell(row, "notes")
		hashInput := strings.Join([]string{date, kind, fmt.Sprintf("%.4f", amount), rowCur, strings.ToLower(walletName), strings.ToLower(catLabel + "/" + subLabel), strings.ToLower(merchant), notes}, "|")
		sum := sha256.Sum256([]byte(hashInput))
		hash := hex.EncodeToString(sum[:])
		if existingHashes[hash] {
			res.Skipped++
			continue
		}
		tr := Transaction{Kind: kind, Date: date, Amount: txAmount, Currency: wallet.Currency, BaseAmount: baseAmount, BaseRate: baseRate, WalletID: wallet.ID, CategoryID: catID, BudgetID: budgetID, Merchant: merchant, NotesMD: notes}
		if _, err := insertTransactionTx(tx, tr, hash, now, now); err != nil {
			res.Failed++
			addImportMessage(res, "line %d: %v", lineNo, err)
			continue
		}
		existingHashes[hash] = true
		res.Created++
	}
	if err := tx.Commit(); err != nil {
		return *res, err
	}
	return *res, nil
}

func normalizeCSVDate(raw string) string {
	raw = strings.TrimSpace(raw)
	if i := strings.IndexAny(raw, " T"); i > 0 {
		raw = raw[:i]
	}
	for _, layout := range []string{"2006-01-02", "2006/01/02", "02/01/2006", "01/02/2006", "02-01-2006", "2006.01.02"} {
		if t, err := time.Parse(layout, raw); err == nil {
			// Ambiguous slash layouts are parsed with the app's ISO default;
			// users should prefer YYYY-MM-DD for unambiguous CSVs.
			return t.Format(dateLayout)
		}
	}
	return raw
}

func normalizeCSVKind(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "income", "credit", "in", "deposit", "earning", "revenue", "+":
		return "income"
	case "expense", "debit", "out", "withdrawal", "spending", "spent", "-", "":
		// Empty kind defaults to expense for bank-statement style exports.
		if strings.TrimSpace(raw) == "" {
			return "expense"
		}
		return "expense"
	default:
		return ""
	}
}

func parseCSVAmount(raw string) (float64, error) {
	v := strings.TrimSpace(raw)
	v = strings.ReplaceAll(v, ",", "")
	v = strings.ReplaceAll(v, "_", "")
	v = strings.TrimLeft(v, "$€£¥₹৳₩₽₺₱฿₫₦₴₪₡₲₵₸₹")
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, errors.New("empty amount")
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, errors.New("invalid amount")
	}
	return f, nil
}

func (s *Service) listBudgetsByLowerName() (map[string]int64, error) {
	rows, err := s.db.DB().Query(`SELECT id, name, kind FROM finance_budgets ORDER BY enabled DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var id int64
		var name, kind string
		if err := rows.Scan(&id, &name, &kind); err != nil {
			return nil, err
		}
		out[strings.ToLower(name)] = id
		out[strings.ToLower(name)+"|"+kind] = id
	}
	return out, rows.Err()
}

// ensureCategoryTx finds or creates a category (optionally nested) inside an
// import transaction. catByName uses lower(name)|kind|parentID keys.
func (s *Service) ensureCategoryTx(tx *sql.Tx, catByName map[string]int64, name, kind string, parentID int64) (int64, error) {
	key := strings.ToLower(name) + "|" + kind + "|" + strconv.FormatInt(parentID, 10)
	if id, ok := catByName[key]; ok {
		return id, nil
	}
	// Accept an existing "both" kind category with the same name and parent.
	bothKey := strings.ToLower(name) + "|both|" + strconv.FormatInt(parentID, 10)
	if id, ok := catByName[bothKey]; ok {
		return id, nil
	}
	now := nowRFC()
	exec, err := tx.Exec(`INSERT INTO finance_categories(name, kind, parent_id, color, sort_order, created_at, updated_at) VALUES(?, ?, ?, '#64748b', 0, ?, ?)`, name, kind, nullID(parentID), now, now)
	if err != nil {
		return 0, err
	}
	id, err := exec.LastInsertId()
	if err != nil {
		return 0, err
	}
	catByName[key] = id
	return id, nil
}

func importDedupeHash(date, kind string, amount float64, currency string, walletID int64, merchant, notes string) string {
	payload := strings.Join([]string{date, kind, fmt.Sprintf("%.4f", amount), currency, strconv.FormatInt(walletID, 10), strings.ToLower(strings.TrimSpace(merchant)), strings.TrimSpace(notes)}, "|")
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}
