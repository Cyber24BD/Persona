package money

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"persona/internal/store"
)

const (
	moduleName = "money"
	dateLayout = "2006-01-02"
	timeLayout = "15:04"
	maxName    = 200
	maxNotes   = 20000
	maxURL     = 2048

	settingBaseCurrency   = "money_base_currency"
	settingAutoRates      = "money_auto_rates"
	settingLastRateSyncAt = "money_last_rate_sync_at"
	settingLastRateStatus = "money_last_rate_sync_status"
	settingLastRateError  = "money_last_rate_sync_error"

	rateSyncInterval = 6 * time.Hour
	rateRetryDelay   = time.Hour
	scheduleTick     = 30 * time.Second
)

var defaultRateEndpoints = []string{
	"https://api.frankfurter.app/latest?from={base}",
	"https://open.er-api.com/v6/latest/{base}",
}

// Reminder is emitted for auto-shown budget windows and subscription cancel /
// renewal deadlines. main.go forwards it to native/in-app notifications.
type Reminder struct {
	Kind     string `json:"kind"` // budget_active, subscription_cancel
	EntityID int64  `json:"entityId"`
	Title    string `json:"title"`
	Message  string `json:"message"`
	DueDate  string `json:"dueDate"`
	DueTime  string `json:"dueTime"`
}

// Service owns the personal money workspace: wallets, flexible categories,
// income/expense transactions, transfers, multi-currency rates, budgets,
// subscriptions, flexible plans, deep analysis and import/export.
type Service struct {
	db            *store.Store
	now           func() time.Time
	client        *http.Client
	rateEndpoints []string
	reminderHook  func(Reminder)
	changedHook   func(action string, id int64)
	hookMu        sync.RWMutex
	scheduleMu    sync.Mutex
	bgMu          sync.Mutex
	bgCancel      context.CancelFunc
	bgDone        chan struct{}

	analysisMu      sync.Mutex
	analysisVersion uint64
	analysisKey     string
	analysisCache   *Analysis
}

// NewService builds the money service over the shared store.
func NewService(st *store.Store) *Service {
	return &Service{
		db:            st,
		now:           time.Now,
		client:        &http.Client{Timeout: 12 * time.Second},
		rateEndpoints: append([]string(nil), defaultRateEndpoints...),
	}
}

// SetReminderHook wires notification delivery.
func (s *Service) SetReminderHook(fn func(Reminder)) {
	s.hookMu.Lock()
	s.reminderHook = fn
	s.hookMu.Unlock()
}

// SetChangedHook wires internal scheduler changes to the UI refresh event.
func (s *Service) SetChangedHook(fn func(action string, id int64)) {
	s.hookMu.Lock()
	s.changedHook = fn
	s.hookMu.Unlock()
}

func (s *Service) emitReminder(r Reminder) {
	s.hookMu.RLock()
	fn := s.reminderHook
	s.hookMu.RUnlock()
	if fn != nil {
		fn(r)
	}
}

func (s *Service) emitChanged(action string, id int64) {
	s.hookMu.RLock()
	fn := s.changedHook
	s.hookMu.RUnlock()
	if fn != nil {
		fn(action, id)
	}
}

// SetRateEndpoints overrides the auto-rate provider templates for tests or
// self-hosted rate services. Templates use {base}.
func (s *Service) SetRateEndpoints(endpoints []string) {
	clean := make([]string, 0, len(endpoints))
	for _, ep := range endpoints {
		if v := strings.TrimSpace(ep); v != "" {
			clean = append(clean, v)
		}
	}
	if len(clean) > 0 {
		s.rateEndpoints = clean
	}
}

func nowRFC() string { return time.Now().UTC().Format(time.RFC3339) }

