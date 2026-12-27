package money

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"persona/internal/store"
)

func newTestService(t *testing.T, now time.Time) (*Service, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "money.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatalf("core migrations: %v", err)
	}
	if err := st.ApplyModuleMigrations("money", migrations); err != nil {
		t.Fatalf("money migrations: %v", err)
	}
	svc := NewService(st)
	svc.now = func() time.Time { return now }
	return svc, st
}

func mustWallet(t *testing.T, svc *Service, name, currency string, opening float64) Wallet {
	t.Helper()
	w, err := svc.CreateWallet(WalletInput{Name: name, Kind: "cash", Currency: currency, OpeningBalance: opening, IncludeInTotal: true, Color: "#4f46e5"})
	if err != nil {
		t.Fatalf("create wallet %s: %v", name, err)
	}
	return w
}

func mustTx(t *testing.T, svc *Service, in TransactionInput) Transaction {
	t.Helper()
	tx, err := svc.CreateTransaction(in)
	if err != nil {
		t.Fatalf("create transaction %+v: %v", in, err)
	}
	return tx
}

func TestCurrenciesRatesConversionAndRebuild(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	svc, _ := newTestService(t, now)
	cur, err := svc.ListCurrencies()
	if err != nil || len(cur) < 10 {
		t.Fatalf("seeded currencies = %d, err=%v", len(cur), err)
	}
	if cur[0].Code != "USD" || !cur[0].IsBase {
		t.Fatalf("base currency should sort first, got %+v", cur[0])
	}
	conv, err := svc.ConvertCurrency(ConvertInput{Amount: 100, From: "USD", To: "EUR"})
	if err != nil || !conv.RateMissing {
		t.Fatalf("expected missing rate, got %+v err=%v", conv, err)
	}
	// Manual USD -> EUR and EUR -> GBP create a multi-hop USD -> GBP path.
	if _, err := svc.SaveRate(RateInput{BaseCode: "USD", QuoteCode: "EUR", Rate: 0.9}); err != nil {
		t.Fatalf("save rate: %v", err)
	}
	if _, err := svc.SaveRate(RateInput{BaseCode: "EUR", QuoteCode: "GBP", Rate: 0.85}); err != nil {
		t.Fatalf("save second rate: %v", err)
	}
	conv, err = svc.ConvertCurrency(ConvertInput{Amount: 100, From: "USD", To: "GBP"})
	if err != nil || conv.RateMissing || conv.Source != "cross_manual" {
		t.Fatalf("cross conversion = %+v err=%v", conv, err)
	}
	if conv.Converted != 76.5 {
		t.Fatalf("100 USD -> GBP = %v, want 76.5 via EUR", conv.Converted)
	}
	if back, _ := svc.ConvertCurrency(ConvertInput{Amount: 90, From: "EUR", To: "USD"}); back.RateMissing || back.Converted != 100 {
		t.Fatalf("inverse conversion = %+v", back)
	}
	// Transactions keep a base-currency snapshot.
	usd := mustWallet(t, svc, "Cash", "USD", 0)
	eur := mustWallet(t, svc, "Euro Account", "EUR", 0)
	_, err = svc.CreateTransaction(TransactionInput{Kind: "expense", Date: "2026-12-27", Amount: 100, Currency: "USD", WalletID: eur.ID, Merchant: "wrong currency"})
	if err == nil {
		t.Fatal("expected wallet currency mismatch error")
	}
	tx := mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-12-27", Amount: 100, WalletID: eur.ID, Merchant: "Paris dinner"})
	if tx.Currency != "EUR" || tx.BaseAmount != 111.11 || tx.BaseRate != 1/0.9 {
		t.Fatalf("EUR transaction snapshot = %+v", tx)
	}
	_ = usd

	// Auto sync never overwrites a manual pair, but adds new auto rates and
	// refreshes base snapshots when a rate changes.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"base":"USD","rates":{"EUR":0.5,"GBP":0.8,"CAD":1.3,"ZZZ":9}}`))
	}))
	defer server.Close()
	svc.SetRateEndpoints([]string{server.URL + "/latest?from={base}"})
	result, err := svc.SyncRates(context.Background())
	if err != nil || result.Error != "" || result.Updated == 0 || len(result.Providers) == 0 {
		t.Fatalf("sync result = %+v err=%v", result, err)
	}
	conv, _ = svc.ConvertCurrency(ConvertInput{Amount: 100, From: "USD", To: "EUR"})
	if conv.Converted != 90 {
		t.Fatalf("manual rate was overwritten: %+v", conv)
	}
	conv, _ = svc.ConvertCurrency(ConvertInput{Amount: 100, From: "USD", To: "CAD"})
	if conv.Converted != 130 {
		t.Fatalf("auto CAD rate not applied: %+v", conv)
	}
	// Update the manual rate -> rebuildBaseAmounts refreshes the EUR expense.
	if _, err := svc.SaveRate(RateInput{BaseCode: "USD", QuoteCode: "EUR", Rate: 0.8}); err != nil {
		t.Fatalf("update manual rate: %v", err)
	}
	got, err := svc.GetTransaction(tx.ID)
	if err != nil || got.BaseAmount != 125 {
		t.Fatalf("base amount after rate change = %+v err=%v", got, err)
	}

	// Custom currency lifecycle.
	if _, err := svc.CreateCurrency(CurrencyInput{Code: "XTS", Name: "Test Coin", Symbol: "T", Decimals: 2}); err != nil {
		t.Fatalf("create currency: %v", err)
	}
	if err := svc.DeleteCurrency("XTS"); err != nil {
		t.Fatalf("delete unused currency: %v", err)
	}
	if err := svc.DeleteCurrency("EUR"); err == nil {
		t.Fatal("expected in-use currency deletion to fail")
	}
}

func TestBaseCurrencyChangeRequiresRatesAndRebases(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	svc, _ := newTestService(t, now)
	usd := mustWallet(t, svc, "Cash", "USD", 1000)
	// A USD expense with no EUR rate cannot be rebased to EUR.
	mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-12-27", Amount: 100, WalletID: usd.ID, CategoryID: 101})
	if _, err := svc.SaveSettings(SettingsInput{BaseCurrency: "EUR", AutoRatesEnabled: true}); err == nil {
		t.Fatal("expected rebase without rate to be rejected")
	}
	if _, err := svc.SaveRate(RateInput{BaseCode: "USD", QuoteCode: "EUR", Rate: 0.9}); err != nil {
		t.Fatalf("save rate: %v", err)
	}
	settings, err := svc.SaveSettings(SettingsInput{BaseCurrency: "EUR", AutoRatesEnabled: true})
	if err != nil || settings.BaseCurrency != "EUR" {
		t.Fatalf("rebase settings = %+v err=%v", settings, err)
	}
	page, err := svc.ListTransactions(TransactionFilter{})
	if err != nil || len(page.Items) != 1 || page.Items[0].BaseAmount != 90 {
		t.Fatalf("rebased transaction = %+v err=%v", page.Items, err)
	}
	// New USD expense converts to EUR via the inverted manual rate.
	tx := mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-12-27", Amount: 50, WalletID: usd.ID})
	if tx.BaseAmount != 45 {
		t.Fatalf("USD expense in EUR base = %+v", tx)
	}
}

