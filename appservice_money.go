package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"persona/internal/app"
	"persona/internal/modules/money"
)

// MoneyService exposes the personal money workspace (wallets, transactions,
// budgets, flexible plans, subscriptions, currencies, analysis, import/export).
type MoneyService struct {
	rt *app.Runtime
}

func NewMoneyService(rt *app.Runtime) *MoneyService {
	return &MoneyService{rt: rt}
}

func emitMoneyChanged(action string, id int64) {
	emitChanged("money", action, id)
}

// --- Settings ---

func (s *MoneyService) GetMoneySettings() (money.Settings, error) {
	return s.rt.Money.GetSettings()
}

func (s *MoneyService) SaveMoneySettings(in money.SettingsInput) (money.Settings, error) {
	out, err := s.rt.Money.SaveSettings(in)
	if err != nil {
		return money.Settings{}, err
	}
	emitMoneyChanged("settings_saved", 0)
	return out, nil
}

// --- Currencies & rates ---

func (s *MoneyService) ListCurrencies() ([]money.Currency, error) {
	return s.rt.Money.ListCurrencies()
}

func (s *MoneyService) CreateCurrency(in money.CurrencyInput) (money.Currency, error) {
	out, err := s.rt.Money.CreateCurrency(in)
	if err != nil {
		return money.Currency{}, err
	}
	emitMoneyChanged("currency_created", 0)
	return out, nil
}

func (s *MoneyService) UpdateCurrency(in money.CurrencyInput) (money.Currency, error) {
	out, err := s.rt.Money.UpdateCurrency(in)
	if err != nil {
		return money.Currency{}, err
	}
	emitMoneyChanged("currency_updated", 0)
	return out, nil
}

func (s *MoneyService) DeleteCurrency(code string) error {
	if err := s.rt.Money.DeleteCurrency(code); err != nil {
		return err
	}
	emitMoneyChanged("currency_deleted", 0)
	return nil
}

func (s *MoneyService) ListRates() ([]money.ExchangeRate, error) {
	return s.rt.Money.ListRates()
}

func (s *MoneyService) SaveRate(in money.RateInput) (money.ExchangeRate, error) {
	out, err := s.rt.Money.SaveRate(in)
	if err != nil {
		return money.ExchangeRate{}, err
	}
	emitMoneyChanged("rate_saved", out.ID)
	return out, nil
}

func (s *MoneyService) DeleteRate(id int64) error {
	if err := s.rt.Money.DeleteRate(id); err != nil {
		return err
	}
	emitMoneyChanged("rate_deleted", id)
	return nil
}

func (s *MoneyService) SyncRates() (money.RateSyncResult, error) {
	out, err := s.rt.Money.SyncRates(context.Background())
	if err != nil {
		return money.RateSyncResult{}, err
	}
	emitMoneyChanged("rates_synced", 0)
	return out, nil
}

func (s *MoneyService) ConvertCurrency(in money.ConvertInput) (money.ConvertResult, error) {
	return s.rt.Money.ConvertCurrency(in)
}

// --- Wallets & transfers ---

func (s *MoneyService) ListWallets(includeArchived bool) ([]money.Wallet, error) {
	return s.rt.Money.ListWallets(includeArchived)
}

func (s *MoneyService) GetWallet(id int64) (money.Wallet, error) {
	return s.rt.Money.GetWallet(id)
}

func (s *MoneyService) CreateWallet(in money.WalletInput) (money.Wallet, error) {
	out, err := s.rt.Money.CreateWallet(in)
	if err != nil {
		return money.Wallet{}, err
	}
	emitMoneyChanged("wallet_created", out.ID)
	return out, nil
}

func (s *MoneyService) UpdateWallet(in money.WalletInput) (money.Wallet, error) {
	out, err := s.rt.Money.UpdateWallet(in)
	if err != nil {
		return money.Wallet{}, err
	}
	emitMoneyChanged("wallet_updated", out.ID)
	return out, nil
}

func (s *MoneyService) DeleteWallet(id int64) error {
	if err := s.rt.Money.DeleteWallet(id); err != nil {
		return err
	}
	emitMoneyChanged("wallet_deleted", id)
	return nil
}

func (s *MoneyService) ListTransfers(filter money.TransferFilter) ([]money.Transfer, error) {
	return s.rt.Money.ListTransfers(filter)
}

func (s *MoneyService) GetTransfer(id int64) (money.Transfer, error) {
	return s.rt.Money.GetTransfer(id)
}

func (s *MoneyService) CreateTransfer(in money.TransferInput) (money.Transfer, error) {
	out, err := s.rt.Money.CreateTransfer(in)
	if err != nil {
		return money.Transfer{}, err
	}
	emitMoneyChanged("transfer_created", out.ID)
	return out, nil
}

