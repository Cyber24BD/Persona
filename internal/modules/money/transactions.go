package money

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
)

const txFrom = ` FROM finance_transactions t
	LEFT JOIN finance_wallets w ON w.id = t.wallet_id
	LEFT JOIN finance_categories c ON c.id = t.category_id
	LEFT JOIN finance_budgets b ON b.id = t.budget_id`

const txSelect = `SELECT t.id, t.kind, t.date, t.amount, t.currency, t.base_amount, t.base_rate,
	t.wallet_id, COALESCE(w.name, ''), COALESCE(w.color, ''),
	COALESCE(t.category_id, 0), COALESCE(c.name, ''), COALESCE(c.color, ''), COALESCE(c.icon, ''),
	COALESCE(t.budget_id, 0), COALESCE(b.name, ''),
	t.merchant, t.notes_md, t.import_hash, t.created_at, t.updated_at` + txFrom

func scanTransaction(sc rowScanner) (Transaction, error) {
	var t Transaction
	err := sc.Scan(&t.ID, &t.Kind, &t.Date, &t.Amount, &t.Currency, &t.BaseAmount, &t.BaseRate,
		&t.WalletID, &t.WalletName, &t.WalletColor,
		&t.CategoryID, &t.CategoryName, &t.CategoryColor, &t.CategoryIcon,
		&t.BudgetID, &t.BudgetName,
		&t.Merchant, &t.NotesMD, &t.ImportHash, &t.CreatedAt, &t.UpdatedAt)
	return t, err
}

func (s *Service) fillCategoryPaths(items []Transaction) {
	if len(items) == 0 {
		return
	}
	idx, err := s.loadCategoryIndex(true)
	if err != nil {
		return
	}
	for i := range items {
		if items[i].CategoryID > 0 {
			if c, ok := idx.byID[items[i].CategoryID]; ok {
				items[i].CategoryPath = c.Path
				if items[i].CategoryName == "" {
					items[i].CategoryName = c.Name
				}
				if items[i].CategoryIcon == "" {
					items[i].CategoryIcon = c.Icon
				}
				if items[i].CategoryColor == "" {
					items[i].CategoryColor = c.Color
				}
			}
		}
	}
}