func TestCategoriesHierarchyValidation(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	svc, _ := newTestService(t, now)
	cats, err := svc.ListCategories(false)
	if err != nil || len(cats) < 30 {
		t.Fatalf("seeded categories = %d err=%v", len(cats), err)
	}
	// Seed hierarchy: Food & Dining (1) > Dining Out (101).
	var dining Category
	for _, c := range cats {
		if c.ID == 101 {
			dining = c
		}
	}
	if dining.Path != "Food & Dining / Dining Out" || dining.Depth != 1 || dining.Icon != "utensils-crossed" {
		t.Fatalf("seed path/depth/icon = %q/%d/%q", dining.Path, dining.Depth, dining.Icon)
	}
	child, err := svc.CreateCategory(CategoryInput{Name: "Sushi Nights", Kind: "expense", ParentID: 101, Color: "#f97316"})
	if err != nil {
		t.Fatalf("create nested category: %v", err)
	}
	if child.Path != "Food & Dining / Dining Out / Sushi Nights" || child.Depth != 2 {
		t.Fatalf("nested path = %q depth=%d", child.Path, child.Depth)
	}
	if _, err := svc.UpdateCategory(CategoryInput{ID: 1, Name: "Food & Dining", Kind: "expense", ParentID: 101, Color: "#ef7d3b"}); err == nil {
		t.Fatal("expected cycle rejection")
	}
	if _, err := svc.CreateCategory(CategoryInput{Name: "Bad Child", Kind: "income", ParentID: 1}); err == nil {
		t.Fatal("expected kind incompatibility rejection")
	}
	if _, err := svc.UpdateCategory(CategoryInput{ID: 1, Name: "Food & Dining", Kind: "income", ParentID: 0, Color: "#ef7d3b"}); err == nil {
		t.Fatal("expected parent kind change with expense children to be rejected")
	}
	if _, err := svc.UpdateCategory(CategoryInput{ID: 1, Name: "Food & Dining", Kind: "both", ParentID: 0, Color: "#ef7d3b"}); err != nil {
		t.Fatalf("both parent should allow mixed children: %v", err)
	}
	// Deleting a parent cascades children and leaves transactions uncategorized.
	wallet := mustWallet(t, svc, "Cash", "USD", 0)
	tx := mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-12-27", Amount: 20, WalletID: wallet.ID, CategoryID: child.ID})
	if err := svc.DeleteCategory(101); err != nil {
		t.Fatalf("delete category subtree: %v", err)
	}
	got, err := svc.GetTransaction(tx.ID)
	if err != nil || got.CategoryID != 0 {
		t.Fatalf("transaction should become uncategorized, got %+v err=%v", got, err)
	}
	if _, err := svc.GetCategory(child.ID); err == nil {
		t.Fatal("child category should be deleted")
	}
}

func TestWalletsAndCrossCurrencyTransfers(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	svc, _ := newTestService(t, now)
	if _, err := svc.SaveRate(RateInput{BaseCode: "USD", QuoteCode: "EUR", Rate: 0.9}); err != nil {
		t.Fatalf("rate: %v", err)
	}
	usd := mustWallet(t, svc, "Cash", "USD", 1000)
	eur := mustWallet(t, svc, "Travel EUR", "EUR", 0)
	tr, err := svc.CreateTransfer(TransferInput{Date: "2026-12-27", FromWalletID: usd.ID, ToWalletID: eur.ID, FromAmount: 100, Fee: 2, Notes: "Trip cash"})
	if err != nil {
		t.Fatalf("create transfer: %v", err)
	}
	if tr.ToAmount != 88.2 || tr.FromCurrency != "USD" || tr.ToCurrency != "EUR" {
		t.Fatalf("auto converted transfer = %+v", tr)
	}
	usdAfter, _ := svc.GetWallet(usd.ID)
	eurAfter, _ := svc.GetWallet(eur.ID)
	if usdAfter.Balance != 898 || eurAfter.Balance != 88.2 {
		t.Fatalf("balances after transfer USD=%v EUR=%v", usdAfter.Balance, eurAfter.Balance)
	}
	if eurAfter.BalanceBase != 98 {
		t.Fatalf("EUR balance in base USD = %v, want 98", eurAfter.BalanceBase)
	}
	// Explicit destination amount is allowed (manual exchange margin).
	if _, err := svc.UpdateTransfer(TransferInput{ID: tr.ID, Date: "2026-12-27", FromWalletID: usd.ID, ToWalletID: eur.ID, FromAmount: 100, ToAmount: 85, Fee: 2}); err != nil {
		t.Fatalf("update transfer: %v", err)
	}
	usdAfter, _ = svc.GetWallet(usd.ID)
	eurAfter, _ = svc.GetWallet(eur.ID)
	if usdAfter.Balance != 898 || eurAfter.Balance != 85 {
		t.Fatalf("balances after edit USD=%v EUR=%v", usdAfter.Balance, eurAfter.Balance)
	}
	// Changing wallet currency after activity is rejected.
	if _, err := svc.UpdateWallet(WalletInput{ID: eur.ID, Name: "Travel EUR", Currency: "USD", Kind: "cash", OpeningBalance: 0, IncludeInTotal: true}); err == nil {
		t.Fatal("expected wallet currency change to be rejected")
	}
	if err := svc.DeleteTransfer(tr.ID); err != nil {
		t.Fatalf("delete transfer: %v", err)
	}
	eurAfter, _ = svc.GetWallet(eur.ID)
	if eurAfter.Balance != 0 {
		t.Fatalf("balance after transfer delete = %v", eurAfter.Balance)
	}
}

