package business

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

const invoiceSelect = `SELECT i.id, i.number, COALESCE(i.client_id, 0), COALESCE(c.name, ''), i.issue_date, i.due_date,
	i.status, i.tax_pct, i.discount, i.notes_md, i.created_at, i.updated_at,
	i.recurrence, i.recurrence_next, i.recurrence_end, COALESCE(i.recurrence_parent_id, 0)
	FROM invoices i LEFT JOIN clients c ON c.id = i.client_id`

type invoiceRow struct {
	ID         int64
	Number     string
	ClientID   int64
	ClientName string
	IssueDate  string
	DueDate    string
	BaseStatus string
	TaxPct     float64
	Discount   float64
	NotesMD    string
	CreatedAt  string
	UpdatedAt  string
	Recurrence string
	RecurrenceNext string
	RecurrenceEnd string
	RecurrenceParentID int64
}

func scanInvoiceRow(sc interface{ Scan(dest ...any) error }) (invoiceRow, error) {
	var r invoiceRow
	err := sc.Scan(&r.ID, &r.Number, &r.ClientID, &r.ClientName, &r.IssueDate, &r.DueDate,
		&r.BaseStatus, &r.TaxPct, &r.Discount, &r.NotesMD, &r.CreatedAt, &r.UpdatedAt,
		&r.Recurrence, &r.RecurrenceNext, &r.RecurrenceEnd, &r.RecurrenceParentID)
	return r, err
}

// effectiveInvoiceStatus turns the stored base status (draft, sent, void) into
// the full status shown to the user. "paid", "partially_paid" and "overdue"
// are derived from payments and the due date.
func effectiveInvoiceStatus(base string, total, paid float64, dueDate, today string) string {
	switch base {
	case "void":
		return "void"
	case "draft":
		return "draft"
	}
	if total <= 0 {
		return "paid"
	}
	if paid >= total-0.005 {
		return "paid"
	}
	if paid > 0.005 {
		return "partially_paid"
	}
	if dueDate != "" && dueDate < today {
		return "overdue"
	}
	return "sent"
}

func calcInvoiceTotals(items []InvoiceItemInput, taxPct, discount float64) (subtotal, total float64, err error) {
	if math.IsNaN(taxPct) || math.IsInf(taxPct, 0) || taxPct < 0 || taxPct > 100 {
		return 0, 0, errors.New("tax percent must be between 0 and 100")
	}
	if math.IsNaN(discount) || math.IsInf(discount, 0) || discount < 0 {
		return 0, 0, errors.New("discount must be zero or more")
	}
	for _, it := range items {
		if math.IsNaN(it.Quantity) || math.IsInf(it.Quantity, 0) || it.Quantity <= 0 {
			return 0, 0, errors.New("line quantity must be more than zero")
		}
		if math.IsNaN(it.UnitPrice) || math.IsInf(it.UnitPrice, 0) || it.UnitPrice < 0 {
			return 0, 0, errors.New("line unit price must be zero or more")
		}
		subtotal += it.Quantity * it.UnitPrice
	}
	subtotal = round2(subtotal)
	discount = round2(discount)
	if discount > subtotal+0.005 {
		return 0, 0, errors.New("discount cannot be larger than the subtotal")
	}
	taxable := subtotal - discount
	total = round2(taxable + taxable*taxPct/100)
	return subtotal, total, nil
}

