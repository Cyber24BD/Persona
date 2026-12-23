package business

// Client is one person or company in the business address book.
type Client struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Company      string   `json:"company"`
	Email        string   `json:"email"`
	Phone        string   `json:"phone"`
	Website      string   `json:"website"`
	Address      string   `json:"address"`
	Kind         string   `json:"kind"`   // person | company
	Status       string   `json:"status"` // lead | active | inactive
	NotesMD      string   `json:"notesMd"`
	Tags         []string `json:"tags"`
	DealCount    int      `json:"dealCount"`
	InvoiceCount int      `json:"invoiceCount"`
	CreatedAt    string   `json:"createdAt"`
	UpdatedAt    string   `json:"updatedAt"`
}

// ClientInput is the editable payload for a client.
type ClientInput struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Company string   `json:"company"`
	Email   string   `json:"email"`
	Phone   string   `json:"phone"`
	Website string   `json:"website"`
	Address string   `json:"address"`
	Kind    string   `json:"kind"`
	Status  string   `json:"status"`
	NotesMD string   `json:"notesMd"`
	Tags    []string `json:"tags"`
}

// ClientFilter selects clients for the list.
type ClientFilter struct {
	Search string `json:"search"`
	Status string `json:"status"`
	Kind   string `json:"kind"`
}

// DealStage is one column of the deals pipeline.
type DealStage struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Position  int     `json:"position"`
	IsWon     bool    `json:"isWon"`
	IsLost    bool    `json:"isLost"`
	DealCount int     `json:"dealCount"`
	DealValue float64 `json:"dealValue"`
}

// DealStageInput is the editable payload for a deal stage.
type DealStageInput struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	IsWon  bool   `json:"isWon"`
	IsLost bool   `json:"isLost"`
}

// Deal is one opportunity in the pipeline.
type Deal struct {
	ID                int64   `json:"id"`
	Title             string  `json:"title"`
	ClientID          int64   `json:"clientId"`
	ClientName        string  `json:"clientName"`
	StageID           int64   `json:"stageId"`
	StageName         string  `json:"stageName"`
	Value             float64 `json:"value"`
	Probability       int     `json:"probability"`
	ExpectedCloseDate string  `json:"expectedCloseDate"`
	NotesMD           string  `json:"notesMd"`
	Position          int     `json:"position"`
	Status            string  `json:"status"` // open | won | lost
	CreatedAt         string  `json:"createdAt"`
	UpdatedAt         string  `json:"updatedAt"`
}

// DealInput is the editable payload for a deal.
type DealInput struct {
	ID                int64   `json:"id"`
	Title             string  `json:"title"`
	ClientID          int64   `json:"clientId"`
	StageID           int64   `json:"stageId"`
	Value             float64 `json:"value"`
	Probability       int     `json:"probability"`
	ExpectedCloseDate string  `json:"expectedCloseDate"`
	NotesMD           string  `json:"notesMd"`
}

// DealFilter selects deals for the list or pipeline.
type DealFilter struct {
	StageID  int64  `json:"stageId"`
	ClientID int64  `json:"clientId"`
	Status   string `json:"status"` // open | won | lost | all
	Search   string `json:"search"`
}

// Product is a product or service that can be put on an invoice.
type Product struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Price       float64 `json:"price"`
	Unit        string  `json:"unit"`
	Active      bool    `json:"active"`
	CreatedAt   string  `json:"createdAt"`
	UpdatedAt   string  `json:"updatedAt"`
}

// ProductInput is the editable payload for a product.
type ProductInput struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Price       float64 `json:"price"`
	Unit        string  `json:"unit"`
	Active      bool    `json:"active"`
}

// ProductFilter selects products.
type ProductFilter struct {
	Search          string `json:"search"`
	IncludeInactive bool   `json:"includeInactive"`
}

// InvoiceItem is one line of an invoice.
type InvoiceItem struct {
	ID          int64   `json:"id"`
	InvoiceID   int64   `json:"invoiceId"`
	Description string  `json:"description"`
	Quantity    float64 `json:"quantity"`
	UnitPrice   float64 `json:"unitPrice"`
	Amount      float64 `json:"amount"`
	ProductID   int64   `json:"productId"`
	Position    int     `json:"position"`
}

// InvoiceItemInput is an editable invoice line.
type InvoiceItemInput struct {
	Description string  `json:"description"`
	Quantity    float64 `json:"quantity"`
	UnitPrice   float64 `json:"unitPrice"`
	ProductID   int64   `json:"productId"`
}

// Payment is money received against an invoice.
type Payment struct {
	ID        int64   `json:"id"`
	InvoiceID int64   `json:"invoiceId"`
	Date      string  `json:"date"`
	Amount    float64 `json:"amount"`
	Method    string  `json:"method"`
	Note      string  `json:"note"`
	CreatedAt string  `json:"createdAt"`
}

