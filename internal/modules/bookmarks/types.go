package bookmarks

// Collection is a folder-like group of bookmarks with a color and icon.
type Collection struct {
	ID                 int64  `json:"id"`
	Name               string `json:"name"`
	Description        string `json:"description"`
	Color              string `json:"color"`
	Icon               string `json:"icon"`
	Position           int    `json:"position"`
	ParentID           int64  `json:"parentId"`
	BookmarkCount      int    `json:"bookmarkCount"`
	TotalBookmarkCount int    `json:"totalBookmarkCount"`
	CreatedAt          string `json:"createdAt"`
	UpdatedAt          string `json:"updatedAt"`
}

// CollectionInput is the editable payload for a bookmark collection.
type CollectionInput struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Color       string `json:"color"`
	Icon        string `json:"icon"`
	Position    int    `json:"position"`
	ParentID    int64  `json:"parentId"`
}

// Bookmark is one saved link with fetched metadata, reading state, collection,
// tags and link-health information.
type Bookmark struct {
	ID              int64    `json:"id"`
	URL             string   `json:"url"`
	CanonicalURL    string   `json:"canonicalUrl"`
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	NotesMD         string   `json:"notesMd"`
	SiteName        string   `json:"siteName"`
	Author          string   `json:"author"`
	FaviconURL      string   `json:"faviconUrl"`
	ImageURL        string   `json:"imageUrl"`
	Domain          string   `json:"domain"`
	ContentType     string   `json:"contentType"`
	ReadingTimeMin  int      `json:"readingTimeMin"`
	WordCount       int      `json:"wordCount"`
	CollectionID    int64    `json:"collectionId"`
	CollectionName  string   `json:"collectionName"`
	CollectionColor string   `json:"collectionColor"`
	Favorite        bool     `json:"favorite"`
	Status          string   `json:"status"`
	Source          string   `json:"source"`
	MetadataStatus  string   `json:"metadataStatus"`
	MetadataError   string   `json:"metadataError"`
	FetchedAt       string   `json:"fetchedAt"`
	LinkStatus      string   `json:"linkStatus"`
	LinkStatusCode  int      `json:"linkStatusCode"`
	LinkFinalURL    string   `json:"linkFinalUrl"`
	LinkCheckedAt   string   `json:"linkCheckedAt"`
	OpenedCount     int      `json:"openedCount"`
	LastOpenedAt    string   `json:"lastOpenedAt"`
	HighlightCount  int      `json:"highlightCount"`
	Tags            []string `json:"tags"`
	CreatedAt       string   `json:"createdAt"`
	UpdatedAt       string   `json:"updatedAt"`
}

// BookmarkDetail is a bookmark with its saved readable text and highlights.
type BookmarkDetail struct {
	Bookmark
	ContentText string      `json:"contentText"`
	Highlights  []Highlight `json:"highlights"`
}