func normalizeInvoiceInput(in InvoiceInput) (InvoiceInput, error) {
	var err error
	if in.NotesMD, err = normText(in.NotesMD, maxNotes, "notes"); err != nil {
		return in, err
	}
	if in.IssueDate, err = normRequiredDate(in.IssueDate, "issue date", todayStr()); err != nil {
		return in, err
	}
	if in.DueDate, err = normOptionalDate(in.DueDate, "due date"); err != nil {
		return in, err
	}
	if in.DueDate == "" {
		issue, _ := time.Parse(dateLayout, in.IssueDate)
		in.DueDate = issue.AddDate(0, 0, 14).Format(dateLayout)
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	switch status {
	case "", "draft":
		in.Status = "draft"
	case "sent", "paid", "partially_paid", "overdue":
		in.Status = "sent"
	case "void":
		in.Status = "void"
	default:
		return in, errors.New("invoice status must be draft, sent or void")
	}
	if in.Items == nil {
		in.Items = []InvoiceItemInput{}
	}
	if len(in.Items) > 200 {
		return in, errors.New("an invoice can have at most 200 lines")
	}
	clean := make([]InvoiceItemInput, 0, len(in.Items))
	for i := range in.Items {
		it := in.Items[i]
		it.Description, err = normName(it.Description, "line description", 500)
		if err != nil {
			return in, fmt.Errorf("line %d: %w", i+1, err)
		}
		if it.Quantity == 0 {
			it.Quantity = 1
		}
		clean = append(clean, it)
	}
	in.Items = clean
	if _, _, err := calcInvoiceTotals(in.Items, in.TaxPct, in.Discount); err != nil {
		return in, err
	}
	rec := strings.ToLower(strings.TrimSpace(in.Recurrence))
	if rec == "none" {
		rec = ""
	}
	if rec != "" && !validRecurrence(rec) {
		return in, errors.New("recurrence must be weekly, monthly, quarterly or yearly")
	}
	in.Recurrence = rec
	in.RecurrenceNext = strings.TrimSpace(in.RecurrenceNext)
	in.RecurrenceEnd = strings.TrimSpace(in.RecurrenceEnd)
	if in.Recurrence == "" {
		in.RecurrenceNext = ""
		in.RecurrenceEnd = ""
	} else {
		if in.RecurrenceNext == "" {
			if in.RecurrenceParentID > 0 {
				in.RecurrenceNext = ""
			} else {
				next, err := advanceRecurrenceDate(in.IssueDate, in.Recurrence)
				if err != nil {
					return in, err
				}
				in.RecurrenceNext = next
			}
		} else if v, err := normOptionalDate(in.RecurrenceNext, "next issue date"); err != nil {
			return in, err
		} else {
			in.RecurrenceNext = v
		}
		if in.RecurrenceEnd != "" {
			if v, err := normOptionalDate(in.RecurrenceEnd, "recurrence end date"); err != nil {
				return in, err
			} else {
				in.RecurrenceEnd = v
			}
			if in.RecurrenceNext != "" && in.RecurrenceEnd < in.RecurrenceNext {
				return in, errors.New("recurrence end date cannot be before the next issue date")
			}
		}
	}
	if in.RecurrenceParentID < 0 {
		in.RecurrenceParentID = 0
	}
	return in, nil
}

func (s *Service) invoiceItems(invoiceID int64) ([]InvoiceItem, error) {
	rows, err := s.db.DB().Query(
		`SELECT id, invoice_id, description, quantity, unit_price, product_id, position
		 FROM invoice_items WHERE invoice_id = ? ORDER BY position, id`, invoiceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InvoiceItem{}
	for rows.Next() {
		var it InvoiceItem
		if err := rows.Scan(&it.ID, &it.InvoiceID, &it.Description, &it.Quantity, &it.UnitPrice, &it.ProductID, &it.Position); err != nil {
			return nil, err
		}
		it.Amount = round2(it.Quantity * it.UnitPrice)
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Service) invoicePayments(invoiceID int64) ([]Payment, error) {
	rows, err := s.db.DB().Query(
		`SELECT id, invoice_id, date, amount, method, note, created_at FROM payments WHERE invoice_id = ? ORDER BY date, id`, invoiceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Payment{}
	for rows.Next() {
		var p Payment
		if err := rows.Scan(&p.ID, &p.InvoiceID, &p.Date, &p.Amount, &p.Method, &p.Note, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) getInvoiceRow(id int64) (invoiceRow, error) {
	if id <= 0 {
		return invoiceRow{}, errors.New("invoice not found")
	}
	r, err := scanInvoiceRow(s.db.DB().QueryRow(invoiceSelect+` WHERE i.id = ?`, id))
	if err == sql.ErrNoRows {
		return invoiceRow{}, errors.New("invoice not found")
	}
	return r, err
}

// GetInvoice returns one invoice with lines, payments and computed totals.
func (s *Service) GetInvoice(id int64) (Invoice, error) {
	row, err := s.getInvoiceRow(id)
	if err != nil {
		return Invoice{}, err
	}
	items, err := s.invoiceItems(id)
	if err != nil {
		return Invoice{}, err
	}
	payments, err := s.invoicePayments(id)
	if err != nil {
		return Invoice{}, err
	}
	subtotal := 0.0
	for _, it := range items {
		subtotal += it.Quantity * it.UnitPrice
	}
	subtotal = round2(subtotal)
	taxable := subtotal - row.Discount
	total := round2(taxable + taxable*row.TaxPct/100)
	if total < 0 {
		total = 0
	}
	paid := 0.0
	for _, p := range payments {
		paid += p.Amount
	}
	paid = round2(paid)
	balance := round2(total - paid)
	if balance < 0 {
		balance = 0
	}
	return Invoice{
		ID:         row.ID,
		Number:     row.Number,
		ClientID:   row.ClientID,
		ClientName: row.ClientName,
		IssueDate:  row.IssueDate,
		DueDate:    row.DueDate,
		Status:     effectiveInvoiceStatus(row.BaseStatus, total, paid, row.DueDate, todayStr()),
		TaxPct:     row.TaxPct,
		Discount:   row.Discount,
		NotesMD:    row.NotesMD,
		Subtotal:   subtotal,
		Total:      total,
		Paid:       paid,
		Balance:    balance,
		Items:      items,
		Payments:   payments,
		Recurrence: row.Recurrence,
		RecurrenceNext: row.RecurrenceNext,
		RecurrenceEnd: row.RecurrenceEnd,
		RecurrenceParentID: row.RecurrenceParentID,
		CreatedAt:  row.CreatedAt,
		UpdatedAt:  row.UpdatedAt,
	}, nil
}

// ListInvoices returns invoices, newest first, matching the filter.
func (s *Service) ListInvoices(filter InvoiceFilter) ([]Invoice, error) {
	// Catch up any due recurring invoices before listing.
	if _, err := s.GenerateRecurringInvoices(""); err != nil {
		return nil, err
	}
	where := []string{"1=1"}
	args := []any{}
	if filter.ClientID > 0 {
		where = append(where, "i.client_id = ?")
		args = append(args, filter.ClientID)
	}
	switch strings.ToLower(strings.TrimSpace(filter.Status)) {
	case "draft", "sent", "void":
		where = append(where, "i.status = ?")
		args = append(args, strings.ToLower(filter.Status))
	case "unpaid":
		where = append(where, "i.status = 'sent'")
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		like := "%" + q + "%"
		where = append(where, "(i.number LIKE ? OR i.notes_md LIKE ? OR COALESCE(c.name, '') LIKE ?)")
		args = append(args, like, like, like)
	}
	rows, err := s.db.DB().Query(
		`SELECT i.id FROM invoices i LEFT JOIN clients c ON c.id = i.client_id WHERE `+
			strings.Join(where, " AND ")+` ORDER BY i.issue_date DESC, i.id DESC`, args...,
	)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	out := []Invoice{}
	for _, id := range ids {
		inv, err := s.GetInvoice(id)
		if err != nil {
			return nil, err
		}
		if strings.ToLower(strings.TrimSpace(filter.Status)) == "unpaid" &&
			(inv.Status == "paid" || inv.Status == "draft" || inv.Status == "void") {
			continue
		}
		out = append(out, inv)
	}
	return out, nil
}

// nextInvoiceNumber builds INV-YYYY-NNNN inside a transaction.
func nextInvoiceNumber(tx *sql.Tx, year int) (string, error) {
	prefix := fmt.Sprintf("INV-%d-", year)
	var maxSeq int
	// 9 = len("INV-2026-")
	if err := tx.QueryRow(
		`SELECT COALESCE(MAX(CAST(substr(number, 10) AS INTEGER)), 0) FROM invoices WHERE number LIKE ?`,
		prefix+"%",
	).Scan(&maxSeq); err != nil {
		return "", err
	}
	for seq := maxSeq + 1; seq < maxSeq+10000; seq++ {
		number := fmt.Sprintf("%s%04d", prefix, seq)
		var exists int
		err := tx.QueryRow(`SELECT 1 FROM invoices WHERE number = ?`, number).Scan(&exists)
		if err == sql.ErrNoRows {
			return number, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", errors.New("could not allocate an invoice number")
}

// CreateInvoice creates an invoice with its lines. The number is automatic:
// INV-<issue year>-<sequence>.
func (s *Service) CreateInvoice(in InvoiceInput) (Invoice, error) {
	in.ID = 0
	if err := s.checkClient(in.ClientID); err != nil {
		return Invoice{}, err
	}
	// Draft is the normal starting status; a new invoice cannot start as void
	// unless asked explicitly, which normalizeInvoiceInput already allows.
	in, err := normalizeInvoiceInput(in)
	if err != nil {
		return Invoice{}, err
	}
	issue, err := time.Parse(dateLayout, in.IssueDate)
	if err != nil {
		return Invoice{}, errors.New("issue date must use YYYY-MM-DD")
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Invoice{}, err
	}
	defer func() { _ = tx.Rollback() }()
	number, err := nextInvoiceNumber(tx, issue.Year())
	if err != nil {
		return Invoice{}, err
	}
	res, err := tx.Exec(
		`INSERT INTO invoices(number, client_id, issue_date, due_date, status, tax_pct, discount, notes_md,
		 recurrence, recurrence_next, recurrence_end, recurrence_parent_id, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		number, nullID(in.ClientID), in.IssueDate, in.DueDate, in.Status, in.TaxPct, in.Discount, in.NotesMD,
		in.Recurrence, in.RecurrenceNext, in.RecurrenceEnd, nullID(in.RecurrenceParentID), now, now,
	)
	if err != nil {
		return Invoice{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Invoice{}, err
	}
	if err := insertInvoiceItems(tx, id, in.Items); err != nil {
		return Invoice{}, err
	}
	if err := writeInvoiceActivity(tx, id, "created", "Invoice created: "+number); err != nil {
		return Invoice{}, err
	}
	if err := tx.Commit(); err != nil {
		return Invoice{}, err
	}
	return s.GetInvoice(id)
}

func insertInvoiceItems(tx *sql.Tx, invoiceID int64, items []InvoiceItemInput) error {
	for i, it := range items {
		productID := it.ProductID
		if productID < 0 {
			productID = 0
		}
		if _, err := tx.Exec(
			`INSERT INTO invoice_items(invoice_id, description, quantity, unit_price, product_id, position) VALUES(?, ?, ?, ?, ?, ?)`,
			invoiceID, it.Description, round2(it.Quantity), round2(it.UnitPrice), productID, i,
		); err != nil {
			return err
		}
	}
	return nil
}

// writeInvoiceActivity logs an invoice event against the invoice row.
func writeInvoiceActivity(tx *sql.Tx, id int64, kind, msg string) error {
	_, err := tx.Exec(
		`INSERT INTO activity_log(entity_module, entity_id, kind, message, actor, created_at) VALUES('business_invoices', ?, ?, ?, 'user', ?)`,
		id, kind, msg, nowRFC(),
	)
	return err
}

// UpdateInvoice edits an invoice and replaces its lines. Payments are kept.
func (s *Service) UpdateInvoice(in InvoiceInput) (Invoice, error) {
	if in.ID <= 0 {
		return Invoice{}, errors.New("invoice is required")
	}
	if _, err := s.getInvoiceRow(in.ID); err != nil {
		return Invoice{}, err
	}
	if err := s.checkClient(in.ClientID); err != nil {
		return Invoice{}, err
	}
	in, err := normalizeInvoiceInput(in)
	if err != nil {
		return Invoice{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Invoice{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE invoices SET client_id = ?, issue_date = ?, due_date = ?, status = ?, tax_pct = ?, discount = ?,
		 notes_md = ?, recurrence = ?, recurrence_next = ?, recurrence_end = ?, updated_at = ? WHERE id = ?`,
		nullID(in.ClientID), in.IssueDate, in.DueDate, in.Status, in.TaxPct, in.Discount, in.NotesMD,
		in.Recurrence, in.RecurrenceNext, in.RecurrenceEnd, now, in.ID,
	); err != nil {
		return Invoice{}, err
	}
	if _, err := tx.Exec(`DELETE FROM invoice_items WHERE invoice_id = ?`, in.ID); err != nil {
		return Invoice{}, err
	}
	if err := insertInvoiceItems(tx, in.ID, in.Items); err != nil {
		return Invoice{}, err
	}
	if err := writeInvoiceActivity(tx, in.ID, "updated", "Invoice updated"); err != nil {
		return Invoice{}, err
	}
	if err := tx.Commit(); err != nil {
		return Invoice{}, err
	}
	return s.GetInvoice(in.ID)
}

// DeleteInvoice removes an invoice with its lines and payments.
func (s *Service) DeleteInvoice(id int64) error {
	row, err := s.getInvoiceRow(id)
	if err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM invoices WHERE id = ?`, id); err != nil {
		return err
	}
	_ = writeInvoiceActivity(tx, id, "deleted", "Invoice deleted: "+row.Number)
	return tx.Commit()
}

// RecordPayment records money received against an invoice.
func (s *Service) RecordPayment(in PaymentInput) (Payment, error) {
	if in.InvoiceID <= 0 {
		return Payment{}, errors.New("invoice is required")
	}
	inv, err := s.GetInvoice(in.InvoiceID)
	if err != nil {
		return Payment{}, err
	}
	if inv.Status == "void" {
		return Payment{}, errors.New("cannot record a payment on a void invoice")
	}
	date, err := normRequiredDate(in.Date, "payment date", todayStr())
	if err != nil {
		return Payment{}, err
	}
	if math.IsNaN(in.Amount) || math.IsInf(in.Amount, 0) || in.Amount <= 0 {
		return Payment{}, errors.New("payment amount must be more than zero")
	}
	amount := round2(in.Amount)
	if amount > inv.Balance+0.005 {
		return Payment{}, fmt.Errorf("payment is larger than the balance (%s)", fmt.Sprintf("%.2f", inv.Balance))
	}
	method, err := normText(in.Method, 80, "payment method")
	if err != nil {
		return Payment{}, err
	}
	note, err := normText(in.Note, 500, "payment note")
	if err != nil {
		return Payment{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Payment{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO payments(invoice_id, date, amount, method, note, created_at) VALUES(?, ?, ?, ?, ?, ?)`,
		in.InvoiceID, date, amount, method, note, now,
	)
	if err != nil {
		return Payment{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Payment{}, err
	}
	// A payment on a draft invoice sends it, so it shows in unpaid lists.
	if inv.Status == "draft" {
		if _, err := tx.Exec(`UPDATE invoices SET status = 'sent', updated_at = ? WHERE id = ?`, now, in.InvoiceID); err != nil {
			return Payment{}, err
		}
	}
	if _, err := tx.Exec(`UPDATE invoices SET updated_at = ? WHERE id = ?`, now, in.InvoiceID); err != nil {
		return Payment{}, err
	}
	if err := writeInvoiceActivity(tx, in.InvoiceID, "payment", fmt.Sprintf("Payment recorded: %.2f", amount)); err != nil {
		return Payment{}, err
	}
	if err := tx.Commit(); err != nil {
		return Payment{}, err
	}
	return Payment{ID: id, InvoiceID: in.InvoiceID, Date: date, Amount: amount, Method: method, Note: note, CreatedAt: now}, nil
}

// DeletePayment removes a payment and updates the invoice status on read.
func (s *Service) DeletePayment(id int64) error {
	if id <= 0 {
		return errors.New("payment not found")
	}
	var invoiceID int64
	err := s.db.DB().QueryRow(`SELECT invoice_id FROM payments WHERE id = ?`, id).Scan(&invoiceID)
	if err == sql.ErrNoRows {
		return errors.New("payment not found")
	}
	if err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM payments WHERE id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE invoices SET updated_at = ? WHERE id = ?`, nowRFC(), invoiceID); err != nil {
		return err
	}
	if err := writeInvoiceActivity(tx, invoiceID, "payment_deleted", "Payment removed"); err != nil {
		return err
	}
	return tx.Commit()
}
