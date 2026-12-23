package main

import (
	"os"
	"path/filepath"
	"time"

	"persona/internal/app"
	"persona/internal/modules/business"
)

// BusinessService exposes clients, deals, products, invoices, money and time
// tracking to the Wails frontend.
type BusinessService struct {
	rt *app.Runtime
}

// CSVExportResult reports a CSV file written to the exports folder.
type CSVExportResult struct {
	Path     string `json:"path"`
	FileName string `json:"fileName"`
	Count    int    `json:"count"`
}

// InvoiceExportResult reports the printable HTML invoice file written.
type InvoiceExportResult struct {
	Path     string `json:"path"`
	FileName string `json:"fileName"`
}

func NewBusinessService(rt *app.Runtime) *BusinessService {
	return &BusinessService{rt: rt}
}

func emitBusinessChanged(action string, id int64) {
	emitChanged("business", action, id)
}

// Overview returns the business dashboard numbers.

func (s *BusinessService) GetBusinessOverview() (business.Overview, error) {
	return s.rt.Business.Overview()
}

// --- Clients ---

func (s *BusinessService) ListClients(filter business.ClientFilter) ([]business.Client, error) {
	return s.rt.Business.ListClients(filter)
}

func (s *BusinessService) GetClient(id int64) (business.Client, error) {
	return s.rt.Business.GetClient(id)
}

func (s *BusinessService) CreateClient(in business.ClientInput) (business.Client, error) {
	c, err := s.rt.Business.CreateClient(in)
	if err != nil {
		return business.Client{}, err
	}
	emitBusinessChanged("client_created", c.ID)
	return c, nil
}

func (s *BusinessService) UpdateClient(in business.ClientInput) (business.Client, error) {
	c, err := s.rt.Business.UpdateClient(in)
	if err != nil {
		return business.Client{}, err
	}
	emitBusinessChanged("client_updated", c.ID)
	return c, nil
}

func (s *BusinessService) DeleteClient(id int64) error {
	if err := s.rt.Business.DeleteClient(id); err != nil {
		return err
	}
	emitBusinessChanged("client_deleted", id)
	return nil
}

// --- Deal stages ---

func (s *BusinessService) ListDealStages() ([]business.DealStage, error) {
	return s.rt.Business.ListDealStages()
}

func (s *BusinessService) CreateDealStage(in business.DealStageInput) (business.DealStage, error) {
	st, err := s.rt.Business.CreateDealStage(in)
	if err != nil {
		return business.DealStage{}, err
	}
	emitBusinessChanged("stage_created", st.ID)
	return st, nil
}

func (s *BusinessService) UpdateDealStage(in business.DealStageInput) (business.DealStage, error) {
	st, err := s.rt.Business.UpdateDealStage(in)
	if err != nil {
		return business.DealStage{}, err
	}
	emitBusinessChanged("stage_updated", st.ID)
	return st, nil
}

func (s *BusinessService) MoveDealStage(id int64, position int) error {
	if err := s.rt.Business.MoveDealStage(id, position); err != nil {
		return err
	}
	emitBusinessChanged("stage_moved", id)
	return nil
}

func (s *BusinessService) DeleteDealStage(id int64) error {
	if err := s.rt.Business.DeleteDealStage(id); err != nil {
		return err
	}
	emitBusinessChanged("stage_deleted", id)
	return nil
}

// --- Deals ---

func (s *BusinessService) ListDeals(filter business.DealFilter) ([]business.Deal, error) {
	return s.rt.Business.ListDeals(filter)
}

func (s *BusinessService) GetDeal(id int64) (business.Deal, error) {
	return s.rt.Business.GetDeal(id)
}

func (s *BusinessService) CreateDeal(in business.DealInput) (business.Deal, error) {
	d, err := s.rt.Business.CreateDeal(in)
	if err != nil {
		return business.Deal{}, err
	}
	emitBusinessChanged("deal_created", d.ID)
	return d, nil
}

func (s *BusinessService) UpdateDeal(in business.DealInput) (business.Deal, error) {
	d, err := s.rt.Business.UpdateDeal(in)
	if err != nil {
		return business.Deal{}, err
	}
	emitBusinessChanged("deal_updated", d.ID)
	return d, nil
}

func (s *BusinessService) DeleteDeal(id int64) error {
	if err := s.rt.Business.DeleteDeal(id); err != nil {
		return err
	}
	emitBusinessChanged("deal_deleted", id)
	return nil
}

func (s *BusinessService) MoveDeal(id, stageID int64, position int) (business.Deal, error) {
	d, err := s.rt.Business.MoveDeal(id, stageID, position)
	if err != nil {
		return business.Deal{}, err
	}
	emitBusinessChanged("deal_moved", d.ID)
	return d, nil
}

