package money

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

func normalizeCurrencyCode(raw string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if len(code) < 3 || len(code) > 6 {
		return "", errors.New("currency code must be 3 to 6 letters")
	}
	for _, r := range code {
		if r < 'A' || r > 'Z' {
			return "", errors.New("currency code must contain only letters")
		}
	}
	return code, nil
}

func normalizeCurrencyInput(in CurrencyInput) (CurrencyInput, error) {
	code, err := normalizeCurrencyCode(in.Code)
	if err != nil {
		return in, err
	}
	in.Code = code
	if in.Name, err = normName(in.Name, "currency name", 100); err != nil {
		return in, err
	}
	if in.Symbol, err = normText(in.Symbol, 16, "currency symbol"); err != nil {
		return in, err
	}
	if in.Symbol == "" {
		in.Symbol = code
	}
	if in.Decimals < 0 || in.Decimals > 4 {
		return in, errors.New("decimals must be between 0 and 4")
	}
	return in, nil
}

func (s *Service) getCurrencyRow(code string) (Currency, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	var c Currency
	err := s.db.DB().QueryRow(`SELECT code, name, symbol, decimals, created_at, updated_at FROM finance_currencies WHERE code = ?`, code).
		Scan(&c.Code, &c.Name, &c.Symbol, &c.Decimals, &c.CreatedAt, &c.UpdatedAt)
	if err == sql.ErrNoRows {
		return Currency{}, fmt.Errorf("currency %s not found", code)
	}
	if err != nil {
		return Currency{}, err
	}
	c.IsBase = code == s.baseCurrency()
	return c, nil
}

// GetCurrency returns one currency with its live rate to the base currency.
func (s *Service) GetCurrency(code string) (Currency, error) {
	c, err := s.getCurrencyRow(code)
	if err != nil {
		return Currency{}, err
	}
	res, err := s.newRateResolver()
	if err != nil {
		return c, err
	}
	if c.IsBase {
		c.BaseRate = 1
		c.RateSource = "base"
	} else if rate, source, _, ok := res.find(c.Code, s.baseCurrency()); ok {
		c.BaseRate = rate
		c.RateSource = source
	} else {
		c.RateSource = "missing"
	}
	return c, nil
}

