package business

import (
	"database/sql"
	"errors"
	"math"
	"strings"
)

const defaultCategoryColor = "#a35f05"

// --- Money categories ---

// ListMoneyCategories returns user-defined categories in name order.
func (s *Service) ListMoneyCategories() ([]MoneyCategory, error) {
	rows, err := s.db.DB().Query(`SELECT id, name, color FROM money_categories ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MoneyCategory{}
	for rows.Next() {
		var c MoneyCategory
		if err := rows.Scan(&c.ID, &c.Name, &c.Color); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) getCategory(id int64) (MoneyCategory, error) {
	if id <= 0 {
		return MoneyCategory{}, errors.New("category not found")
	}
	var c MoneyCategory
	err := s.db.DB().QueryRow(`SELECT id, name, color FROM money_categories WHERE id = ?`, id).Scan(&c.ID, &c.Name, &c.Color)
	if err == sql.ErrNoRows {
		return MoneyCategory{}, errors.New("category not found")
	}
	return c, err
}

func normalizeCategoryInput(in MoneyCategoryInput) (MoneyCategoryInput, error) {
	var err error
	if in.Name, err = normName(in.Name, "category name", maxName); err != nil {
		return in, err
	}
	in.Color = strings.TrimSpace(in.Color)
	if in.Color == "" {
		in.Color = defaultCategoryColor
	}
	if !validHexColor(in.Color) {
		return in, errors.New("category color must be a hex color")
	}
	return in, nil
}

// CreateMoneyCategory adds an income or expense category.
func (s *Service) CreateMoneyCategory(in MoneyCategoryInput) (MoneyCategory, error) {
	in.ID = 0
	in, err := normalizeCategoryInput(in)
	if err != nil {
		return MoneyCategory{}, err
	}
	res, err := s.db.DB().Exec(`INSERT INTO money_categories(name, color) VALUES(?, ?)`, in.Name, in.Color)
	if err != nil {
		return MoneyCategory{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return MoneyCategory{}, err
	}
	return s.getCategory(id)
}

// UpdateMoneyCategory renames or recolors a category.
func (s *Service) UpdateMoneyCategory(in MoneyCategoryInput) (MoneyCategory, error) {
	if in.ID <= 0 {
		return MoneyCategory{}, errors.New("category is required")
	}
	if _, err := s.getCategory(in.ID); err != nil {
		return MoneyCategory{}, err
	}
	in, err := normalizeCategoryInput(in)
	if err != nil {
		return MoneyCategory{}, err
	}
	if _, err := s.db.DB().Exec(`UPDATE money_categories SET name = ?, color = ? WHERE id = ?`, in.Name, in.Color, in.ID); err != nil {
		return MoneyCategory{}, err
	}
	return s.getCategory(in.ID)
}

// DeleteMoneyCategory removes a category. Entries keep their amount and lose
// the category link.
func (s *Service) DeleteMoneyCategory(id int64) error {
	if _, err := s.getCategory(id); err != nil {
		return err
	}
	_, err := s.db.DB().Exec(`DELETE FROM money_categories WHERE id = ?`, id)
	return err
}

// --- Money entries ---

const moneySelect = `SELECT m.id, m.date, m.kind, m.amount, COALESCE(m.category_id, 0), COALESCE(cat.name, ''),
	COALESCE(cat.color, ''), COALESCE(m.client_id, 0), COALESCE(cl.name, ''), m.project_id, m.account_label,
	m.notes_md, m.receipt_id, m.created_at, m.updated_at, m.recurring_rule_id,
	COALESCE(a.file_name, ''), COALESCE(a.mime, ''), COALESCE(a.size_bytes, 0), COALESCE(a.stored_name, '')
	FROM money_entries m
	LEFT JOIN money_categories cat ON cat.id = m.category_id
	LEFT JOIN clients cl ON cl.id = m.client_id
	LEFT JOIN attachments a ON a.id = m.receipt_id AND a.owner_module = 'business_money'`

func (s *Service) scanMoneyEntry(sc interface{ Scan(dest ...any) error }) (MoneyEntry, error) {
	var m MoneyEntry
	var stored string
	err := sc.Scan(&m.ID, &m.Date, &m.Kind, &m.Amount, &m.CategoryID, &m.CategoryName,
		&m.CategoryColor, &m.ClientID, &m.ClientName, &m.ProjectID, &m.AccountLabel,
		&m.NotesMD, &m.ReceiptID, &m.CreatedAt, &m.UpdatedAt, &m.RecurringRuleID,
		&m.ReceiptFileName, &m.ReceiptMime, &m.ReceiptSize, &stored)
	if err != nil {
		return m, err
	}
	if m.ReceiptID > 0 {
		m.ReceiptPending = !s.receiptAvailable(stored)
	}
	return m, nil
}

// decorateMoneyEntry resolves the optional soft project link. It must run only
// after the scan's rows are closed so the single SQLite connection is free.
func (s *Service) decorateMoneyEntry(m *MoneyEntry) {
	if m.ProjectID > 0 && s.dir != nil {
		m.ProjectName, _ = s.dir.ProjectName(m.ProjectID)
	}
}

func normalizeMoneyInput(in MoneyEntryInput) (MoneyEntryInput, error) {
	var err error
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	if in.Kind != "income" && in.Kind != "expense" {
		return in, errors.New("money kind must be income or expense")
	}
	if math.IsNaN(in.Amount) || math.IsInf(in.Amount, 0) || in.Amount <= 0 {
		return in, errors.New("amount must be more than zero")
	}
	in.Amount = round2(in.Amount)
	if in.Date, err = normRequiredDate(in.Date, "date", todayStr()); err != nil {
		return in, err
	}
	if in.AccountLabel, err = normText(in.AccountLabel, 120, "account"); err != nil {
		return in, err
	}
	if in.NotesMD, err = normText(in.NotesMD, maxNotes, "notes"); err != nil {
		return in, err
	}
	return in, nil
}

// GetMoneyEntry returns one entry.
func (s *Service) GetMoneyEntry(id int64) (MoneyEntry, error) {
	if id <= 0 {
		return MoneyEntry{}, errors.New("money entry not found")
	}
	m, err := s.scanMoneyEntry(s.db.DB().QueryRow(moneySelect+` WHERE m.id = ?`, id))
	if err == sql.ErrNoRows {
		return MoneyEntry{}, errors.New("money entry not found")
	}
	if err != nil {
		return m, err
	}
	s.decorateMoneyEntry(&m)
	return m, nil
}

// ListMoneyEntries returns entries matching the filter, newest date first.
func (s *Service) ListMoneyEntries(filter MoneyFilter) ([]MoneyEntry, error) {
	where := []string{"1=1"}
	args := []any{}
	if kind := strings.ToLower(strings.TrimSpace(filter.Kind)); kind != "" {
		where = append(where, "m.kind = ?")
		args = append(args, kind)
	}
	if filter.CategoryID > 0 {
		where = append(where, "m.category_id = ?")
		args = append(args, filter.CategoryID)
	}
	if filter.ClientID > 0 {
		where = append(where, "m.client_id = ?")
		args = append(args, filter.ClientID)
	}
	if from, err := normOptionalDate(filter.From, "from date"); err != nil {
		return nil, err
	} else if from != "" {
		where = append(where, "m.date >= ?")
		args = append(args, from)
	}
	if to, err := normOptionalDate(filter.To, "to date"); err != nil {
		return nil, err
	} else if to != "" {
		where = append(where, "m.date <= ?")
		args = append(args, to)
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		like := "%" + q + "%"
		where = append(where, "(m.notes_md LIKE ? OR m.account_label LIKE ? OR COALESCE(cat.name, '') LIKE ? OR COALESCE(cl.name, '') LIKE ?)")
		args = append(args, like, like, like, like)
	}
	rows, err := s.db.DB().Query(moneySelect+" WHERE "+strings.Join(where, " AND ")+` ORDER BY m.date DESC, m.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	out := []MoneyEntry{}
	for rows.Next() {
		m, err := s.scanMoneyEntry(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	for i := range out {
		s.decorateMoneyEntry(&out[i])
	}
	return out, nil
}

// CreateMoneyEntry records income or an expense.
func (s *Service) CreateMoneyEntry(in MoneyEntryInput) (MoneyEntry, error) {
	in.ID = 0
	in, err := normalizeMoneyInput(in)
	if err != nil {
		return MoneyEntry{}, err
	}
	if in.CategoryID > 0 {
		if _, err := s.getCategory(in.CategoryID); err != nil {
			return MoneyEntry{}, err
		}
	}
	if err := s.checkClient(in.ClientID); err != nil {
		return MoneyEntry{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return MoneyEntry{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO money_entries(date, kind, amount, category_id, client_id, project_id, account_label, notes_md, recurring_rule_id, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Date, in.Kind, in.Amount, nullID(in.CategoryID), nullID(in.ClientID), in.ProjectID, in.AccountLabel, in.NotesMD,
		nonNegativeID(in.RecurringRuleID), now, now,
	)
	if err != nil {
		return MoneyEntry{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return MoneyEntry{}, err
	}
	if err := storeLog(tx, "business_money", id, "created", "Money entry added: "+in.Kind); err != nil {
		return MoneyEntry{}, err
	}
	if err := tx.Commit(); err != nil {
		return MoneyEntry{}, err
	}
	return s.GetMoneyEntry(id)
}

// UpdateMoneyEntry edits an entry. The receipt stays attached.
func (s *Service) UpdateMoneyEntry(in MoneyEntryInput) (MoneyEntry, error) {
	if in.ID <= 0 {
		return MoneyEntry{}, errors.New("money entry is required")
	}
	cur, err := s.GetMoneyEntry(in.ID)
	if err != nil {
		return MoneyEntry{}, err
	}
	in, err = normalizeMoneyInput(in)
	if err != nil {
		return MoneyEntry{}, err
	}
	if in.CategoryID > 0 {
		if _, err := s.getCategory(in.CategoryID); err != nil {
			return MoneyEntry{}, err
		}
	}
	if err := s.checkClient(in.ClientID); err != nil {
		return MoneyEntry{}, err
	}
	ruleID := cur.RecurringRuleID
	if in.RecurringRuleID > 0 {
		ruleID = in.RecurringRuleID
	}
	if _, err := s.db.DB().Exec(
		`UPDATE money_entries SET date = ?, kind = ?, amount = ?, category_id = ?, client_id = ?, project_id = ?,
		 account_label = ?, notes_md = ?, recurring_rule_id = ?, updated_at = ? WHERE id = ?`,
		in.Date, in.Kind, in.Amount, nullID(in.CategoryID), nullID(in.ClientID), in.ProjectID, in.AccountLabel, in.NotesMD,
		nonNegativeID(ruleID), nowRFC(), in.ID,
	); err != nil {
		return MoneyEntry{}, err
	}
	_ = s.logMoney(in.ID, "updated", "Money entry updated")
	return s.GetMoneyEntry(in.ID)
}

// DeleteMoneyEntry removes an entry with its receipt file.
func (s *Service) DeleteMoneyEntry(id int64) error {
	m, err := s.GetMoneyEntry(id)
	if err != nil {
		return err
	}
	stored := ""
	if m.ReceiptID > 0 {
		_ = s.db.DB().QueryRow(
			`SELECT stored_name FROM attachments WHERE id = ? AND owner_module = 'business_money'`, m.ReceiptID,
		).Scan(&stored)
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM attachments WHERE owner_module = 'business_money' AND owner_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM money_entries WHERE id = ?`, id); err != nil {
		return err
	}
	if err := storeLog(tx, "business_money", id, "deleted", "Money entry deleted"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.removeReceiptFile(stored)
	return nil
}