// --- Products ---

func (s *BusinessService) ListProducts(filter business.ProductFilter) ([]business.Product, error) {
	return s.rt.Business.ListProducts(filter)
}

func (s *BusinessService) GetProduct(id int64) (business.Product, error) {
	return s.rt.Business.GetProduct(id)
}

func (s *BusinessService) CreateProduct(in business.ProductInput) (business.Product, error) {
	p, err := s.rt.Business.CreateProduct(in)
	if err != nil {
		return business.Product{}, err
	}
	emitBusinessChanged("product_created", p.ID)
	return p, nil
}

func (s *BusinessService) UpdateProduct(in business.ProductInput) (business.Product, error) {
	p, err := s.rt.Business.UpdateProduct(in)
	if err != nil {
		return business.Product{}, err
	}
	emitBusinessChanged("product_updated", p.ID)
	return p, nil
}

func (s *BusinessService) DeleteProduct(id int64) error {
	if err := s.rt.Business.DeleteProduct(id); err != nil {
		return err
	}
	emitBusinessChanged("product_deleted", id)
	return nil
}

// --- Invoices ---

func (s *BusinessService) ListInvoices(filter business.InvoiceFilter) ([]business.Invoice, error) {
	return s.rt.Business.ListInvoices(filter)
}

func (s *BusinessService) GetInvoice(id int64) (business.Invoice, error) {
	return s.rt.Business.GetInvoice(id)
}

func (s *BusinessService) CreateInvoice(in business.InvoiceInput) (business.Invoice, error) {
	inv, err := s.rt.Business.CreateInvoice(in)
	if err != nil {
		return business.Invoice{}, err
	}
	emitBusinessChanged("invoice_created", inv.ID)
	return inv, nil
}

func (s *BusinessService) UpdateInvoice(in business.InvoiceInput) (business.Invoice, error) {
	inv, err := s.rt.Business.UpdateInvoice(in)
	if err != nil {
		return business.Invoice{}, err
	}
	emitBusinessChanged("invoice_updated", inv.ID)
	return inv, nil
}

func (s *BusinessService) DeleteInvoice(id int64) error {
	if err := s.rt.Business.DeleteInvoice(id); err != nil {
		return err
	}
	emitBusinessChanged("invoice_deleted", id)
	return nil
}

// ExportInvoicesCSV writes filtered invoices to a CSV file in exports.
func (s *BusinessService) ExportInvoicesCSV(filter business.InvoiceFilter) (CSVExportResult, error) {
	content, count, err := s.rt.Business.ExportInvoicesCSV(filter)
	if err != nil {
		return CSVExportResult{}, err
	}
	return s.writeCSVExport("invoices", content, count)
}

// ExportMoneyCSV writes filtered money entries to a CSV file in exports.
func (s *BusinessService) ExportMoneyCSV(filter business.MoneyFilter) (CSVExportResult, error) {
	content, count, err := s.rt.Business.ExportMoneyCSV(filter)
	if err != nil {
		return CSVExportResult{}, err
	}
	return s.writeCSVExport("money", content, count)
}

func (s *BusinessService) writeCSVExport(prefix, content string, count int) (CSVExportResult, error) {
	dir := filepath.Join(s.rt.Paths.DataDir, "exports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return CSVExportResult{}, err
	}
	fileName := prefix + "-" + time.Now().Format("20060102-150405") + ".csv"
	path := filepath.Join(dir, fileName)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return CSVExportResult{}, err
	}
	return CSVExportResult{Path: path, FileName: fileName, Count: count}, nil
}

// ExportInvoiceHTML writes a print-ready HTML invoice to the exports folder.
func (s *BusinessService) ExportInvoiceHTML(id int64) (InvoiceExportResult, error) {
	content, fileName, err := s.rt.Business.ExportInvoiceHTML(id)
	if err != nil {
		return InvoiceExportResult{}, err
	}
	dir := filepath.Join(s.rt.Paths.DataDir, "exports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return InvoiceExportResult{}, err
	}
	path := filepath.Join(dir, fileName)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return InvoiceExportResult{}, err
	}
	return InvoiceExportResult{Path: path, FileName: fileName}, nil
}

func (s *BusinessService) RecordPayment(in business.PaymentInput) (business.Payment, error) {
	p, err := s.rt.Business.RecordPayment(in)
	if err != nil {
		return business.Payment{}, err
	}
	emitBusinessChanged("payment_recorded", p.InvoiceID)
	return p, nil
}

func (s *BusinessService) DeletePayment(id int64) error {
	if err := s.rt.Business.DeletePayment(id); err != nil {
		return err
	}
	emitBusinessChanged("payment_deleted", id)
	return nil
}

// --- Money ---