// BookmarkInput is the editable payload for create and update. Metadata and
// link-health fields are managed by metadata fetch/link check endpoints.
type BookmarkInput struct {
	ID           int64    `json:"id"`
	URL          string   `json:"url"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	NotesMD      string   `json:"notesMd"`
	SiteName     string   `json:"siteName"`
	Author       string   `json:"author"`
	FaviconURL   string   `json:"faviconUrl"`
	ImageURL     string   `json:"imageUrl"`
	ContentType  string   `json:"contentType"`
	CollectionID int64    `json:"collectionId"`
	Favorite     bool     `json:"favorite"`
	Status       string   `json:"status"`
	Source       string   `json:"source"`
	Tags         []string `json:"tags"`
}

// BookmarkFilter selects bookmarks for the list pane.
type BookmarkFilter struct {
	View                  string `json:"view"`                  // all, unread, reading, read, favorites, highlights, broken, archived
	CollectionID          int64  `json:"collectionId"`          // 0 = any, >0 = specific collection
	IncludeSubcollections bool   `json:"includeSubcollections"` // include bookmarks in nested subcollections
	Unfiled               bool   `json:"unfiled"`
	Tag                   string `json:"tag"`
	Domain                string `json:"domain"`
	ContentType           string `json:"contentType"`
	Search                string `json:"search"`
	Sort                  string `json:"sort"` // recent, oldest, title, domain, reading_time, last_opened, most_opened
	Limit                 int    `json:"limit"`
}

// Highlight is a saved quote and optional annotation on a bookmark.
type Highlight struct {
	ID         int64  `json:"id"`
	BookmarkID int64  `json:"bookmarkId"`
	Quote      string `json:"quote"`
	Note       string `json:"note"`
	Color      string `json:"color"`
	Position   int    `json:"position"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

// HighlightInput is the editable payload for a highlight.
type HighlightInput struct {
	ID         int64  `json:"id"`
	BookmarkID int64  `json:"bookmarkId"`
	Quote      string `json:"quote"`
	Note       string `json:"note"`
	Color      string `json:"color"`
	Position   int    `json:"position"`
}

// DomainCount is one domain with its bookmark count.
type DomainCount struct {
	Domain string `json:"domain"`
	Count  int    `json:"count"`
}

// TagCount is one tag with its bookmark count.
type TagCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// TypeCount is one content type with its bookmark count.
type TypeCount struct {
	Type  string `json:"type"`
	Count int    `json:"count"`
}

// Summary is the bookmarks dashboard and sidebar facet payload.
type Summary struct {
	Total           int           `json:"total"`
	Unread          int           `json:"unread"`
	Reading         int           `json:"reading"`
	Read            int           `json:"read"`
	Archived        int           `json:"archived"`
	Favorites       int           `json:"favorites"`
	Highlights      int           `json:"highlights"`
	Broken          int           `json:"broken"`
	Redirects       int           `json:"redirects"`
	Blocked         int           `json:"blocked"`
	MetadataPending int           `json:"metadataPending"`
	Collections     int           `json:"collections"`
	TotalReadingMin int           `json:"totalReadingMin"`
	AddedToday      int           `json:"addedToday"`
	AddedWeek       int           `json:"addedWeek"`
	AddedMonth      int           `json:"addedMonth"`
	Domains         []DomainCount `json:"domains"`
	Tags            []TagCount    `json:"tags"`
	ContentTypes    []TypeCount   `json:"contentTypes"`
}

// MetadataPreview is page metadata fetched before saving a bookmark.
type MetadataPreview struct {
	URL            string `json:"url"`
	CanonicalURL   string `json:"canonicalUrl"`
	Title          string `json:"title"`
	Description    string `json:"description"`
	SiteName       string `json:"siteName"`
	Author         string `json:"author"`
	FaviconURL     string `json:"faviconUrl"`
	ImageURL       string `json:"imageUrl"`
	Domain         string `json:"domain"`
	ContentType    string `json:"contentType"`
	ReadingTimeMin int    `json:"readingTimeMin"`
	WordCount      int    `json:"wordCount"`
	ContentText    string `json:"contentText"`
	MetadataStatus string `json:"metadataStatus"`
	MetadataError  string `json:"metadataError"`
	LinkStatus     string `json:"linkStatus"`
	LinkStatusCode int    `json:"linkStatusCode"`
	LinkFinalURL   string `json:"linkFinalUrl"`
}

// BulkInput applies one bulk action to several bookmarks.
type BulkInput struct {
	IDs          []int64 `json:"ids"`
	Action       string  `json:"action"` // delete, archive, unarchive, favorite, unfavorite, mark_read, mark_unread, mark_reading, collection, add_tag, remove_tag
	CollectionID int64   `json:"collectionId"`
	Tag          string  `json:"tag"`
}

// BulkResult reports how many bookmarks a bulk action changed.
type BulkResult struct {
	Updated int `json:"updated"`
	Deleted int `json:"deleted"`
}

// LinkCheckResult summarizes link-health checks.
type LinkCheckResult struct {
	Checked   int        `json:"checked"`
	Ok        int        `json:"ok"`
	Redirect  int        `json:"redirect"`
	Broken    int        `json:"broken"`
	Blocked   int        `json:"blocked"`
	Bookmarks []Bookmark `json:"bookmarks"`
}

// ImportResult reports what an import changed.
type ImportResult struct {
	Imported           int      `json:"imported"`
	Skipped            int      `json:"skipped"`
	Duplicates         int      `json:"duplicates"`
	CollectionsCreated int      `json:"collectionsCreated"`
	HighlightsImported int      `json:"highlightsImported"`
	Errors             []string `json:"errors"`
}

// ExportResult reports where a bookmarks export was written.
type ExportResult struct {
	Path     string `json:"path"`
	FileName string `json:"fileName"`
	Format   string `json:"format"`
	Count    int    `json:"count"`
}
