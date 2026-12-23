package journal

// Entry is one day's journal entry.
type Entry struct {
	ID           int64        `json:"id"`
	Date         string       `json:"date"`
	Title        string       `json:"title"`
	Mood         int          `json:"mood"`   // 0 unset, 1..5
	Energy       int          `json:"energy"` // 0 unset, 1..5
	Gratitude    string       `json:"gratitude"`
	Highlights   string       `json:"highlights"`
	Challenges   string       `json:"challenges"`
	ReflectionMD string       `json:"reflectionMd"`
	Tags         []string     `json:"tags"`
	Attachments  []Attachment `json:"attachments"`
	WordCount    int          `json:"wordCount"`
	Excerpt      string       `json:"excerpt"`
	CreatedAt    string       `json:"createdAt"`
	UpdatedAt    string       `json:"updatedAt"`
}

// Attachment is one audio memo attached to a journal entry. Pending is true
// when the local file is not available yet (for example a Cloud Sync
// placeholder waiting to download on demand).
type Attachment struct {
	ID        int64  `json:"id"`
	EntryID   int64  `json:"entryId"`
	FileName  string `json:"fileName"`
	Mime      string `json:"mime"`
	SizeBytes int64  `json:"sizeBytes"`
	CreatedAt string `json:"createdAt"`
	Pending   bool   `json:"pending"`
}

// AttachmentData carries an audio memo's bytes for playback.
type AttachmentData struct {
	ID       int64  `json:"id"`
	EntryID  int64  `json:"entryId"`
	FileName string `json:"fileName"`
	Mime     string `json:"mime"`
	Base64   string `json:"base64"`
}

// EntryInput is the editable payload for saving a journal entry. SaveEntry
// upserts by date when ID is zero, so there is one entry per day.
type EntryInput struct {
	ID           int64    `json:"id"`
	Date         string   `json:"date"`
	Title        string   `json:"title"`
	Mood         int      `json:"mood"`
	Energy       int      `json:"energy"`
	Gratitude    string   `json:"gratitude"`
	Highlights   string   `json:"highlights"`
	Challenges   string   `json:"challenges"`
	ReflectionMD string   `json:"reflectionMd"`
	Tags         []string `json:"tags"`
}

// EntryFilter selects journal entries for the timeline.
type EntryFilter struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Search string `json:"search"`
	Tag    string `json:"tag"`
	Mood   int    `json:"mood"`
	Limit  int    `json:"limit"`
}

// MoodCount is one bar in the mood distribution.
type MoodCount struct {
	Mood  int `json:"mood"`
	Count int `json:"count"`
}

// Summary holds journal streaks, averages and mood counts.
type Summary struct {
	Total            int         `json:"total"`
	CurrentStreak    int         `json:"currentStreak"`
	BestStreak       int         `json:"bestStreak"`
	AverageMood      float64     `json:"averageMood"`
	AverageEnergy    float64     `json:"averageEnergy"`
	WrittenThisMonth int         `json:"writtenThisMonth"`
	DaysThisMonth    int         `json:"daysThisMonth"`
	MoodCounts       []MoodCount `json:"moodCounts"`
	TodayWritten     bool        `json:"todayWritten"`
}