// ListCurrencies returns every currency ordered with the base currency first.
func (s *Service) ListCurrencies() ([]Currency, error) {
	res, err := s.newRateResolver()
	if err != nil {
		return nil, err
	}
	rows, err := s.db.DB().Query(`SELECT code, name, symbol, decimals, created_at, updated_at FROM finance_currencies ORDER BY code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Currency{}
	for rows.Next() {
		var c Currency
		if err := rows.Scan(&c.Code, &c.Name, &c.Symbol, &c.Decimals, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.IsBase = c.Code == res.base
		if c.IsBase {
			c.BaseRate = 1
			c.RateSource = "base"
		} else if rate, source, _, ok := res.find(c.Code, res.base); ok {
			c.BaseRate = rate
			c.RateSource = source
		} else {
			c.RateSource = "missing"
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsBase != out[j].IsBase {
			return out[i].IsBase
		}
		return out[i].Code < out[j].Code
	})
	return out, nil
}

// CreateCurrency adds a custom currency. It is immediately usable for wallets
// and budgets; add a manual rate or run auto sync to convert it.
func (s *Service) CreateCurrency(in CurrencyInput) (Currency, error) {
	in, err := normalizeCurrencyInput(in)
	if err != nil {
		return Currency{}, err
	}
	now := nowRFC()
	if _, err := s.db.DB().Exec(`INSERT INTO finance_currencies(code, name, symbol, decimals, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`,
		in.Code, in.Name, in.Symbol, in.Decimals, now, now); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return Currency{}, fmt.Errorf("currency %s already exists", in.Code)
		}
		return Currency{}, err
	}
	return s.GetCurrency(in.Code)
}

// UpdateCurrency edits a currency's name, symbol or decimals.
func (s *Service) UpdateCurrency(in CurrencyInput) (Currency, error) {
	in, err := normalizeCurrencyInput(in)
	if err != nil {
		return Currency{}, err
	}
	if _, err := s.getCurrencyRow(in.Code); err != nil {
		return Currency{}, err
	}
	if _, err := s.db.DB().Exec(`UPDATE finance_currencies SET name = ?, symbol = ?, decimals = ?, updated_at = ? WHERE code = ?`,
		in.Name, in.Symbol, in.Decimals, nowRFC(), in.Code); err != nil {
		return Currency{}, err
	}
	if in.Code == s.baseCurrency() || in.Decimals != 2 {
		_ = s.rebuildBaseAmounts()
	}
	return s.GetCurrency(in.Code)
}

// DeleteCurrency removes a currency that is not used by any records and is not
// the base currency.
func (s *Service) DeleteCurrency(code string) error {
	code, err := normalizeCurrencyCode(code)
	if err != nil {
		return err
	}
	if _, err := s.getCurrencyRow(code); err != nil {
		return err
	}
	if code == s.baseCurrency() {
		return errors.New("the base currency cannot be deleted; change the base currency first")
	}
	for _, q := range []string{
		`SELECT COUNT(*) FROM finance_wallets WHERE currency = ?`,
		`SELECT COUNT(*) FROM finance_transactions WHERE currency = ?`,
		`SELECT COUNT(*) FROM finance_budgets WHERE currency = ?`,
		`SELECT COUNT(*) FROM finance_subscriptions WHERE currency = ?`,
		`SELECT COUNT(*) FROM finance_plan_items WHERE currency = ?`,
	} {
		var n int
		if err := s.db.DB().QueryRow(q, code).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("currency %s is still used by existing records", code)
		}
	}
	_, err = s.db.DB().Exec(`DELETE FROM finance_currencies WHERE code = ?`, code)
	return err
}

// --- Rates ---

const rateSelect = `SELECT id, base_code, quote_code, rate, source, fetched_at, updated_at FROM finance_rates`

func scanRate(sc rowScanner) (ExchangeRate, error) {
	var r ExchangeRate
	if err := sc.Scan(&r.ID, &r.BaseCode, &r.QuoteCode, &r.Rate, &r.Source, &r.FetchedAt, &r.UpdatedAt); err != nil {
		return r, err
	}
	if r.Rate > 0 {
		r.InverseRate = 1 / r.Rate
	}
	return r, nil
}

func (s *Service) getRateRow(id int64) (ExchangeRate, error) {
	if id <= 0 {
		return ExchangeRate{}, errors.New("rate not found")
	}
	r, err := scanRate(s.db.DB().QueryRow(rateSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return ExchangeRate{}, errors.New("rate not found")
	}
	return r, err
}

// GetRate returns one stored exchange rate by id (used by AI/MCP snapshots).
func (s *Service) GetRate(id int64) (ExchangeRate, error) {
	return s.getRateRow(id)
}

// ListRates returns every stored direct conversion pair, manual first.
func (s *Service) ListRates() ([]ExchangeRate, error) {
	rows, err := s.db.DB().Query(rateSelect + ` ORDER BY CASE source WHEN 'manual' THEN 0 ELSE 1 END, base_code, quote_code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ExchangeRate{}
	for rows.Next() {
		r, err := scanRate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveRate upserts a manual exchange rate. Manual rows always override auto
// rows for the same pair until deleted.
func (s *Service) SaveRate(in RateInput) (ExchangeRate, error) {
	base, err := normalizeCurrencyCode(in.BaseCode)
	if err != nil {
		return ExchangeRate{}, fmt.Errorf("base currency: %w", err)
	}
	quote, err := normalizeCurrencyCode(in.QuoteCode)
	if err != nil {
		return ExchangeRate{}, fmt.Errorf("quote currency: %w", err)
	}
	if base == quote {
		return ExchangeRate{}, errors.New("base and quote currency must differ")
	}
	if !finite(in.Rate) || in.Rate <= 0 {
		return ExchangeRate{}, errors.New("rate must be more than zero")
	}
	if _, err := s.getCurrencyRow(base); err != nil {
		return ExchangeRate{}, err
	}
	if _, err := s.getCurrencyRow(quote); err != nil {
		return ExchangeRate{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return ExchangeRate{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var id int64
	err = tx.QueryRow(`SELECT id FROM finance_rates WHERE base_code = ? AND quote_code = ?`, base, quote).Scan(&id)
	switch {
	case err == sql.ErrNoRows:
		res, ierr := tx.Exec(`INSERT INTO finance_rates(base_code, quote_code, rate, source, fetched_at, updated_at) VALUES(?, ?, ?, 'manual', '', ?)`,
			base, quote, in.Rate, now)
		if ierr != nil {
			return ExchangeRate{}, ierr
		}
		id, err = res.LastInsertId()
		if err != nil {
			return ExchangeRate{}, err
		}
	case err != nil:
		return ExchangeRate{}, err
	default:
		if _, err := tx.Exec(`UPDATE finance_rates SET rate = ?, source = 'manual', fetched_at = '', updated_at = ? WHERE id = ?`, in.Rate, now, id); err != nil {
			return ExchangeRate{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return ExchangeRate{}, err
	}
	if err := s.rebuildBaseAmounts(); err != nil {
		return ExchangeRate{}, err
	}
	return s.getRateRow(id)
}

// DeleteRate removes a stored manual or auto rate and refreshes base snapshots.
func (s *Service) DeleteRate(id int64) error {
	if _, err := s.getRateRow(id); err != nil {
		return err
	}
	if _, err := s.db.DB().Exec(`DELETE FROM finance_rates WHERE id = ?`, id); err != nil {
		return err
	}
	return s.rebuildBaseAmounts()
}

// SyncRates fetches automatic rates for the base currency from the configured
// free providers, never overwriting manual overrides. Provider failures are
// reported in RateSyncResult.Error without discarding existing rates.
func (s *Service) SyncRates(ctx context.Context) (RateSyncResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	settings, err := s.GetSettings()
	if err != nil {
		return RateSyncResult{}, err
	}
	base := settings.BaseCurrency
	result := RateSyncResult{SyncedAt: nowRFC()}
	fetched, providers, fetchErr := s.fetchRates(ctx, base)
	result.Providers = providers
	if fetchErr != nil {
		result.Error = fetchErr.Error()
		_ = s.db.SetSetting(settingLastRateSyncAt, result.SyncedAt)
		_ = s.db.SetSetting(settingLastRateStatus, "error")
		_ = s.db.SetSetting(settingLastRateError, result.Error)
		return result, nil
	}
	known, err := s.currencyMap()
	if err != nil {
		return RateSyncResult{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return RateSyncResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	for code, rate := range fetched {
		if code == base || rate <= 0 || !finite(rate) {
			continue
		}
		if _, ok := known[code]; !ok {
			result.Skipped++
			continue
		}
		var id int64
		var source string
		err := tx.QueryRow(`SELECT id, source FROM finance_rates WHERE base_code = ? AND quote_code = ?`, base, code).Scan(&id, &source)
		switch {
		case err == sql.ErrNoRows:
			if _, err := tx.Exec(`INSERT INTO finance_rates(base_code, quote_code, rate, source, fetched_at, updated_at) VALUES(?, ?, ?, 'auto', ?, ?)`,
				base, code, rate, now, now); err != nil {
				return RateSyncResult{}, err
			}
			result.Updated++
		case err != nil:
			return RateSyncResult{}, err
		case source == "manual":
			result.Skipped++
		default:
			if _, err := tx.Exec(`UPDATE finance_rates SET rate = ?, source = 'auto', fetched_at = ?, updated_at = ? WHERE id = ?`, rate, now, now, id); err != nil {
				return RateSyncResult{}, err
			}
			result.Updated++
		}
	}
	if err := tx.Commit(); err != nil {
		return RateSyncResult{}, err
	}
	if result.Updated > 0 {
		if err := s.rebuildBaseAmounts(); err != nil {
			return RateSyncResult{}, err
		}
	}
	status := "ok"
	if len(providers) == 0 {
		status = "ok (no matching currencies)"
	}
	_ = s.db.SetSetting(settingLastRateSyncAt, result.SyncedAt)
	_ = s.db.SetSetting(settingLastRateStatus, status)
	_ = s.db.SetSetting(settingLastRateError, "")
	return result, nil
}

// EnsureCurrency creates a currency row when missing (used by imports).
func (s *Service) ensureCurrencyTx(tx *sql.Tx, code, name, symbol string, decimals int) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return errors.New("currency code is required")
	}
	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM finance_currencies WHERE code = ?`, code).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if name == "" {
		name = code
	}
	if symbol == "" {
		symbol = code
	}
	if decimals < 0 || decimals > 4 {
		decimals = 2
	}
	if decimals == 0 && symbol == code && name == code {
		decimals = 2
	}
	now := nowRFC()
	_, err := tx.Exec(`INSERT INTO finance_currencies(code, name, symbol, decimals, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`,
		code, name, symbol, decimals, now, now)
	return err
}

func formatRateForDebug(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

var _ = math.Round
