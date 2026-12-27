package money

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

const walletSelect = `SELECT w.id, w.name, w.kind, w.currency, w.opening_balance, w.institution, w.color, w.icon,
	w.include_in_total, w.archived, w.notes, w.sort_order, w.created_at, w.updated_at FROM finance_wallets w`

func scanWallet(sc rowScanner) (Wallet, error) {
	var w Wallet
	var include, archived int
	if err := sc.Scan(&w.ID, &w.Name, &w.Kind, &w.Currency, &w.OpeningBalance, &w.Institution, &w.Color, &w.Icon,
		&include, &archived, &w.Notes, &w.SortOrder, &w.CreatedAt, &w.UpdatedAt); err != nil {
		return Wallet{}, err
	}
	w.IncludeInTotal = include != 0
	w.Archived = archived != 0
	return w, nil
}

func (s *Service) walletBalanceMap() (map[int64]float64, error) {
	out := map[int64]float64{}
	rows, err := s.db.DB().Query(`SELECT wallet_id, SUM(CASE WHEN kind = 'income' THEN amount ELSE -amount END) FROM finance_transactions GROUP BY wallet_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var sum float64
		if err := rows.Scan(&id, &sum); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out[id] += sum
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	rows, err = s.db.DB().Query(`SELECT from_wallet_id, SUM(from_amount + fee) FROM finance_transfers GROUP BY from_wallet_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var sum float64
		if err := rows.Scan(&id, &sum); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out[id] -= sum
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	rows, err = s.db.DB().Query(`SELECT to_wallet_id, SUM(to_amount) FROM finance_transfers GROUP BY to_wallet_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var sum float64
		if err := rows.Scan(&id, &sum); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out[id] += sum
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return out, nil
}

func (s *Service) decorateWalletBalances(res *rateResolver, balances map[int64]float64, wallets []Wallet) {
	for i := range wallets {
		w := &wallets[i]
		w.Balance = res.round(w.Currency, w.OpeningBalance+balances[w.ID])
		if converted, _, _, _, ok := res.convert(w.Balance, w.Currency, res.base); ok {
			w.BalanceBase = converted
		}
	}
}

func normalizeWalletInput(in WalletInput) (WalletInput, error) {
	var err error
	if in.Name, err = normName(in.Name, "wallet name", maxName); err != nil {
		return in, err
	}
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	if in.Kind == "" {
		in.Kind = "cash"
	}
	if len(in.Kind) > 40 {
		return in, errors.New("wallet kind is too long")
	}
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	if !finite(in.OpeningBalance) {
		return in, errors.New("opening balance must be a finite number")
	}
	if in.Institution, err = normText(in.Institution, maxName, "institution"); err != nil {
		return in, err
	}
	if in.Icon, err = normText(in.Icon, 40, "wallet icon"); err != nil {
		return in, err
	}
	if in.Notes, err = normText(in.Notes, maxNotes, "notes"); err != nil {
		return in, err
	}
	in.Color = cleanColor(in.Color, "#4f46e5")
	return in, nil
}

// ListWallets returns wallets with live derived balances in wallet and base currency.
func (s *Service) ListWallets(includeArchived bool) ([]Wallet, error) {
	res, err := s.newRateResolver()
	if err != nil {
		return nil, err
	}
	q := walletSelect
	if !includeArchived {
		q += ` WHERE w.archived = 0`
	}
	q += ` ORDER BY w.archived, w.sort_order, w.name COLLATE NOCASE, w.id`
	rows, err := s.db.DB().Query(q)
	if err != nil {
		return nil, err
	}
	out := []Wallet{}
	for rows.Next() {
		w, err := scanWallet(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	balances, err := s.walletBalanceMap()
	if err != nil {
		return nil, err
	}
	s.decorateWalletBalances(res, balances, out)
	return out, nil
}

// GetWallet returns one wallet with its derived balance.
func (s *Service) GetWallet(id int64) (Wallet, error) {
	if id <= 0 {
		return Wallet{}, errors.New("wallet not found")
	}
	w, err := scanWallet(s.db.DB().QueryRow(walletSelect+` WHERE w.id = ?`, id))
	if err == sql.ErrNoRows {
		return Wallet{}, errors.New("wallet not found")
	}
	if err != nil {
		return Wallet{}, err
	}
	res, err := s.newRateResolver()
	if err != nil {
		return Wallet{}, err
	}
	balances, err := s.walletBalanceMap()
	if err != nil {
		return Wallet{}, err
	}
	list := []Wallet{w}
	s.decorateWalletBalances(res, balances, list)
	return list[0], nil
}

func (s *Service) defaultWalletRow() (Wallet, error) {
	w, err := scanWallet(s.db.DB().QueryRow(walletSelect + ` WHERE w.archived = 0 ORDER BY w.sort_order, w.id LIMIT 1`))
	if err == sql.ErrNoRows {
		return Wallet{}, errors.New("no wallet found; create a wallet first")
	}
	return w, err
}

func (s *Service) resolveWalletForWrite(walletID int64) (Wallet, error) {
	if walletID > 0 {
		return s.GetWallet(walletID)
	}
	return s.defaultWalletRow()
}

func (s *Service) autoCreateDefaultWallet(res *rateResolver) (Wallet, error) {
	currency := res.base
	if !res.has(currency) {
		if list, err := s.ListCurrencies(); err == nil && len(list) > 0 {
			currency = list[0].Code
		} else {
			return Wallet{}, errors.New("no currencies exist; add a currency first")
		}
	}
	now := nowRFC()
	// Round the opening balance to the base currency precision.
	var symbol string
	decimals := 2
	if c, ok := res.currencies[currency]; ok {
		symbol = c.Symbol
		decimals = c.Decimals
	}
	_ = symbol
	_ = decimals
	if _, err := s.db.DB().Exec(`INSERT INTO finance_wallets(name, kind, currency, opening_balance, color, include_in_total, archived, sort_order, created_at, updated_at) VALUES('Cash', 'cash', ?, 0, '#4f46e5', 1, 0, 0, ?, ?)`,
		currency, now, now); err != nil {
		return Wallet{}, err
	}
	return s.defaultWalletRow()
}

// CreateWallet adds a place where money lives.
func (s *Service) CreateWallet(in WalletInput) (Wallet, error) {
	in.ID = 0
	in, err := normalizeWalletInput(in)
	if err != nil {
		return Wallet{}, err
	}
	res, err := s.newRateResolver()
	if err != nil {
		return Wallet{}, err
	}
	if in.Currency == "" {
		in.Currency = res.base
	}
	if !res.has(in.Currency) {
		return Wallet{}, fmt.Errorf("currency %s does not exist", in.Currency)
	}
	now := nowRFC()
	resExec, err := s.db.DB().Exec(`INSERT INTO finance_wallets(name, kind, currency, opening_balance, institution, color, icon, include_in_total, archived, notes, sort_order, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Name, in.Kind, in.Currency, in.OpeningBalance, in.Institution, in.Color, in.Icon, boolInt(in.IncludeInTotal), boolInt(in.Archived), in.Notes, in.SortOrder, now, now)
	if err != nil {
		return Wallet{}, err
	}
	id, err := resExec.LastInsertId()
	if err != nil {
		return Wallet{}, err
	}
	// Record the opening balance as a real base snapshot adjustment in activity
	// only; balances stay derived (opening_balance + transactions + transfers).
	return s.GetWallet(id)
}

// UpdateWallet edits wallet metadata. Changing currency is rejected once the
// wallet has any transactions or transfers so historical balances stay exact.
func (s *Service) UpdateWallet(in WalletInput) (Wallet, error) {
	if in.ID <= 0 {
		return Wallet{}, errors.New("wallet id is required")
	}
	current, err := s.GetWallet(in.ID)
	if err != nil {
		return Wallet{}, err
	}
	in, err = normalizeWalletInput(in)
	if err != nil {
		return Wallet{}, err
	}
	res, err := s.newRateResolver()
	if err != nil {
		return Wallet{}, err
	}
	if in.Currency == "" {
		in.Currency = current.Currency
	}
	if !res.has(in.Currency) {
		return Wallet{}, fmt.Errorf("currency %s does not exist", in.Currency)
	}
	if in.Currency != current.Currency {
		var n int
		if err := s.db.DB().QueryRow(`SELECT (SELECT COUNT(*) FROM finance_transactions WHERE wallet_id = ?) + (SELECT COUNT(*) FROM finance_transfers WHERE from_wallet_id = ? OR to_wallet_id = ?)`, in.ID, in.ID, in.ID).Scan(&n); err != nil {
			return Wallet{}, err
		}
		if n > 0 {
			return Wallet{}, errors.New("wallet currency cannot change after it has transactions or transfers; create a new wallet instead")
		}
	}
	if _, err := s.db.DB().Exec(`UPDATE finance_wallets SET name = ?, kind = ?, currency = ?, opening_balance = ?, institution = ?, color = ?, icon = ?, include_in_total = ?, archived = ?, notes = ?, sort_order = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.Kind, in.Currency, in.OpeningBalance, in.Institution, in.Color, in.Icon, boolInt(in.IncludeInTotal), boolInt(in.Archived), in.Notes, in.SortOrder, nowRFC(), in.ID); err != nil {
		return Wallet{}, err
	}
	return s.GetWallet(in.ID)
}

// DeleteWallet removes a wallet together with its transactions and transfers.
// Budgets, subscriptions and plan items stay and simply lose the wallet link.
func (s *Service) DeleteWallet(id int64) error {
	if _, err := s.GetWallet(id); err != nil {
		return err
	}
	_, err := s.db.DB().Exec(`DELETE FROM finance_wallets WHERE id = ?`, id)
	return err
}

// --- Transfers ---

const transferSelect = `SELECT t.id, t.date, t.from_wallet_id, t.to_wallet_id, COALESCE(fw.name, ''), COALESCE(tw.name, ''),
	t.from_amount, t.to_amount, t.fee, t.from_currency, t.to_currency, t.notes, t.created_at, t.updated_at
	FROM finance_transfers t
	LEFT JOIN finance_wallets fw ON fw.id = t.from_wallet_id
	LEFT JOIN finance_wallets tw ON tw.id = t.to_wallet_id`

func scanTransfer(sc rowScanner) (Transfer, error) {
	var t Transfer
	err := sc.Scan(&t.ID, &t.Date, &t.FromWalletID, &t.ToWalletID, &t.FromWalletName, &t.ToWalletName,
		&t.FromAmount, &t.ToAmount, &t.Fee, &t.FromCurrency, &t.ToCurrency, &t.Notes, &t.CreatedAt, &t.UpdatedAt)
	return t, err
}

// ListTransfers returns transfers newest first.
func (s *Service) ListTransfers(filter TransferFilter) ([]Transfer, error) {
	where := []string{"1=1"}
	args := []any{}
	if filter.WalletID > 0 {
		where = append(where, "(t.from_wallet_id = ? OR t.to_wallet_id = ?)")
		args = append(args, filter.WalletID, filter.WalletID)
	}
	if from, err := normOptionalDate(filter.From, "from date"); err != nil {
		return nil, err
	} else if from != "" {
		where = append(where, "t.date >= ?")
		args = append(args, from)
	}
	if to, err := normOptionalDate(filter.To, "to date"); err != nil {
		return nil, err
	} else if to != "" {
		where = append(where, "t.date <= ?")
		args = append(args, to)
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := s.db.DB().Query(transferSelect+" WHERE "+strings.Join(where, " AND ")+` ORDER BY t.date DESC, t.id DESC LIMIT ?`, append(args, limit)...)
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

// GetTransfer returns one transfer.
func (s *Service) GetTransfer(id int64) (Transfer, error) {
	if id <= 0 {
		return Transfer{}, errors.New("transfer not found")
	}
	t, err := scanTransfer(s.db.DB().QueryRow(transferSelect+` WHERE t.id = ?`, id))
	if err == sql.ErrNoRows {
		return Transfer{}, errors.New("transfer not found")
	}
	return t, err
}

func (s *Service) normalizeTransfer(in TransferInput) (Transfer, error) {
	var err error
	date, err := normDate(in.Date, "date", todayLocal(s.now()))
	if err != nil {
		return Transfer{}, err
	}
	if in.FromWalletID <= 0 || in.ToWalletID <= 0 {
		return Transfer{}, errors.New("from and to wallets are required")
	}
	if in.FromWalletID == in.ToWalletID {
		return Transfer{}, errors.New("from and to wallets must be different")
	}
	from, err := s.GetWallet(in.FromWalletID)
	if err != nil {
		return Transfer{}, err
	}
	to, err := s.GetWallet(in.ToWalletID)
	if err != nil {
		return Transfer{}, err
	}
	if !finite(in.FromAmount) || in.FromAmount <= 0 {
		return Transfer{}, errors.New("from amount must be more than zero")
	}
	if !finite(in.Fee) || in.Fee < 0 {
		return Transfer{}, errors.New("fee cannot be negative")
	}
	if !finite(in.ToAmount) || in.ToAmount < 0 {
		return Transfer{}, errors.New("to amount cannot be negative")
	}
	res, err := s.newRateResolver()
	if err != nil {
		return Transfer{}, err
	}
	des := res.currencies[from.Currency].Decimals
	if _, ok := res.currencies[from.Currency]; !ok {
		des = 2
	}
	fromAmount := roundTo(in.FromAmount, des)
	fee := roundTo(in.Fee, des)
	if fee >= fromAmount {
		return Transfer{}, errors.New("fee must be less than the from amount")
	}
	toDecimals := 2
	if c, ok := res.currencies[to.Currency]; ok {
		toDecimals = c.Decimals
	}
	toAmount := in.ToAmount
	if toAmount == 0 {
		if from.Currency == to.Currency {
			toAmount = fromAmount - fee
		} else {
			converted, _, _, _, ok := res.convert(fromAmount-fee, from.Currency, to.Currency)
			if !ok {
				return Transfer{}, fmt.Errorf("no exchange rate from %s to %s; set the to amount manually", from.Currency, to.Currency)
			}
			toAmount = converted
		}
	}
	toAmount = roundTo(toAmount, toDecimals)
	if toAmount <= 0 {
		return Transfer{}, errors.New("to amount must be more than zero")
	}
	notes, err := normText(in.Notes, maxNotes, "notes")
	if err != nil {
		return Transfer{}, err
	}
	return Transfer{Date: date, FromWalletID: in.FromWalletID, ToWalletID: in.ToWalletID, FromAmount: fromAmount, ToAmount: toAmount, Fee: fee, FromCurrency: from.Currency, ToCurrency: to.Currency, Notes: notes}, nil
}

// CreateTransfer moves money between wallets.
func (s *Service) CreateTransfer(in TransferInput) (Transfer, error) {
	in.ID = 0
	t, err := s.normalizeTransfer(in)
	if err != nil {
		return Transfer{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Transfer{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(`INSERT INTO finance_transfers(date, from_wallet_id, to_wallet_id, from_amount, to_amount, fee, from_currency, to_currency, notes, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.Date, t.FromWalletID, t.ToWalletID, t.FromAmount, t.ToAmount, t.Fee, t.FromCurrency, t.ToCurrency, t.Notes, now, now)
	if err != nil {
		return Transfer{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Transfer{}, err
	}
	if err := s.logActivity(tx, id, "transfer_created", "Wallet transfer recorded"); err != nil {
		return Transfer{}, err
	}
	if err := tx.Commit(); err != nil {
		return Transfer{}, err
	}
	return s.GetTransfer(id)
}

// UpdateTransfer edits an existing transfer.
func (s *Service) UpdateTransfer(in TransferInput) (Transfer, error) {
	if in.ID <= 0 {
		return Transfer{}, errors.New("transfer id is required")
	}
	if _, err := s.GetTransfer(in.ID); err != nil {
		return Transfer{}, err
	}
	t, err := s.normalizeTransfer(in)
	if err != nil {
		return Transfer{}, err
	}
	if _, err := s.db.DB().Exec(`UPDATE finance_transfers SET date = ?, from_wallet_id = ?, to_wallet_id = ?, from_amount = ?, to_amount = ?, fee = ?, from_currency = ?, to_currency = ?, notes = ?, updated_at = ? WHERE id = ?`,
		t.Date, t.FromWalletID, t.ToWalletID, t.FromAmount, t.ToAmount, t.Fee, t.FromCurrency, t.ToCurrency, t.Notes, nowRFC(), in.ID); err != nil {
		return Transfer{}, err
	}
	return s.GetTransfer(in.ID)
}

// DeleteTransfer removes a transfer and frees both wallet balances.
func (s *Service) DeleteTransfer(id int64) error {
	if _, err := s.GetTransfer(id); err != nil {
		return err
	}
	_, err := s.db.DB().Exec(`DELETE FROM finance_transfers WHERE id = ?`, id)
	return err
}