func (s *MoneyService) UpdateTransfer(in money.TransferInput) (money.Transfer, error) {
	out, err := s.rt.Money.UpdateTransfer(in)
	if err != nil {
		return money.Transfer{}, err
	}
	emitMoneyChanged("transfer_updated", out.ID)
	return out, nil
}

func (s *MoneyService) DeleteTransfer(id int64) error {
	if err := s.rt.Money.DeleteTransfer(id); err != nil {
		return err
	}
	emitMoneyChanged("transfer_deleted", id)
	return nil
}

// --- Categories ---

func (s *MoneyService) ListCategories(includeArchived bool) ([]money.Category, error) {
	return s.rt.Money.ListCategories(includeArchived)
}

func (s *MoneyService) GetCategory(id int64) (money.Category, error) {
	return s.rt.Money.GetCategory(id)
}

func (s *MoneyService) CreateCategory(in money.CategoryInput) (money.Category, error) {
	out, err := s.rt.Money.CreateCategory(in)
	if err != nil {
		return money.Category{}, err
	}
	emitMoneyChanged("category_created", out.ID)
	return out, nil
}

func (s *MoneyService) UpdateCategory(in money.CategoryInput) (money.Category, error) {
	out, err := s.rt.Money.UpdateCategory(in)
	if err != nil {
		return money.Category{}, err
	}
	emitMoneyChanged("category_updated", out.ID)
	return out, nil
}

func (s *MoneyService) DeleteCategory(id int64) error {
	if err := s.rt.Money.DeleteCategory(id); err != nil {
		return err
	}
	emitMoneyChanged("category_deleted", id)
	return nil
}

// --- Transactions ---

func (s *MoneyService) ListTransactions(filter money.TransactionFilter) (money.TransactionPage, error) {
	return s.rt.Money.ListTransactions(filter)
}

func (s *MoneyService) GetTransaction(id int64) (money.Transaction, error) {
	return s.rt.Money.GetTransaction(id)
}

func (s *MoneyService) CreateTransaction(in money.TransactionInput) (money.Transaction, error) {
	out, err := s.rt.Money.CreateTransaction(in)
	if err != nil {
		return money.Transaction{}, err
	}
	emitMoneyChanged("transaction_created", out.ID)
	return out, nil
}

func (s *MoneyService) UpdateTransaction(in money.TransactionInput) (money.Transaction, error) {
	out, err := s.rt.Money.UpdateTransaction(in)
	if err != nil {
		return money.Transaction{}, err
	}
	emitMoneyChanged("transaction_updated", out.ID)
	return out, nil
}

func (s *MoneyService) DeleteTransaction(id int64) error {
	if err := s.rt.Money.DeleteTransaction(id); err != nil {
		return err
	}
	emitMoneyChanged("transaction_deleted", id)
	return nil
}

// --- Budgets ---

func (s *MoneyService) ListBudgets() ([]money.Budget, error) {
	return s.rt.Money.ListBudgets()
}

func (s *MoneyService) GetBudget(id int64) (money.Budget, error) {
	return s.rt.Money.GetBudget(id)
}

func (s *MoneyService) CreateBudget(in money.BudgetInput) (money.Budget, error) {
	out, err := s.rt.Money.CreateBudget(in)
	if err != nil {
		return money.Budget{}, err
	}
	emitMoneyChanged("budget_created", out.ID)
	return out, nil
}

func (s *MoneyService) UpdateBudget(in money.BudgetInput) (money.Budget, error) {
	out, err := s.rt.Money.UpdateBudget(in)
	if err != nil {
		return money.Budget{}, err
	}
	emitMoneyChanged("budget_updated", out.ID)
	return out, nil
}

func (s *MoneyService) DeleteBudget(id int64) error {
	if err := s.rt.Money.DeleteBudget(id); err != nil {
		return err
	}
	emitMoneyChanged("budget_deleted", id)
	return nil
}

func (s *MoneyService) GetBudgetStatus(id int64) (money.BudgetStatus, error) {
	return s.rt.Money.GetBudgetStatus(id)
}

func (s *MoneyService) BudgetStatuses() ([]money.BudgetStatus, error) {
	return s.rt.Money.BudgetStatuses()
}

func (s *MoneyService) QuickLogBudgetSpend(budgetID int64, amount float64, walletID int64, merchant, notes, date string) (money.BudgetSpendResult, error) {
	out, err := s.rt.Money.QuickLogBudgetSpend(budgetID, amount, walletID, merchant, notes, date)
	if err != nil {
		return money.BudgetSpendResult{}, err
	}
	emitMoneyChanged("budget_spent", out.Budget.ID)
	return out, nil
}

// --- Subscriptions ---

