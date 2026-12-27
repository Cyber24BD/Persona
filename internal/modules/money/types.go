package money

// --- Settings ---

// Settings is the module's flexible finance configuration. Base currency is
// only the reporting currency: every wallet, transaction and budget keeps its
// own currency.
type Settings struct {
	BaseCurrency        string `json:"baseCurrency"`
	AutoRatesEnabled    bool   `json:"autoRatesEnabled"`
	LastRateSyncAt      string `json:"lastRateSyncAt"`
	LastRateSyncStatus  string `json:"lastRateSyncStatus"`
	LastRateSyncError   string `json:"lastRateSyncError"`
	BaseCurrencySymbol  string `json:"baseCurrencySymbol"`
	BaseCurrencyDecimal int    `json:"baseCurrencyDecimals"`
}

// SettingsInput updates reporting-currency behavior.
type SettingsInput struct {
	BaseCurrency     string `json:"baseCurrency"`
	AutoRatesEnabled bool   `json:"autoRatesEnabled"`
}

// --- Currencies & rates ---

// Currency is one supported currency with its precision.
type Currency struct {
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Symbol     string  `json:"symbol"`
	Decimals   int     `json:"decimals"`
	IsBase     bool    `json:"isBase"`
	BaseRate   float64 `json:"baseRate"`   // 1 unit of this currency in the base currency
	RateSource string  `json:"rateSource"` // base, manual, auto, mixed, missing
	CreatedAt  string  `json:"createdAt"`
	UpdatedAt  string  `json:"updatedAt"`
}

// CurrencyInput creates or edits a currency.
type CurrencyInput struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Symbol   string `json:"symbol"`
	Decimals int    `json:"decimals"`
}

// ExchangeRate is one directed conversion row: 1 base_code = rate quote_code.
type ExchangeRate struct {
	ID          int64   `json:"id"`
	BaseCode    string  `json:"baseCode"`
	QuoteCode   string  `json:"quoteCode"`
	Rate        float64 `json:"rate"`
	InverseRate float64 `json:"inverseRate"`
	Source      string  `json:"source"` // manual | auto
	FetchedAt   string  `json:"fetchedAt"`
	UpdatedAt   string  `json:"updatedAt"`
}

// RateInput saves a manual exchange rate. A manual rate always wins over auto.
type RateInput struct {
	ID        int64   `json:"id"`
	BaseCode  string  `json:"baseCode"`
	QuoteCode string  `json:"quoteCode"`
	Rate      float64 `json:"rate"`
}

// ConvertInput converts between any two currencies using manual direct rates
// first, then auto direct rates, then inverse and multi-hop cross rates.
type ConvertInput struct {
	Amount float64 `json:"amount"`
	From   string  `json:"from"`
	To     string  `json:"to"`
}

// ConvertResult reports the converted value and the effective rate path.
type ConvertResult struct {
	Amount      float64 `json:"amount"`
	From        string  `json:"from"`
	To          string  `json:"to"`
	Rate        float64 `json:"rate"`
	Converted   float64 `json:"converted"`
	Source      string  `json:"source"` // same, direct, inverse, cross, manual, auto, missing
	Path        string  `json:"path"`   // e.g. USD -> EUR -> BDT
	RateMissing bool    `json:"rateMissing"`
}

// RateSyncResult summarizes one auto-rate refresh.
type RateSyncResult struct {
	Updated   int      `json:"updated"`
	Skipped   int      `json:"skipped"`
	Providers []string `json:"providers"`
	Error     string   `json:"error"`
	SyncedAt  string   `json:"syncedAt"`
}

// --- Wallets ---

// Wallet is a place where money lives: cash, bank account, card, savings,
// e-wallet, investment or anything else. Balance is always derived from
// opening balance + income - expenses - outgoing transfers + incoming transfers.
type Wallet struct {
	ID             int64   `json:"id"`
	Name           string  `json:"name"`
	Kind           string  `json:"kind"`
	Currency       string  `json:"currency"`
	OpeningBalance float64 `json:"openingBalance"`
	Balance        float64 `json:"balance"`
	BalanceBase    float64 `json:"balanceBase"`
	Institution    string  `json:"institution"`
	Color          string  `json:"color"`
	Icon           string  `json:"icon"`
	IncludeInTotal bool    `json:"includeInTotal"`
	Archived       bool    `json:"archived"`
	Notes          string  `json:"notes"`
	SortOrder      int     `json:"sortOrder"`
	CreatedAt      string  `json:"createdAt"`
	UpdatedAt      string  `json:"updatedAt"`
}

// WalletInput creates or updates a wallet.
type WalletInput struct {
	ID             int64   `json:"id"`
	Name           string  `json:"name"`
	Kind           string  `json:"kind"`
	Currency       string  `json:"currency"`
	OpeningBalance float64 `json:"openingBalance"`
	Institution    string  `json:"institution"`
	Color          string  `json:"color"`
	Icon           string  `json:"icon"`
	IncludeInTotal bool    `json:"includeInTotal"`
	Archived       bool    `json:"archived"`
	Notes          string  `json:"notes"`
	SortOrder      int     `json:"sortOrder"`
}