func TestDinnerBudgetAutoShowOverUnderAndReminder(t *testing.T) {
	now := time.Date(2026, 12, 27, 19, 30, 0, 0, time.Local)
	svc, _ := newTestService(t, now)
	wallet := mustWallet(t, svc, "Cash", "USD", 500)
	dinner, err := svc.CreateBudget(BudgetInput{
		Name: "Dinner tonight", Amount: 50, Currency: "USD", Kind: "expense", CategoryID: 101, IncludeChildren: false,
		WalletID: wallet.ID, Period: "once", StartDate: "2026-12-27", EndDate: "2026-12-27", StartTime: "18:00", EndTime: "23:00",
		WarningPct: 80, AutoShow: true, Color: "#ef7d3b", Enabled: true,
	})
	if err != nil {
		t.Fatalf("create dinner budget: %v", err)
	}
	status, err := svc.GetBudgetStatusAt(dinner.ID, now)
	if err != nil {
		t.Fatalf("dinner status: %v", err)
	}
	if !status.ActiveNow || status.Upcoming || status.Status != "active" || status.WindowStart != "2026-12-27" || status.DaysLeft != 0 {
		t.Fatalf("dinner should be active at night: %+v", status)
	}
	// Before the 18:00 window it is upcoming, not active.
	before := time.Date(2026, 12, 27, 17, 0, 0, 0, time.Local)
	statusBefore, _ := svc.GetBudgetStatusAt(dinner.ID, before)
	if statusBefore.ActiveNow || !statusBefore.Upcoming {
		t.Fatalf("dinner before 18:00 = active:%v upcoming:%v", statusBefore.ActiveNow, statusBefore.Upcoming)
	}
	// Reminder fires once when the window opens.
	rems, err := svc.CheckBudgetRemindersAt(now)
	if err != nil || len(rems) != 1 || rems[0].Kind != "budget_active" || rems[0].EntityID != dinner.ID {
		t.Fatalf("dinner reminder = %+v err=%v", rems, err)
	}
	if again, _ := svc.CheckBudgetRemindersAt(now); len(again) != 0 {
		t.Fatalf("dinner reminder fired twice: %+v", again)
	}
	// Low spend: 30 of 50 leaves 20.
	low, err := svc.QuickLogBudgetSpend(dinner.ID, 30, wallet.ID, "Sushi place", "", "2026-12-27")
	if err != nil {
		t.Fatalf("quick log low: %v", err)
	}
	if low.Budget.Spent != 30 || low.Budget.Remaining != 20 || low.Budget.Over || low.Budget.Status != "active" || low.Transaction.BudgetID != dinner.ID {
		t.Fatalf("low spend status = %+v tx=%+v", low.Budget, low.Transaction)
	}
	// High spend pushes it over: 25 more -> 55 of 50, -5 remaining, over.
	high, err := svc.QuickLogBudgetSpend(dinner.ID, 25, wallet.ID, "Dessert", "", "2026-12-27")
	if err != nil {
		t.Fatalf("quick log high: %v", err)
	}
	if high.Budget.Spent != 55 || high.Budget.Remaining != -5 || !high.Budget.Over || high.Budget.Status != "over" || high.Budget.Percent != 110 {
		t.Fatalf("high spend status = %+v", high.Budget)
	}
	walletAfter, _ := svc.GetWallet(wallet.ID)
	if walletAfter.Balance != 445 {
		t.Fatalf("wallet balance after dinner = %v, want 445", walletAfter.Balance)
	}
	// Transactions outside the explicit budget don't change it.
	mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-12-27", Amount: 100, WalletID: wallet.ID, CategoryID: 102, Merchant: "Groceries"})
	st, _ := svc.GetBudgetStatusAt(dinner.ID, now)
	if st.Spent != 55 {
		t.Fatalf("unrelated category changed dinner spend: %v", st.Spent)
	}
}

func TestBudgetRolloverAndCustomCycle(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.Local)
	svc, _ := newTestService(t, now)
	wallet := mustWallet(t, svc, "Cash", "USD", 5000)
	monthly, err := svc.CreateBudget(BudgetInput{
		Name: "Food monthly", Amount: 100, Currency: "USD", Kind: "expense", CategoryID: 1, IncludeChildren: true,
		Period: "monthly", StartDate: "2026-10-01", Rollover: true, WarningPct: 80, Enabled: true, AutoShow: true,
	})
	if err != nil {
		t.Fatalf("monthly budget: %v", err)
	}
	// Oct: 60 spent -> 40 carry. Nov: 70 spent -> 40+100-70 = 70 carry. Dec: 20 spent -> effective 170.
	mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-10-10", Amount: 60, WalletID: wallet.ID, CategoryID: 102})
	mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-11-10", Amount: 70, WalletID: wallet.ID, CategoryID: 101})
	mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-12-05", Amount: 20, WalletID: wallet.ID, CategoryID: 102})
	st, err := svc.GetBudgetStatusAt(monthly.ID, now)
	if err != nil {
		t.Fatalf("monthly status: %v", err)
	}
	if st.EffectiveAmount != 170 || st.RolloverAmount != 70 || st.Spent != 20 || st.Remaining != 150 || st.WindowStart != "2026-12-01" || st.WindowEnd != "2026-12-31" {
		t.Fatalf("rollover status = %+v", st)
	}
	// excludeChildren must not count subcategory transactions.
	rootOnly, err := svc.CreateBudget(BudgetInput{Name: "Root only", Amount: 100, Currency: "USD", Kind: "expense", CategoryID: 1, IncludeChildren: false, Period: "monthly", StartDate: "2026-12-01", Enabled: true})
	if err != nil {
		t.Fatalf("root budget: %v", err)
	}
	rootSt, _ := svc.GetBudgetStatusAt(rootOnly.ID, now)
	if rootSt.Spent != 0 {
		t.Fatalf("root-only budget counted child category: %+v", rootSt)
	}
	// Custom 10-day cycle anchored Dec 1 with a 50 budget.
	custom, err := svc.CreateBudget(BudgetInput{Name: "Ten day challenge", Amount: 50, Currency: "USD", Kind: "expense", Period: "custom", PeriodDays: 10, StartDate: "2026-12-01", WarningPct: 70, Enabled: true})
	if err != nil {
		t.Fatalf("custom budget: %v", err)
	}
	mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-12-12", Amount: 40, WalletID: wallet.ID, CategoryID: 101})
	stCustom, _ := svc.GetBudgetStatusAt(custom.ID, now)
	if stCustom.WindowStart != "2026-12-11" || stCustom.WindowEnd != "2026-12-20" || stCustom.Spent != 40 || stCustom.Status != "warning" {
		t.Fatalf("custom window status = %+v", stCustom)
	}
	// Category subtree deletion sets budget category to NULL but keeps the budget.
	if err := svc.DeleteCategory(1); err != nil {
		t.Fatalf("delete category: %v", err)
	}
	got, err := svc.GetBudget(monthly.ID)
	if err != nil || got.CategoryID != 0 {
		t.Fatalf("budget after category delete = %+v err=%v", got, err)
	}
}