// PaymentInput records a payment on an invoice.
type PaymentInput struct {
	InvoiceID int64   `json:"invoiceId"`
	Date      string  `json:"date"`
	Amount    float64 `json:"amount"`
	Method    string  `json:"method"`
	Note      string  `json:"note"`
}

// Invoice is one invoice with its lines, payments and computed totals.
type Invoice struct {
	ID                 int64         `json:"id"`
	Number             string        `json:"number"`
	ClientID           int64         `json:"clientId"`
	ClientName         string        `json:"clientName"`
	IssueDate          string        `json:"issueDate"`
	DueDate            string        `json:"dueDate"`
	Status             string        `json:"status"` // draft | sent | partially_paid | paid | overdue | void
	TaxPct             float64       `json:"taxPct"`
	Discount           float64       `json:"discount"`
	NotesMD            string        `json:"notesMd"`
	Subtotal           float64       `json:"subtotal"`
	Total              float64       `json:"total"`
	Paid               float64       `json:"paid"`
	Balance            float64       `json:"balance"`
	Items              []InvoiceItem `json:"items"`
	Payments           []Payment     `json:"payments"`
	Recurrence         string        `json:"recurrence"` // "" | weekly | monthly | quarterly | yearly
	RecurrenceNext     string        `json:"recurrenceNext"`
	RecurrenceEnd      string        `json:"recurrenceEnd"`
	RecurrenceParentID int64         `json:"recurrenceParentId"`
	CreatedAt          string        `json:"createdAt"`
	UpdatedAt          string        `json:"updatedAt"`
}

// InvoiceInput is the editable payload for an invoice.
type InvoiceInput struct {
	ID                 int64              `json:"id"`
	ClientID           int64              `json:"clientId"`
	IssueDate          string             `json:"issueDate"`
	DueDate            string             `json:"dueDate"`
	Status             string             `json:"status"` // draft | sent | void
	TaxPct             float64            `json:"taxPct"`
	Discount           float64            `json:"discount"`
	NotesMD            string             `json:"notesMd"`
	Items              []InvoiceItemInput `json:"items"`
	Recurrence         string             `json:"recurrence"`
	RecurrenceNext     string             `json:"recurrenceNext"`
	RecurrenceEnd      string             `json:"recurrenceEnd"`
	RecurrenceParentID int64              `json:"recurrenceParentId"`
}

// InvoiceFilter selects invoices for the list.
type InvoiceFilter struct {
	Status   string `json:"status"` // "" = all, "unpaid" = sent/partial/overdue
	ClientID int64  `json:"clientId"`
	Search   string `json:"search"`
}

// MoneyCategory is a user-defined income or expense category.
type MoneyCategory struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// MoneyCategoryInput is the editable payload for a money category.
type MoneyCategoryInput struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// MoneyEntry is one income or expense record.
type MoneyEntry struct {
	ID              int64   `json:"id"`
	Date            string  `json:"date"`
	Kind            string  `json:"kind"` // income | expense
	Amount          float64 `json:"amount"`
	CategoryID      int64   `json:"categoryId"`
	CategoryName    string  `json:"categoryName"`
	CategoryColor   string  `json:"categoryColor"`
	ClientID        int64   `json:"clientId"`
	ClientName      string  `json:"clientName"`
	ProjectID       int64   `json:"projectId"`
	ProjectName     string  `json:"projectName"`
	AccountLabel    string  `json:"accountLabel"`
	NotesMD         string  `json:"notesMd"`
	ReceiptID       int64   `json:"receiptId"`
	ReceiptFileName string  `json:"receiptFileName"`
	ReceiptMime     string  `json:"receiptMime"`
	ReceiptSize     int64   `json:"receiptSize"`
	ReceiptPending  bool    `json:"receiptPending"`
	RecurringRuleID int64   `json:"recurringRuleId"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
}

// MoneyEntryInput is the editable payload for a money entry.
type MoneyEntryInput struct {
	ID              int64   `json:"id"`
	Date            string  `json:"date"`
	Kind            string  `json:"kind"`
	Amount          float64 `json:"amount"`
	CategoryID      int64   `json:"categoryId"`
	ClientID        int64   `json:"clientId"`
	ProjectID       int64   `json:"projectId"`
	AccountLabel    string  `json:"accountLabel"`
	NotesMD         string  `json:"notesMd"`
	RecurringRuleID int64   `json:"recurringRuleId"`
}

// MoneyFilter selects money entries.
type MoneyFilter struct {
	Kind       string `json:"kind"`
	CategoryID int64  `json:"categoryId"`
	ClientID   int64  `json:"clientId"`
	From       string `json:"from"`
	To         string `json:"to"`
	Search     string `json:"search"`
}

// TimeEntry is one tracked block of time, manual or from the timer.
type TimeEntry struct {
	ID              int64   `json:"id"`
	ProjectID       int64   `json:"projectId"`
	ProjectName     string  `json:"projectName"`
	TaskID          int64   `json:"taskId"`
	TaskTitle       string  `json:"taskTitle"`
	ClientID        int64   `json:"clientId"`
	ClientName      string  `json:"clientName"`
	Description     string  `json:"description"`
	Date            string  `json:"date"`      // local YYYY-MM-DD of start_at
	StartTime       string  `json:"startTime"` // local HH:MM of start_at
	StartAt         string  `json:"startAt"`   // RFC 3339 UTC
	EndAt           string  `json:"endAt"`     // RFC 3339 UTC, empty while running
	DurationMinutes int     `json:"durationMinutes"`
	Billable        bool    `json:"billable"`
	HourlyRate      float64 `json:"hourlyRate"`
	Amount          float64 `json:"amount"`
	Invoiced        bool    `json:"invoiced"`
	Running         bool    `json:"running"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
}

