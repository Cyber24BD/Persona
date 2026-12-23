package schedule

// CalendarBook is one local calendar or one read-only ICS subscription.
type CalendarBook struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Visible   bool   `json:"visible"`
	Kind      string `json:"kind"` // local | ics
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`

	EventCount   int              `json:"eventCount"`
	Subscription *ICSSubscription `json:"subscription"`
}

// BookInput is the editable payload for a local calendar book.
type BookInput struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Color   string `json:"color"`
	Visible bool   `json:"visible"`
}

// ICSSubscription is the sync state of one ICS calendar book.
type ICSSubscription struct {
	ID             int64  `json:"id"`
	BookID         int64  `json:"bookId"`
	URL            string `json:"url"`
	RefreshMinutes int    `json:"refreshMinutes"`
	ETag           string `json:"etag"`
	LastSyncedAt   string `json:"lastSyncedAt"`
	LastError      string `json:"lastError"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

// ICSSubscriptionInput creates a read-only ICS calendar book.
type ICSSubscriptionInput struct {
	Name           string `json:"name"`
	Color          string `json:"color"`
	URL            string `json:"url"`
	RefreshMinutes int    `json:"refreshMinutes"`
}

// ICSSubscriptionUpdateInput edits an existing ICS calendar book.
type ICSSubscriptionUpdateInput struct {
	BookID         int64  `json:"bookId"`
	Name           string `json:"name"`
	Color          string `json:"color"`
	Visible        bool   `json:"visible"`
	URL            string `json:"url"`
	RefreshMinutes int    `json:"refreshMinutes"`
}

// Event is a stored calendar event. Occurrences of repeating events are
// returned separately as EventOccurrence values.
type Event struct {
	ID              int64       `json:"id"`
	BookID          int64       `json:"bookId"`
	UID             string      `json:"uid"`
	Source          string      `json:"source"` // local | ics
	Title           string      `json:"title"`
	Description     string      `json:"description"`
	Location        string      `json:"location"`
	Category        string      `json:"category"`
	StartAt         string      `json:"startAt"`
	EndAt           string      `json:"endAt"`
	AllDay          bool        `json:"allDay"`
	Color           string      `json:"color"`
	RRule           string      `json:"rrule"`
	RRuleUntil      string      `json:"rruleUntil"`
	ReminderMinutes []int       `json:"reminderMinutes"`
	CreatedAt       string      `json:"createdAt"`
	UpdatedAt       string      `json:"updatedAt"`
	BookName        string      `json:"bookName"`
	BookColor       string      `json:"bookColor"`
	BookKind        string      `json:"bookKind"`
	Links           []EventLink `json:"links"`
}

// EventOccurrence is one concrete instance of an event inside a date range.
type EventOccurrence struct {
	EventID         int64       `json:"eventId"`
	BookID          int64       `json:"bookId"`
	UID             string      `json:"uid"`
	Source          string      `json:"source"`
	Title           string      `json:"title"`
	Description     string      `json:"description"`
	Location        string      `json:"location"`
	Category        string      `json:"category"`
	StartAt         string      `json:"startAt"`
	EndAt           string      `json:"endAt"`
	AllDay          bool        `json:"allDay"`
	Color           string      `json:"color"`
	RRule           string      `json:"rrule"`
	RRuleUntil      string      `json:"rruleUntil"`
	ReminderMinutes []int       `json:"reminderMinutes"`
	BookName        string      `json:"bookName"`
	BookColor       string      `json:"bookColor"`
	BookKind        string      `json:"bookKind"`
	Links           []EventLink `json:"links"`
	Key             string      `json:"key"`
}

// EventLink links an event to a record in another module.
type EventLink struct {
	ID       int64  `json:"id"`
	EventID  int64  `json:"eventId"`
	Module   string `json:"module"`
	EntityID int64  `json:"entityId"`
	Label    string `json:"label"`
	Found    bool   `json:"found"`
}

// EventLinkInput is the editable payload for an event link.
type EventLinkInput struct {
	Module   string `json:"module"`
	EntityID int64  `json:"entityId"`
}

// EventInput is the editable payload for create and update.
type EventInput struct {
	ID              int64            `json:"id"`
	BookID          int64            `json:"bookId"`
	Title           string           `json:"title"`
	Description     string           `json:"description"`
	Location        string           `json:"location"`
	Category        string           `json:"category"`
	StartAt         string           `json:"startAt"`
	EndAt           string           `json:"endAt"`
	AllDay          bool             `json:"allDay"`
	Color           string           `json:"color"`
	RRule           string           `json:"rrule"`
	RRuleUntil      string           `json:"rruleUntil"`
	ReminderMinutes []int            `json:"reminderMinutes"`
	Links           []EventLinkInput `json:"links"`
}

// EventFilter selects occurrences for a date range.
type EventFilter struct {
	Start         string  `json:"start"`
	End           string  `json:"end"`
	BookIDs       []int64 `json:"bookIds"`
	IncludeHidden bool    `json:"includeHidden"`
	Search        string  `json:"search"`
	Category      string  `json:"category"`
}

// Reminder is passed to the reminder hook when an event reminder is due.
type Reminder struct {
	EventID       int64  `json:"eventId"`
	BookID        int64  `json:"bookId"`
	Title         string `json:"title"`
	StartAt       string `json:"startAt"`
	MinutesBefore int    `json:"minutesBefore"`
	Source        string `json:"source"`
}

// ICSExport is generated calendar data ready to be written as an .ics file.
type ICSExport struct {
	Content  string `json:"content"`
	Count    int    `json:"count"`
	FileName string `json:"fileName"`
}

// ImportICSResult reports how many events were imported or updated.
type ImportICSResult struct {
	BookID   int64  `json:"bookId"`
	BookName string `json:"bookName"`
	Created  int    `json:"created"`
	Updated  int    `json:"updated"`
	Skipped  int    `json:"skipped"`
	Total    int    `json:"total"`
}

// LinkDirectory resolves a human label for an event link. It is wired by the
// app so the schedule module does not import other modules directly.
type LinkDirectory interface {
	DescribeLink(module string, id int64) (label string, found bool)
}