func (s *MoneyService) ListSubscriptions(filter money.SubscriptionFilter) ([]money.Subscription, error) {
	return s.rt.Money.ListSubscriptions(filter)
}

func (s *MoneyService) GetSubscription(id int64) (money.Subscription, error) {
	return s.rt.Money.GetSubscription(id)
}

func (s *MoneyService) CreateSubscription(in money.SubscriptionInput) (money.Subscription, error) {
	out, err := s.rt.Money.CreateSubscription(in)
	if err != nil {
		return money.Subscription{}, err
	}
	emitMoneyChanged("subscription_created", out.ID)
	return out, nil
}

func (s *MoneyService) UpdateSubscription(in money.SubscriptionInput) (money.Subscription, error) {
	out, err := s.rt.Money.UpdateSubscription(in)
	if err != nil {
		return money.Subscription{}, err
	}
	emitMoneyChanged("subscription_updated", out.ID)
	return out, nil
}

func (s *MoneyService) DeleteSubscription(id int64) error {
	if err := s.rt.Money.DeleteSubscription(id); err != nil {
		return err
	}
	emitMoneyChanged("subscription_deleted", id)
	return nil
}

func (s *MoneyService) CancelSubscription(id int64, reason string) (money.Subscription, error) {
	out, err := s.rt.Money.CancelSubscription(id, reason)
	if err != nil {
		return money.Subscription{}, err
	}
	emitMoneyChanged("subscription_cancelled", out.ID)
	return out, nil
}

func (s *MoneyService) SetSubscriptionStatus(id int64, status, reason string) (money.Subscription, error) {
	out, err := s.rt.Money.SetSubscriptionStatus(id, status, reason)
	if err != nil {
		return money.Subscription{}, err
	}
	emitMoneyChanged("subscription_status", out.ID)
	return out, nil
}

func (s *MoneyService) PostSubscriptionCharge(id int64, date string) (money.SubscriptionChargeResult, error) {
	out, err := s.rt.Money.PostSubscriptionCharge(id, date)
	if err != nil {
		return money.SubscriptionChargeResult{}, err
	}
	emitMoneyChanged("subscription_charged", out.Subscription.ID)
	return out, nil
}

func (s *MoneyService) RunSubscriptionChargesNow() (int, error) {
	n, err := s.rt.Money.ProcessDueSubscriptionsAt(time.Now())
	if err != nil {
		return n, err
	}
	if n > 0 {
		emitMoneyChanged("subscription_posted", 0)
	}
	return n, nil
}

func (s *MoneyService) SubscriptionSummary() (money.SubscriptionSummary, error) {
	return s.rt.Money.SubscriptionSummary()
}

func (s *MoneyService) ListSubscriptionHistory(subscriptionID int64, limit int) ([]money.SubscriptionHistory, error) {
	return s.rt.Money.ListSubscriptionHistory(subscriptionID, limit)
}

// --- Recurring income / expense rules ---

func (s *MoneyService) ListRecurringRules(filter money.RecurringRuleFilter) ([]money.RecurringRule, error) {
	return s.rt.Money.ListRecurringRules(filter)
}

func (s *MoneyService) GetRecurringRule(id int64) (money.RecurringRule, error) {
	return s.rt.Money.GetRecurringRule(id)
}

func (s *MoneyService) CreateRecurringRule(in money.RecurringRuleInput) (money.RecurringRule, error) {
	out, err := s.rt.Money.CreateRecurringRule(in)
	if err != nil {
		return money.RecurringRule{}, err
	}
	emitMoneyChanged("recurring_rule_created", out.ID)
	return out, nil
}

func (s *MoneyService) UpdateRecurringRule(in money.RecurringRuleInput) (money.RecurringRule, error) {
	out, err := s.rt.Money.UpdateRecurringRule(in)
	if err != nil {
		return money.RecurringRule{}, err
	}
	emitMoneyChanged("recurring_rule_updated", out.ID)
	return out, nil
}

func (s *MoneyService) DeleteRecurringRule(id int64) error {
	if err := s.rt.Money.DeleteRecurringRule(id); err != nil {
		return err
	}
	emitMoneyChanged("recurring_rule_deleted", id)
	return nil
}

func (s *MoneyService) SetRecurringRuleActive(id int64, active bool) (money.RecurringRule, error) {
	out, err := s.rt.Money.SetRecurringRuleActive(id, active)
	if err != nil {
		return money.RecurringRule{}, err
	}
	emitMoneyChanged("recurring_rule_status", out.ID)
	return out, nil
}

func (s *MoneyService) PostRecurringRule(id int64, date string) (money.RecurringPostResult, error) {
	out, err := s.rt.Money.PostRecurringRule(id, date)
	if err != nil {
		return money.RecurringPostResult{}, err
	}
	emitMoneyChanged("recurring_rule_posted", out.Rule.ID)
	return out, nil
}