func todayLocal(now time.Time) string { return now.Format(dateLayout) }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func validHex(s string) bool {
	if len(s) != 4 && len(s) != 7 {
		return false
	}
	if s[0] != '#' {
		return false
	}
	for _, r := range s[1:] {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func cleanColor(raw, fallback string) string {
	v := strings.TrimSpace(raw)
	if v == "" {
		v = fallback
	}
	if !validHex(v) {
		return fallback
	}
	return v
}

func normText(raw string, max int, field string) (string, error) {
	v := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n"))
	if utf8.RuneCountInString(v) > max {
		return "", fmt.Errorf("%s is too long (max %d characters)", field, max)
	}
	return v, nil
}

func normName(raw, field string, max int) (string, error) {
	v, err := normText(raw, max, field)
	if err != nil {
		return "", err
	}
	if v == "" {
		return "", fmt.Errorf("%s is required", field)
	}
	return v, nil
}

func validDate(v string) bool {
	if len(v) != 10 {
		return false
	}
	_, err := time.Parse(dateLayout, v)
	return err == nil
}

func normDate(raw, field string, fallback string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		v = fallback
	}
	if !validDate(v) {
		return "", fmt.Errorf("%s must use YYYY-MM-DD", field)
	}
	return v, nil
}

func normOptionalDate(raw, field string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", nil
	}
	if !validDate(v) {
		return "", fmt.Errorf("%s must use YYYY-MM-DD", field)
	}
	return v, nil
}

func validTime(v string) bool {
	if len(v) != 5 || v[2] != ':' {
		return false
	}
	_, err := time.Parse(timeLayout, v)
	return err == nil
}

func normOptionalTime(raw, field string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", nil
	}
	if !validTime(v) {
		return "", fmt.Errorf("%s must use HH:MM", field)
	}
	return v, nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func roundTo(v float64, decimals int) float64 {
	if decimals < 0 {
		decimals = 0
	}
	if decimals > 6 {
		decimals = 6
	}
	p := math.Pow10(decimals)
	return math.Round(v*p) / p
}

func escapeLike(v string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(v)
}

func positiveID(id int64) int64 {
	if id < 0 {
		return 0
	}
	return id
}

func (s *Service) logActivity(tx *sql.Tx, id int64, kind, message string) error {
	_, err := tx.Exec(`INSERT INTO activity_log(entity_module, entity_id, kind, message, actor, created_at) VALUES(?, ?, ?, ?, 'user', ?)`,
		moduleName, id, kind, message, nowRFC())
	return err
}

// --- Settings ---

func (s *Service) readSetting(key, fallback string) string {
	v, ok, err := s.db.GetSetting(key)
	if err != nil || !ok {
		return fallback
	}
	return v
}

func (s *Service) baseCurrency() string {
	code := strings.ToUpper(strings.TrimSpace(s.readSetting(settingBaseCurrency, "USD")))
	if code == "" {
		code = "USD"
	}
	return code
}

// GetSettings returns reporting-currency behavior.
func (s *Service) GetSettings() (Settings, error) {
	out := Settings{
		BaseCurrency:       s.baseCurrency(),
		AutoRatesEnabled:   s.readSetting(settingAutoRates, "1") == "1",
		LastRateSyncAt:     s.readSetting(settingLastRateSyncAt, ""),
		LastRateSyncStatus: s.readSetting(settingLastRateStatus, ""),
		LastRateSyncError:  s.readSetting(settingLastRateError, ""),
	}
	res, err := s.newRateResolver()
	if err != nil {
		return out, err
	}
	if c, ok := res.currencies[out.BaseCurrency]; ok {
		out.BaseCurrencySymbol = c.Symbol
		out.BaseCurrencyDecimal = c.Decimals
	} else {
		out.BaseCurrencySymbol = out.BaseCurrency
		out.BaseCurrencyDecimal = 2
	}
	return out, nil
}