// Transfer moves money between two wallets, optionally across currencies and
// with a fee deducted from the source wallet.
type Transfer struct {
	ID             int64   `json:"id"`
	Date           string  `json:"date"`
	FromWalletID   int64   `json:"fromWalletId"`
	ToWalletID     int64   `json:"toWalletId"`
	FromWalletName string  `json:"fromWalletName"`
	ToWalletName   string  `json:"toWalletName"`
	FromAmount     float64 `json:"fromAmount"`
	ToAmount       float64 `json:"toAmount"`
	Fee            float64 `json:"fee"`
	FromCurrency   string  `json:"fromCurrency"`
	ToCurrency     string  `json:"toCurrency"`
	Notes          string  `json:"notes"`
	CreatedAt      string  `json:"createdAt"`
	UpdatedAt      string  `json:"updatedAt"`
}

// TransferInput creates or updates a wallet transfer. ToAmount 0 means convert
// automatically from the current rate.
type TransferInput struct {
	ID           int64   `json:"id"`
	Date         string  `json:"date"`
	FromWalletID int64   `json:"fromWalletId"`
	ToWalletID   int64   `json:"toWalletId"`
	FromAmount   float64 `json:"fromAmount"`
	ToAmount     float64 `json:"toAmount"`
	Fee          float64 `json:"fee"`
	Notes        string  `json:"notes"`
}

// TransferFilter selects transfers for the ledger.
type TransferFilter struct {
	WalletID int64  `json:"walletId"`
	From     string `json:"from"`
	To       string `json:"to"`
	Limit    int    `json:"limit"`
}

// --- Categories ---

// Category is a category or subcategory. parentId 0 means root; nesting can be
// several levels deep and is only limited by cycle protection.
type Category struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"` // income | expense | both
	ParentID   int64  `json:"parentId"`
	Color      string `json:"color"`
	Icon       string `json:"icon"`
	SortOrder  int    `json:"sortOrder"`
	Archived   bool   `json:"archived"`
	Path       string `json:"path"`
	Depth      int    `json:"depth"`
	ChildCount int    `json:"childCount"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

// CategoryInput creates or updates a category.
type CategoryInput struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	ParentID  int64  `json:"parentId"`
	Color     string `json:"color"`
	Icon      string `json:"icon"`
	SortOrder int    `json:"sortOrder"`
	Archived  bool   `json:"archived"`
}

// --- Transactions ---

// Transaction is one income or expense in its wallet's currency. BaseAmount is
// the reporting-currency snapshot used by all fast analytics.
type Transaction struct {
	ID            int64   `json:"id"`
	Kind          string  `json:"kind"`
	Date          string  `json:"date"`
	Amount        float64 `json:"amount"`
	Currency      string  `json:"currency"`
	BaseAmount    float64 `json:"baseAmount"`
	BaseRate      float64 `json:"baseRate"`
	WalletID      int64   `json:"walletId"`
	WalletName    string  `json:"walletName"`
	WalletColor   string  `json:"walletColor"`
	CategoryID    int64   `json:"categoryId"`
	CategoryName  string  `json:"categoryName"`
	CategoryPath  string  `json:"categoryPath"`
	CategoryColor string  `json:"categoryColor"`
	CategoryIcon  string  `json:"categoryIcon"`
	BudgetID      int64   `json:"budgetId"`
	BudgetName    string  `json:"budgetName"`
	Merchant      string  `json:"merchant"`
	NotesMD       string  `json:"notesMd"`
	ImportHash    string  `json:"importHash"`
	CreatedAt     string  `json:"createdAt"`
	UpdatedAt     string  `json:"updatedAt"`
}

// TransactionInput creates or updates a transaction. Currency empty means the
// wallet currency; if supplied it must match the wallet.
type TransactionInput struct {
	ID         int64   `json:"id"`
	Kind       string  `json:"kind"`
	Date       string  `json:"date"`
	Amount     float64 `json:"amount"`
	Currency   string  `json:"currency"`
	WalletID   int64   `json:"walletId"`
	CategoryID int64   `json:"categoryId"`
	BudgetID   int64   `json:"budgetId"`
	Merchant   string  `json:"merchant"`
	NotesMD    string  `json:"notesMd"`
}

// TransactionFilter filters and paginates transactions.
type TransactionFilter struct {
	Kind                 string  `json:"kind"`
	WalletID             int64   `json:"walletId"`
	CategoryID           int64   `json:"categoryId"`
	IncludeSubcategories bool    `json:"includeSubcategories"`
	BudgetID             int64   `json:"budgetId"`
	From                 string  `json:"from"`
	To                   string  `json:"to"`
	Search               string  `json:"search"`
	Currency             string  `json:"currency"`
	MinAmount            float64 `json:"minAmount"`
	MaxAmount            float64 `json:"maxAmount"`
	Sort                 string  `json:"sort"` // date_desc, date_asc, amount_desc, amount_asc
	Limit                int     `json:"limit"`
	Offset               int     `json:"offset"`
}

// TransactionPage is one page of filtered transactions plus the total count.
type TransactionPage struct {
	Items  []Transaction `json:"items"`
	Total  int           `json:"total"`
	Limit  int           `json:"limit"`
	Offset int           `json:"offset"`
}

// --- Budgets ---

// Budget is a flexible spending or income envelope. It can be a one-off event
// (period once, for example Dinner tonight with a 50 currency budget), a custom
// N-day cycle, or a daily/weekly/monthly/yearly cycle with optional rollover and
// optional display window (startTime/endTime).
type Budget struct {
	ID              int64   `json:"id"`
	Name            string  `json:"name"`
	Amount          float64 `json:"amount"`
	Currency        string  `json:"currency"`
	Kind            string  `json:"kind"` // expense | income
	CategoryID      int64   `json:"categoryId"`
	CategoryName    string  `json:"categoryName"`
	CategoryColor   string  `json:"categoryColor"`
	CategoryIcon    string  `json:"categoryIcon"`
	IncludeChildren bool    `json:"includeChildren"`
	WalletID        int64   `json:"walletId"`
	WalletName      string  `json:"walletName"`
	Period          string  `json:"period"` // once, daily, weekly, monthly, yearly, custom
	PeriodDays      int     `json:"periodDays"`
	StartDate       string  `json:"startDate"`
	EndDate         string  `json:"endDate"`
	StartTime       string  `json:"startTime"`
	EndTime         string  `json:"endTime"`
	Rollover        bool    `json:"rollover"`
	WarningPct      int     `json:"warningPct"`
	AutoShow        bool    `json:"autoShow"`
	Color           string  `json:"color"`
	Icon            string  `json:"icon"`
	Notes           string  `json:"notes"`
	Enabled         bool    `json:"enabled"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
}

