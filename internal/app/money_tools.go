package app

import (
	"context"
	"encoding/json"
	"errors"

	"persona/internal/ai"
	"persona/internal/modules/money"
)

// registerMoneyTools wires the personal money workspace into the shared AI/MCP
// tool registry. Read tools never mutate; all writes/deletes use the same
// service methods as the UI and support audit/undo.
func registerMoneyTools(reg *ai.Registry, svc *money.Service) {
	if reg == nil || svc == nil {
		return
	}

	// --- Reads ---

	addRead(reg, "money_get_settings", "money", "Get money settings: base reporting currency, auto-rate toggle, last rate sync status.",
		s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) { return svc.GetSettings() })

	addRead(reg, "money_overview", "money", "Money dashboard: net worth from all wallets, month income/expense/net, today totals, active/upcoming auto-show budgets, over-budget count, upcoming subscriptions with monthly cost, recent transactions, top expense categories, 30-day daily series and next-7-day plan totals.",
		s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) { return svc.Overview() })

	addRead(reg, "money_analysis", "money", "Deep money analysis for a date range. from/to YYYY-MM-DD (default last 30 days), granularity day/week/month (auto when omitted), currency display currency (default base), kind expense/income/empty, walletId, categoryId with includeSubcategories for drill-down, budgetId. Returns income/expense/net/savings rate, previous-period deltas, time series, hierarchical category breakdown with subcategory shares/averages, top merchants, wallet flows, weekday spending, heatmap, largest expense and insights.",
		s(map[string]string{
			"from": tString, "to": tString, "granularity": tString, "currency": tString, "kind": tString,
			"walletId": tInteger, "categoryId": tInteger, "includeSubcategories": tBool, "budgetId": tInteger,
		}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f money.AnalysisFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return svc.GetAnalysis(f)
		})

	addRead(reg, "money_convert_currency", "money", "Convert an amount between two currencies using manual direct rates first, then auto rates, then inverse/multi-hop cross rates. Reports rate, source and path.",
		s(map[string]string{"amount": tNumber, "from": tString, "to": tString}, "amount", "from", "to"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in money.ConvertInput
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return svc.ConvertCurrency(in)
		})

	addRead(reg, "money_list_currencies", "money", "List supported currencies with symbol, decimals, base flag, live rate to base and rate source.",
		s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) { return svc.ListCurrencies() })

	addRead(reg, "money_list_rates", "money", "List stored exchange-rate pairs (manual first, then auto).",
		s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) { return svc.ListRates() })

	addRead(reg, "money_list_wallets", "money", "List wallets/accounts with derived balances in wallet and base currency. includeArchived optional.",
		s(map[string]string{"includeArchived": tBool}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				IncludeArchived bool `json:"includeArchived"`
			}
			_ = decodeArgs(raw, &in)
			return svc.ListWallets(in.IncludeArchived)
		})

	addRead(reg, "money_list_categories", "money", "List category/subcategory tree in display order with path, depth and child count.",
		s(map[string]string{"includeArchived": tBool}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				IncludeArchived bool `json:"includeArchived"`
			}
			_ = decodeArgs(raw, &in)
			return svc.ListCategories(in.IncludeArchived)
		})

	addRead(reg, "money_list_transactions", "money", "List filtered, paginated transactions (newest first). Filters: kind, walletId, categoryId (+includeSubcategories), budgetId, from, to, search, currency, minAmount, maxAmount, sort (date_desc/date_asc/amount_desc/amount_asc), limit (max 500), offset. Returns items, total, limit, offset.",
		s(map[string]string{
			"kind": tString, "walletId": tInteger, "categoryId": tInteger, "includeSubcategories": tBool,
			"budgetId": tInteger, "from": tString, "to": tString, "search": tString, "currency": tString,
			"minAmount": tNumber, "maxAmount": tNumber, "sort": tString, "limit": tInteger, "offset": tInteger,
		}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f money.TransactionFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return svc.ListTransactions(f)
		})

	addRead(reg, "money_get_transaction", "money", "Get one transaction by id.",
		s(map[string]string{"id": tInteger}, "id"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.GetTransaction(id)
		})

	addRead(reg, "money_list_budgets", "money", "List budget envelope definitions (one-off events like Dinner, daily/weekly/monthly/yearly/custom cycles) with category, wallet, rollover, warning and auto-show settings.",
		s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) { return svc.ListBudgets() })

	addRead(reg, "money_budget_statuses", "money", "Live status of every enabled budget: spent, remaining, percent, rollover amount, effective amount, over/under, activeNow/upcoming/ended, window dates/times.",
		s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) { return svc.BudgetStatuses() })

	addRead(reg, "money_get_budget_status", "money", "Live status for one budget by id.",
		s(map[string]string{"id": tInteger}, "id"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.GetBudgetStatus(id)
		})

	addRead(reg, "money_list_subscriptions", "money", "List subscriptions with status, next renewal, cancel deadline, days remaining, normalized monthly/yearly cost. Optional status filter and search.",
		s(map[string]string{"status": tString, "search": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f money.SubscriptionFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return svc.ListSubscriptions(f)
		})

	addRead(reg, "money_subscription_summary", "money", "Subscription totals: active/paused/cancelled/ended counts, monthly and yearly base-currency cost, next renewal and cancel deadlines due soon.",
		s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) { return svc.SubscriptionSummary() })

	addRead(reg, "money_subscription_history", "money", "List subscription price/cycle/status history newest first. Optional subscriptionId and limit (max 500).",
		s(map[string]string{"subscriptionId": tInteger, "limit": tInteger}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				SubscriptionID int64 `json:"subscriptionId"`
				Limit          int   `json:"limit"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return svc.ListSubscriptionHistory(in.SubscriptionID, in.Limit)
		})

	addRead(reg, "money_get_plan", "money", "Project the next N days (flexible, 1-180, default 14) of cash flow from current wallet total, planned income/expenses, upcoming subscription renewals and budget display windows. Optional start YYYY-MM-DD (default today) and display currency (default base). Returns per-day opening/income/expense/closing, items, auto items and lowest balance/deficit.",
		s(map[string]string{"start": tString, "days": tInteger, "currency": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				Start    string `json:"start"`
				Days     int    `json:"days"`
				Currency string `json:"currency"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return svc.GetPlan(in.Start, in.Days, in.Currency)
		})

	addRead(reg, "money_list_plan_items", "money", "List planned income/expense lines in an inclusive date range (optional from/to YYYY-MM-DD).",
		s(map[string]string{"from": tString, "to": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				From string `json:"from"`
				To   string `json:"to"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return svc.ListPlanItems(in.From, in.To)
		})

	// --- Settings, currencies & rates ---

	reg.MustRegister(ai.Tool{
		Name: "money_update_settings", Module: "money", Kind: ai.KindWrite,
		Description: "Change the base reporting currency and/or auto-rate toggle. Changing base currency rebases all transaction snapshots and requires rates from every used currency to the new base.",
		InputSchema: s(map[string]string{"baseCurrency": tString, "autoRatesEnabled": tBool}, "baseCurrency", "autoRatesEnabled"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in money.SettingsInput
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return svc.SaveSettings(in)
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			cur, err := svc.GetSettings()
			if err != nil {
				return nil, err
			}
			return json.Marshal(cur)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var prev money.Settings
			if err := json.Unmarshal(before, &prev); err != nil {
				return errors.New("cannot read previous settings")
			}
			_, err := svc.SaveSettings(money.SettingsInput{BaseCurrency: prev.BaseCurrency, AutoRatesEnabled: prev.AutoRatesEnabled})
			return err
		},
	})

	addCreate(reg, "money_create_currency", "money", "Add a custom currency (code 3-6 letters, name, symbol, decimals 0-4).",
		s(map[string]string{"code": tString, "name": tString, "symbol": tString, "decimals": tInteger}, "code", "name", "decimals"),
		svc.CreateCurrency, func(after json.RawMessage) error {
			var c money.Currency
			if err := json.Unmarshal(after, &c); err != nil {
				return err
			}
			return svc.DeleteCurrency(c.Code)
		})
	// Currency update/delete use a code key instead of an integer id, so they are
	// registered explicitly below.
	reg.MustRegister(ai.Tool{
		Name: "money_update_currency", Module: "money", Kind: ai.KindWrite,
		Description: "Update a currency's name, symbol or decimals. Send code plus fields to change.",
		InputSchema: s(map[string]string{"code": tString, "name": tString, "symbol": tString, "decimals": tInteger}, "code"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				Code string `json:"code"`
			}
			_ = json.Unmarshal(raw, &in)
			cur, err := svc.ListCurrencies()
			if err != nil {
				return nil, err
			}
			merged := money.CurrencyInput{Code: in.Code, Decimals: 2}
			for _, c := range cur {
				if c.Code == in.Code {
					merged = money.CurrencyInput{Code: c.Code, Name: c.Name, Symbol: c.Symbol, Decimals: c.Decimals}
				}
			}
			var patch map[string]json.RawMessage
			if err := json.Unmarshal(raw, &patch); err != nil {
				return nil, err
			}
			if v, ok := patch["name"]; ok {
				_ = json.Unmarshal(v, &merged.Name)
			}
			if v, ok := patch["symbol"]; ok {
				_ = json.Unmarshal(v, &merged.Symbol)
			}
			if v, ok := patch["decimals"]; ok {
				_ = json.Unmarshal(v, &merged.Decimals)
			}
			return svc.UpdateCurrency(merged)
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				Code string `json:"code"`
			}
			_ = json.Unmarshal(raw, &in)
			c, err := svc.GetCurrency(in.Code)
			if err != nil {
				return nil, err
			}
			return json.Marshal(c)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var prev money.Currency
			if err := json.Unmarshal(before, &prev); err != nil {
				return errors.New("cannot read previous currency")
			}
			_, err := svc.UpdateCurrency(money.CurrencyInput{Code: prev.Code, Name: prev.Name, Symbol: prev.Symbol, Decimals: prev.Decimals})
			return err
		},
	})
	reg.MustRegister(ai.Tool{
		Name: "money_delete_currency", Module: "money", Kind: ai.KindDelete,
		Description: "Delete an unused non-base currency. Always asks approval.",
		InputSchema: s(map[string]string{"code": tString}, "code"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				Code string `json:"code"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if err := svc.DeleteCurrency(in.Code); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "code": in.Code}, nil
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				Code string `json:"code"`
			}
			_ = json.Unmarshal(raw, &in)
			c, err := svc.GetCurrency(in.Code)
			if err != nil {
				return nil, err
			}
			return json.Marshal(c)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var prev money.Currency
			if err := json.Unmarshal(before, &prev); err != nil {
				return errors.New("cannot read previous currency")
			}
			_, err := svc.CreateCurrency(money.CurrencyInput{Code: prev.Code, Name: prev.Name, Symbol: prev.Symbol, Decimals: prev.Decimals})
			return err
		},
	})

	addCreate(reg, "money_save_rate", "money", "Save a manual exchange rate (1 baseCode = rate quoteCode). Manual rates always override auto rates for the same pair and refresh base-currency snapshots.",
		s(map[string]string{"baseCode": tString, "quoteCode": tString, "rate": tNumber}, "baseCode", "quoteCode", "rate"),
		svc.SaveRate, func(after json.RawMessage) error {
			var r money.ExchangeRate
			if err := json.Unmarshal(after, &r); err != nil {
				return err
			}
			return svc.DeleteRate(r.ID)
		})
	addDelete(reg, "money_delete_rate", "money", "Delete a stored rate (manual or auto). Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"), svc.DeleteRate, svc.GetRate, func(in money.ExchangeRate) (money.ExchangeRate, error) {
			return svc.SaveRate(money.RateInput{BaseCode: in.BaseCode, QuoteCode: in.QuoteCode, Rate: in.Rate})
		})
	reg.MustRegister(ai.Tool{
		Name: "money_sync_rates", Module: "money", Kind: ai.KindWrite,
		Description: "Fetch automatic exchange rates for the base currency from the configured free providers. Manual rates are never overwritten; returns updated/skipped counts and provider errors.",
		InputSchema: s(map[string]string{}),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			return svc.SyncRates(ctx)
		},
	})

	// --- Wallets & transfers ---

	addCreate(reg, "money_create_wallet", "money", "Create a wallet where money lives (cash, bank, card, savings, ewallet, investment, loan, other). currency defaults to base; openingBalance can be negative. includeInTotal defaults to true via UI/tools should pass it.",
		s(map[string]string{"name": tString, "kind": tString, "currency": tString, "openingBalance": tNumber, "institution": tString, "color": tString, "icon": tString, "includeInTotal": tBool, "archived": tBool, "notes": tString, "sortOrder": tInteger}, "name"),
		svc.CreateWallet, undoDelete(svc.DeleteWallet))
	addUpdate(reg, "money_update_wallet", "money", "Update wallet metadata/opening balance. Send id plus fields to change. Currency cannot change after transactions/transfers exist.",
		s(map[string]string{"id": tInteger, "name": tString, "kind": tString, "currency": tString, "openingBalance": tNumber, "institution": tString, "color": tString, "icon": tString, "includeInTotal": tBool, "archived": tBool, "notes": tString, "sortOrder": tInteger}, "id"),
		svc.UpdateWallet, svc.GetWallet)
	addDelete(reg, "money_delete_wallet", "money", "Delete a wallet together with its transactions and transfers. Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"), svc.DeleteWallet, svc.GetWallet, svc.CreateWallet)

	addCreate(reg, "money_create_transfer", "money", "Transfer money between two wallets (optionally across currencies, with optional fee). toAmount 0 converts automatically from current rates; Fee is deducted from source.",
		s(map[string]string{"date": tString, "fromWalletId": tInteger, "toWalletId": tInteger, "fromAmount": tNumber, "toAmount": tNumber, "fee": tNumber, "notes": tString}, "fromWalletId", "toWalletId", "fromAmount"),
		svc.CreateTransfer, undoDelete(svc.DeleteTransfer))
	addUpdate(reg, "money_update_transfer", "money", "Update a wallet transfer. Send id plus fields to change.",
		s(map[string]string{"id": tInteger, "date": tString, "fromWalletId": tInteger, "toWalletId": tInteger, "fromAmount": tNumber, "toAmount": tNumber, "fee": tNumber, "notes": tString}, "id"),
		svc.UpdateTransfer, svc.GetTransfer)
	addDelete(reg, "money_delete_transfer", "money", "Delete a wallet transfer. Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"), svc.DeleteTransfer, svc.GetTransfer, svc.CreateTransfer)

	// --- Categories ---

	addCreate(reg, "money_create_category", "money", "Create a category or subcategory (parentId 0 for root; any depth up to 8). kind income/expense/both must be compatible with the parent.",
		s(map[string]string{"name": tString, "kind": tString, "parentId": tInteger, "color": tString, "icon": tString, "sortOrder": tInteger, "archived": tBool}, "name"),
		svc.CreateCategory, undoDelete(svc.DeleteCategory))
	addUpdate(reg, "money_update_category", "money", "Update a category/subcategory. Send id plus fields to change; cycles and incompatible kinds are rejected.",
		s(map[string]string{"id": tInteger, "name": tString, "kind": tString, "parentId": tInteger, "color": tString, "icon": tString, "sortOrder": tInteger, "archived": tBool}, "id"),
		svc.UpdateCategory, svc.GetCategory)
	addDelete(reg, "money_delete_category", "money", "Delete a category and all its subcategories; transactions/budgets become uncategorized. Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"), svc.DeleteCategory, svc.GetCategory, svc.CreateCategory)

	// --- Transactions ---

	addCreate(reg, "money_create_transaction", "money", "Record income or an expense. amount is in the wallet currency (currency optional, must match wallet; walletId 0 uses the default wallet and auto-creates Cash if none exists). Optional categoryId, budgetId (envelope), merchant, notesMd. date defaults to today.",
		s(map[string]string{"kind": tString, "date": tString, "amount": tNumber, "currency": tString, "walletId": tInteger, "categoryId": tInteger, "budgetId": tInteger, "merchant": tString, "notesMd": tString}, "kind", "amount"),
		svc.CreateTransaction, undoDelete(svc.DeleteTransaction))
	addUpdate(reg, "money_update_transaction", "money", "Update a transaction. Send id plus fields to change; kind, amount, wallet, category, budget, merchant, notes and date can change.",
		s(map[string]string{"id": tInteger, "kind": tString, "date": tString, "amount": tNumber, "currency": tString, "walletId": tInteger, "categoryId": tInteger, "budgetId": tInteger, "merchant": tString, "notesMd": tString}, "id"),
		svc.UpdateTransaction, svc.GetTransaction)
	addDelete(reg, "money_delete_transaction", "money", "Delete a transaction (linked plan items reopen). Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"), svc.DeleteTransaction, svc.GetTransaction, svc.CreateTransaction)

	// --- Budgets ---

	addCreate(reg, "money_create_budget", "money", "Create a flexible budget/envelope. period once/daily/weekly/monthly/yearly/custom (+periodDays 1-366); startDate/endDate; optional startTime/endTime HH:MM display window (auto-show at night); amount + currency (default base); kind expense/income; categoryId + includeChildren; walletId; rollover; warningPct 1-100; autoShow; color/icon/notes. New budgets are enabled.",
		s(map[string]string{
			"name": tString, "amount": tNumber, "currency": tString, "kind": tString, "categoryId": tInteger,
			"includeChildren": tBool, "walletId": tInteger, "period": tString, "periodDays": tInteger,
			"startDate": tString, "endDate": tString, "startTime": tString, "endTime": tString,
			"rollover": tBool, "warningPct": tInteger, "autoShow": tBool, "color": tString, "icon": tString, "notes": tString,
		}, "name", "amount"),
		svc.CreateBudget, undoDelete(svc.DeleteBudget))
	addUpdate(reg, "money_update_budget", "money", "Update a budget/envelope. Send id plus fields to change. enabled false disables it.",
		s(map[string]string{
			"id": tInteger, "name": tString, "amount": tNumber, "currency": tString, "kind": tString, "categoryId": tInteger,
			"includeChildren": tBool, "walletId": tInteger, "period": tString, "periodDays": tInteger,
			"startDate": tString, "endDate": tString, "startTime": tString, "endTime": tString,
			"rollover": tBool, "warningPct": tInteger, "autoShow": tBool, "color": tString, "icon": tString, "notes": tString, "enabled": tBool,
		}, "id"),
		svc.UpdateBudget, svc.GetBudget)
	addDelete(reg, "money_delete_budget", "money", "Delete a budget envelope (transactions/plan items keep their amounts and lose the budget link). Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"), svc.DeleteBudget, svc.GetBudget, svc.CreateBudget)
	reg.MustRegister(ai.Tool{
		Name: "money_quick_log_budget_spend", Module: "money", Kind: ai.KindWrite,
		Description: "Log actual spending (or income for an income budget) against a budget envelope in one step. amount is in the budget currency and is converted into wallet currency when needed. Over-budget amounts are accepted and flag the budget over; under-budget amounts leave remaining positive. walletId 0 uses the budget wallet or default. date defaults to today.",
		InputSchema: s(map[string]string{"budgetId": tInteger, "amount": tNumber, "walletId": tInteger, "merchant": tString, "notes": tString, "date": tString}, "budgetId", "amount"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				BudgetID int64   `json:"budgetId"`
				Amount   float64 `json:"amount"`
				WalletID int64   `json:"walletId"`
				Merchant string  `json:"merchant"`
				Notes    string  `json:"notes"`
				Date     string  `json:"date"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.BudgetID <= 0 {
				return nil, errors.New("budgetId is required")
			}
			return svc.QuickLogBudgetSpend(in.BudgetID, in.Amount, in.WalletID, in.Merchant, in.Notes, in.Date)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var res money.BudgetSpendResult
			if err := json.Unmarshal(after, &res); err != nil || res.Transaction.ID <= 0 {
				return errors.New("cannot find the logged spend")
			}
			return svc.DeleteTransaction(res.Transaction.ID)
		},
	})

	// --- Subscriptions ---

	addCreate(reg, "money_create_subscription", "money", "Create a subscription tracker. cycle weekly/monthly/quarterly/semiannual/yearly/custom (+customDays), intervalCount (default 1), nextBillingDate required, startDate, endDate, cancelByDate, reminderDays 0-60 (notify before cancel deadline), autoRenew, autoPost (auto-create expense on due date), notifyBeforeEnd, walletId, categoryId, url, notes, color/icon. Status starts active.",
		s(map[string]string{
			"name": tString, "amount": tNumber, "currency": tString, "cycle": tString, "intervalCount": tInteger,
			"customDays": tInteger, "nextBillingDate": tString, "startDate": tString, "endDate": tString,
			"cancelByDate": tString, "reminderDays": tInteger, "autoRenew": tBool, "autoPost": tBool,
			"notifyBeforeEnd": tBool, "walletId": tInteger, "categoryId": tInteger, "url": tString, "notes": tString,
			"color": tString, "icon": tString,
		}, "name", "amount", "nextBillingDate"),
		svc.CreateSubscription, undoDelete(svc.DeleteSubscription))
	addUpdate(reg, "money_update_subscription", "money", "Update a subscription. Send id plus fields to change. Changing amount/cycle/interval logs price history; status can be active/paused/cancelled/ended.",
		s(map[string]string{
			"id": tInteger, "name": tString, "amount": tNumber, "currency": tString, "cycle": tString, "intervalCount": tInteger,
			"customDays": tInteger, "nextBillingDate": tString, "startDate": tString, "endDate": tString,
			"cancelByDate": tString, "reminderDays": tInteger, "autoRenew": tBool, "autoPost": tBool,
			"notifyBeforeEnd": tBool, "status": tString, "walletId": tInteger, "categoryId": tInteger, "url": tString, "notes": tString,
			"color": tString, "icon": tString,
		}, "id"),
		svc.UpdateSubscription, svc.GetSubscription)
	addDelete(reg, "money_delete_subscription", "money", "Delete a subscription and its history; already posted charges stay in the ledger. Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"), svc.DeleteSubscription, svc.GetSubscription, svc.CreateSubscription)
	reg.MustRegister(ai.Tool{
		Name: "money_cancel_subscription", Module: "money", Kind: ai.KindWrite,
		Description: "Cancel a subscription before it renews, stopping future auto charges and cancellation reminders.",
		InputSchema: s(map[string]string{"id": tInteger, "reason": tString}, "id"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				ID     int64  `json:"id"`
				Reason string `json:"reason"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.ID <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.CancelSubscription(in.ID, in.Reason)
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			sub, err := svc.GetSubscription(idFrom(raw))
			if err != nil {
				return nil, err
			}
			return json.Marshal(sub)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var prev money.Subscription
			if err := json.Unmarshal(before, &prev); err != nil {
				return errors.New("cannot read previous subscription")
			}
			if prev.Status == "cancelled" {
				return nil
			}
			_, err := svc.SetSubscriptionStatus(prev.ID, prev.Status, "undo cancel")
			return err
		},
	})
	reg.MustRegister(ai.Tool{
		Name: "money_set_subscription_status", Module: "money", Kind: ai.KindWrite,
		Description: "Pause, resume, cancel or end a subscription: status active/paused/cancelled/ended.",
		InputSchema: s(map[string]string{"id": tInteger, "status": tString, "reason": tString}, "id", "status"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				ID     int64  `json:"id"`
				Status string `json:"status"`
				Reason string `json:"reason"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.ID <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.SetSubscriptionStatus(in.ID, in.Status, in.Reason)
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			sub, err := svc.GetSubscription(idFrom(raw))
			if err != nil {
				return nil, err
			}
			return json.Marshal(sub)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var prev money.Subscription
			if err := json.Unmarshal(before, &prev); err != nil {
				return errors.New("cannot read previous subscription")
			}
			_, err := svc.SetSubscriptionStatus(prev.ID, prev.Status, "undo")
			return err
		},
	})
	reg.MustRegister(ai.Tool{
		Name: "money_post_subscription_charge", Module: "money", Kind: ai.KindWrite,
		Description: "Manually log the next charge of an active subscription as an expense and advance its next billing date by one cycle. Optional date defaults to today.",
		InputSchema: s(map[string]string{"id": tInteger, "date": tString}, "id"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				ID   int64  `json:"id"`
				Date string `json:"date"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.ID <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.PostSubscriptionCharge(in.ID, in.Date)
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			sub, err := svc.GetSubscription(idFrom(raw))
			if err != nil {
				return nil, err
			}
			return json.Marshal(sub)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var res money.SubscriptionChargeResult
			if err := json.Unmarshal(after, &res); err == nil && res.Transaction.ID > 0 {
				_ = svc.DeleteTransaction(res.Transaction.ID)
			}
			var prev money.Subscription
			if err := json.Unmarshal(before, &prev); err != nil {
				return errors.New("cannot read previous subscription")
			}
			in := money.SubscriptionInput{ID: prev.ID, Name: prev.Name, Amount: prev.Amount, Currency: prev.Currency, Cycle: prev.Cycle, IntervalCount: prev.IntervalCount, CustomDays: prev.CustomDays, NextBillingDate: prev.NextBillingDate, StartDate: prev.StartDate, EndDate: prev.EndDate, CancelByDate: prev.CancelByDate, ReminderDays: prev.ReminderDays, AutoRenew: prev.AutoRenew, AutoPost: prev.AutoPost, NotifyBeforeEnd: prev.NotifyBeforeEnd, Status: prev.Status, WalletID: prev.WalletID, CategoryID: prev.CategoryID, URL: prev.URL, Notes: prev.Notes, Color: prev.Color, Icon: prev.Icon}
			_, err := svc.UpdateSubscription(in)
			return err
		},
	})

	// --- Recurring income / expense rules ---

	addRead(reg, "money_list_recurring_rules", "money",
		"List recurring personal income/expense rules (salary, rent, bills, allowances) with next due date, frequency, auto-post, reminder settings and normalized monthly/yearly base cost. Optional kind (income/expense), active (active/inactive) and search.",
		s(map[string]string{"kind": tString, "active": tString, "search": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f money.RecurringRuleFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return svc.ListRecurringRules(f)
		})
	addCreate(reg, "money_create_recurring_rule", "money",
		"Create a recurring income or expense rule. kind income/expense, amount + currency, frequency daily/weekly/monthly/quarterly/semiannual/yearly/custom (+customDays), intervalCount (default 1), startDate, nextDate (default startDate), endDate optional, walletId/categoryId/budgetId optional, autoPost (auto-create a transaction when due), reminderDays 0-60 + notify (upcoming reminder), notes/color/icon. New rules start active.",
		s(map[string]string{
			"name": tString, "kind": tString, "amount": tNumber, "currency": tString, "walletId": tInteger,
			"categoryId": tInteger, "budgetId": tInteger, "frequency": tString, "intervalCount": tInteger,
			"customDays": tInteger, "startDate": tString, "nextDate": tString, "endDate": tString,
			"autoPost": tBool, "reminderDays": tInteger, "notify": tBool, "notes": tString, "color": tString, "icon": tString,
		}, "name", "amount"),
		svc.CreateRecurringRule, undoDelete(svc.DeleteRecurringRule))
	addUpdate(reg, "money_update_recurring_rule", "money",
		"Update a recurring income/expense rule. Send id plus fields to change. active false pauses it. Editing resets its pending reminder so it can notify again.",
		s(map[string]string{
			"id": tInteger, "name": tString, "kind": tString, "amount": tNumber, "currency": tString, "walletId": tInteger,
			"categoryId": tInteger, "budgetId": tInteger, "frequency": tString, "intervalCount": tInteger,
			"customDays": tInteger, "startDate": tString, "nextDate": tString, "endDate": tString,
			"autoPost": tBool, "reminderDays": tInteger, "notify": tBool, "active": tBool, "notes": tString, "color": tString, "icon": tString,
		}, "id"),
		svc.UpdateRecurringRule, svc.GetRecurringRule)
	addDelete(reg, "money_delete_recurring_rule", "money",
		"Delete a recurring rule. Transactions already posted stay in the ledger and lose the rule link. Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"), svc.DeleteRecurringRule, svc.GetRecurringRule, svc.CreateRecurringRule)
	reg.MustRegister(ai.Tool{
		Name: "money_set_recurring_rule_active", Module: "money", Kind: ai.KindWrite,
		Description: "Pause or resume a recurring income/expense rule (active true/false).",
		InputSchema: s(map[string]string{"id": tInteger, "active": tBool}, "id", "active"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				ID     int64 `json:"id"`
				Active bool  `json:"active"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.ID <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.SetRecurringRuleActive(in.ID, in.Active)
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			r, err := svc.GetRecurringRule(idFrom(raw))
			if err != nil {
				return nil, err
			}
			return json.Marshal(r)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var prev money.RecurringRule
			if err := json.Unmarshal(before, &prev); err != nil {
				return errors.New("cannot read previous recurring rule")
			}
			_, err := svc.SetRecurringRuleActive(prev.ID, prev.Active)
			return err
		},
	})
	reg.MustRegister(ai.Tool{
		Name: "money_post_recurring_rule", Module: "money", Kind: ai.KindWrite,
		Description: "Post the next occurrence of a recurring rule as a real transaction and advance its schedule by one cycle. Optional date is the ledger date (defaults to today).",
		InputSchema: s(map[string]string{"id": tInteger, "date": tString}, "id"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				ID   int64  `json:"id"`
				Date string `json:"date"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.ID <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.PostRecurringRule(in.ID, in.Date)
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			r, err := svc.GetRecurringRule(idFrom(raw))
			if err != nil {
				return nil, err
			}
			return json.Marshal(r)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var res money.RecurringPostResult
			if err := json.Unmarshal(after, &res); err == nil && res.Transaction.ID > 0 {
				_ = svc.DeleteTransaction(res.Transaction.ID)
			}
			var prev money.RecurringRule
			if err := json.Unmarshal(before, &prev); err != nil {
				return errors.New("cannot read previous recurring rule")
			}
			in := money.RecurringRuleInput{ID: prev.ID, Name: prev.Name, Kind: prev.Kind, Amount: prev.Amount, Currency: prev.Currency, WalletID: prev.WalletID, CategoryID: prev.CategoryID, BudgetID: prev.BudgetID, Frequency: prev.Frequency, IntervalCount: prev.IntervalCount, CustomDays: prev.CustomDays, StartDate: prev.StartDate, NextDate: prev.NextDate, EndDate: prev.EndDate, AutoPost: prev.AutoPost, ReminderDays: prev.ReminderDays, Notify: prev.Notify, Active: prev.Active, Notes: prev.Notes, Color: prev.Color, Icon: prev.Icon}
			_, err := svc.UpdateRecurringRule(in)
			return err
		},
	})

	// --- Flexible plan ---

	addCreate(reg, "money_create_plan_item", "money", "Add a planned income or expense for a future/current date. date, kind income/expense, title, amount, currency (default wallet/base), optional walletId, categoryId, budgetId, notes. Status starts planned.",
		s(map[string]string{"date": tString, "kind": tString, "title": tString, "amount": tNumber, "currency": tString, "walletId": tInteger, "categoryId": tInteger, "budgetId": tInteger, "notes": tString}, "title", "amount"),
		svc.CreatePlanItem, undoDelete(svc.DeletePlanItem))
	addUpdate(reg, "money_update_plan_item", "money", "Update a planned item. Send id plus fields to change. status planned/skipped/done (done posts to the ledger). Posted items stay done and ignore status changes.",
		s(map[string]string{"id": tInteger, "date": tString, "kind": tString, "title": tString, "amount": tNumber, "currency": tString, "walletId": tInteger, "categoryId": tInteger, "budgetId": tInteger, "notes": tString, "status": tString}, "id"),
		svc.UpdatePlanItem, svc.GetPlanItem)
	addDelete(reg, "money_delete_plan_item", "money", "Delete a planned item (a posted transaction stays). Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"), svc.DeletePlanItem, svc.GetPlanItem, svc.CreatePlanItem)
	reg.MustRegister(ai.Tool{
		Name: "money_post_plan_item", Module: "money", Kind: ai.KindWrite,
		Description: "Turn a planned line into a real transaction. Optional actualAmount is in the plan item's currency (can be high or low vs plan), walletId override, date override (defaults to plan date). Posting is idempotent.",
		InputSchema: s(map[string]string{"id": tInteger, "actualAmount": tNumber, "walletId": tInteger, "date": tString}, "id"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in money.PlanPostInput
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.ID <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.PostPlanItem(in)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var res money.PlanPostResult
			if err := json.Unmarshal(after, &res); err != nil || res.Transaction.ID <= 0 {
				return errors.New("cannot find the posted transaction")
			}
			return svc.DeleteTransaction(res.Transaction.ID)
		},
	})
	reg.MustRegister(ai.Tool{
		Name: "money_clear_plan_items", Module: "money", Kind: ai.KindWrite,
		Description: "Delete planned (not posted) plan items in an optional from/to date range.",
		InputSchema: s(map[string]string{"from": tString, "to": tString}),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				From string `json:"from"`
				To   string `json:"to"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			n, err := svc.ClearPlanItems(in.From, in.To)
			if err != nil {
				return nil, err
			}
			return map[string]any{"deleted": n}, nil
		},
	})
}
