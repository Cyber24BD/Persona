package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ProviderEndpoints lets tests point metadata providers at local mock servers.
type ProviderEndpoints struct {
	BooksSearch  string
	BooksLookup  string
	MoviesSearch string
	MoviesLookup string
	SeriesSearch string
	SeriesLookup string
	AnimeSearch  string
	AnimeLookup  string
}

func defaultProviderEndpoints() ProviderEndpoints {
	return ProviderEndpoints{
		BooksSearch:  "https://www.googleapis.com/books/v1/volumes",
		BooksLookup:  "https://www.googleapis.com/books/v1/volumes",
		MoviesSearch: "https://itunes.apple.com/search",
		MoviesLookup: "https://itunes.apple.com/lookup",
		SeriesSearch: "https://api.tvmaze.com/search/shows",
		SeriesLookup: "https://api.tvmaze.com/shows",
		AnimeSearch:  "https://api.jikan.moe/v4/anime",
		AnimeLookup:  "https://api.jikan.moe/v4/anime",
	}
}

// SetProviderEndpoints overrides online metadata endpoints (used by tests or
// self-hosted proxies).
func (s *Service) SetProviderEndpoints(p ProviderEndpoints) {
	def := defaultProviderEndpoints()
	if p.BooksSearch != "" {
		def.BooksSearch = p.BooksSearch
	}
	if p.BooksLookup != "" {
		def.BooksLookup = p.BooksLookup
	}
	if p.MoviesSearch != "" {
		def.MoviesSearch = p.MoviesSearch
	}
	if p.MoviesLookup != "" {
		def.MoviesLookup = p.MoviesLookup
	}
	if p.SeriesSearch != "" {
		def.SeriesSearch = p.SeriesSearch
	}
	if p.SeriesLookup != "" {
		def.SeriesLookup = p.SeriesLookup
	}
	if p.AnimeSearch != "" {
		def.AnimeSearch = p.AnimeSearch
	}
	if p.AnimeLookup != "" {
		def.AnimeLookup = p.AnimeLookup
	}
	s.endpoints = def
}

func (s *Service) getJSON(rawURL string, dst any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "PersonaMediaLibrary/0.1 (+local personal library)")
	req.Header.Set("Accept", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline") {
			return errors.New("the provider took too long to respond")
		}
		return fmt.Errorf("could not reach the provider: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		if resp.StatusCode == http.StatusTooManyRequests {
			return errors.New("provider is rate-limiting requests; try again shortly")
		}
		return fmt.Errorf("provider returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("could not read provider response: %v", err)
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return errors.New("provider returned an unexpected response")
	}
	return nil
}

