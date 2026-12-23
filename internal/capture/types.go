package capture

// Kind is the record type a quick capture should create.
type Kind string

const (
	KindTodo  Kind = "todo"
	KindEvent Kind = "event"
	KindHabit Kind = "habit"
	KindNote  Kind = "note"
	KindGoal  Kind = "goal"
)

// Parsed is the result of reading a free-form sentence. It is sent to the UI
// as a live preview and then used to create the record.
type Parsed struct {
	Kind Kind   `json:"kind"`
	Title string `json:"title"`

	// Todo fields.
	DueDate    string `json:"dueDate"`
	DueTime    string `json:"dueTime"`
	ReminderAt string `json:"reminderAt"`
	Priority   int    `json:"priority"`
	Repeat     string `json:"repeat"`

	// Event fields.
	AllDay          bool   `json:"allDay"`
	StartAt         string `json:"startAt"`
	EndAt           string `json:"endAt"`
	RRule           string `json:"rrule"`
	DurationMin     int    `json:"durationMin"`
	ReminderMinutes []int  `json:"reminderMinutes"`
	BookID          int64  `json:"bookId"`
	BookName        string `json:"bookName"`

	// Habit fields.
	HabitKind    string  `json:"habitKind"`
	TargetType   string  `json:"targetType"`
	TargetValue  float64 `json:"targetValue"`
	Unit         string  `json:"unit"`
	TimesPerWeek int     `json:"timesPerWeek"`
	ReminderTime string  `json:"reminderTime"`

	// Note fields.
	BodyMD string `json:"bodyMd"`

	Tags     []string `json:"tags"`
	Warnings []string `json:"warnings"`
	Summary  string   `json:"summary"`
}

// Result reports the record created by Create.
type Result struct {
	Kind    Kind   `json:"kind"`
	Module  string `json:"module"`
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Parsed  Parsed `json:"parsed"`
}