func TestSubscriptionsReminderCancelAndAutoPost(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	svc, _ := newTestService(t, now)
	wallet := mustWallet(t, svc, "Card", "USD", 200)
	netflix, err := svc.CreateSubscription(SubscriptionInput{
		Name: "Netflix", Amount: 15, Currency: "USD", Cycle: "monthly", IntervalCount: 1, NextBillingDate: "2026-12-30", StartDate: "2026-11-30",
		ReminderDays: 3, AutoRenew: true, AutoPost: true, NotifyBeforeEnd: true, Status: "active", WalletID: wallet.ID, CategoryID: 191,
	})
	if err != nil {
		t.Fatalf("create subscription: %v", err)
	}
	if netflix.CancelDeadline != "2026-12-27" || netflix.DaysUntilRenewal != 3 || netflix.DaysUntilCancel != 0 {
		t.Fatalf("deadline fields = %+v", netflix)
	}
	if netflix.MonthlyBase != 15 || netflix.YearlyBase != 180 {
		t.Fatalf("monthly/yearly = %v/%v", netflix.MonthlyBase, netflix.YearlyBase)
	}
	rems, err := svc.CheckSubscriptionRemindersAt(now)
	if err != nil || len(rems) != 1 || rems[0].Kind != "subscription_cancel" || rems[0].EntityID != netflix.ID {
		t.Fatalf("cancel reminder = %+v err=%v", rems, err)
	}
	if again, _ := svc.CheckSubscriptionRemindersAt(now); len(again) != 0 {
		t.Fatalf("cancel reminder fired twice: %+v", again)
	}
	// Cancel before end: no reminder and no renewal charge.
	cancelled, err := svc.CancelSubscription(netflix.ID, "not watching anymore")
	if err != nil || cancelled.Status != "cancelled" || cancelled.CancelledAt == "" {
		t.Fatalf("cancel = %+v err=%v", cancelled, err)
	}
	posted, err := svc.ProcessDueSubscriptionsAt(time.Date(2026, 12, 30, 9, 0, 0, 0, time.Local))
	if err != nil || posted != 0 {
		t.Fatalf("cancelled sub should not charge: posted=%d err=%v", posted, err)
	}
	// A different subscription with autoPost charges once on its due date and advances one month.
	spotify, err := svc.CreateSubscription(SubscriptionInput{
		Name: "Spotify", Amount: 10, Currency: "USD", Cycle: "monthly", IntervalCount: 1, NextBillingDate: "2026-12-28", StartDate: "2026-12-01",
		ReminderDays: 2, AutoRenew: true, AutoPost: true, NotifyBeforeEnd: true, Status: "active", WalletID: wallet.ID, CategoryID: 191,
	})
	if err != nil {
		t.Fatalf("create spotify: %v", err)
	}
	posted, err = svc.ProcessDueSubscriptionsAt(time.Date(2026, 12, 29, 9, 0, 0, 0, time.Local))
	if err != nil || posted != 1 {
		t.Fatalf("spotify due charge posted=%d err=%v", posted, err)
	}
	spotify, _ = svc.GetSubscription(spotify.ID)
	if spotify.NextBillingDate != "2027-01-28" || spotify.Status != "active" {
		t.Fatalf("spotify after charge = %+v", spotify)
	}
	if again, _ := svc.ProcessDueSubscriptionsAt(time.Date(2026, 12, 29, 9, 0, 0, 0, time.Local)); again != 0 {
		t.Fatalf("spotify charged twice: %d", again)
	}
	page, _ := svc.ListTransactions(TransactionFilter{Search: "Spotify"})
	if page.Total != 1 || page.Items[0].Amount != 10 || page.Items[0].Kind != "expense" {
		t.Fatalf("spotify transaction = %+v", page)
	}
	walletAfter, _ := svc.GetWallet(wallet.ID)
	if walletAfter.Balance != 190 {
		t.Fatalf("wallet after spotify charge = %v", walletAfter.Balance)
	}
	// Price change history.
	in := SubscriptionInput{ID: spotify.ID, Name: spotify.Name, Amount: 12.99, Currency: spotify.Currency, Cycle: "monthly", IntervalCount: 1, NextBillingDate: spotify.NextBillingDate, StartDate: spotify.StartDate, ReminderDays: spotify.ReminderDays, AutoRenew: true, AutoPost: true, NotifyBeforeEnd: true, Status: "active", WalletID: wallet.ID, CategoryID: 191}
	if _, err := svc.UpdateSubscription(in); err != nil {
		t.Fatalf("update price: %v", err)
	}
	hist, _ := svc.ListSubscriptionHistory(spotify.ID, 10)
	foundPrice := false
	for _, h := range hist {
		if h.Kind == "price_change" && h.NewAmount == 12.99 {
			foundPrice = true
		}
	}
	if !foundPrice {
		t.Fatalf("missing price history: %+v", hist)
	}
	// Summary counts only the active subscription (Netflix cancelled).
	summary, err := svc.SubscriptionSummary()
	if err != nil || summary.ActiveCount != 1 || summary.MonthlyBase != 12.99 || summary.CancelledCount != 1 || summary.NextRenewal == nil || summary.NextRenewal.ID != spotify.ID {
		t.Fatalf("summary = %+v err=%v", summary, err)
	}
}

func TestFlexiblePlanProjectionPostingAndBudgetEvents(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	svc, _ := newTestService(t, now)
	wallet := mustWallet(t, svc, "Cash", "USD", 1000)
	income, err := svc.CreatePlanItem(PlanItemInput{Date: "2026-12-27", Kind: "income", Title: "Client payout", Amount: 400, Currency: "USD", WalletID: wallet.ID})
	if err != nil {
		t.Fatalf("create plan income: %v", err)
	}
	if _, err := svc.CreatePlanItem(PlanItemInput{Date: "2026-12-28", Kind: "expense", Title: "Groceries", Amount: 120, Currency: "USD", WalletID: wallet.ID, CategoryID: 102}); err != nil {
		t.Fatalf("create plan expense: %v", err)
	}
	skipped, err := svc.CreatePlanItem(PlanItemInput{Date: "2026-12-28", Kind: "expense", Title: "Skipped thing", Amount: 999, Currency: "USD"})
	if err != nil {
		t.Fatalf("create skipped plan: %v", err)
	}
	if _, err := svc.UpdatePlanItem(PlanItemInput{ID: skipped.ID, Date: skipped.Date, Kind: skipped.Kind, Title: skipped.Title, Amount: skipped.Amount, Currency: "USD", Status: "skipped"}); err != nil {
		t.Fatalf("skip plan item: %v", err)
	}
	// Subscription renewal on day 2 + dinner budget window on day 2.
	if _, err := svc.CreateSubscription(SubscriptionInput{Name: "Cloud", Amount: 20, Currency: "USD", Cycle: "monthly", IntervalCount: 1, NextBillingDate: "2026-12-29", StartDate: "2026-11-29", ReminderDays: 2, AutoRenew: true, NotifyBeforeEnd: true, Status: "active", WalletID: wallet.ID}); err != nil {
		t.Fatalf("create sub: %v", err)
	}
	if _, err := svc.CreateBudget(BudgetInput{Name: "Concert", Amount: 75, Currency: "USD", Kind: "expense", Period: "once", StartDate: "2026-12-29", EndDate: "2026-12-29", StartTime: "19:00", EndTime: "23:00", AutoShow: true, Enabled: true}); err != nil {
		t.Fatalf("create event budget: %v", err)
	}
	plan, err := svc.GetPlan("2026-12-27", 3, "USD")
	if err != nil {
		t.Fatalf("get plan: %v", err)
	}
	if plan.Days != 3 || len(plan.DaysList) != 3 || plan.StartingBalance != 1000 {
		t.Fatalf("plan shape = %+v", plan)
	}
	if plan.DaysList[0].ProjectedIncome != 400 || plan.DaysList[0].Closing != 1400 {
		t.Fatalf("day 0 = %+v", plan.DaysList[0])
	}
	if plan.DaysList[1].ProjectedExpense != 120 || plan.DaysList[1].Closing != 1280 {
		t.Fatalf("day 1 = %+v", plan.DaysList[1])
	}
	if plan.DaysList[2].ProjectedExpense != 20 || plan.DaysList[2].Closing != 1260 {
		t.Fatalf("day 2 = %+v", plan.DaysList[2])
	}
	if plan.ProjectedIncome != 400 || plan.ProjectedExpense != 140 || plan.EndingBalance != 1260 || plan.LowestBalance != 1000 || plan.LowestDate != "2026-12-27" {
		t.Fatalf("plan totals = %+v", plan)
	}
	foundSub, foundBudget := false, false
	for _, ev := range plan.DaysList[2].AutoItems {
		if ev.Kind == "subscription" && ev.Title == "Cloud" && ev.Amount == 20 && ev.AffectsBalance {
			foundSub = true
		}
		if ev.Kind == "budget" && ev.Title == "Concert" && !ev.AffectsBalance {
			foundBudget = true
		}
	}
	if !foundSub || !foundBudget {
		t.Fatalf("auto items missing sub=%v budget=%v: %+v", foundSub, foundBudget, plan.DaysList[2].AutoItems)
	}
	// Post the expense with an actual amount of 135 (over plan) -> real expense, done item.
	expenseItem := plan.DaysList[1].Items[0]
	posted, err := svc.PostPlanItem(PlanPostInput{ID: expenseItem.ID, ActualAmount: 135})
	if err != nil {
		t.Fatalf("post plan item: %v", err)
	}
	if posted.Item.Status != "done" || posted.Item.PostedTransactionID != posted.Transaction.ID || posted.Transaction.Amount != 135 || posted.Transaction.CategoryID != 102 {
		t.Fatalf("posted plan item = %+v", posted)
	}
	// Idempotent posting.
	again, err := svc.PostPlanItem(PlanPostInput{ID: expenseItem.ID})
	if err != nil || again.Transaction.ID != posted.Transaction.ID {
		t.Fatalf("idempotent post = %+v err=%v", again, err)
	}
	walletAfter, _ := svc.GetWallet(wallet.ID)
	if walletAfter.Balance != 865 {
		t.Fatalf("wallet after posting = %v", walletAfter.Balance)
	}
	// Deleting the real transaction reopens the plan item.
	if err := svc.DeleteTransaction(posted.Transaction.ID); err != nil {
		t.Fatalf("delete posted tx: %v", err)
	}
	item, _ := svc.GetPlanItem(expenseItem.ID)
	if item.Status != "planned" || item.PostedTransactionID != 0 {
		t.Fatalf("plan item after tx delete = %+v", item)
	}
	// Update status done posts via UpdatePlanItem, and ClearPlanItems keeps posted lines.
	if _, err := svc.UpdatePlanItem(PlanItemInput{ID: income.ID, Date: income.Date, Kind: income.Kind, Title: income.Title, Amount: income.Amount, Currency: "USD", WalletID: wallet.ID, Status: "done"}); err != nil {
		t.Fatalf("update plan done: %v", err)
	}
	incomeAfter, _ := svc.GetPlanItem(income.ID)
	if incomeAfter.Status != "done" || incomeAfter.PostedTransactionID == 0 {
		t.Fatalf("income item should be posted: %+v", incomeAfter)
	}
	cleared, err := svc.ClearPlanItems("2026-12-27", "2026-12-29")
	if err != nil || cleared < 1 {
		t.Fatalf("clear plan items = %d err=%v", cleared, err)
	}
	if _, err := svc.GetPlanItem(income.ID); err != nil {
		t.Fatalf("posted plan item should survive clear: %v", err)
	}
}