// SaveSettings changes the base (reporting) currency and/or auto-rate setting.
// Changing the base currency requires rates for every currency currently used
// by transactions so base snapshots can be rebuilt without losing value.
func (s *Service) SaveSettings(in SettingsInput) (Settings, error) {
	cur, err := s.GetSettings()
	if err != nil {
		return Settings{}, err
	}
	nextBase := strings.ToUpper(strings.TrimSpace(in.BaseCurrency))
	if nextBase == "" {
		nextBase = cur.BaseCurrency
	}
	res, err := s.newRateResolver()
	if err != nil {
		return Settings{}, err
	}
	if _, ok := res.currencies[nextBase]; !ok {
		return Settings{}, fmt.Errorf("currency %s does not exist", nextBase)
	}
	if nextBase != cur.BaseCurrency {
		rows, err := s.db.DB().Query(`SELECT DISTINCT currency FROM finance_transactions UNION SELECT DISTINCT currency FROM finance_wallets UNION SELECT DISTINCT currency FROM finance_budgets`)
		if err != nil {
			return Settings{}, err
		}
		var used []string
		for rows.Next() {
			var code string
			if err := rows.Scan(&code); err != nil {
				_ = rows.Close()
				return Settings{}, err
			}
			used = append(used, code)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return Settings{}, err
		}
		_ = rows.Close()
		for _, code := range used {
			if code == nextBase {
				continue
			}
			if _, _, _, ok := res.find(code, nextBase); !ok {
				return Settings{}, fmt.Errorf("no exchange rate from %s to %s; add a manual rate before changing the base currency", code, nextBase)
			}
		}
	}
	if err := s.db.SetSetting(settingBaseCurrency, nextBase); err != nil {
		return Settings{}, err
	}
	if err := s.db.SetSetting(settingAutoRates, boolSetting(in.AutoRatesEnabled)); err != nil {
		return Settings{}, err
	}
	if nextBase != cur.BaseCurrency {
		if err := s.rebuildBaseAmounts(); err != nil {
			return Settings{}, err
		}
	}
	return s.GetSettings()
}