func parseYear(raw string) int {
	raw = strings.TrimSpace(raw)
	for i := 0; i+4 <= len(raw); i++ {
		s := raw[i : i+4]
		if s[0] >= '1' && s[0] <= '9' && allDigits(s) {
			n, _ := strconv.Atoi(s)
			if n >= 1000 && n <= 2100 {
				return n
			}
		}
	}
	return 0
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

var htmlTagRe = regexp.MustCompile(`(?is)<[^>]+>`)

func cleanHTMLText(raw string) string {
	if raw == "" {
		return ""
	}
	text := htmlTagRe.ReplaceAllString(raw, " ")
	text = html.UnescapeString(text)
	text = strings.Join(strings.Fields(text), " ")
	return truncateRunes(text, 4000)
}

func cleanSearchGenres(list []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, g := range list {
		g = strings.TrimSpace(g)
		if g == "" || seen[strings.ToLower(g)] {
			continue
		}
		seen[strings.ToLower(g)] = true
		out = append(out, truncateRunes(g, 60))
		if len(out) >= 10 {
			break
		}
	}
	return out
}

func upgradeArtwork(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	raw = strings.Replace(raw, "http://", "https://", 1)
	raw = strings.Replace(raw, "100x100bb", "600x600bb", 1)
	return truncateRunes(raw, maxURLChars)
}

// --- Google Books (books + learning) ---

type googleBooksSearchResponse struct {
	Items []googleBookItem `json:"items"`
}

type googleBookItem struct {
	ID         string               `json:"id"`
	VolumeInfo googleBookVolumeInfo `json:"volumeInfo"`
}

type googleBookVolumeInfo struct {
	Title         string   `json:"title"`
	Authors       []string `json:"authors"`
	Publisher     string   `json:"publisher"`
	PublishedDate string   `json:"publishedDate"`
	Description   string   `json:"description"`
	PageCount     int      `json:"pageCount"`
	Categories    []string `json:"categories"`
	InfoLink      string   `json:"infoLink"`
	CanonicalLink string   `json:"canonicalVolumeLink"`
	ImageLinks    struct {
		Thumbnail      string `json:"thumbnail"`
		SmallThumbnail string `json:"smallThumbnail"`
	} `json:"imageLinks"`
}

func googleBookToResult(item googleBookItem, mediaType string) SearchResult {
	vi := item.VolumeInfo
	creator := strings.Join(vi.Authors, ", ")
	if creator == "" {
		creator = vi.Publisher
	}
	cover := upgradeArtwork(vi.ImageLinks.Thumbnail)
	if cover == "" {
		cover = upgradeArtwork(vi.ImageLinks.SmallThumbnail)
	}
	link := vi.CanonicalLink
	if link == "" {
		link = vi.InfoLink
	}
	return SearchResult{
		Key: "google_books:" + item.ID, MediaType: mediaType, Provider: "google_books", ProviderLabel: "Google Books",
		SourceID: item.ID, SourceURL: link, Title: strings.TrimSpace(vi.Title), Creator: truncateRunes(creator, maxCreatorChars),
		Year: parseYear(vi.PublishedDate), Description: cleanHTMLText(vi.Description),
		CoverURL: cover, Genres: cleanSearchGenres(vi.Categories), PagesTotal: vi.PageCount,
	}
}

func (s *Service) searchGoogleBooks(query, mediaType string) ([]SearchResult, error) {
	u, err := url.Parse(s.endpoints.BooksSearch)
	if err != nil {
		return nil, errors.New("books provider is not configured")
	}
	q := u.Query()
	q.Set("q", query)
	q.Set("maxResults", "12")
	u.RawQuery = q.Encode()
	var res googleBooksSearchResponse
	if err := s.getJSON(u.String(), &res); err != nil {
		return nil, err
	}
	out := make([]SearchResult, 0, len(res.Items))
	for _, item := range res.Items {
		if strings.TrimSpace(item.VolumeInfo.Title) == "" {
			continue
		}
		out = append(out, googleBookToResult(item, mediaType))
	}
	return out, nil
}

func (s *Service) lookupGoogleBook(id string) (SearchResult, error) {
	base := strings.TrimRight(s.endpoints.BooksLookup, "/")
	rawURL := base + "/" + url.PathEscape(id)
	var item googleBookItem
	if err := s.getJSON(rawURL, &item); err != nil {
		return SearchResult{}, err
	}
	return googleBookToResult(item, TypeBook), nil
}

// --- iTunes Movies (movie + documentary) ---

type itunesSearchResponse struct {
	Results []itunesMovieItem `json:"results"`
}

type itunesMovieItem struct {
	TrackID          int64  `json:"trackId"`
	TrackName        string `json:"trackName"`
	ArtistName       string `json:"artistName"`
	ReleaseDate      string `json:"releaseDate"`
	PrimaryGenreName string `json:"primaryGenreName"`
	ArtworkURL100    string `json:"artworkUrl100"`
	LongDescription  string `json:"longDescription"`
	ShortDescription string `json:"shortDescription"`
	TrackTimeMillis  int64  `json:"trackTimeMillis"`
	TrackViewURL     string `json:"trackViewUrl"`
}

func itunesMovieToResult(item itunesMovieItem, mediaType string) SearchResult {
	desc := item.LongDescription
	if strings.TrimSpace(desc) == "" {
		desc = item.ShortDescription
	}
	genres := []string{}
	if strings.TrimSpace(item.PrimaryGenreName) != "" {
		genres = append(genres, item.PrimaryGenreName)
	}
	minutes := 0
	if item.TrackTimeMillis > 0 {
		minutes = int((item.TrackTimeMillis + 59999) / 60000)
	}
	return SearchResult{
		Key: "itunes:" + strconv.FormatInt(item.TrackID, 10), MediaType: mediaType, Provider: "itunes", ProviderLabel: "iTunes",
		SourceID: strconv.FormatInt(item.TrackID, 10), SourceURL: item.TrackViewURL, Title: strings.TrimSpace(item.TrackName),
		Creator: truncateRunes(strings.TrimSpace(item.ArtistName), maxCreatorChars), Year: parseYear(item.ReleaseDate),
		Description: cleanHTMLText(desc), CoverURL: upgradeArtwork(item.ArtworkURL100), Genres: cleanSearchGenres(genres),
		DurationMinutes: minutes,
	}
}

func (s *Service) searchITunesMovies(query, mediaType string) ([]SearchResult, error) {
	u, err := url.Parse(s.endpoints.MoviesSearch)
	if err != nil {
		return nil, errors.New("movie provider is not configured")
	}
	q := u.Query()
	q.Set("term", query)
	q.Set("media", "movie")
	q.Set("entity", "movie")
	q.Set("limit", "15")
	u.RawQuery = q.Encode()
	var res itunesSearchResponse
	if err := s.getJSON(u.String(), &res); err != nil {
		return nil, err
	}
	out := make([]SearchResult, 0, len(res.Results))
	filteredDocs := make([]SearchResult, 0, len(res.Results))
	for _, item := range res.Results {
		if strings.TrimSpace(item.TrackName) == "" || item.TrackID <= 0 {
			continue
		}
		r := itunesMovieToResult(item, mediaType)
		if mediaType == TypeDocumentary && strings.Contains(strings.ToLower(item.PrimaryGenreName), "documentary") {
			filteredDocs = append(filteredDocs, r)
		}
		out = append(out, r)
	}
	if mediaType == TypeDocumentary && len(filteredDocs) > 0 {
		out = filteredDocs
	}
	return out, nil
}

func (s *Service) lookupITunesMovie(id string) (SearchResult, error) {
	u, err := url.Parse(s.endpoints.MoviesLookup)
	if err != nil {
		return SearchResult{}, errors.New("movie provider is not configured")
	}
	q := u.Query()
	q.Set("id", id)
	u.RawQuery = q.Encode()
	var res itunesSearchResponse
	if err := s.getJSON(u.String(), &res); err != nil {
		return SearchResult{}, err
	}
	if len(res.Results) == 0 {
		return SearchResult{}, errors.New("title not found at provider")
	}
	return itunesMovieToResult(res.Results[0], TypeMovie), nil
}

// --- TVmaze (series) ---

type tvmazeShow struct {
	ID             int      `json:"id"`
	URL            string   `json:"url"`
	Name           string   `json:"name"`
	Language       string   `json:"language"`
	Genres         []string `json:"genres"`
	Premiered      string   `json:"premiered"`
	Summary        string   `json:"summary"`
	Runtime        int      `json:"runtime"`
	AverageRuntime int      `json:"averageRuntime"`
	Network        *struct {
		Name string `json:"name"`
	} `json:"network"`
	WebChannel *struct {
		Name string `json:"name"`
	} `json:"webChannel"`
	Image *struct {
		Medium   string `json:"medium"`
		Original string `json:"original"`
	} `json:"image"`
	Embedded struct {
		Seasons []struct {
			ID           int `json:"id"`
			Number       int `json:"number"`
			EpisodeOrder int `json:"episodeOrder"`
		} `json:"seasons"`
		Episodes []struct {
			Season int `json:"season"`
			Number int `json:"number"`
		} `json:"episodes"`
	} `json:"_embedded"`
}

type tvmazeSearchItem struct {
	Score float64    `json:"score"`
	Show  tvmazeShow `json:"show"`
}

func tvmazeToResult(show tvmazeShow) SearchResult {
	creator := ""
	if show.Network != nil {
		creator = show.Network.Name
	}
	if creator == "" && show.WebChannel != nil {
		creator = show.WebChannel.Name
	}
	cover := ""
	if show.Image != nil {
		cover = show.Image.Original
		if cover == "" {
			cover = show.Image.Medium
		}
	}
	seasonsTotal := 0
	seasonsByNumber := 0
	for _, s := range show.Embedded.Seasons {
		if s.Number > seasonsByNumber {
			seasonsByNumber = s.Number
		}
	}
	seasonsTotal = len(show.Embedded.Seasons)
	if seasonsTotal == 0 {
		seasonsTotal = seasonsByNumber
	}
	episodesTotal := len(show.Embedded.Episodes)
	if episodesTotal == 0 {
		for _, s := range show.Embedded.Seasons {
			episodesTotal += s.EpisodeOrder
		}
	}
	if episodesTotal == 0 && show.Embedded.Episodes != nil {
		maxEp := 0
		for _, e := range show.Embedded.Episodes {
			if e.Number > maxEp {
				maxEp = e.Number
			}
		}
		episodesTotal = maxEp
	}
	return SearchResult{
		Key: "tvmaze:" + strconv.Itoa(show.ID), MediaType: TypeSeries, Provider: "tvmaze", ProviderLabel: "TVmaze",
		SourceID: strconv.Itoa(show.ID), SourceURL: show.URL, Title: strings.TrimSpace(show.Name),
		Creator: truncateRunes(strings.TrimSpace(creator), maxCreatorChars), Year: parseYear(show.Premiered),
		Description: cleanHTMLText(show.Summary), CoverURL: upgradeArtwork(cover), Genres: cleanSearchGenres(show.Genres),
		SeasonsTotal: seasonsTotal, EpisodesTotal: episodesTotal,
	}
}

func (s *Service) searchTVMaze(query string) ([]SearchResult, error) {
	u, err := url.Parse(s.endpoints.SeriesSearch)
	if err != nil {
		return nil, errors.New("series provider is not configured")
	}
	q := u.Query()
	q.Set("q", query)
	u.RawQuery = q.Encode()
	var items []tvmazeSearchItem
	if err := s.getJSON(u.String(), &items); err != nil {
		return nil, err
	}
	out := make([]SearchResult, 0, len(items))
	for _, item := range items {
		if item.Show.ID <= 0 || strings.TrimSpace(item.Show.Name) == "" {
			continue
		}
		out = append(out, tvmazeToResult(item.Show))
		if len(out) >= 15 {
			break
		}
	}
	return out, nil
}

func (s *Service) lookupTVMazeShow(id string) (SearchResult, error) {
	base := strings.TrimRight(s.endpoints.SeriesLookup, "/")
	rawURL := base + "/" + url.PathEscape(id) + "?embed=seasons,episodes"
	var show tvmazeShow
	if err := s.getJSON(rawURL, &show); err != nil {
		return SearchResult{}, err
	}
	if show.ID <= 0 {
		return SearchResult{}, errors.New("series not found at provider")
	}
	return tvmazeToResult(show), nil
}

// --- Jikan (anime) ---

type jikanSearchResponse struct {
	Data []jikanAnime `json:"data"`
}

type jikanLookupResponse struct {
	Data jikanAnime `json:"data"`
}

type jikanAnime struct {
	MalID        int    `json:"mal_id"`
	URL          string `json:"url"`
	Title        string `json:"title"`
	TitleEnglish string `json:"title_english"`
	Synopsis     string `json:"synopsis"`
	Type         string `json:"type"`
	Episodes     int    `json:"episodes"`
	Status       string `json:"status"`
	Aired        struct {
		From string `json:"from"`
	} `json:"aired"`
	Score  float64 `json:"score"`
	Genres []struct {
		Name string `json:"name"`
	} `json:"genres"`
	Studios []struct {
		Name string `json:"name"`
	} `json:"studios"`
	Themes []struct {
		Name string `json:"name"`
	} `json:"themes"`
	Images struct {
		JPG struct {
			ImageURL      string `json:"image_url"`
			SmallImageURL string `json:"small_image_url"`
			LargeImageURL string `json:"large_image_url"`
		} `json:"jpg"`
		WebP struct {
			ImageURL      string `json:"image_url"`
			LargeImageURL string `json:"large_image_url"`
		} `json:"webp"`
	} `json:"images"`
}

func jikanToResult(a jikanAnime) SearchResult {
	title := strings.TrimSpace(a.Title)
	if title == "" {
		title = strings.TrimSpace(a.TitleEnglish)
	}
	creators := []string{}
	for _, s := range a.Studios {
		if strings.TrimSpace(s.Name) != "" {
			creators = append(creators, strings.TrimSpace(s.Name))
		}
	}
	genres := []string{}
	for _, g := range a.Genres {
		if strings.TrimSpace(g.Name) != "" {
			genres = append(genres, strings.TrimSpace(g.Name))
		}
	}
	for _, t := range a.Themes {
		if strings.TrimSpace(t.Name) != "" {
			genres = append(genres, strings.TrimSpace(t.Name))
		}
	}
	cover := a.Images.WebP.LargeImageURL
	if cover == "" {
		cover = a.Images.JPG.LargeImageURL
	}
	if cover == "" {
		cover = a.Images.JPG.ImageURL
	}
	return SearchResult{
		Key: "jikan:" + strconv.Itoa(a.MalID), MediaType: TypeAnime, Provider: "jikan", ProviderLabel: "Jikan / MyAnimeList",
		SourceID: strconv.Itoa(a.MalID), SourceURL: a.URL, Title: title,
		Creator: truncateRunes(strings.Join(creators, ", "), maxCreatorChars), Year: parseYear(a.Aired.From),
		Description: cleanHTMLText(a.Synopsis), CoverURL: upgradeArtwork(cover), Genres: cleanSearchGenres(genres),
		EpisodesTotal: a.Episodes,
	}
}

func (s *Service) searchJikan(query string) ([]SearchResult, error) {
	u, err := url.Parse(s.endpoints.AnimeSearch)
	if err != nil {
		return nil, errors.New("anime provider is not configured")
	}
	q := u.Query()
	q.Set("q", query)
	q.Set("limit", "12")
	q.Set("sfw", "true")
	u.RawQuery = q.Encode()
	var res jikanSearchResponse
	if err := s.getJSON(u.String(), &res); err != nil {
		return nil, err
	}
	out := make([]SearchResult, 0, len(res.Data))
	for _, a := range res.Data {
		if a.MalID <= 0 || (strings.TrimSpace(a.Title) == "" && strings.TrimSpace(a.TitleEnglish) == "") {
			continue
		}
		out = append(out, jikanToResult(a))
	}
	return out, nil
}

func (s *Service) lookupJikanAnime(id string) (SearchResult, error) {
	base := strings.TrimRight(s.endpoints.AnimeLookup, "/")
	rawURL := base + "/" + url.PathEscape(id) + "/full"
	var res jikanLookupResponse
	if err := s.getJSON(rawURL, &res); err != nil {
		return SearchResult{}, err
	}
	if res.Data.MalID <= 0 {
		return SearchResult{}, errors.New("anime not found at provider")
	}
	return jikanToResult(res.Data), nil
}

// --- Public online search & metadata refresh ---

// SearchOnline searches a metadata provider for a media type. Book and
// learning use Google Books, movie/documentary use iTunes, series use TVmaze
// and anime uses Jikan/MyAnimeList.
func (s *Service) SearchOnline(query, mediaType string) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []SearchResult{}, errors.New("enter a title to search for")
	}
	if len([]rune(query)) > 200 {
		return []SearchResult{}, errors.New("search query is too long")
	}
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	if mediaType == "" {
		mediaType = TypeBook
	}
	if !validMediaType(mediaType) {
		return []SearchResult{}, errors.New("media type must be book, movie, series, anime, documentary or learning")
	}
	switch mediaType {
	case TypeBook, TypeLearning:
		return s.searchGoogleBooks(query, mediaType)
	case TypeMovie, TypeDocumentary:
		return s.searchITunesMovies(query, mediaType)
	case TypeSeries:
		return s.searchTVMaze(query)
	case TypeAnime:
		return s.searchJikan(query)
	}
	return []SearchResult{}, nil
}