func TestOverviewAndDeepAnalysis(t *testing.T) {
	now := time.Date(2026, 12, 27, 19, 30, 0, 0, time.Local)
	svc, _ := newTestService(t, now)
	if _, err := svc.SaveRate(RateInput{BaseCode: "USD", QuoteCode: "EUR", Rate: 0.5}); err != nil {
		t.Fatalf("rate: %v", err)
	}
	usd := mustWallet(t, svc, "Cash", "USD", 1000)
	eur := mustWallet(t, svc, "Euro", "EUR", 200)
	// Income 800 USD, expenses across categories and currencies.
	mustTx(t, svc, TransactionInput{Kind: "income", Date: "2026-12-02", Amount: 800, WalletID: usd.ID, CategoryID: 14, Merchant: "Employer"})
	mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-12-05", Amount: 200, WalletID: usd.ID, CategoryID: 102, Merchant: "Supermarket"})
	mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-12-10", Amount: 100, WalletID: usd.ID, CategoryID: 101, Merchant: "Restaurant A"})
	mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-12-12", Amount: 50, WalletID: usd.ID, CategoryID: 101, Merchant: "Restaurant A"})
	mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-12-20", Amount: 60, Currency: "EUR", WalletID: eur.ID, CategoryID: 111, Merchant: "Fuel Station"})
	mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-12-21", Amount: 40, WalletID: usd.ID, Merchant: "Mystery"})
	// Last month expense for delta comparison.
	mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-11-20", Amount: 100, WalletID: usd.ID, CategoryID: 102})

	ov, err := svc.OverviewAt(now)
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	// Month: income 800, expense 200+100+50+60EUR(=120USD)+40 = 510.
	if ov.BaseCurrency != "USD" || ov.MonthIncome != 800 || ov.MonthExpense != 510 || ov.MonthNet != 290 {
		t.Fatalf("overview month = income %v expense %v net %v", ov.MonthIncome, ov.MonthExpense, ov.MonthNet)
	}
	// Net worth is all-time: USD cash 1000 + 800 income - 390 December expenses - 100 November expense = 1310;
	// EUR wallet 200 - 60 = 140 EUR -> 280 USD; total 1590.
	if ov.NetWorth != 1590 {
		t.Fatalf("net worth = %v, want 1590 (wallets %+v)", ov.NetWorth, ov.Wallets)
	}
	if len(ov.Daily) != 30 || len(ov.TopCategories) == 0 || ov.TopCategories[0].Name != "Food & Dining" {
		t.Fatalf("overview daily/top categories = daily %d top %+v", len(ov.Daily), ov.TopCategories)
	}
	if ov.TopCategories[0].Amount != 350 {
		t.Fatalf("top category food should aggregate children = %v, want 350", ov.TopCategories[0].Amount)
	}
	if len(ov.RecentTransactions) == 0 || ov.TransactionCount != 7 {
		t.Fatalf("recent/count = %d/%d", len(ov.RecentTransactions), ov.TransactionCount)
	}

	analysis, err := svc.GetAnalysis(AnalysisFilter{From: "2026-12-01", To: "2026-12-31", Granularity: "day", Currency: "USD", Kind: "expense"})
	if err != nil {
		t.Fatalf("analysis: %v", err)
	}
	if analysis.Income != 0 || analysis.Expense != 510 || analysis.ExpenseCount != 5 || analysis.TransactionCount != 5 {
		t.Fatalf("analysis totals = income %v expense %v expenseCount %d txCount %d", analysis.Income, analysis.Expense, analysis.ExpenseCount, analysis.TransactionCount)
	}
	if analysis.SavingsRate != 0 || analysis.AverageDailySpend != 510.0/31 {
		t.Fatalf("savings/avg daily = %v/%v", analysis.SavingsRate, analysis.AverageDailySpend)
	}
	if analysis.PreviousExpense != 100 || analysis.ExpenseChangePct < 400 {
		t.Fatalf("previous/delta = %v/%v", analysis.PreviousExpense, analysis.ExpenseChangePct)
	}
	if len(analysis.Series) != 31 || len(analysis.DailyAverageSeries) != 31 {
		t.Fatalf("daily series length = %d/%d", len(analysis.Series), len(analysis.DailyAverageSeries))
	}
	if len(analysis.Categories) == 0 || analysis.Categories[0].Name != "Food & Dining" || analysis.Categories[0].Amount != 350 {
		t.Fatalf("top category tree = %+v", analysis.Categories)
	}
	food := analysis.Categories[0]
	if len(food.Children) < 2 {
		t.Fatalf("food should have subcategory children: %+v", food)
	}
	foundDining, foundGroceries := false, false
	for _, child := range food.Children {
		if child.Name == "Dining Out" && child.Amount == 150 && child.Count == 2 {
			foundDining = true
		}
		if child.Name == "Groceries" && child.Amount == 200 {
			foundGroceries = true
		}
	}
	if !foundDining || !foundGroceries {
		t.Fatalf("subcategory analysis missing: %+v", food.Children)
	}
	if analysis.TopMerchantName != "Supermarket" || len(analysis.Merchants) == 0 || analysis.Merchants[0].Amount != 200 {
		t.Fatalf("merchants = %+v", analysis.Merchants)
	}
	// Transport includes EUR transaction converted at 0.5 -> 120 USD.
	foundTransport := false
	for _, c := range analysis.Categories {
		if c.Name == "Transport" && c.Amount == 120 {
			foundTransport = true
		}
	}
	if !foundTransport {
		t.Fatalf("transport analysis missing/misconverted: %+v", analysis.Categories)
	}
	if len(analysis.Weekdays) != 7 || len(analysis.Heatmap) != 31 {
		t.Fatalf("weekday/heatmap shape = %d/%d", len(analysis.Weekdays), len(analysis.Heatmap))
	}
	sumWeekdays := 0.0
	for _, w := range analysis.Weekdays {
		sumWeekdays += w.Amount
	}
	if sumWeekdays != 510 {
		t.Fatalf("weekdays sum = %v, want 510", sumWeekdays)
	}
	heatSum := 0.0
	for _, h := range analysis.Heatmap {
		heatSum += h.Amount
	}
	if heatSum != 510 {
		t.Fatalf("heatmap sum = %v, want 510", heatSum)
	}
	if analysis.LargestExpense == nil || analysis.LargestExpense.Amount != 200 || len(analysis.Insights) == 0 {
		t.Fatalf("largest/insights = %+v / %+v", analysis.LargestExpense, analysis.Insights)
	}
	// Display-currency analysis (EUR at 0.5): expense becomes 255 EUR.
	eurAnalysis, err := svc.GetAnalysis(AnalysisFilter{From: "2026-12-01", To: "2026-12-31", Granularity: "month", Currency: "EUR", Kind: "expense"})
	if err != nil || eurAnalysis.Expense != 255 || eurAnalysis.Categories[0].Amount != 175 {
		t.Fatalf("EUR analysis = expense %v category %+v err=%v", eurAnalysis.Expense, eurAnalysis.Categories, err)
	}
	// Category drill-down keeps hierarchy only under the selected root.
	drill, err := svc.GetAnalysis(AnalysisFilter{From: "2026-12-01", To: "2026-12-31", Granularity: "day", Kind: "expense", CategoryID: 1, IncludeSubcategories: true})
	if err != nil || len(drill.Categories) != 1 || drill.Categories[0].CategoryID != 1 || drill.Categories[0].Amount != 350 || len(drill.Categories[0].Children) < 2 || drill.FilteredCategory == nil {
		t.Fatalf("drill-down = %+v err=%v", drill.Categories, err)
	}
	// All-kinds analysis includes income and expense and savings rate.
	all, err := svc.GetAnalysis(AnalysisFilter{From: "2026-12-01", To: "2026-12-31", Granularity: "week", Kind: ""})
	if err != nil || all.Income != 800 || all.Expense != 510 || all.Net != 290 || all.SavingsRate != 36.25 || len(all.Series) == 0 {
		t.Fatalf("all-kinds analysis = income %v expense %v net %v rate %v series %d err=%v", all.Income, all.Expense, all.Net, all.SavingsRate, len(all.Series), err)
	}
}