func boolSetting(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// --- Rate resolver ---

type rateEdge struct {
	to     string
	rate   float64
	source string
	manual bool
}

type rateResolver struct {
	edges      map[string][]rateEdge
	currencies map[string]Currency
	base       string
}

func (s *Service) newRateResolver() (*rateResolver, error) {
	base := s.baseCurrency()
	r := &rateResolver{edges: map[string][]rateEdge{}, currencies: map[string]Currency{}, base: base}
	crows, err := s.db.DB().Query(`SELECT code, name, symbol, decimals FROM finance_currencies`)
	if err != nil {
		return nil, err
	}
	for crows.Next() {
		var c Currency
		if err := crows.Scan(&c.Code, &c.Name, &c.Symbol, &c.Decimals); err != nil {
			_ = crows.Close()
			return nil, err
		}
		r.currencies[c.Code] = c
	}
	if err := crows.Err(); err != nil {
		_ = crows.Close()
		return nil, err
	}
	_ = crows.Close()

	rows, err := s.db.DB().Query(`SELECT base_code, quote_code, rate, source FROM finance_rates ORDER BY source DESC, id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var from, to, source string
		var rate float64
		if err := rows.Scan(&from, &to, &rate, &source); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if rate <= 0 || from == to {
			continue
		}
		manual := source == "manual"
		r.addEdge(from, to, rate, source, manual)
		r.addEdge(to, from, 1/rate, source, manual)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	// Manual edges first, then direct over inverse, then a stable order.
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
	return r, nil
}

func (r *rateResolver) addEdge(from, to string, rate float64, source string, manual bool) {
	if from == "" || to == "" || from == to || rate <= 0 || !finite(rate) {
		return
	}
	r.edges[from] = append(r.edges[from], rateEdge{to: to, rate: rate, source: source, manual: manual})
}

func (r *rateResolver) round(code string, v float64) float64 {
	d := 2
	if c, ok := r.currencies[code]; ok {
		d = c.Decimals
	}
	return roundTo(v, d)
}

func (r *rateResolver) has(code string) bool {
	_, ok := r.currencies[code]
	return ok
}

// find returns the effective rate from -> to. It prefers direct manual rates,
// then direct auto rates, then inverse rates, then the shortest manual-first
// multi-hop path (for example USD -> EUR -> BDT).
func (r *rateResolver) find(from, to string) (rate float64, source string, path string, ok bool) {
	from = strings.ToUpper(strings.TrimSpace(from))
	to = strings.ToUpper(strings.TrimSpace(to))
	if from == "" || to == "" {
		return 0, "missing", "", false
	}
	if from == to {
		return 1, "same", from, true
	}
	if !r.has(from) || !r.has(to) {
		return 0, "missing", "", false
	}
	type state struct {
		code   string
		rate   float64
		path   []string
		manual bool
		hops   int
	}
	visited := map[string]bool{from: true}
	queue := []state{{code: from, rate: 1, path: []string{from}}}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, edge := range r.edges[cur.code] {
			if visited[edge.to] {
				continue
			}
			next := state{
				code:   edge.to,
				rate:   cur.rate * edge.rate,
				path:   append(append([]string(nil), cur.path...), edge.to),
				manual: cur.manual || edge.manual,
				hops:   cur.hops + 1,
			}
			if edge.to == to {
				src := "auto"
				if next.manual {
					src = "manual"
				}
				if len(next.path) > 2 {
					src = "cross_" + src
				} else if !edge.manual && len(next.path) == 2 && cur.hops == 0 {
					// An inverse edge has the same source as the stored row.
					src = edge.source
					if edge.source == "" {
						src = "auto"
					}
				}
				return next.rate, src, strings.Join(next.path, " -> "), true
			}
			visited[edge.to] = true
			queue = append(queue, next)
		}
	}
	return 0, "missing", "", false
}

func (r *rateResolver) convert(amount float64, from, to string) (converted, rate float64, source, path string, ok bool) {
	rate, source, path, ok = r.find(from, to)
	if !ok {
		return 0, 0, source, path, false
	}
	return r.round(to, amount*rate), rate, source, path, true
}

// ConvertCurrency converts an amount using the live rate graph.
func (s *Service) ConvertCurrency(in ConvertInput) (ConvertResult, error) {
	from := strings.ToUpper(strings.TrimSpace(in.From))
	to := strings.ToUpper(strings.TrimSpace(in.To))
	if !finite(in.Amount) {
		return ConvertResult{}, errors.New("amount must be a finite number")
	}
	if from == "" || to == "" {
		return ConvertResult{}, errors.New("from and to currencies are required")
	}
	res, err := s.newRateResolver()
	if err != nil {
		return ConvertResult{}, err
	}
	rate, source, path, ok := res.find(from, to)
	if !ok {
		return ConvertResult{Amount: in.Amount, From: from, To: to, Source: "missing", RateMissing: true}, nil
	}
	return ConvertResult{
		Amount:    in.Amount,
		From:      from,
		To:        to,
		Rate:      rate,
		Converted: res.round(to, in.Amount*rate),
		Source:    source,
		Path:      path,
	}, nil
}

// rebuildBaseAmounts refreshes the reporting-currency snapshot on every
// transaction after rates or the base currency change.
func (s *Service) rebuildBaseAmounts() error {
	res, err := s.newRateResolver()
	if err != nil {
		return err
	}
	type row struct {
		id       int64
		amount   float64
		currency string
		oldRate  float64
	}
	rows, err := s.db.DB().Query(`SELECT id, amount, currency, base_rate FROM finance_transactions`)
	if err != nil {
		return err
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.amount, &r.currency, &r.oldRate); err != nil {
			_ = rows.Close()
			return err
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	if len(list) == 0 {
		return nil
	}
	rates := map[string]float64{}
	for _, r := range list {
		if _, ok := rates[r.currency]; ok {
			continue
		}
		rate, _, _, found := res.find(r.currency, res.base)
		if !found {
			rate = r.oldRate
			if rate <= 0 {
				rate = 1
			}
		}
		rates[r.currency] = rate
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.Prepare(`UPDATE finance_transactions SET base_amount = ?, base_rate = ? WHERE id = ?`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, r := range list {
		rate := rates[r.currency]
		base := res.round(res.base, r.amount*rate)
		if _, err := stmt.Exec(base, rate, r.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// --- Generic SQL helpers ---

type rowScanner interface {
	Scan(dest ...any) error
}

func (s *Service) currencyMap() (map[string]Currency, error) {
	rows, err := s.db.DB().Query(`SELECT code, name, symbol, decimals, created_at, updated_at FROM finance_currencies`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Currency{}
	for rows.Next() {
		var c Currency
		if err := rows.Scan(&c.Code, &c.Name, &c.Symbol, &c.Decimals, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out[c.Code] = c
	}
	return out, rows.Err()
}

// --- Background scheduler ---

// StartBackground starts the 30-second scanner for subscription charges,
// cancel/renewal reminders, budget display reminders and automatic rate sync.
func (s *Service) StartBackground() {
	s.bgMu.Lock()
	defer s.bgMu.Unlock()
	if s.bgCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.bgCancel = cancel
	s.bgDone = done
	go func() {
		defer close(done)
		timer := time.NewTimer(scheduleTick)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				s.RunScheduledAt(s.now())
				timer.Reset(scheduleTick)
			}
		}
	}()
}

// StopBackground stops the background scanner and waits briefly for it.
func (s *Service) StopBackground() {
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
		case <-time.After(2 * time.Second):
		}
	}
}

// RunScheduledAt runs one scheduler pass (also used by tests and a manual
// "run now" action). It returns reminders fired and subscription charges posted.
func (s *Service) RunScheduledAt(now time.Time) ([]Reminder, int) {
	s.scheduleMu.Lock()
	defer s.scheduleMu.Unlock()
	var reminders []Reminder
	posted, _ := s.ProcessDueSubscriptionsAt(now)
	if posted > 0 {
		s.emitChanged("subscription_posted", 0)
	}
	postedRules, _ := s.ProcessDueRecurringRulesAt(now)
	if postedRules > 0 {
		s.emitChanged("recurring_posted", 0)
	}
	subReminders, _ := s.CheckSubscriptionRemindersAt(now)
	recurringReminders, _ := s.CheckRecurringRuleRemindersAt(now)
	budgetReminders, _ := s.CheckBudgetRemindersAt(now)
	reminders = append(reminders, subReminders...)
	reminders = append(reminders, recurringReminders...)
	reminders = append(reminders, budgetReminders...)
	for _, r := range reminders {
		s.emitReminder(r)
		s.emitChanged("reminder", r.EntityID)
	}
	s.maybeAutoSyncRates(now)
	return reminders, posted
}

func (s *Service) maybeAutoSyncRates(now time.Time) {
	if s.readSetting(settingAutoRates, "1") != "1" {
		return
	}
	lastRaw := s.readSetting(settingLastRateSyncAt, "")
	wait := rateSyncInterval
	status := s.readSetting(settingLastRateStatus, "")
	if strings.HasPrefix(status, "error") {
		wait = rateRetryDelay
	}
	if lastRaw != "" {
		if last, err := time.Parse(time.RFC3339, lastRaw); err == nil && now.Sub(last) < wait && now.Sub(last) >= 0 {
			return
		}
	}
	_, _ = s.SyncRates(context.Background())
}

// EncodeJSON is a small helper for export/import tests and adapters.
func EncodeJSON(v any) ([]byte, error) { return json.Marshal(v) }

// rateResponse is parsed leniently from Frankfurter and open.er-api responses.
type rateResponse struct {
	Base  string             `json:"base"`
	Rates map[string]float64 `json:"rates"`
}

func (s *Service) fetchRates(ctx context.Context, base string) (map[string]float64, []string, error) {
	out := map[string]float64{}
	var providers []string
	var lastErr error
	for _, template := range s.rateEndpoints {
		u := strings.ReplaceAll(template, "{base}", url.PathEscape(base))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Accept", "application/json")
		resp, err := s.client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("rate provider returned HTTP %d", resp.StatusCode)
			continue
		}
		var parsed rateResponse
		if err := json.Unmarshal(body, &parsed); err != nil {
			lastErr = err
			continue
		}
		host, _ := url.Parse(u)
		label := "rates"
		if host != nil && host.Host != "" {
			label = host.Host
		}
		added := 0
		for code, rate := range parsed.Rates {
			code = strings.ToUpper(strings.TrimSpace(code))
			if code == "" || code == base || rate <= 0 || !finite(rate) {
				continue
			}
			if _, exists := out[code]; !exists {
				added++
			}
			out[code] = rate
		}
		if added > 0 {
			providers = append(providers, label)
		}
	}
	if len(out) == 0 {
		if lastErr == nil {
			lastErr = errors.New("rate provider returned no usable rates")
		}
		return nil, providers, lastErr
	}
	return out, providers, nil
}