// BudgetInput creates or updates a budget.
type BudgetInput struct {
	ID              int64   `json:"id"`
	Name            string  `json:"name"`
	Amount          float64 `json:"amount"`
	Currency        string  `json:"currency"`
	Kind            string  `json:"kind"`
	CategoryID      int64   `json:"categoryId"`
	IncludeChildren bool    `json:"includeChildren"`
	WalletID        int64   `json:"walletId"`
	Period          string  `json:"period"`
	PeriodDays      int     `json:"periodDays"`
	StartDate       string  `json:"startDate"`
	EndDate         string  `json:"endDate"`
	StartTime       string  `json:"startTime"`
	EndTime         string  `json:"endTime"`
	Rollover        bool    `json:"rollover"`
	WarningPct      int     `json:"warningPct"`
	AutoShow        bool    `json:"autoShow"`
	Color           string  `json:"color"`
	Icon            string  `json:"icon"`
	Notes           string  `json:"notes"`
	Enabled         bool    `json:"enabled"`
}

// BudgetStatus is a live budget envelope calculation. Spent and remaining are
// in the budget's own currency. Status is one of scheduled, active, warning,
// over, reached, ahead, ended or disabled.
type BudgetStatus struct {
	Budget
	Spent            float64 `json:"spent"`
	Remaining        float64 `json:"remaining"`
	Percent          float64 `json:"percent"`
	EffectiveAmount  float64 `json:"effectiveAmount"`
	RolloverAmount   float64 `json:"rolloverAmount"`
	Status           string  `json:"status"`
	WindowStart      string  `json:"windowStart"`
	WindowEnd        string  `json:"windowEnd"`
	WindowStartTime  string  `json:"windowStartTime"`
	WindowEndTime    string  `json:"windowEndTime"`
	ActiveNow        bool    `json:"activeNow"`
	Upcoming         bool    `json:"upcoming"`
	Over             bool    `json:"over"`
	Ended            bool    `json:"ended"`
	TransactionCount int     `json:"transactionCount"`
	DaysLeft         int     `json:"daysLeft"`
}

// BudgetSpendResult is returned when a quick spend is logged against a budget.
type BudgetSpendResult struct {
	Transaction Transaction  `json:"transaction"`
	Budget      BudgetStatus `json:"budget"`
}

// --- Subscriptions ---

// Subscription tracks a recurring paid service with renewal, optional
// auto-posting, price/status history and a cancel-before-renewal reminder.
type Subscription struct {
	ID               int64   `json:"id"`
	Name             string  `json:"name"`
	Amount           float64 `json:"amount"`
	Currency         string  `json:"currency"`
	Cycle            string  `json:"cycle"` // weekly, monthly, quarterly, semiannual, yearly, custom
	IntervalCount    int     `json:"intervalCount"`
	CustomDays       int     `json:"customDays"`
	NextBillingDate  string  `json:"nextBillingDate"`
	StartDate        string  `json:"startDate"`
	EndDate          string  `json:"endDate"`
	CancelByDate     string  `json:"cancelByDate"`
	CancelDeadline   string  `json:"cancelDeadline"`
	ReminderDays     int     `json:"reminderDays"`
	AutoRenew        bool    `json:"autoRenew"`
	AutoPost         bool    `json:"autoPost"`
	NotifyBeforeEnd  bool    `json:"notifyBeforeEnd"`
	Status           string  `json:"status"` // active, paused, cancelled, ended
	WalletID         int64   `json:"walletId"`
	WalletName       string  `json:"walletName"`
	CategoryID       int64   `json:"categoryId"`
	CategoryName     string  `json:"categoryName"`
	CategoryColor    string  `json:"categoryColor"`
	CategoryIcon     string  `json:"categoryIcon"`
	URL              string  `json:"url"`
	Notes            string  `json:"notes"`
	Color            string  `json:"color"`
	Icon             string  `json:"icon"`
	DaysUntilRenewal int     `json:"daysUntilRenewal"`
	DaysUntilCancel  int     `json:"daysUntilCancel"`
	MonthlyBase      float64 `json:"monthlyBase"`
	YearlyBase       float64 `json:"yearlyBase"`
	MonthlyCurrency  float64 `json:"monthlyCurrency"`
	CancelledAt      string  `json:"cancelledAt"`
	CreatedAt        string  `json:"createdAt"`
	UpdatedAt        string  `json:"updatedAt"`
}

