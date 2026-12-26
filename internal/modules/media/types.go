package media

// Section and type constants shared by the service, tools and UI.
const (
	SectionRead  = "read"
	SectionWatch = "watch"
	SectionLearn = "learn"

	TypeBook        = "book"
	TypeMovie       = "movie"
	TypeSeries      = "series"
	TypeAnime       = "anime"
	TypeDocumentary = "documentary"
	TypeLearning    = "learning"

	StatusWishlist  = "wishlist"
	StatusStarted   = "started"
	StatusCompleted = "completed"
	StatusDropped   = "dropped"
)

// MediaEntry is one book, movie, series, anime, documentary or learning item in
// the personal watch/read library.
type MediaEntry struct {
	ID              int64    `json:"id"`
	Title           string   `json:"title"`
	MediaType       string   `json:"mediaType"`
	Status          string   `json:"status"`
	Creator         string   `json:"creator"`
	Year            int      `json:"year"`
	Description     string   `json:"description"`
	CoverURL        string   `json:"coverUrl"`
	Genres          []string `json:"genres"`
	Rating          int      `json:"rating"`
	Favorite        bool     `json:"favorite"`
	Tags            []string `json:"tags"`
	NotesMD         string   `json:"notesMd"`
	PagesTotal      int      `json:"pagesTotal"`
	PagesCurrent    int      `json:"pagesCurrent"`
	SeasonsTotal    int      `json:"seasonsTotal"`
	EpisodesTotal   int      `json:"episodesTotal"`
	CurrentSeason   int      `json:"currentSeason"`
	CurrentEpisode  int      `json:"currentEpisode"`
	DurationMinutes int      `json:"durationMinutes"`
	DropReason      string   `json:"dropReason"`
	Source          string   `json:"source"`
	SourceID        string   `json:"sourceId"`
	SourceURL       string   `json:"sourceUrl"`
	ProgressPercent int      `json:"progressPercent"`
	StartedAt       string   `json:"startedAt"`
	CompletedAt     string   `json:"completedAt"`
	DroppedAt       string   `json:"droppedAt"`
	CreatedAt       string   `json:"createdAt"`
	UpdatedAt       string   `json:"updatedAt"`
}

// MediaEntryDetail is an entry with its activity/status history.
type MediaEntryDetail struct {
	MediaEntry
	History []MediaEvent `json:"history"`
}

// MediaEntryInput is the editable payload for creating or updating an entry.
type MediaEntryInput struct {
	ID              int64    `json:"id"`
	Title           string   `json:"title"`
	MediaType       string   `json:"mediaType"`
	Status          string   `json:"status"`
	Creator         string   `json:"creator"`
	Year            int      `json:"year"`
	Description     string   `json:"description"`
	CoverURL        string   `json:"coverUrl"`
	Genres          []string `json:"genres"`
	Rating          int      `json:"rating"`
	Favorite        bool     `json:"favorite"`
	Tags            []string `json:"tags"`
	NotesMD         string   `json:"notesMd"`
	PagesTotal      int      `json:"pagesTotal"`
	PagesCurrent    int      `json:"pagesCurrent"`
	SeasonsTotal    int      `json:"seasonsTotal"`
	EpisodesTotal   int      `json:"episodesTotal"`
	CurrentSeason   int      `json:"currentSeason"`
	CurrentEpisode  int      `json:"currentEpisode"`
	DurationMinutes int      `json:"durationMinutes"`
	DropReason      string   `json:"dropReason"`
	Source          string   `json:"source"`
	SourceID        string   `json:"sourceId"`
	SourceURL       string   `json:"sourceUrl"`
}

// MediaFilter selects entries for the library view.
type MediaFilter struct {
	Section      string `json:"section"`   // read, watch, learn or ""
	MediaType    string `json:"mediaType"` // book, movie, series, anime, documentary, learning or ""
	Status       string `json:"status"`    // wishlist, started, completed, dropped or ""
	FavoriteOnly bool   `json:"favoriteOnly"`
	Tag          string `json:"tag"`
	Search       string `json:"search"`
	Sort         string `json:"sort"` // recent, updated, title, year, rating, completed
	Limit        int    `json:"limit"`
}

// MediaEvent is one history line for an entry (created, status change, progress).
type MediaEvent struct {
	ID         int64  `json:"id"`
	EntryID    int64  `json:"entryId"`
	Kind       string `json:"kind"`
	FromStatus string `json:"fromStatus"`
	ToStatus   string `json:"toStatus"`
	Message    string `json:"message"`
	CreatedAt  string `json:"createdAt"`
}

// MediaTypeCount is one type with its entry count.
type MediaTypeCount struct {
	Type  string `json:"type"`
	Count int    `json:"count"`
}

// MediaSummary is the library dashboard payload.
type MediaSummary struct {
	Total             int              `json:"total"`
	Wishlist          int              `json:"wishlist"`
	Started           int              `json:"started"`
	Completed         int              `json:"completed"`
	Dropped           int              `json:"dropped"`
	Favorites         int              `json:"favorites"`
	PagesRead         int              `json:"pagesRead"`
	CompletedThisYear int              `json:"completedThisYear"`
	ByType            []MediaTypeCount `json:"byType"`
}

// SearchResult is one normalized result from an online metadata provider.
type SearchResult struct {
	Key             string   `json:"key"`
	MediaType       string   `json:"mediaType"`
	Provider        string   `json:"provider"`
	ProviderLabel   string   `json:"providerLabel"`
	SourceID        string   `json:"sourceId"`
	SourceURL       string   `json:"sourceUrl"`
	Title           string   `json:"title"`
	Creator         string   `json:"creator"`
	Year            int      `json:"year"`
	Description     string   `json:"description"`
	CoverURL        string   `json:"coverUrl"`
	Genres          []string `json:"genres"`
	PagesTotal      int      `json:"pagesTotal"`
	SeasonsTotal    int      `json:"seasonsTotal"`
	EpisodesTotal   int      `json:"episodesTotal"`
	DurationMinutes int      `json:"durationMinutes"`
}