func TestExportImportReplaceMergeAndCSV(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	svc, _ := newTestService(t, now)
	if _, err := svc.SaveRate(RateInput{BaseCode: "USD", QuoteCode: "EUR", Rate: 0.9}); err != nil {
		t.Fatalf("rate: %v", err)
	}
	usd := mustWallet(t, svc, "Cash", "USD", 1000)
	eur := mustWallet(t, svc, "Travel", "EUR", 50)
	budget, err := svc.CreateBudget(BudgetInput{Name: "Food", Amount: 300, Currency: "USD", Kind: "expense", CategoryID: 1, IncludeChildren: true, Period: "monthly", StartDate: "2026-12-01", WarningPct: 80, AutoShow: true, Enabled: true})
	if err != nil {
		t.Fatalf("budget: %v", err)
	}
	sub, err := svc.CreateSubscription(SubscriptionInput{Name: "Music", Amount: 9.99, Currency: "USD", Cycle: "monthly", IntervalCount: 1, NextBillingDate: "2027-01-05", StartDate: "2026-12-05", ReminderDays: 3, AutoRenew: true, NotifyBeforeEnd: true, Status: "active", WalletID: usd.ID, CategoryID: 191})
	if err != nil {
		t.Fatalf("sub: %v", err)
	}
	_ = sub
	mustTx(t, svc, TransactionInput{Kind: "income", Date: "2026-12-01", Amount: 500, WalletID: usd.ID, CategoryID: 14, Merchant: "Client"})
	mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-12-03", Amount: 25, WalletID: usd.ID, CategoryID: 101, BudgetID: budget.ID, Merchant: "Lunch"})
	mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-12-04", Amount: 20, Currency: "EUR", WalletID: eur.ID, CategoryID: 183, Merchant: "Metro"})
	if _, err := svc.CreateTransfer(TransferInput{Date: "2026-12-02", FromWalletID: usd.ID, ToWalletID: eur.ID, FromAmount: 50, Fee: 1}); err != nil {
		t.Fatalf("transfer: %v", err)
	}
	if _, err := svc.CreatePlanItem(PlanItemInput{Date: "2026-12-30", Kind: "expense", Title: "Trip", Amount: 80, Currency: "USD", WalletID: usd.ID}); err != nil {
		t.Fatalf("plan: %v", err)
	}

	raw, err := svc.ExportJSONBytes()
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	var file ExportFile
	if err := json.Unmarshal(raw, &file); err != nil || file.Format != "persona-money" || len(file.Transactions) != 3 || len(file.Wallets) != 2 {
		t.Fatalf("export file = format %q tx %d wallets %d err=%v", file.Format, len(file.Transactions), len(file.Wallets), err)
	}
	// Replace into a fresh database restores everything with IDs.
	fresh, _ := newTestService(t, now)
	res, err := fresh.ImportJSON(string(raw), "replace")
	if err != nil || res.Failed != 0 || res.Created == 0 {
		t.Fatalf("replace import = %+v err=%v", res, err)
	}
	ov, err := fresh.OverviewAt(now)
	if err != nil {
		t.Fatalf("overview after replace: %v", err)
	}
	// USD: 1000+500-25-51 = 1424; EUR: 50-20+44.1 = 74.1 -> 82.333.. USD; net = 1506.33.
	if ov.TransactionCount != 3 || ov.WalletCount != 2 || ov.MonthExpense != 47.22 {
		t.Fatalf("restored overview = tx %d wallets %d expense %v", ov.TransactionCount, ov.WalletCount, ov.MonthExpense)
	}
	restoredBudgets, _ := fresh.ListBudgets()
	restoredSubs, _ := fresh.ListSubscriptions(SubscriptionFilter{})
	restoredTransfers, _ := fresh.ListTransfers(TransferFilter{})
	restoredPlan, _ := fresh.ListPlanItems("", "")
	if len(restoredBudgets) != 1 || len(restoredSubs) != 1 || len(restoredTransfers) != 1 || len(restoredPlan) != 1 {
		t.Fatalf("restored counts budget=%d sub=%d transfer=%d plan=%d", len(restoredBudgets), len(restoredSubs), len(restoredTransfers), len(restoredPlan))
	}
	if restoredBudget, _ := fresh.GetBudgetStatusAt(budget.ID, now); restoredBudget.Spent != 25 || restoredSubs[0].Name != "Music" || restoredSubs[0].NextBillingDate != "2027-01-05" {
		t.Fatalf("restored budget/sub details = %+v / %+v", restoredBudget, restoredSubs[0])
	}
	// Merge is duplicate-safe.
	merge1, err := fresh.ImportJSON(string(raw), "merge")
	if err != nil || merge1.Failed != 0 {
		t.Fatalf("merge1 = %+v err=%v", merge1, err)
	}
	merge2, err := fresh.ImportJSON(string(raw), "merge")
	if err != nil || merge2.Failed != 0 || merge2.Created != 0 {
		t.Fatalf("merge2 should create nothing new = %+v err=%v", merge2, err)
	}
	page, _ := fresh.ListTransactions(TransactionFilter{})
	if page.Total != 3 {
		t.Fatalf("transactions after repeated merge = %d, want 3", page.Total)
	}

	// CSV export/import: header, quotes and auto-created category/subcategory.
	csvText, count, err := svc.ExportTransactionsCSV(TransactionFilter{Kind: "expense"})
	if err != nil || count != 2 || !strings.Contains(csvText, "base_currency") || !strings.HasPrefix(csvText, "\uFEFF") {
		t.Fatalf("csv export count=%d err=%v head=%q", count, err, csvText[:min(80, len(csvText))])
	}
	csvSvc, _ := newTestService(t, now)
	csvImport, err := csvSvc.ImportTransactionsCSV(csvText, "Imported Cash")
	if err != nil || csvImport.Created != 2 || csvImport.Failed != 0 {
		t.Fatalf("csv import = %+v err=%v", csvImport, err)
	}
	again, err := csvSvc.ImportTransactionsCSV(csvText, "Imported Cash")
	if err != nil || again.Created != 0 || again.Skipped != 2 {
		t.Fatalf("csv duplicate import = %+v err=%v", again, err)
	}
	// Flexible headers / formats, income aliases, auto category creation.
	custom := "Date,Type,Amount,Currency,Account,Category,Subcategory,Payee,Memo\n" +
		"2026-12-10,credit,\"1,250.50\",USD,Main,Salary,Bonus,Employer,December\n" +
		"2026-12-11,debit,45.00,USD,Main,Food & Dining / Dining Out,,Cafe,Coffee\n" +
		"bad-date,debit,10,USD,Main,Food,,X,Bad row\n"
	csvSvc2, _ := newTestService(t, now)
	customRes, err := csvSvc2.ImportTransactionsCSV(custom, "")
	if err != nil || customRes.Created != 2 || customRes.Failed != 1 {
		t.Fatalf("custom csv import = %+v err=%v", customRes, err)
	}
	cats, _ := csvSvc2.ListCategories(true)
	foundSub := false
	for _, c := range cats {
		if c.Name == "Dining Out" && c.Path == "Food & Dining / Dining Out" {
			foundSub = true
		}
	}
	if !foundSub {
		t.Fatalf("CSV subcategory not created under parent: %+v", cats)
	}
}