// SubscriptionInput creates or updates a subscription.
type SubscriptionInput struct {
	ID              int64   `json:"id"`
	Name            string  `json:"name"`
	Amount          float64 `json:"amount"`
	Currency        string  `json:"currency"`
	Cycle           string  `json:"cycle"`
	IntervalCount   int     `json:"intervalCount"`
	CustomDays      int     `json:"customDays"`
	NextBillingDate string  `json:"nextBillingDate"`
	StartDate       string  `json:"startDate"`
	EndDate         string  `json:"endDate"`
	CancelByDate    string  `json:"cancelByDate"`
	ReminderDays    int     `json:"reminderDays"`
	AutoRenew       bool    `json:"autoRenew"`
	AutoPost        bool    `json:"autoPost"`
	NotifyBeforeEnd bool    `json:"notifyBeforeEnd"`
	Status          string  `json:"status"`
	WalletID        int64   `json:"walletId"`
	CategoryID      int64   `json:"categoryId"`
	URL             string  `json:"url"`
	Notes           string  `json:"notes"`
	Color           string  `json:"color"`
	Icon            string  `json:"icon"`
}

// SubscriptionFilter filters subscriptions.
type SubscriptionFilter struct {
	Status string `json:"status"`
	Search string `json:"search"`
}

// SubscriptionHistory is one price, cycle or status change line.
type SubscriptionHistory struct {
	ID             int64   `json:"id"`
	SubscriptionID int64   `json:"subscriptionId"`
	Kind           string  `json:"kind"`
	OldAmount      float64 `json:"oldAmount"`
	NewAmount      float64 `json:"newAmount"`
	OldCycle       string  `json:"oldCycle"`
	NewCycle       string  `json:"newCycle"`
	Message        string  `json:"message"`
	CreatedAt      string  `json:"createdAt"`
}

// SubscriptionSummary totals active subscriptions in the base currency.
type SubscriptionSummary struct {
	ActiveCount    int           `json:"activeCount"`
	PausedCount    int           `json:"pausedCount"`
	CancelledCount int           `json:"cancelledCount"`
	EndedCount     int           `json:"endedCount"`
	MonthlyBase    float64       `json:"monthlyBase"`
	YearlyBase     float64       `json:"yearlyBase"`
	NextRenewal    *Subscription `json:"nextRenewal"`
	CancelDueSoon  int           `json:"cancelDueSoon"`
	BaseCurrency   string        `json:"baseCurrency"`
}

// SubscriptionChargeResult is returned when a subscription charge is posted.
type SubscriptionChargeResult struct {
	Subscription Subscription `json:"subscription"`
	Transaction  Transaction  `json:"transaction"`
}

// --- Recurring income / expense rules ---