// TimeEntryInput is the editable payload for a manual time entry.
type TimeEntryInput struct {
	ID              int64   `json:"id"`
	ProjectID       int64   `json:"projectId"`
	TaskID          int64   `json:"taskId"`
	ClientID        int64   `json:"clientId"`
	Description     string  `json:"description"`
	Date            string  `json:"date"`
	StartTime       string  `json:"startTime"`
	DurationMinutes int     `json:"durationMinutes"`
	Billable        bool    `json:"billable"`
	HourlyRate      float64 `json:"hourlyRate"`
	Invoiced        bool    `json:"invoiced"`
}

// TimeEntryFilter selects time entries.
type TimeEntryFilter struct {
	ProjectID int64  `json:"projectId"`
	ClientID  int64  `json:"clientId"`
	From      string `json:"from"`
	To        string `json:"to"`
	Billable  bool   `json:"billable"`
	Search    string `json:"search"`
}

// TimerStartInput starts a running timer.
type TimerStartInput struct {
	ProjectID   int64   `json:"projectId"`
	TaskID      int64   `json:"taskId"`
	ClientID    int64   `json:"clientId"`
	Description string  `json:"description"`
	Billable    bool    `json:"billable"`
	HourlyRate  float64 `json:"hourlyRate"`
}

// MonthTotals is one month of income and expense totals.
type MonthTotals struct {
	Month   string  `json:"month"` // YYYY-MM
	Income  float64 `json:"income"`
	Expense float64 `json:"expense"`
}

// TopClient is a client ranked by income.
type TopClient struct {
	ClientID int64   `json:"clientId"`
	Name     string  `json:"name"`
	Income   float64 `json:"income"`
}

// ActivityItem is one recent business event shown on the overview.
type ActivityItem struct {
	ID        int64  `json:"id"`
	Module    string `json:"module"`
	EntityID  int64  `json:"entityId"`
	Kind      string `json:"kind"`
	Message   string `json:"message"`
	CreatedAt string `json:"createdAt"`
}

// Overview is the Business dashboard payload.
type Overview struct {
	Currency             string         `json:"currency"`
	Month                string         `json:"month"`
	Revenue              float64        `json:"revenue"`
	Expenses             float64        `json:"expenses"`
	Profit               float64        `json:"profit"`
	OutstandingTotal     float64        `json:"outstandingTotal"`
	OutstandingInvoices  []Invoice      `json:"outstandingInvoices"`
	PipelineValue        float64        `json:"pipelineValue"`
	OpenDealCount        int            `json:"openDealCount"`
	ClientCount          int            `json:"clientCount"`
	ActiveProductCount   int            `json:"activeProductCount"`
	TopClients           []TopClient    `json:"topClients"`
	Monthly              []MonthTotals  `json:"monthly"`
	TimeMinutesThisMonth int            `json:"timeMinutesThisMonth"`
	BillableMinutesMonth int            `json:"billableMinutesMonth"`
	UninvoicedMinutes    int            `json:"uninvoicedMinutes"`
	RecentActivity       []ActivityItem `json:"recentActivity"`
}

// ReceiptData is a money entry receipt returned for preview or download.
type ReceiptData struct {
	ID       int64  `json:"id"`
	FileName string `json:"fileName"`
	Mime     string `json:"mime"`
	Base64   string `json:"base64"`
}

// Directory resolves labels for soft links to other modules. The app wires
// this so business never imports projects or todos directly.
type Directory interface {
	ProjectName(id int64) (string, bool)
	TaskTitle(id int64) (string, bool)
}