func (s *BusinessService) ListMoneyCategories() ([]business.MoneyCategory, error) {
	return s.rt.Business.ListMoneyCategories()
}

func (s *BusinessService) CreateMoneyCategory(in business.MoneyCategoryInput) (business.MoneyCategory, error) {
	c, err := s.rt.Business.CreateMoneyCategory(in)
	if err != nil {
		return business.MoneyCategory{}, err
	}
	emitBusinessChanged("category_created", c.ID)
	return c, nil
}

func (s *BusinessService) UpdateMoneyCategory(in business.MoneyCategoryInput) (business.MoneyCategory, error) {
	c, err := s.rt.Business.UpdateMoneyCategory(in)
	if err != nil {
		return business.MoneyCategory{}, err
	}
	emitBusinessChanged("category_updated", c.ID)
	return c, nil
}

func (s *BusinessService) DeleteMoneyCategory(id int64) error {
	if err := s.rt.Business.DeleteMoneyCategory(id); err != nil {
		return err
	}
	emitBusinessChanged("category_deleted", id)
	return nil
}

func (s *BusinessService) ListMoneyEntries(filter business.MoneyFilter) ([]business.MoneyEntry, error) {
	return s.rt.Business.ListMoneyEntries(filter)
}

func (s *BusinessService) GetMoneyEntry(id int64) (business.MoneyEntry, error) {
	return s.rt.Business.GetMoneyEntry(id)
}

func (s *BusinessService) CreateMoneyEntry(in business.MoneyEntryInput) (business.MoneyEntry, error) {
	m, err := s.rt.Business.CreateMoneyEntry(in)
	if err != nil {
		return business.MoneyEntry{}, err
	}
	emitBusinessChanged("money_created", m.ID)
	return m, nil
}

func (s *BusinessService) UpdateMoneyEntry(in business.MoneyEntryInput) (business.MoneyEntry, error) {
	m, err := s.rt.Business.UpdateMoneyEntry(in)
	if err != nil {
		return business.MoneyEntry{}, err
	}
	emitBusinessChanged("money_updated", m.ID)
	return m, nil
}

func (s *BusinessService) DeleteMoneyEntry(id int64) error {
	if err := s.rt.Business.DeleteMoneyEntry(id); err != nil {
		return err
	}
	emitBusinessChanged("money_deleted", id)
	return nil
}

func (s *BusinessService) SetMoneyEntryReceipt(entryID int64, fileName, mime, contentBase64 string) (business.MoneyEntry, error) {
	m, err := s.rt.Business.SetMoneyEntryReceipt(entryID, fileName, mime, contentBase64)
	if err != nil {
		return business.MoneyEntry{}, err
	}
	emitBusinessChanged("money_receipt", m.ID)
	return m, nil
}

func (s *BusinessService) GetMoneyEntryReceipt(entryID int64) (business.ReceiptData, error) {
	return s.rt.Business.GetMoneyEntryReceipt(entryID)
}

func (s *BusinessService) DeleteMoneyEntryReceipt(entryID int64) (business.MoneyEntry, error) {
	m, err := s.rt.Business.DeleteMoneyEntryReceipt(entryID)
	if err != nil {
		return business.MoneyEntry{}, err
	}
	emitBusinessChanged("money_receipt_removed", m.ID)
	return m, nil
}

// --- Time ---

func (s *BusinessService) ListTimeEntries(filter business.TimeEntryFilter) ([]business.TimeEntry, error) {
	return s.rt.Business.ListTimeEntries(filter)
}

func (s *BusinessService) GetTimeEntry(id int64) (business.TimeEntry, error) {
	return s.rt.Business.GetTimeEntry(id)
}

func (s *BusinessService) CreateTimeEntry(in business.TimeEntryInput) (business.TimeEntry, error) {
	t, err := s.rt.Business.CreateTimeEntry(in)
	if err != nil {
		return business.TimeEntry{}, err
	}
	emitBusinessChanged("time_created", t.ID)
	return t, nil
}

func (s *BusinessService) UpdateTimeEntry(in business.TimeEntryInput) (business.TimeEntry, error) {
	t, err := s.rt.Business.UpdateTimeEntry(in)
	if err != nil {
		return business.TimeEntry{}, err
	}
	emitBusinessChanged("time_updated", t.ID)
	return t, nil
}

func (s *BusinessService) DeleteTimeEntry(id int64) error {
	if err := s.rt.Business.DeleteTimeEntry(id); err != nil {
		return err
	}
	emitBusinessChanged("time_deleted", id)
	return nil
}

func (s *BusinessService) StartTimer(in business.TimerStartInput) (business.TimeEntry, error) {
	t, err := s.rt.Business.StartTimer(in)
	if err != nil {
		return business.TimeEntry{}, err
	}
	emitBusinessChanged("timer_started", t.ID)
	return t, nil
}