// validateTransactionLinks checks wallet, category, budget and currency rules.
func (s *Service) normalizeTransaction(in TransactionInput, res *rateResolver, allowAutoWallet bool) (Transaction, error) {
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	if in.Kind != "income" && in.Kind != "expense" {
		return Transaction{}, errors.New("transaction kind must be income or expense")
	}
	date, err := normDate(in.Date, "date", todayLocal(s.now()))
	if err != nil {
		return Transaction{}, err
	}
	if !finite(in.Amount) || in.Amount <= 0 {
		return Transaction{}, errors.New("amount must be more than zero")
	}
	var wallet Wallet
	if in.WalletID > 0 {
		wallet, err = s.GetWallet(in.WalletID)
		if err != nil {
			return Transaction{}, err
		}
	} else if allowAutoWallet {
		wallet, err = s.defaultWalletRow()
		if err != nil {
			wallet, err = s.autoCreateDefaultWallet(res)
			if err != nil {
				return Transaction{}, err
			}
		}
	} else {
		return Transaction{}, errors.New("wallet is required")
	}
	cur := strings.ToUpper(strings.TrimSpace(in.Currency))
	if cur == "" {
		cur = wallet.Currency
	}
	if cur != wallet.Currency {
		return Transaction{}, fmt.Errorf("amount currency %s must match the wallet currency %s", cur, wallet.Currency)
	}
	decimals := 2
	if c, ok := res.currencies[cur]; ok {
		decimals = c.Decimals
	}
	amount := roundTo(in.Amount, decimals)
	if amount <= 0 {
		return Transaction{}, errors.New("amount is too small for this currency")
	}
	baseAmount, baseRate, _, _, ok := res.convert(amount, cur, res.base)
	if !ok {
		return Transaction{}, fmt.Errorf("no exchange rate from %s to %s; add a manual rate or sync rates", cur, res.base)
	}
	in.CategoryID = positiveID(in.CategoryID)
	if in.CategoryID > 0 {
		cat, err := s.getCategoryRow(in.CategoryID)
		if err != nil {
			return Transaction{}, err
		}
		if !kindCompatible(cat.Kind, in.Kind) && cat.Kind != "both" {
			return Transaction{}, fmt.Errorf("category %q is for %s, not %s", cat.Name, cat.Kind, in.Kind)
		}
	}
	in.BudgetID = positiveID(in.BudgetID)
	if in.BudgetID > 0 {
		var n int
		if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM finance_budgets WHERE id = ?`, in.BudgetID).Scan(&n); err != nil {
			return Transaction{}, err
		}
		if n == 0 {
			return Transaction{}, errors.New("budget not found")
		}
	}
	merchant, err := normText(in.Merchant, maxName, "merchant")
	if err != nil {
		return Transaction{}, err
	}
	notes, err := normText(in.NotesMD, maxNotes, "notes")
	if err != nil {
		return Transaction{}, err
	}
	return Transaction{
		ID: in.ID, Kind: in.Kind, Date: date, Amount: amount, Currency: cur,
		BaseAmount: baseAmount, BaseRate: baseRate, WalletID: wallet.ID,
		CategoryID: in.CategoryID, BudgetID: in.BudgetID, Merchant: merchant, NotesMD: notes,
	}, nil
}

// GetTransaction returns one transaction.
func (s *Service) GetTransaction(id int64) (Transaction, error) {
	if id <= 0 {
		return Transaction{}, errors.New("transaction not found")
	}
	t, err := scanTransaction(s.db.DB().QueryRow(txSelect+` WHERE t.id = ?`, id))
	if err == sql.ErrNoRows {
		return Transaction{}, errors.New("transaction not found")
	}
	if err != nil {
		return Transaction{}, err
	}
	items := []Transaction{t}
	s.fillCategoryPaths(items)
	return items[0], nil
}

func buildTransactionWhere(filter TransactionFilter) (string, []any, error) {
	where := []string{"1=1"}
	args := []any{}
	if kind := strings.ToLower(strings.TrimSpace(filter.Kind)); kind != "" {
		if kind != "income" && kind != "expense" && kind != "all" {
			return "", nil, errors.New("kind filter must be income, expense or empty")
		}
		if kind != "all" {
			where = append(where, "t.kind = ?")
			args = append(args, kind)
		}
	}
	if filter.WalletID > 0 {
		where = append(where, "t.wallet_id = ?")
		args = append(args, filter.WalletID)
	}
	// Category filters are appended by the service methods after expanding
	// subcategories, so buildTransactionWhere only handles scalar filters.
	if filter.BudgetID > 0 {
		where = append(where, "t.budget_id = ?")
		args = append(args, filter.BudgetID)
	}
	if from, err := normOptionalDate(filter.From, "from date"); err != nil {
		return "", nil, err
	} else if from != "" {
		where = append(where, "t.date >= ?")
		args = append(args, from)
	}
	if to, err := normOptionalDate(filter.To, "to date"); err != nil {
		return "", nil, err
	} else if to != "" {
		where = append(where, "t.date <= ?")
		args = append(args, to)
	}
	if cur := strings.ToUpper(strings.TrimSpace(filter.Currency)); cur != "" {
		where = append(where, "t.currency = ?")
		args = append(args, cur)
	}
	if filter.MinAmount > 0 {
		where = append(where, "t.amount >= ?")
		args = append(args, filter.MinAmount)
	}
	if filter.MaxAmount > 0 {
		where = append(where, "t.amount <= ?")
		args = append(args, filter.MaxAmount)
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		like := "%" + escapeLike(q) + "%"
		where = append(where, `(t.merchant LIKE ? ESCAPE '\' OR t.notes_md LIKE ? ESCAPE '\' OR COALESCE(w.name, '') LIKE ? ESCAPE '\' OR COALESCE(c.name, '') LIKE ? ESCAPE '\' OR COALESCE(b.name, '') LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like, like, like)
	}
	return strings.Join(where, " AND "), args, nil
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat("?,", n-1) + "?"
}

func transactionSort(sortKey string) string {
	switch strings.ToLower(strings.TrimSpace(sortKey)) {
	case "date_asc":
		return "t.date ASC, t.id ASC"
	case "amount_desc":
		return "t.amount DESC, t.date DESC, t.id DESC"
	case "amount_asc":
		return "t.amount ASC, t.date DESC, t.id DESC"
	default:
		return "t.date DESC, t.id DESC"
	}
}

func (s *Service) applyCategoryExpansion(filter TransactionFilter, where *[]string, args *[]any) error {
	if filter.CategoryID <= 0 || !filter.IncludeSubcategories {
		return nil
	}
	idx, err := s.loadCategoryIndex(true)
	if err != nil {
		return err
	}
	ids := idx.descendants(filter.CategoryID, true)
	if len(ids) == 0 {
		ids = []int64{filter.CategoryID}
	}
	*where = append(*where, "t.category_id IN ("+placeholders(len(ids))+")")
	for _, id := range ids {
		*args = append(*args, id)
	}
	return nil
}

// ListTransactions returns a filtered, paginated transaction page. The total is
// computed with the same filter for pagers; rows are capped at 500 per request.
func (s *Service) ListTransactions(filter TransactionFilter) (TransactionPage, error) {
	// Build where without the placeholder indirection; category expansion is
	// handled explicitly here.
	baseFilter := filter
	if filter.CategoryID > 0 && filter.IncludeSubcategories {
		// Let buildTransactionWhere produce all non-category clauses by temporarily
		// disabling the category. Then append the expanded IN list below.
		baseFilter.CategoryID = 0
	}
	whereSQL, args, err := buildTransactionWhere(baseFilter)
	if err != nil {
		return TransactionPage{}, err
	}
	if filter.CategoryID > 0 {
		whereParts := []string{whereSQL}
		if err := s.applyCategoryExpansion(filter, &whereParts, &args); err != nil {
			return TransactionPage{}, err
		}
		if !filter.IncludeSubcategories {
			whereParts = append(whereParts, "t.category_id = ?")
			args = append(args, filter.CategoryID)
		}
		whereSQL = strings.Join(whereParts, " AND ")
	}
	var total int
	if err := s.db.DB().QueryRow(`SELECT COUNT(*)`+txFrom+` WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return TransactionPage{}, err
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}
	rows, err := s.db.DB().Query(txSelect+` WHERE `+whereSQL+` ORDER BY `+transactionSort(filter.Sort)+` LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return TransactionPage{}, err
	}
	items := []Transaction{}
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			_ = rows.Close()
			return TransactionPage{}, err
		}
		items = append(items, t)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return TransactionPage{}, err
	}
	_ = rows.Close()
	s.fillCategoryPaths(items)
	return TransactionPage{Items: items, Total: total, Limit: limit, Offset: offset}, nil
}

