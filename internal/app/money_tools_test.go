package app

import (
	"context"
	"encoding/json"
	"testing"

	"persona/internal/ai"
	"persona/internal/modules/money"
)

func TestMoneyToolsSearchQuickSpendUndoAndClear(t *testing.T) {
	rt := newClearRuntime(t)
	reg := ai.NewRegistry()
	registerMoneyTools(reg, rt.Money)
	ctx := context.Background()

	for _, name := range []string{"money_overview", "money_analysis", "money_list_transactions", "money_budget_statuses", "money_get_plan", "money_convert_currency"} {
		if tool, ok := reg.Get(name); !ok || tool.Kind != ai.KindRead {
			t.Fatalf("read tool %s missing or wrong kind", name)
		}
	}
	walletTool, ok := reg.Get("money_create_wallet")
	if !ok || walletTool.Kind != ai.KindWrite || walletTool.Undo == nil {
		t.Fatal("money_create_wallet missing/incomplete")
	}
	res, err := walletTool.Handler(ctx, rawArg(t, map[string]any{"name": "Wallet Test", "kind": "cash", "currency": "USD", "openingBalance": 100, "includeInTotal": true}))
	if err != nil {
		t.Fatal(err)
	}
	wallet := res.(money.Wallet)

	txTool, _ := reg.Get("money_create_transaction")
	res, err = txTool.Handler(ctx, rawArg(t, map[string]any{"kind": "expense", "amount": 12.5, "walletId": wallet.ID, "categoryId": 101, "merchant": "UniqueMoneyMerchant"}))
	if err != nil {
		t.Fatal(err)
	}
	tx := res.(money.Transaction)
	if tx.BaseAmount != 12.5 || tx.Currency != "USD" {
		t.Fatalf("tool transaction = %+v", tx)
	}

	// Central workspace search indexes money transactions.
	hits, err := rt.SearchAll("UniqueMoneyMerchant", 10)
	if err != nil || len(hits) != 1 || hits[0].Module != "money" || hits[0].ID != tx.ID {
		t.Fatalf("workspace search = %+v err=%v", hits, err)
	}

	// One-off budget + quick spend tool, then undo removes the spend.
	budgetTool, _ := reg.Get("money_create_budget")
	res, err = budgetTool.Handler(ctx, rawArg(t, map[string]any{
		"name": "Dinner tool", "amount": 50, "currency": "USD", "kind": "expense", "categoryId": 101,
		"period": "once", "startDate": "2026-12-27", "endDate": "2026-12-27", "startTime": "18:00", "endTime": "23:00",
		"autoShow": true, "walletId": wallet.ID,
	}))
	if err != nil {
		t.Fatal(err)
	}
	budget := res.(money.Budget)
	spendTool, ok := reg.Get("money_quick_log_budget_spend")
	if !ok || spendTool.Undo == nil {
		t.Fatal("money_quick_log_budget_spend missing/undo missing")
	}
	res, err = spendTool.Handler(ctx, rawArg(t, map[string]any{"budgetId": budget.ID, "amount": 65, "walletId": wallet.ID, "date": "2026-12-27"}))
	if err != nil {
		t.Fatal(err)
	}
	spent := res.(money.BudgetSpendResult)
	after, _ := json.Marshal(spent)
	if err := spendTool.Undo(ctx, nil, after); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Money.GetTransaction(spent.Transaction.ID); err == nil {
		t.Fatal("undo quick spend did not delete transaction")
	}
	afterTx, _ := json.Marshal(tx)
	if err := txTool.Undo(ctx, nil, afterTx); err != nil {
		t.Fatal(err)
	}

	if _, err := rt.Money.CreatePlanItem(money.PlanItemInput{Date: "2026-12-28", Kind: "expense", Title: "Clear plan", Amount: 10, Currency: "USD"}); err != nil {
		t.Fatal(err)
	}
	cats, err := rt.ClearCategories()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range cats {
		if c.Key == "money" {
			found = true
			if c.Count == 0 {
				t.Fatalf("money clear category has zero count: %+v", c)
			}
		}
	}
	if !found {
		t.Fatal("money clear category missing")
	}
	if _, err := rt.ClearData([]string{"money"}); err != nil {
		t.Fatal(err)
	}
	if wallets, _ := rt.Money.ListWallets(true); len(wallets) != 0 {
		t.Fatalf("wallets not cleared: %d", len(wallets))
	}
	if budgets, _ := rt.Money.ListBudgets(); len(budgets) != 0 {
		t.Fatalf("budgets not cleared: %d", len(budgets))
	}
	if items, _ := rt.Money.ListPlanItems("", ""); len(items) != 0 {
		t.Fatalf("plan items not cleared: %d", len(items))
	}
	// Currency catalog survives clearing so the workspace remains usable.
	if currencies, _ := rt.Money.ListCurrencies(); len(currencies) < 10 {
		t.Fatalf("currency catalog should survive clear, got %d", len(currencies))
	}
}

var _ = ai.KindRead