func (s *MoneyService) ProcessDueRecurringRulesNow() (int, error) {
	n, err := s.rt.Money.ProcessDueRecurringRulesAt(time.Now())
	if err != nil {
		return n, err
	}
	if n > 0 {
		emitMoneyChanged("recurring_posted", 0)
	}
	return n, nil
}

// --- Flexible plan ---

func (s *MoneyService) GetPlan(start string, days int, currency string) (money.PlanResult, error) {
	return s.rt.Money.GetPlan(start, days, currency)
}

func (s *MoneyService) ListPlanItems(from, to string) ([]money.PlanItem, error) {
	return s.rt.Money.ListPlanItems(from, to)
}

func (s *MoneyService) CreatePlanItem(in money.PlanItemInput) (money.PlanItem, error) {
	out, err := s.rt.Money.CreatePlanItem(in)
	if err != nil {
		return money.PlanItem{}, err
	}
	emitMoneyChanged("plan_created", out.ID)
	return out, nil
}

func (s *MoneyService) UpdatePlanItem(in money.PlanItemInput) (money.PlanItem, error) {
	out, err := s.rt.Money.UpdatePlanItem(in)
	if err != nil {
		return money.PlanItem{}, err
	}
	emitMoneyChanged("plan_updated", out.ID)
	return out, nil
}

func (s *MoneyService) DeletePlanItem(id int64) error {
	if err := s.rt.Money.DeletePlanItem(id); err != nil {
		return err
	}
	emitMoneyChanged("plan_deleted", id)
	return nil
}

func (s *MoneyService) PostPlanItem(in money.PlanPostInput) (money.PlanPostResult, error) {
	out, err := s.rt.Money.PostPlanItem(in)
	if err != nil {
		return money.PlanPostResult{}, err
	}
	emitMoneyChanged("plan_posted", out.Item.ID)
	return out, nil
}

func (s *MoneyService) ClearPlanItems(from, to string) (int, error) {
	n, err := s.rt.Money.ClearPlanItems(from, to)
	if err != nil {
		return n, err
	}
	emitMoneyChanged("plan_cleared", 0)
	return n, nil
}

// --- Overview & analysis ---

func (s *MoneyService) GetMoneyOverview() (money.Overview, error) {
	return s.rt.Money.Overview()
}

func (s *MoneyService) GetMoneyAnalysis(filter money.AnalysisFilter) (money.Analysis, error) {
	return s.rt.Money.GetAnalysis(filter)
}

// --- Export / import ---

func (s *MoneyService) exportDir() (string, error) {
	dir := filepath.Join(s.rt.Paths.DataDir, "exports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func (s *MoneyService) writeExport(prefix, ext string, content []byte, count int) (money.ExportResult, error) {
	dir, err := s.exportDir()
	if err != nil {
		return money.ExportResult{}, err
	}
	fileName := prefix + "-" + time.Now().Format("20060102-150405") + ext
	path := filepath.Join(dir, fileName)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return money.ExportResult{}, err
	}
	return money.ExportResult{Path: path, FileName: fileName, Count: count}, nil
}

// ExportMoneyJSON writes the complete portable money dataset to exports/.
func (s *MoneyService) ExportMoneyJSON() (money.ExportResult, error) {
	file, err := s.rt.Money.BuildExport()
	if err != nil {
		return money.ExportResult{}, err
	}
	content, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return money.ExportResult{}, err
	}
	return s.writeExport("money", ".json", content, len(file.Transactions))
}

// ExportTransactionsCSV writes filtered transactions to exports/.
func (s *MoneyService) ExportTransactionsCSV(filter money.TransactionFilter) (money.ExportResult, error) {
	content, count, err := s.rt.Money.ExportTransactionsCSV(filter)
	if err != nil {
		return money.ExportResult{}, err
	}
	return s.writeExport("money-transactions", ".csv", []byte(content), count)
}

// ImportMoneyJSON imports a money JSON export (mode "replace" or "merge").
func (s *MoneyService) ImportMoneyJSON(raw, mode string) (money.ImportResult, error) {
	out, err := s.rt.Money.ImportJSON(raw, mode)
	if err != nil {
		return money.ImportResult{}, err
	}
	emitMoneyChanged("imported", 0)
	return out, nil
}

// ImportTransactionsCSV imports a flexible transaction CSV from a bank or spreadsheet.
func (s *MoneyService) ImportTransactionsCSV(raw, defaultWallet string) (money.ImportResult, error) {
	out, err := s.rt.Money.ImportTransactionsCSV(raw, defaultWallet)
	if err != nil {
		return money.ImportResult{}, err
	}
	emitMoneyChanged("imported", 0)
	return out, nil
}