func (s *BusinessService) StopTimer(id int64) (business.TimeEntry, error) {
	t, err := s.rt.Business.StopTimer(id)
	if err != nil {
		return business.TimeEntry{}, err
	}
	emitBusinessChanged("timer_stopped", t.ID)
	return t, nil
}

func (s *BusinessService) SetTimeEntryInvoiced(id int64, invoiced bool) (business.TimeEntry, error) {
	t, err := s.rt.Business.SetTimeEntryInvoiced(id, invoiced)
	if err != nil {
		return business.TimeEntry{}, err
	}
	emitBusinessChanged("time_invoiced", t.ID)
	return t, nil
}

func (s *BusinessService) RunningTimer() (*business.TimeEntry, error) {
	return s.rt.Business.RunningTimer()
}

// --- Budgets ---

func (s *BusinessService) ListBudgets() ([]business.Budget, error) {
	return s.rt.Business.ListBudgets()
}

func (s *BusinessService) GetBudget(id int64) (business.Budget, error) {
	return s.rt.Business.GetBudget(id)
}

func (s *BusinessService) CreateBudget(in business.BudgetInput) (business.Budget, error) {
	b, err := s.rt.Business.CreateBudget(in)
	if err != nil {
		return business.Budget{}, err
	}
	emitBusinessChanged("budget_created", b.ID)
	return b, nil
}

func (s *BusinessService) UpdateBudget(in business.BudgetInput) (business.Budget, error) {
	b, err := s.rt.Business.UpdateBudget(in)
	if err != nil {
		return business.Budget{}, err
	}
	emitBusinessChanged("budget_updated", b.ID)
	return b, nil
}

func (s *BusinessService) DeleteBudget(id int64) error {
	if err := s.rt.Business.DeleteBudget(id); err != nil {
		return err
	}
	emitBusinessChanged("budget_deleted", id)
	return nil
}

// BudgetStatus returns enabled budget progress and totals for a month
// ("YYYY-MM", empty means the current local month).
func (s *BusinessService) BudgetStatus(month string) (business.BudgetSummary, error) {
	return s.rt.Business.BudgetStatus(month)
}

// --- Recurring money, bills and subscriptions ---

func (s *BusinessService) ListRecurringRules(filter business.RecurringRuleFilter) ([]business.RecurringRule, error) {
	return s.rt.Business.ListRules(filter)
}

func (s *BusinessService) GetRecurringRule(id int64) (business.RecurringRule, error) {
	return s.rt.Business.GetRule(id)
}

func (s *BusinessService) CreateRecurringRule(in business.RecurringRuleInput) (business.RecurringRule, error) {
	r, err := s.rt.Business.CreateRule(in)
	if err != nil {
		return business.RecurringRule{}, err
	}
	emitBusinessChanged("recurring_rule_created", r.ID)
	return r, nil
}

func (s *BusinessService) UpdateRecurringRule(in business.RecurringRuleInput) (business.RecurringRule, error) {
	r, err := s.rt.Business.UpdateRule(in)
	if err != nil {
		return business.RecurringRule{}, err
	}
	emitBusinessChanged("recurring_rule_updated", r.ID)
	return r, nil
}

func (s *BusinessService) DeleteRecurringRule(id int64) error {
	if err := s.rt.Business.DeleteRule(id); err != nil {
		return err
	}
	emitBusinessChanged("recurring_rule_deleted", id)
	return nil
}

// RunRecurringNow posts all due recurring money occurrences up to today and
// returns how many money entries were created.
func (s *BusinessService) RunRecurringNow() (int, error) {
	n, err := s.rt.Business.GenerateRecurringMoney("")
	if err != nil {
		return n, err
	}
	if n > 0 {
		emitBusinessChanged("recurring_posted", 0)
	}
	return n, nil
}

// UpcomingBills expands active recurring rules into occurrences in the next
// days window (default 30).
func (s *BusinessService) UpcomingBills(days int) ([]business.UpcomingBill, error) {
	return s.rt.Business.UpcomingBills(days)
}

// SubscriptionSummary totals active subscription rules with normalized monthly
// and yearly costs, and reports the next renewal.
func (s *BusinessService) SubscriptionSummary() (business.SubscriptionSummary, error) {
	return s.rt.Business.SubscriptionSummary()
}

// ListSubscriptionPriceHistory returns logged subscription price/frequency
// changes, newest first. ruleID 0 lists every rule.
func (s *BusinessService) ListSubscriptionPriceHistory(ruleID int64, limit int) ([]business.SubscriptionPriceChange, error) {
	return s.rt.Business.ListSubscriptionPriceHistory(ruleID, limit)
}