func TestHighVolumePaginationAndAnalysis(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	svc, _ := newTestService(t, now)
	wallet := mustWallet(t, svc, "Bulk", "USD", 0)
	res, err := svc.newRateResolver()
	if err != nil {
		t.Fatalf("resolver: %v", err)
	}
	tx, err := svc.db.DB().Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	start, _ := parseDay("2025-01-01")
	for i := 0; i < 2000; i++ {
		date := formatDay(start.AddDate(0, 0, i%700))
		kind := "expense"
		amount := float64(5 + i%50)
		if i%10 == 0 {
			kind = "income"
			amount = 500
		}
		base, rate, _, _, _ := res.convert(amount, "USD", "USD")
		tr := Transaction{Kind: kind, Date: date, Amount: amount, Currency: "USD", BaseAmount: base, BaseRate: rate, WalletID: wallet.ID, CategoryID: int64(101 + i%2)}
		if i%3 == 0 {
			tr.CategoryID = 102
		}
		if _, err := insertTransactionTx(tx, tr, fmt.Sprintf("bulk-%d", i), nowRFC(), nowRFC()); err != nil {
			_ = tx.Rollback()
			t.Fatalf("bulk insert %d: %v", i, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit bulk: %v", err)
	}
	page, err := svc.ListTransactions(TransactionFilter{Limit: 50, Offset: 100})
	if err != nil || page.Total != 2000 || len(page.Items) != 50 || page.Offset != 100 {
		t.Fatalf("page = total %d items %d err=%v", page.Total, len(page.Items), err)
	}
	if capped, _ := svc.ListTransactions(TransactionFilter{Limit: 9999}); len(capped.Items) != 500 {
		t.Fatalf("limit not capped at 500: %d", len(capped.Items))
	}
	analysis, err := svc.GetAnalysis(AnalysisFilter{From: "2025-01-01", To: "2026-12-31", Granularity: "month", Kind: ""})
	if err != nil || analysis.TransactionCount != 2000 || len(analysis.Series) == 0 || len(analysis.Series) > 36 {
		t.Fatalf("bulk analysis = tx %d series %d err=%v", analysis.TransactionCount, len(analysis.Series), err)
	}
	// Cached second call returns identical data and invalidates after a write.
	cached, err := svc.GetAnalysis(AnalysisFilter{From: "2025-01-01", To: "2026-12-31", Granularity: "month", Kind: ""})
	if err != nil || cached.Expense != analysis.Expense {
		t.Fatalf("cached analysis mismatch: %v vs %v", cached.Expense, analysis.Expense)
	}
	mustTx(t, svc, TransactionInput{Kind: "expense", Date: "2026-12-27", Amount: 1000, WalletID: wallet.ID, CategoryID: 101})
	after, _ := svc.GetAnalysis(AnalysisFilter{From: "2025-01-01", To: "2026-12-31", Granularity: "month", Kind: ""})
	if after.Expense <= analysis.Expense {
		t.Fatalf("analysis cache did not invalidate after write: before %v after %v", analysis.Expense, after.Expense)
	}
}

func TestRecurringRulesAutoPostReminderPlanAndExport(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	svc, _ := newTestService(t, now)
	wallet := mustWallet(t, svc, "Bank", "USD", 0)

	salary, err := svc.CreateRecurringRule(RecurringRuleInput{
		Name: "Salary", Kind: "income", Amount: 1000, Currency: "USD", WalletID: wallet.ID, CategoryID: 14,
		Frequency: "monthly", IntervalCount: 1, StartDate: "2026-12-01", NextDate: "2026-12-28",
		AutoPost: true, ReminderDays: 2, Notify: true, Active: true, Color: "#157f52",
	})
	if err != nil {
		t.Fatalf("create salary rule: %v", err)
	}
	if !salary.Active || salary.DaysUntilDue != 1 || salary.MonthlyBase != 1000 || salary.YearlyBase != 12000 {
		t.Fatalf("salary rule fields = %+v", salary)
	}
	if _, err := svc.CreateRecurringRule(RecurringRuleInput{Name: "Bad custom", Kind: "expense", Amount: 10, Frequency: "custom", CustomDays: 0}); err == nil {
		t.Fatal("expected custom frequency validation error")
	}
	if _, err := svc.CreateRecurringRule(RecurringRuleInput{Name: "Bad date", Kind: "expense", Amount: 10, StartDate: "2026-12-20", NextDate: "2026-12-10"}); err == nil {
		t.Fatal("expected next date before start error")
	}

	// Upcoming reminder fires once in the reminder window.
	rems, err := svc.CheckRecurringRuleRemindersAt(now)
	if err != nil || len(rems) != 1 || rems[0].Kind != "recurring_due" || rems[0].EntityID != salary.ID || rems[0].DueDate != "2026-12-28" {
		t.Fatalf("recurring reminder = %+v err=%v", rems, err)
	}
	if again, _ := svc.CheckRecurringRuleRemindersAt(now); len(again) != 0 {
		t.Fatalf("reminder fired twice: %+v", again)
	}

	// Due auto-post posts salary once and advances one month.
	posted, err := svc.ProcessDueRecurringRulesAt(time.Date(2026, 12, 28, 9, 0, 0, 0, time.Local))
	if err != nil || posted != 1 {
		t.Fatalf("process salary posted=%d err=%v", posted, err)
	}
	salary, _ = svc.GetRecurringRule(salary.ID)
	if salary.NextDate != "2027-01-28" || salary.LastPostedDate != "2026-12-28" || !salary.Active {
		t.Fatalf("salary after post = %+v", salary)
	}
	if again, _ := svc.ProcessDueRecurringRulesAt(time.Date(2026, 12, 28, 9, 0, 0, 0, time.Local)); again != 0 {
		t.Fatalf("salary double-posted: %d", again)
	}
	w, _ := svc.GetWallet(wallet.ID)
	if w.Balance != 1000 {
		t.Fatalf("wallet after salary = %v", w.Balance)
	}

	// Expense rule with no reminders still auto-posts.
	rent, err := svc.CreateRecurringRule(RecurringRuleInput{
		Name: "Rent", Kind: "expense", Amount: 400, Currency: "USD", WalletID: wallet.ID, CategoryID: 121,
		Frequency: "monthly", StartDate: "2026-12-01", NextDate: "2026-12-29", AutoPost: true, Notify: false, Active: true,
	})
	if err != nil {
		t.Fatalf("create rent rule: %v", err)
	}
	posted, err = svc.ProcessDueRecurringRulesAt(time.Date(2026, 12, 29, 9, 0, 0, 0, time.Local))
	if err != nil || posted != 1 {
		t.Fatalf("process rent posted=%d err=%v", posted, err)
	}
	rent, _ = svc.GetRecurringRule(rent.ID)
	if rent.NextDate != "2027-01-29" || rent.Active != true {
		t.Fatalf("rent after post = %+v", rent)
	}
	w, _ = svc.GetWallet(wallet.ID)
	if w.Balance != 600 {
		t.Fatalf("wallet after rent = %v", w.Balance)
	}

	// Manual future rule appears in the flexible plan projection and can be posted now.
	internet, err := svc.CreateRecurringRule(RecurringRuleInput{
		Name: "Internet", Kind: "expense", Amount: 50, Currency: "USD", WalletID: wallet.ID, CategoryID: 133,
		Frequency: "monthly", StartDate: "2026-12-30", NextDate: "2026-12-30", AutoPost: false, Notify: true, ReminderDays: 0, Active: true,
	})
	if err != nil {
		t.Fatalf("create internet rule: %v", err)
	}
	plan, err := svc.GetPlan("2026-12-27", 5, "USD")
	if err != nil {
		t.Fatalf("plan with recurring rules: %v", err)
	}
	foundRecurring := false
	for _, ev := range plan.DaysList[3].AutoItems {
		if ev.Kind == "recurring_expense" && ev.Title == "Internet" && ev.Amount == 50 && ev.AffectsBalance {
			foundRecurring = true
		}
	}
	if !foundRecurring || plan.DaysList[3].ProjectedExpense != 50 {
		t.Fatalf("recurring item missing from plan / day4 = %+v", plan.DaysList[3])
	}
	manual, err := svc.PostRecurringRule(internet.ID, "2026-12-27")
	if err != nil || manual.Transaction.Kind != "expense" || manual.Transaction.Amount != 50 || manual.Transaction.CategoryID != 133 || manual.Transaction.Date != "2026-12-27" {
		t.Fatalf("manual recurring post = %+v err=%v", manual, err)
	}
	if manual.Rule.NextDate != "2027-01-30" {
		t.Fatalf("manual rule next date = %s", manual.Rule.NextDate)
	}
	w, _ = svc.GetWallet(wallet.ID)
	if w.Balance != 550 {
		t.Fatalf("wallet after manual internet = %v", w.Balance)
	}
	// Pause/resume.
	if paused, err := svc.SetRecurringRuleActive(internet.ID, false); err != nil || paused.Active {
		t.Fatalf("pause rule = %+v err=%v", paused, err)
	}
	if resumed, err := svc.SetRecurringRuleActive(internet.ID, true); err != nil || !resumed.Active {
		t.Fatalf("resume rule = %+v err=%v", resumed, err)
	}

	// JSON export replace + repeated merge keeps exactly three recurring rules.
	raw, err := svc.ExportJSONBytes()
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	fresh, _ := newTestService(t, now)
	if res, err := fresh.ImportJSON(string(raw), "replace"); err != nil || res.Failed != 0 {
		t.Fatalf("replace import = %+v err=%v", res, err)
	}
	restored, _ := fresh.ListRecurringRules(RecurringRuleFilter{})
	if len(restored) != 3 {
		t.Fatalf("restored recurring rules = %d, want 3: %+v", len(restored), restored)
	}
	_, _ = fresh.ImportJSON(string(raw), "merge")
	merge2, err := fresh.ImportJSON(string(raw), "merge")
	if err != nil || merge2.Failed != 0 {
		t.Fatalf("merge2 = %+v err=%v", merge2, err)
	}
	restored, _ = fresh.ListRecurringRules(RecurringRuleFilter{})
	if len(restored) != 3 {
		t.Fatalf("recurring rules after merge = %d, want 3", len(restored))
	}
	if err := svc.DeleteRecurringRule(rent.ID); err != nil {
		t.Fatalf("delete rule: %v", err)
	}
	page, _ := svc.ListTransactions(TransactionFilter{Search: "Rent"})
	if page.Total != 1 || page.Items[0].Amount != 400 {
		t.Fatalf("posted transaction should stay after rule delete: %+v", page)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
