package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"persona/internal/ai"
	"persona/internal/modules/business"
)

func rawHasKey(raw json.RawMessage, key string) bool {
	probe := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return false
	}
	_, ok := probe[key]
	return ok
}

// registerBudgetTools wires budget, recurring bill and subscription operations
// into the AI/MCP tool registry. It is called from BuildTools.
func registerBudgetTools(reg *ai.Registry, b *business.Service) {
	if b == nil {
		return
	}

	// --- Budgets ---
	addRead(reg, "budgets_list", "business",
		"List spending budgets (overall and per expense category) with period, amount and enabled state.",
		s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) { return b.ListBudgets() })
	addRead(reg, "budgets_get", "business",
		"Get one budget by id.",
		s(map[string]string{"id": tInteger}, "id"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return b.GetBudget(id)
		})
	addRead(reg, "budgets_status", "business",
		"Evaluate enabled budgets for a month (YYYY-MM, default current local month): spent, remaining, percent, status (ok under 80%, warning 80-100%, over 100%) and totals. Monthly budgets cover the calendar month; weekly budgets cover the current Monday-Sunday week (or the last day of a past/future month); yearly budgets cover the calendar year.",
		s(map[string]string{"month": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				Month string `json:"month"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return b.BudgetStatus(strings.TrimSpace(in.Month))
		})
	addUpdate(reg, "budgets_update", "business",
		"Update a budget. Send id plus only the fields to change (name, categoryId 0=overall, period monthly/weekly/yearly, amount, rollover, warningPct 50-99, enabled).",
		s(map[string]string{
			"id": tInteger, "name": tString, "categoryId": tInteger, "period": tString, "amount": tNumber,
			"rollover": tBool, "warningPct": tInteger, "enabled": tBool,
		}, "id"),
		b.UpdateBudget, b.GetBudget)
	addDelete(reg, "budgets_delete", "business",
		"Delete a spending budget. Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"),
		b.DeleteBudget, b.GetBudget,
		func(in business.BudgetInput) (business.Budget, error) {
			in.ID = 0
			return b.CreateBudget(in)
		})

	// --- Recurring money rules, bills and subscriptions ---
	addRead(reg, "recurring_rules_list", "business",
		"List recurring income/expense rules (bills, subscriptions, repeating income). Filter by kind (income/expense), active (active/inactive or empty for all), subscriptionOnly and search.",
		s(map[string]string{"kind": tString, "active": tString, "subscriptionOnly": tBool, "search": tString}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f business.RecurringRuleFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return b.ListRules(f)
		})
	addRead(reg, "recurring_rules_get", "business",
		"Get one recurring money rule by id.",
		s(map[string]string{"id": tInteger}, "id"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return b.GetRule(id)
		})
	addUpdate(reg, "recurring_rules_update", "business",
		"Update a recurring money rule. Send id plus only the fields to change. frequency: weekly, monthly, quarterly or yearly. nextDate and dates are YYYY-MM-DD. reminderDays 0-60. autoPost posts due occurrences automatically. isSubscription marks a subscription for cost tracking. active pauses/resumes. Changing nextDate resets its reminder marker.",
		s(map[string]string{
			"id": tInteger, "name": tString, "kind": tString, "amount": tNumber, "categoryId": tInteger,
			"clientId": tInteger, "accountLabel": tString, "notesMd": tString, "frequency": tString,
			"nextDate": tString, "endDate": tString, "autoPost": tBool, "isSubscription": tBool,
			"reminderDays": tInteger, "active": tBool,
		}, "id"),
		b.UpdateRule, b.GetRule)
	addDelete(reg, "recurring_rules_delete", "business",
		"Delete a recurring money rule. Money entries it already posted stay in the ledger. Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"),
		b.DeleteRule, b.GetRule,
		func(in business.RecurringRuleInput) (business.RecurringRule, error) {
			in.ID = 0
			return b.CreateRule(in)
		})
	addRead(reg, "upcoming_bills_list", "business",
		"List upcoming recurring bills, subscriptions and income occurrences due in the next N days (default 30, max 365), sorted by due date, with category, daysUntil, subscription flag and auto-post state.",
		s(map[string]string{"days": tInteger}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				Days int `json:"days"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return b.UpcomingBills(in.Days)
		})
	addRead(reg, "subscriptions_summary", "business",
		"Summarize active subscription rules: count, normalized monthly and yearly totals (weekly*52/12, monthly, quarterly/3, yearly/12), item list and next renewal.",
		s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) { return b.SubscriptionSummary() })
	addRead(reg, "subscription_price_history_list", "business",
		"List logged subscription price/frequency changes newest first (ruleId 0 = all rules, limit default 50 max 200), including old/new amounts, monthly delta and change date.",
		s(map[string]string{"ruleId": tInteger, "limit": tInteger}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				RuleID int64 `json:"ruleId"`
				Limit  int   `json:"limit"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return b.ListSubscriptionPriceHistory(in.RuleID, in.Limit)
		})

	// Recurring rule creation needs raw key detection so omitted booleans
	// default to autoPost=true, active=true and reminderDays=3.
	registerRecurringRuleCreateTool(reg, b)
	// Budget creation defaults enabled=true when omitted.
	registerBudgetCreateTool(reg, b)
}

func registerBudgetCreateTool(reg *ai.Registry, b *business.Service) {
	reg.MustRegister(ai.Tool{
		Name: "budgets_create", Module: "business", Kind: ai.KindWrite,
		Description: "Create a spending budget. categoryId 0 (or omitted) means an overall budget across all expenses. period: monthly (default), weekly or yearly. amount is the limit. rollover carries unspent budget into the next period (default false). warningPct sets the warning threshold (50-99, default 80). Name defaults to the category name or 'Overall budget'. enabled defaults to true.",
		InputSchema: s(map[string]string{
			"name": tString, "categoryId": tInteger, "period": tString, "amount": tNumber,
			"rollover": tBool, "warningPct": tInteger, "enabled": tBool,
		}, "amount"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in business.BudgetInput
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if !rawHasKey(raw, "enabled") {
				in.Enabled = true
			}
			return b.CreateBudget(in)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			id := idFrom(after)
			if id <= 0 {
				return errors.New("could not find the created budget")
			}
			return b.DeleteBudget(id)
		},
	})
}

func registerRecurringRuleCreateTool(reg *ai.Registry, b *business.Service) {
	reg.MustRegister(ai.Tool{
		Name: "recurring_rules_create", Module: "business", Kind: ai.KindWrite,
		Description: "Create a recurring money rule (bill, subscription or repeating income). kind: income or expense. amount > 0. frequency: weekly, monthly (default), quarterly or yearly. nextDate YYYY-MM-DD is required; endDate optional and must be on or after nextDate. reminderDays 0-60 (default 3). autoPost posts due occurrences into money entries automatically (default true). isSubscription marks a subscription (default false). active defaults to true.",
		InputSchema: s(map[string]string{
			"name": tString, "kind": tString, "amount": tNumber, "categoryId": tInteger,
			"clientId": tInteger, "accountLabel": tString, "notesMd": tString, "frequency": tString,
			"nextDate": tString, "endDate": tString, "autoPost": tBool, "isSubscription": tBool,
			"reminderDays": tInteger, "active": tBool,
		}, "name", "kind", "amount", "nextDate"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in business.RecurringRuleInput
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if !rawHasKey(raw, "autoPost") {
				in.AutoPost = true
			}
			if !rawHasKey(raw, "active") {
				in.Active = true
			}
			if !rawHasKey(raw, "reminderDays") {
				in.ReminderDays = 3
			}
			return b.CreateRule(in)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			id := idFrom(after)
			if id <= 0 {
				return errors.New("could not find the created rule")
			}
			return b.DeleteRule(id)
		},
	})
}