// allTransactions returns every matching transaction for exports (no pagination).
func (s *Service) allTransactions(filter TransactionFilter) ([]Transaction, error) {
	baseFilter := filter
	baseFilter.CategoryID = 0
	baseFilter.Limit = 0
	baseFilter.Offset = 0
	whereSQL, args, err := buildTransactionWhere(baseFilter)
	if err != nil {
		return nil, err
	}
	if filter.CategoryID > 0 {
		whereParts := []string{whereSQL}
		if err := s.applyCategoryExpansion(filter, &whereParts, &args); err != nil {
			return nil, err
		}
		if !filter.IncludeSubcategories {
			whereParts = append(whereParts, "t.category_id = ?")
			args = append(args, filter.CategoryID)
		}
		whereSQL = strings.Join(whereParts, " AND ")
	}
	rows, err := s.db.DB().Query(txSelect+` WHERE `+whereSQL+` ORDER BY `+transactionSort(filter.Sort), args...)
	if err != nil {
		return nil, err
	}
	items := []Transaction{}
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		items = append(items, t)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	s.fillCategoryPaths(items)
	return items, nil
}

// CreateTransaction records income or an expense.
func (s *Service) CreateTransaction(in TransactionInput) (Transaction, error) {
	in.ID = 0
	res, err := s.newRateResolver()
	if err != nil {
		return Transaction{}, err
	}
	t, err := s.normalizeTransaction(in, res, true)
	if err != nil {
		return Transaction{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Transaction{}, err
	}
	defer func() { _ = tx.Rollback() }()
	resExec, err := tx.Exec(`INSERT INTO finance_transactions(kind, date, amount, currency, base_amount, base_rate, wallet_id, category_id, budget_id, merchant, notes_md, import_hash, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?)`,
		t.Kind, t.Date, t.Amount, t.Currency, t.BaseAmount, t.BaseRate, t.WalletID, nullID(t.CategoryID), nullID(t.BudgetID), t.Merchant, t.NotesMD, now, now)
	if err != nil {
		return Transaction{}, err
	}
	id, err := resExec.LastInsertId()
	if err != nil {
		return Transaction{}, err
	}
	if err := s.logActivity(tx, id, "transaction_created", "Transaction added: "+t.Kind); err != nil {
		return Transaction{}, err
	}
	if err := tx.Commit(); err != nil {
		return Transaction{}, err
	}
	return s.GetTransaction(id)
}

func nullID(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

// UpdateTransaction edits a transaction. Its import hash is preserved.
func (s *Service) UpdateTransaction(in TransactionInput) (Transaction, error) {
	if in.ID <= 0 {
		return Transaction{}, errors.New("transaction id is required")
	}
	existing, err := s.GetTransaction(in.ID)
	if err != nil {
		return Transaction{}, err
	}
	if in.WalletID <= 0 {
		in.WalletID = existing.WalletID
	}
	res, err := s.newRateResolver()
	if err != nil {
		return Transaction{}, err
	}
	t, err := s.normalizeTransaction(in, res, false)
	if err != nil {
		return Transaction{}, err
	}
	if _, err := s.db.DB().Exec(`UPDATE finance_transactions SET kind = ?, date = ?, amount = ?, currency = ?, base_amount = ?, base_rate = ?, wallet_id = ?, category_id = ?, budget_id = ?, merchant = ?, notes_md = ?, updated_at = ? WHERE id = ?`,
		t.Kind, t.Date, t.Amount, t.Currency, t.BaseAmount, t.BaseRate, t.WalletID, nullID(t.CategoryID), nullID(t.BudgetID), t.Merchant, t.NotesMD, nowRFC(), in.ID); err != nil {
		return Transaction{}, err
	}
	return s.GetTransaction(in.ID)
}

// DeleteTransaction removes a transaction and re-opens any plan item posted from it.
func (s *Service) DeleteTransaction(id int64) error {
	if _, err := s.GetTransaction(id); err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`UPDATE finance_plan_items SET status = 'planned', posted_transaction_id = NULL, updated_at = ? WHERE posted_transaction_id = ?`, nowRFC(), id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM finance_transactions WHERE id = ?`, id); err != nil {
		return err
	}
	if err := s.logActivity(tx, id, "transaction_deleted", "Transaction removed"); err != nil {
		return err
	}
	return tx.Commit()
}

// insertTransactionTx is a fast, already-validated insert used by imports.
func insertTransactionTx(tx *sql.Tx, t Transaction, importHash, createdAt, updatedAt string) (int64, error) {
	res, err := tx.Exec(`INSERT INTO finance_transactions(kind, date, amount, currency, base_amount, base_rate, wallet_id, category_id, budget_id, merchant, notes_md, import_hash, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.Kind, t.Date, t.Amount, t.Currency, t.BaseAmount, t.BaseRate, t.WalletID, nullID(t.CategoryID), nullID(t.BudgetID), t.Merchant, t.NotesMD, importHash, createdAt, updatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

var _ = math.Round
