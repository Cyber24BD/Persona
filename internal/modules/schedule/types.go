package schedule

// CalendarBook is one local calendar or one read-only ICS subscription.
type CalendarBook struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Visible   bool   `json:"visible"`
	Kind      string `json:"kind"` // local | ics | google | caldav
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`

	EventCount   int              `json:"eventCount"`
	Subscription *ICSSubscription `json:"subscription"`
	AccountID    int64            `json:"accountId"`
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

// CalendarAccount connects one Persona calendar book to a two-way remote
// calendar (Google Calendar or a CalDAV collection). Credentials and OAuth
// tokens are stored in internal/secrets, never in these rows.
type CalendarAccount struct {
	ID             int64  `json:"id"`
	Provider       string `json:"provider"` // google | caldav
	Name           string `json:"name"`
	BookID         int64  `json:"bookId"`
	CalendarID     string `json:"calendarId"`
	ServerURL      string `json:"serverUrl"`
	Username       string `json:"username"`
	SyncEnabled    bool   `json:"syncEnabled"`
	RefreshMinutes int    `json:"refreshMinutes"`
	Color          string `json:"color"`
	LastSyncedAt   string `json:"lastSyncedAt"`
	LastError      string `json:"lastError"`
	SyncToken      string `json:"syncToken"`
	DeltaToken     string `json:"deltaToken"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`

	Connected          bool `json:"connected"`
	PasswordConfigured bool `json:"passwordConfigured"`
	EventCount         int  `json:"eventCount"`
}

// CalendarAccountInput creates a synced calendar account. For Google the
// calendar must already be selected and OAuth connected; for CalDAV provide
// the calendar collection URL, username and password.
type CalendarAccountInput struct {
	Provider       string `json:"provider"`
	Name           string `json:"name"`
	CalendarID     string `json:"calendarId"`
	ServerURL      string `json:"serverUrl"`
	Username       string `json:"username"`
	Password       string `json:"password"`
	Color          string `json:"color"`
	SyncEnabled    bool   `json:"syncEnabled"`
	RefreshMinutes int    `json:"refreshMinutes"`
}

// CalendarAccountUpdateInput edits an existing account without changing its
// provider, remote calendar or book. Password empty keeps the saved one.
type CalendarAccountUpdateInput struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Color          string `json:"color"`
	Username       string `json:"username"`
	Password       string `json:"password"`
	SyncEnabled    bool   `json:"syncEnabled"`
	RefreshMinutes int    `json:"refreshMinutes"`
}

// CalendarSyncSummary reports one sync run between a local book and a remote
// calendar.
type CalendarSyncSummary struct {
	AccountID      int64           `json:"accountId"`
	BookID         int64           `json:"bookId"`
	Provider       string          `json:"provider"`
	Pulled         int             `json:"pulled"`
	Pushed         int             `json:"pushed"`
	DeletedLocal   int             `json:"deletedLocal"`
	DeletedRemote  int             `json:"deletedRemote"`
	Conflicts      int             `json:"conflicts"`
	ConflictTitles []string        `json:"conflictTitles"`
	Skipped        int             `json:"skipped"`
	LastSyncedAt   string          `json:"lastSyncedAt"`
	Error          string          `json:"error"`
	Account        CalendarAccount `json:"account"`
}

// GoogleOAuthStart is returned after Persona opens a temporary loopback
// callback listener for a Google OAuth authorization request.
type GoogleOAuthStart struct {
	AuthURL     string `json:"authUrl"`
	RedirectURI string `json:"redirectUri"`
	ExpiresIn   int    `json:"expiresIn"`
}

// GoogleOAuthStatus reports the current Google connection state without ever
// returning the client secret or tokens.
type GoogleOAuthStatus struct {
	ClientConfigured bool   `json:"clientConfigured"`
	ClientID         string `json:"clientId"`
	Connected        bool   `json:"connected"`
	Authorized       bool   `json:"authorized"`
	Email            string `json:"email"`
	Pending          bool   `json:"pending"`
	Error            string `json:"error"`
	RedirectURI      string `json:"redirectUri"`
}

// GoogleCalendarChoice is one calendar available to the connected Google
// account.
type GoogleCalendarChoice struct {
	ID      string `json:"id"`
	Summary string `json:"summary"`
	Primary bool   `json:"primary"`
	Color   string `json:"color"`
}

// CalDAVCalendarChoice is one collection discovered on a CalDAV server.
type CalDAVCalendarChoice struct {
	URL   string `json:"url"`
	Name  string `json:"name"`
	Color string `json:"color"`
}