// RecurringRule is a scheduled personal income or expense (salary, rent,
// utility bill, allowance…) that can auto-post or be posted manually.
type RecurringRule struct {
	ID              int64   `json:"id"`
	Name            string  `json:"name"`
	Kind            string  `json:"kind"` // income | expense
	Amount          float64 `json:"amount"`
	Currency        string  `json:"currency"`
	WalletID        int64   `json:"walletId"`
	WalletName      string  `json:"walletName"`
	CategoryID      int64   `json:"categoryId"`
	CategoryName    string  `json:"categoryName"`
	CategoryColor   string  `json:"categoryColor"`
	CategoryIcon    string  `json:"categoryIcon"`
	BudgetID        int64   `json:"budgetId"`
	BudgetName      string  `json:"budgetName"`
	Frequency       string  `json:"frequency"` // daily, weekly, monthly, quarterly, semiannual, yearly, custom
	IntervalCount   int     `json:"intervalCount"`
	CustomDays      int     `json:"customDays"`
	StartDate       string  `json:"startDate"`
	NextDate        string  `json:"nextDate"`
	EndDate         string  `json:"endDate"`
	AutoPost        bool    `json:"autoPost"`
	ReminderDays    int     `json:"reminderDays"`
	Notify          bool    `json:"notify"`
	Active          bool    `json:"active"`
	Notes           string  `json:"notes"`
	Color           string  `json:"color"`
	Icon            string  `json:"icon"`
	LastPostedDate  string  `json:"lastPostedDate"`
	DaysUntilDue    int     `json:"daysUntilDue"`
	MonthlyCurrency float64 `json:"monthlyCurrency"`
	MonthlyBase     float64 `json:"monthlyBase"`
	YearlyBase      float64 `json:"yearlyBase"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
}

// RecurringRuleInput creates or updates a recurring rule.
type RecurringRuleInput struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	Kind          string  `json:"kind"`
	Amount        float64 `json:"amount"`
	Currency      string  `json:"currency"`
	WalletID      int64   `json:"walletId"`
	CategoryID    int64   `json:"categoryId"`
	BudgetID      int64   `json:"budgetId"`
	Frequency     string  `json:"frequency"`
	IntervalCount int     `json:"intervalCount"`
	CustomDays    int     `json:"customDays"`
	StartDate     string  `json:"startDate"`
	NextDate      string  `json:"nextDate"`
	EndDate       string  `json:"endDate"`
	AutoPost      bool    `json:"autoPost"`
	ReminderDays  int     `json:"reminderDays"`
	Notify        bool    `json:"notify"`
	Active        bool    `json:"active"`
	Notes         string  `json:"notes"`
	Color         string  `json:"color"`
	Icon          string  `json:"icon"`
}

// RecurringRuleFilter filters recurring rules.
type RecurringRuleFilter struct {
	Kind   string `json:"kind"`
	Active string `json:"active"`
	Search string `json:"search"`
}

// RecurringPostResult is returned when a recurring occurrence is posted.
type RecurringPostResult struct {
	Rule        RecurringRule `json:"rule"`
	Transaction Transaction   `json:"transaction"`
}

// --- Flexible plan ---

// PlanItem is one planned income or expense on a future (or current) date.
type PlanItem struct {
	ID                  int64   `json:"id"`
	Date                string  `json:"date"`
	Kind                string  `json:"kind"`
	Title               string  `json:"title"`
	Amount              float64 `json:"amount"`
	Currency            string  `json:"currency"`
	WalletID            int64   `json:"walletId"`
	WalletName          string  `json:"walletName"`
	CategoryID          int64   `json:"categoryId"`
	CategoryName        string  `json:"categoryName"`
	CategoryColor       string  `json:"categoryColor"`
	CategoryIcon        string  `json:"categoryIcon"`
	BudgetID            int64   `json:"budgetId"`
	BudgetName          string  `json:"budgetName"`
	Notes               string  `json:"notes"`
	Status              string  `json:"status"` // planned, done, skipped
	PostedTransactionID int64   `json:"postedTransactionId"`
	CreatedAt           string  `json:"createdAt"`
	UpdatedAt           string  `json:"updatedAt"`
}

// PlanItemInput creates or updates a plan item.
type PlanItemInput struct {
	ID         int64   `json:"id"`
	Date       string  `json:"date"`
	Kind       string  `json:"kind"`
	Title      string  `json:"title"`
	Amount     float64 `json:"amount"`
	Currency   string  `json:"currency"`
	WalletID   int64   `json:"walletId"`
	CategoryID int64   `json:"categoryId"`
	BudgetID   int64   `json:"budgetId"`
	Notes      string  `json:"notes"`
	Status     string  `json:"status"`
}

// PlanAutoItem is an automatically projected event (subscription renewal or a
// budget display window) on a plan day.
type PlanAutoItem struct {
	Kind           string  `json:"kind"` // subscription, budget
	SourceID       int64   `json:"sourceId"`
	Title          string  `json:"title"`
	Amount         float64 `json:"amount"`
	Currency       string  `json:"currency"`
	Date           string  `json:"date"`
	AffectsBalance bool    `json:"affectsBalance"`
	Note           string  `json:"note"`
}

// PlanDay is one day in the flexible plan projection.
type PlanDay struct {
	Date             string         `json:"date"`
	Opening          float64        `json:"opening"`
	ProjectedIncome  float64        `json:"projectedIncome"`
	ProjectedExpense float64        `json:"projectedExpense"`
	Closing          float64        `json:"closing"`
	Items            []PlanItem     `json:"items"`
	AutoItems        []PlanAutoItem `json:"autoItems"`
}

// PlanResult is the next-N-days cash-flow plan in the requested display currency.
type PlanResult struct {
	Start            string    `json:"start"`
	Days             int       `json:"days"`
	Currency         string    `json:"currency"`
	BaseCurrency     string    `json:"baseCurrency"`
	StartingBalance  float64   `json:"startingBalance"`
	ProjectedIncome  float64   `json:"projectedIncome"`
	ProjectedExpense float64   `json:"projectedExpense"`
	EndingBalance    float64   `json:"endingBalance"`
	LowestBalance    float64   `json:"lowestBalance"`
	LowestDate       string    `json:"lowestDate"`
	Deficit          bool      `json:"deficit"`
	ItemCount        int       `json:"itemCount"`
	DaysList         []PlanDay `json:"daysList"`
}

// PlanPostResult is returned when a planned item is posted to the ledger.
type PlanPostResult struct {
	Item        PlanItem    `json:"item"`
	Transaction Transaction `json:"transaction"`
}

// PlanPostInput optionally overrides amount (in the plan item currency), wallet
// and date when posting a plan item.
type PlanPostInput struct {
	ID           int64   `json:"id"`
	ActualAmount float64 `json:"actualAmount"`
	WalletID     int64   `json:"walletId"`
	Date         string  `json:"date"`
}

// --- Overview & analysis ---

// CategoryAmount is one compact category amount row.
type CategoryAmount struct {
	CategoryID int64   `json:"categoryId"`
	Name       string  `json:"name"`
	Color      string  `json:"color"`
	Amount     float64 `json:"amount"`
	Count      int     `json:"count"`
	SharePct   float64 `json:"sharePct"`
}

// DailyPoint is one day of base-currency income/expense values.
type DailyPoint struct {
	Date    string  `json:"date"`
	Income  float64 `json:"income"`
	Expense float64 `json:"expense"`
	Net     float64 `json:"net"`
}

// Overview is the Money home dashboard payload.
type Overview struct {
	BaseCurrency          string           `json:"baseCurrency"`
	NetWorth              float64          `json:"netWorth"`
	MonthIncome           float64          `json:"monthIncome"`
	MonthExpense          float64          `json:"monthExpense"`
	MonthNet              float64          `json:"monthNet"`
	TodayIncome           float64          `json:"todayIncome"`
	TodayExpense          float64          `json:"todayExpense"`
	WalletCount           int              `json:"walletCount"`
	Wallets               []Wallet         `json:"wallets"`
	ActiveBudgets         []BudgetStatus   `json:"activeBudgets"`
	BudgetAlertCount      int              `json:"budgetAlertCount"`
	OverBudgetCount       int              `json:"overBudgetCount"`
	UpcomingSubscriptions []Subscription   `json:"upcomingSubscriptions"`
	SubscriptionMonthly   float64          `json:"subscriptionMonthly"`
	RecentTransactions    []Transaction    `json:"recentTransactions"`
	TopCategories         []CategoryAmount `json:"topCategories"`
	Daily                 []DailyPoint     `json:"daily"`
	PlanNext7Expense      float64          `json:"planNext7Expense"`
	PlanNext7Income       float64          `json:"planNext7Income"`
	LastRateSyncAt        string           `json:"lastRateSyncAt"`
	TransactionCount      int              `json:"transactionCount"`
}

// AnalysisFilter selects a money analysis window and optional drill-down.
type AnalysisFilter struct {
	From                 string `json:"from"`
	To                   string `json:"to"`
	Granularity          string `json:"granularity"` // day, week, month
	Currency             string `json:"currency"`    // display currency, default base
	Kind                 string `json:"kind"`        // expense, income or empty/all
	WalletID             int64  `json:"walletId"`
	CategoryID           int64  `json:"categoryId"`
	IncludeSubcategories bool   `json:"includeSubcategories"`
	BudgetID             int64  `json:"budgetId"`
}

// AnalysisPoint is one time bucket in the deep analysis.
type AnalysisPoint struct {
	Key        string  `json:"key"`
	Label      string  `json:"label"`
	Income     float64 `json:"income"`
	Expense    float64 `json:"expense"`
	Net        float64 `json:"net"`
	Cumulative float64 `json:"cumulative"`
	Count      int     `json:"count"`
}

// CategorySpend is a hierarchical category breakdown node.
type CategorySpend struct {
	CategoryID  int64           `json:"categoryId"`
	Name        string          `json:"name"`
	Path        string          `json:"path"`
	Color       string          `json:"color"`
	Kind        string          `json:"kind"`
	ParentID    int64           `json:"parentId"`
	Depth       int             `json:"depth"`
	Amount      float64         `json:"amount"`
	OwnAmount   float64         `json:"ownAmount"`
	Count       int             `json:"count"`
	SharePct    float64         `json:"sharePct"`
	Average     float64         `json:"average"`
	HasChildren bool            `json:"hasChildren"`
	Children    []CategorySpend `json:"children"`
}

// MerchantSpend is a top-merchant expense row.
type MerchantSpend struct {
	Name     string  `json:"name"`
	Amount   float64 `json:"amount"`
	Count    int     `json:"count"`
	SharePct float64 `json:"sharePct"`
}

// WalletFlow is a per-wallet income/expense flow row in the analysis window.
type WalletFlow struct {
	WalletID    int64   `json:"walletId"`
	Name        string  `json:"name"`
	Color       string  `json:"color"`
	Currency    string  `json:"currency"`
	Balance     float64 `json:"balance"`
	BalanceBase float64 `json:"balanceBase"`
	Income      float64 `json:"income"`
	Expense     float64 `json:"expense"`
	Net         float64 `json:"net"`
	Count       int     `json:"count"`
}

// WeekdaySpend is spending by day of week.
type WeekdaySpend struct {
	Weekday int     `json:"weekday"` // 0 Monday .. 6 Sunday
	Label   string  `json:"label"`
	Amount  float64 `json:"amount"`
	Count   int     `json:"count"`
	Average float64 `json:"average"`
}

// HeatCell is one spending-heatmap day.
type HeatCell struct {
	Date   string  `json:"date"`
	Amount float64 `json:"amount"`
	Count  int     `json:"count"`
	Level  int     `json:"level"` // 0..4
}

// Insight is a short data-backed observation.
type Insight struct {
	Kind   string  `json:"kind"`
	Title  string  `json:"title"`
	Detail string  `json:"detail"`
	Value  float64 `json:"value"`
	Tone   string  `json:"tone"` // good, warn, bad, info
}

// Analysis is the deep per-expense/category analytics payload. Amounts are in
// the requested display currency (default base).
type Analysis struct {
	From               string          `json:"from"`
	To                 string          `json:"to"`
	Granularity        string          `json:"granularity"`
	Currency           string          `json:"currency"`
	BaseCurrency       string          `json:"baseCurrency"`
	Income             float64         `json:"income"`
	Expense            float64         `json:"expense"`
	Net                float64         `json:"net"`
	SavingsRate        float64         `json:"savingsRate"`
	TransactionCount   int             `json:"transactionCount"`
	ExpenseCount       int             `json:"expenseCount"`
	AverageExpense     float64         `json:"averageExpense"`
	AverageDailySpend  float64         `json:"averageDailySpend"`
	PreviousIncome     float64         `json:"previousIncome"`
	PreviousExpense    float64         `json:"previousExpense"`
	IncomeChangePct    float64         `json:"incomeChangePct"`
	ExpenseChangePct   float64         `json:"expenseChangePct"`
	TopCategoryName    string          `json:"topCategoryName"`
	TopCategoryAmount  float64         `json:"topCategoryAmount"`
	TopMerchantName    string          `json:"topMerchantName"`
	LargestExpense     *Transaction    `json:"largestExpense"`
	DailyAverageSeries []float64       `json:"dailyAverageSeries"`
	Series             []AnalysisPoint `json:"series"`
	Categories         []CategorySpend `json:"categories"`
	Merchants          []MerchantSpend `json:"merchants"`
	WalletFlows        []WalletFlow    `json:"walletFlows"`
	Weekdays           []WeekdaySpend  `json:"weekdays"`
	Heatmap            []HeatCell      `json:"heatmap"`
	Insights           []Insight       `json:"insights"`
	FilteredCategory   *CategorySpend  `json:"filteredCategory"`
}

// --- Export / import ---

// ExportFile is the complete portable money dataset.
type ExportFile struct {
	Format              string                `json:"format"`
	Version             int                   `json:"version"`
	ExportedAt          string                `json:"exportedAt"`
	Settings            ExportSettings        `json:"settings"`
	Currencies          []Currency            `json:"currencies"`
	Rates               []ExchangeRate        `json:"rates"`
	Wallets             []ExportWallet        `json:"wallets"`
	Categories          []ExportCategory      `json:"categories"`
	Budgets             []ExportBudget        `json:"budgets"`
	Subscriptions       []ExportSubscription  `json:"subscriptions"`
	SubscriptionHistory []SubscriptionHistory `json:"subscriptionHistory"`
	RecurringRules      []ExportRecurringRule `json:"recurringRules"`
	Transactions        []ExportTransaction   `json:"transactions"`
	Transfers           []ExportTransfer      `json:"transfers"`
	PlanItems           []ExportPlanItem      `json:"planItems"`
}

// ExportSettings carries module settings inside a backup/export.
type ExportSettings struct {
	BaseCurrency     string `json:"baseCurrency"`
	AutoRatesEnabled bool   `json:"autoRatesEnabled"`
}

// ExportWallet is a portable wallet without derived balances.
type ExportWallet struct {
	ID             int64   `json:"id"`
	Name           string  `json:"name"`
	Kind           string  `json:"kind"`
	Currency       string  `json:"currency"`
	OpeningBalance float64 `json:"openingBalance"`
	Institution    string  `json:"institution"`
	Color          string  `json:"color"`
	Icon           string  `json:"icon"`
	IncludeInTotal bool    `json:"includeInTotal"`
	Archived       bool    `json:"archived"`
	Notes          string  `json:"notes"`
	SortOrder      int     `json:"sortOrder"`
	CreatedAt      string  `json:"createdAt"`
	UpdatedAt      string  `json:"updatedAt"`
}

// ExportCategory is a portable category.
type ExportCategory struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	ParentID  int64  `json:"parentId"`
	Color     string `json:"color"`
	Icon      string `json:"icon"`
	SortOrder int    `json:"sortOrder"`
	Archived  bool   `json:"archived"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// ExportBudget is a portable budget.
type ExportBudget struct {
	ID              int64   `json:"id"`
	Name            string  `json:"name"`
	Amount          float64 `json:"amount"`
	Currency        string  `json:"currency"`
	Kind            string  `json:"kind"`
	CategoryID      int64   `json:"categoryId"`
	IncludeChildren bool    `json:"includeChildren"`
	WalletID        int64   `json:"walletId"`
	Period          string  `json:"period"`
	PeriodDays      int     `json:"periodDays"`
	StartDate       string  `json:"startDate"`
	EndDate         string  `json:"endDate"`
	StartTime       string  `json:"startTime"`
	EndTime         string  `json:"endTime"`
	Rollover        bool    `json:"rollover"`
	WarningPct      int     `json:"warningPct"`
	AutoShow        bool    `json:"autoShow"`
	Color           string  `json:"color"`
	Icon            string  `json:"icon"`
	Notes           string  `json:"notes"`
	Enabled         bool    `json:"enabled"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
}

// ExportSubscription is a portable subscription.
type ExportSubscription struct {
	ID              int64   `json:"id"`
	Name            string  `json:"name"`
	Amount          float64 `json:"amount"`
	Currency        string  `json:"currency"`
	Cycle           string  `json:"cycle"`
	IntervalCount   int     `json:"intervalCount"`
	CustomDays      int     `json:"customDays"`
	NextBillingDate string  `json:"nextBillingDate"`
	StartDate       string  `json:"startDate"`
	EndDate         string  `json:"endDate"`
	CancelByDate    string  `json:"cancelByDate"`
	ReminderDays    int     `json:"reminderDays"`
	AutoRenew       bool    `json:"autoRenew"`
	AutoPost        bool    `json:"autoPost"`
	NotifyBeforeEnd bool    `json:"notifyBeforeEnd"`
	Status          string  `json:"status"`
	WalletID        int64   `json:"walletId"`
	CategoryID      int64   `json:"categoryId"`
	URL             string  `json:"url"`
	Notes           string  `json:"notes"`
	Color           string  `json:"color"`
	Icon            string  `json:"icon"`
	CancelledAt     string  `json:"cancelledAt"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
}

// ExportRecurringRule is a portable recurring income/expense rule.
type ExportRecurringRule struct {
	ID             int64   `json:"id"`
	Name           string  `json:"name"`
	Kind           string  `json:"kind"`
	Amount         float64 `json:"amount"`
	Currency       string  `json:"currency"`
	WalletID       int64   `json:"walletId"`
	CategoryID     int64   `json:"categoryId"`
	BudgetID       int64   `json:"budgetId"`
	Frequency      string  `json:"frequency"`
	IntervalCount  int     `json:"intervalCount"`
	CustomDays     int     `json:"customDays"`
	StartDate      string  `json:"startDate"`
	NextDate       string  `json:"nextDate"`
	EndDate        string  `json:"endDate"`
	AutoPost       bool    `json:"autoPost"`
	ReminderDays   int     `json:"reminderDays"`
	Notify         bool    `json:"notify"`
	Active         bool    `json:"active"`
	Notes          string  `json:"notes"`
	Color          string  `json:"color"`
	Icon           string  `json:"icon"`
	LastPostedDate string  `json:"lastPostedDate"`
	CreatedAt      string  `json:"createdAt"`
	UpdatedAt      string  `json:"updatedAt"`
}

// ExportTransaction is a portable transaction.
type ExportTransaction struct {
	ID         int64   `json:"id"`
	Kind       string  `json:"kind"`
	Date       string  `json:"date"`
	Amount     float64 `json:"amount"`
	Currency   string  `json:"currency"`
	WalletID   int64   `json:"walletId"`
	CategoryID int64   `json:"categoryId"`
	BudgetID   int64   `json:"budgetId"`
	Merchant   string  `json:"merchant"`
	NotesMD    string  `json:"notesMd"`
	ImportHash string  `json:"importHash"`
	CreatedAt  string  `json:"createdAt"`
	UpdatedAt  string  `json:"updatedAt"`
}

// ExportTransfer is a portable wallet transfer.
type ExportTransfer struct {
	ID           int64   `json:"id"`
	Date         string  `json:"date"`
	FromWalletID int64   `json:"fromWalletId"`
	ToWalletID   int64   `json:"toWalletId"`
	FromAmount   float64 `json:"fromAmount"`
	ToAmount     float64 `json:"toAmount"`
	Fee          float64 `json:"fee"`
	Notes        string  `json:"notes"`
	CreatedAt    string  `json:"createdAt"`
	UpdatedAt    string  `json:"updatedAt"`
}

// ExportPlanItem is a portable planned item.
type ExportPlanItem struct {
	ID                  int64   `json:"id"`
	Date                string  `json:"date"`
	Kind                string  `json:"kind"`
	Title               string  `json:"title"`
	Amount              float64 `json:"amount"`
	Currency            string  `json:"currency"`
	WalletID            int64   `json:"walletId"`
	CategoryID          int64   `json:"categoryId"`
	BudgetID            int64   `json:"budgetId"`
	Notes               string  `json:"notes"`
	Status              string  `json:"status"`
	PostedTransactionID int64   `json:"postedTransactionId"`
	CreatedAt           string  `json:"createdAt"`
	UpdatedAt           string  `json:"updatedAt"`
}

// ImportResult summarizes a JSON or CSV import.
type ImportResult struct {
	Mode     string   `json:"mode"` // replace or merge
	Created  int      `json:"created"`
	Updated  int      `json:"updated"`
	Skipped  int      `json:"skipped"`
	Failed   int      `json:"failed"`
	Messages []string `json:"messages"`
}

// ExportResult is returned by Wails export methods that write to the exports folder.
type ExportResult struct {
	Path     string `json:"path"`
	FileName string `json:"fileName"`
	Count    int    `json:"count"`
}