func providerLabel(provider string) string {
	switch provider {
	case "google_books":
		return "Google Books"
	case "itunes":
		return "iTunes"
	case "tvmaze":
		return "TVmaze"
	case "jikan":
		return "Jikan / MyAnimeList"
	default:
		return provider
	}
}

// RefreshEntryMetadata refetches online details for an entry created from a
// search result, keeping the user's status, progress, notes, rating and tags.
func (s *Service) RefreshEntryMetadata(id int64) (MediaEntry, error) {
	cur, err := s.getEntry(id)
	if err != nil {
		return MediaEntry{}, err
	}
	if strings.TrimSpace(cur.Source) == "" || strings.TrimSpace(cur.SourceID) == "" {
		return MediaEntry{}, errors.New("manual entries have no online source to refresh")
	}
	var res SearchResult
	switch cur.Source {
	case "google_books":
		res, err = s.lookupGoogleBook(cur.SourceID)
	case "itunes":
		res, err = s.lookupITunesMovie(cur.SourceID)
	case "tvmaze":
		res, err = s.lookupTVMazeShow(cur.SourceID)
	case "jikan":
		res, err = s.lookupJikanAnime(cur.SourceID)
	default:
		return MediaEntry{}, errors.New("this entry has an unsupported online source")
	}
	if err != nil {
		return MediaEntry{}, err
	}
	in := entryToInput(cur, cur.Status, cur.DropReason)
	if res.Title != "" {
		in.Title = res.Title
	}
	if res.Creator != "" {
		in.Creator = res.Creator
	}
	if res.Year > 0 {
		in.Year = res.Year
	}
	if res.Description != "" {
		in.Description = res.Description
	}
	if res.CoverURL != "" {
		in.CoverURL = res.CoverURL
	}
	if len(res.Genres) > 0 {
		in.Genres = res.Genres
	}
	if res.SourceURL != "" {
		in.SourceURL = res.SourceURL
	}
	if res.PagesTotal > 0 {
		in.PagesTotal = res.PagesTotal
		if in.PagesCurrent > in.PagesTotal {
			in.PagesCurrent = in.PagesTotal
		}
	}
	if res.SeasonsTotal > 0 {
		in.SeasonsTotal = res.SeasonsTotal
		if in.CurrentSeason > in.SeasonsTotal {
			in.CurrentSeason = in.SeasonsTotal
		}
	}
	if res.EpisodesTotal > 0 {
		in.EpisodesTotal = res.EpisodesTotal
		if in.CurrentEpisode > in.EpisodesTotal {
			in.CurrentEpisode = in.EpisodesTotal
		}
	}
	if res.DurationMinutes > 0 {
		in.DurationMinutes = res.DurationMinutes
	}
	updated, err := s.UpdateEntry(in)
	if err != nil {
		return MediaEntry{}, err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return MediaEntry{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.addEventTx(tx, id, "metadata", cur.Status, cur.Status,
		truncateRunes("Details refreshed from "+providerLabel(cur.Source), 400)); err != nil {
		return MediaEntry{}, err
	}
	if err := tx.Commit(); err != nil {
		return MediaEntry{}, err
	}
	return updated, nil
}
