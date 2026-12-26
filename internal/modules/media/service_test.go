package media_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"persona/internal/modules"
	"persona/internal/modules/media"
	"persona/internal/store"
)

func newEnv(t *testing.T) *media.Service {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "media.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	svc := media.NewService(st)
	reg := modules.NewRegistry(media.NewModule(svc))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	if err := reg.StartAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestLibraryCRUDProgressStatusHistoryFiltersAndSummary(t *testing.T) {
	svc := newEnv(t)

	book, err := svc.CreateEntry(media.MediaEntryInput{
		Title: "The Pragmatic Programmer", MediaType: media.TypeBook, Status: media.StatusStarted,
		Creator: "Andrew Hunt, David Thomas", Year: 1999, Description: "Craft book",
		Genres: []string{"Software Engineering", "software engineering", "Career"}, Tags: []string{"tech", "#must-read"},
		PagesTotal: 300, PagesCurrent: 50, Favorite: true, Rating: 4,
	})
	if err != nil {
		t.Fatal(err)
	}
	if book.ID <= 0 || book.ProgressPercent != 17 || book.StartedAt == "" || book.CompletedAt != "" || len(book.Tags) != 2 || len(book.Genres) != 2 {
		t.Fatalf("created book = %+v", book)
	}
	tagSet := map[string]bool{}
	for _, tag := range book.Tags {
		tagSet[tag] = true
	}
	if !tagSet["tech"] || !tagSet["must-read"] {
		t.Fatalf("tags = %+v", book.Tags)
	}

	upd := inputFrom(book, func(in *media.MediaEntryInput) {
		in.PagesCurrent = 120
	})
	book, err = svc.UpdateEntry(upd)
	if err != nil || book.ProgressPercent != 40 {
		t.Fatalf("progress update = %+v err=%v", book, err)
	}
	detail, err := svc.GetEntry(book.ID)
	if err != nil || len(detail.History) < 2 {
		t.Fatalf("history after progress = %+v err=%v", detail.History, err)
	}
	if detail.History[0].Kind != "progress" || !strings.Contains(detail.History[0].Message, "page 120 of 300") {
		t.Fatalf("progress event = %+v", detail.History[0])
	}

	book, err = svc.SetStatus(book.ID, media.StatusDropped, "too slow")
	if err != nil || book.DroppedAt == "" || book.CompletedAt != "" || book.DropReason != "too slow" {
		t.Fatalf("dropped = %+v err=%v", book, err)
	}
	detail, _ = svc.GetEntry(book.ID)
	if !strings.Contains(detail.History[0].Message, "Dropped after page 120 of 300") || !strings.Contains(detail.History[0].Message, "too slow") {
		t.Fatalf("drop event = %+v", detail.History[0])
	}

	book, err = svc.SetStatus(book.ID, media.StatusCompleted, "")
	if err != nil || book.CompletedAt == "" || book.DroppedAt != "" || book.DropReason != "" || book.PagesCurrent != 300 || book.ProgressPercent != 100 {
		t.Fatalf("completed = %+v err=%v", book, err)
	}

	series, err := svc.CreateEntry(media.MediaEntryInput{
		Title: "Arcane", MediaType: media.TypeSeries, Status: media.StatusStarted,
		Creator: "Netflix", Year: 2021, Genres: []string{"Animation", "Action"},
		SeasonsTotal: 2, EpisodesTotal: 20, CurrentSeason: 1, CurrentEpisode: 3, Tags: []string{"animation"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if series.ProgressPercent != 15 || series.StartedAt == "" {
		t.Fatalf("series progress = %+v", series)
	}
	series, err = svc.UpdateEntry(inputFrom(series, func(in *media.MediaEntryInput) {
		in.CurrentSeason = 2
		in.CurrentEpisode = 2
	}))
	if err != nil || series.ProgressPercent != 60 {
		t.Fatalf("series progress 2 = %+v err=%v", series, err)
	}
	series, err = svc.SetStatus(series.ID, media.StatusDropped, "lost interest")
	if err != nil || series.DroppedAt == "" {
		t.Fatalf("series dropped = %+v err=%v", series, err)
	}
	detail, _ = svc.GetEntry(series.ID)
	if !strings.Contains(detail.History[0].Message, "Dropped after S2 E2") || !strings.Contains(detail.History[0].Message, "lost interest") {
		t.Fatalf("series drop event = %+v", detail.History[0])
	}

	anime, err := svc.CreateEntry(media.MediaEntryInput{
		Title: "Frieren", MediaType: media.TypeAnime, Status: media.StatusWishlist,
		Creator: "Madhouse", Year: 2023, Favorite: true, Rating: 5, Source: "jikan", SourceID: "7",
		EpisodesTotal: 28, Genres: []string{"Adventure", "Fantasy"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateEntry(media.MediaEntryInput{Title: "Frieren duplicate", MediaType: media.TypeAnime, Source: "jikan", SourceID: "7"}); !errors.Is(err, media.ErrDuplicateEntry) {
		t.Fatalf("duplicate source error = %v", err)
	}
	if _, err := svc.CreateEntry(media.MediaEntryInput{Title: "", MediaType: media.TypeBook}); err == nil {
		t.Fatal("expected empty title error")
	}
	if _, err := svc.CreateEntry(media.MediaEntryInput{Title: "Bad year", MediaType: media.TypeBook, Year: 50}); err == nil {
		t.Fatal("expected bad year error")
	}
	if _, err := svc.SetRating(anime.ID, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetRating(anime.ID, 9); err == nil {
		t.Fatal("expected rating range error")
	}
	if _, err := svc.SetFavorite(anime.ID, false); err != nil {
		t.Fatal(err)
	}

	// Section/type/status/tag/search/sort filters.
	watch, err := svc.ListEntries(media.MediaFilter{Section: media.SectionWatch})
	if err != nil || len(watch) != 2 {
		t.Fatalf("watch list = %+v err=%v", watch, err)
	}
	wish, err := svc.ListEntries(media.MediaFilter{Section: media.SectionWatch, Status: media.StatusWishlist})
	if err != nil || len(wish) != 1 || wish[0].ID != anime.ID {
		t.Fatalf("wishlist watch = %+v err=%v", wish, err)
	}
	tagged, err := svc.ListEntries(media.MediaFilter{Tag: "TECH"})
	if err != nil || len(tagged) != 1 || tagged[0].ID != book.ID {
		t.Fatalf("tag filter = %+v err=%v", tagged, err)
	}
	searched, err := svc.ListEntries(media.MediaFilter{Search: "netflix"})
	if err != nil || len(searched) != 1 || searched[0].ID != series.ID {
		t.Fatalf("creator search = %+v err=%v", searched, err)
	}
	byTitle, _ := svc.ListEntries(media.MediaFilter{Sort: "title"})
	if len(byTitle) != 3 || byTitle[0].Title != "Arcane" {
		t.Fatalf("sort title = %+v", byTitle)
	}

	summary, err := svc.Summary()
	if err != nil {
		t.Fatal(err)
	}
	if summary.Total != 3 || summary.Completed != 1 || summary.Dropped != 1 || summary.Wishlist != 1 ||
		summary.Started != 0 || summary.PagesRead != 300 || summary.Favorites != 1 || summary.CompletedThisYear != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	if len(summary.ByType) != 3 {
		t.Fatalf("summary by type = %+v", summary.ByType)
	}

	// Moving back to wishlist clears lifecycle timestamps.
	book, err = svc.SetStatus(book.ID, media.StatusWishlist, "")
	if err != nil || book.StartedAt != "" || book.CompletedAt != "" || book.DroppedAt != "" {
		t.Fatalf("reset to wishlist = %+v err=%v", book, err)
	}
	if err := svc.DeleteEntry(series.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetEntry(series.ID); err == nil {
		t.Fatal("deleted entry still exists")
	}
}

func inputFrom(e media.MediaEntry, mutate func(*media.MediaEntryInput)) media.MediaEntryInput {
	in := media.MediaEntryInput{
		ID: e.ID, Title: e.Title, MediaType: e.MediaType, Status: e.Status, Creator: e.Creator, Year: e.Year,
		Description: e.Description, CoverURL: e.CoverURL, Genres: append([]string(nil), e.Genres...),
		Rating: e.Rating, Favorite: e.Favorite, Tags: append([]string(nil), e.Tags...), NotesMD: e.NotesMD,
		PagesTotal: e.PagesTotal, PagesCurrent: e.PagesCurrent, SeasonsTotal: e.SeasonsTotal,
		EpisodesTotal: e.EpisodesTotal, CurrentSeason: e.CurrentSeason, CurrentEpisode: e.CurrentEpisode,
		DurationMinutes: e.DurationMinutes, DropReason: e.DropReason, Source: e.Source, SourceID: e.SourceID, SourceURL: e.SourceURL,
	}
	if mutate != nil {
		mutate(&in)
	}
	return in
}

func TestOnlineSearchAndRefreshWithMockProviders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/books":
			if r.URL.Query().Get("q") == "fail" {
				http.Error(w, "boom", http.StatusInternalServerError)
				return
			}
			fmt.Fprint(w, `{"items":[{"id":"b1","volumeInfo":{"title":"Dune","authors":["Frank Herbert"],"publishedDate":"1965-08-01","description":"<p>Desert planet <b>epic</b></p>","pageCount":412,"categories":["Science Fiction","Adventure"],"imageLinks":{"thumbnail":"http://books.google.com/cover.jpg"},"canonicalVolumeLink":"https://books.google.com/books?id=b1"}}]}`)
		case "/books/b1":
			fmt.Fprint(w, `{"id":"b1","volumeInfo":{"title":"Dune","authors":["Frank Herbert"],"publishedDate":"1965-08-01","description":"Updated description","pageCount":412,"categories":["Science Fiction"],"imageLinks":{"thumbnail":"https://books.google.com/cover2.jpg"}}}`)
		case "/movies":
			fmt.Fprint(w, `{"results":[{"trackId":10,"trackName":"Inception","artistName":"Warner Bros.","releaseDate":"2010-07-16T07:00:00Z","primaryGenreName":"Sci-Fi & Fantasy","artworkUrl100":"https://example.com/art/100x100bb.jpg","longDescription":"Dream heist","trackTimeMillis":8880000,"trackViewUrl":"https://itunes.apple.com/movie/10"},{"trackId":11,"trackName":"Planet Earth","artistName":"BBC","releaseDate":"2006-03-05T08:00:00Z","primaryGenreName":"Documentary","artworkUrl100":"https://example.com/art/100x100bb.jpg","shortDescription":"Nature documentary","trackTimeMillis":3000000,"trackViewUrl":"https://itunes.apple.com/movie/11"}]}`)
		case "/movies/lookup":
			if r.URL.Query().Get("id") != "10" {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, `{"results":[{"trackId":10,"trackName":"Inception","artistName":"Warner Bros.","releaseDate":"2010-07-16T07:00:00Z","primaryGenreName":"Sci-Fi & Fantasy","artworkUrl100":"https://example.com/art/100x100bb.jpg","longDescription":"Updated dream heist","trackTimeMillis":8880000,"trackViewUrl":"https://itunes.apple.com/movie/10"}]}`)
		case "/shows":
			fmt.Fprint(w, `[{"score":0.9,"show":{"id":42,"url":"https://www.tvmaze.com/shows/42","name":"Severance","genres":["Drama","Science-Fiction"],"premiered":"2022-02-18","summary":"<p>Work-life <b>balance</b></p>","image":{"medium":"https://example.com/medium.jpg","original":"https://example.com/original.jpg"},"network":{"name":"Apple TV+"}}}]`)
		case "/shows/42":
			fmt.Fprint(w, `{"id":42,"url":"https://www.tvmaze.com/shows/42","name":"Severance","genres":["Drama"],"premiered":"2022-02-18","summary":"<p>Updated summary</p>","image":{"original":"https://example.com/original2.jpg"},"network":{"name":"Apple TV+"},"_embedded":{"seasons":[{"id":1,"number":1,"episodeOrder":9},{"id":2,"number":2,"episodeOrder":10}],"episodes":[{"season":1,"number":1},{"season":1,"number":2},{"season":2,"number":1}]}}`)
		case "/anime":
			fmt.Fprint(w, `{"data":[{"mal_id":7,"url":"https://myanimelist.net/anime/7","title":"Frieren","title_english":"Frieren: Beyond Journey's End","synopsis":"Elf mage journey","episodes":28,"aired":{"from":"2023-09-29T00:00:00+00:00"},"genres":[{"name":"Adventure"},{"name":"Fantasy"}],"studios":[{"name":"Madhouse"}],"themes":[{"name":"Magic"}],"images":{"jpg":{"image_url":"https://example.com/jpg.jpg","large_image_url":"https://example.com/jpg-large.jpg"},"webp":{"image_url":"https://example.com/webp.webp","large_image_url":"https://example.com/webp-large.webp"}}}]}`)
		case "/anime/7/full":
			fmt.Fprint(w, `{"data":{"mal_id":7,"url":"https://myanimelist.net/anime/7","title":"Frieren","title_english":"Frieren: Beyond Journey's End","synopsis":"Updated elf mage journey","episodes":28,"aired":{"from":"2023-09-29T00:00:00+00:00"},"genres":[{"name":"Adventure"},{"name":"Fantasy"}],"studios":[{"name":"Madhouse"}],"themes":[{"name":"Magic"}],"images":{"jpg":{"large_image_url":"https://example.com/jpg-large2.jpg"},"webp":{"large_image_url":"https://example.com/webp-large2.webp"}}}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := newEnv(t)
	svc.SetProviderEndpoints(media.ProviderEndpoints{
		BooksSearch: server.URL + "/books", BooksLookup: server.URL + "/books",
		MoviesSearch: server.URL + "/movies", MoviesLookup: server.URL + "/movies/lookup",
		SeriesSearch: server.URL + "/shows", SeriesLookup: server.URL + "/shows",
		AnimeSearch: server.URL + "/anime", AnimeLookup: server.URL + "/anime",
	})

	books, err := svc.SearchOnline("dune", media.TypeBook)
	if err != nil || len(books) != 1 || books[0].Title != "Dune" || books[0].Creator != "Frank Herbert" ||
		books[0].Year != 1965 || books[0].PagesTotal != 412 || books[0].Provider != "google_books" ||
		!strings.HasPrefix(books[0].CoverURL, "https://") || strings.Contains(books[0].Description, "<") {
		t.Fatalf("book search = %+v err=%v", books, err)
	}
	learning, err := svc.SearchOnline("dune", media.TypeLearning)
	if err != nil || len(learning) != 1 || learning[0].MediaType != media.TypeLearning {
		t.Fatalf("learning search = %+v err=%v", learning, err)
	}
	movies, err := svc.SearchOnline("inception", media.TypeMovie)
	if err != nil || len(movies) != 2 || movies[0].Provider != "itunes" || movies[0].DurationMinutes != 148 ||
		!strings.Contains(movies[0].CoverURL, "600x600bb") {
		t.Fatalf("movie search = %+v err=%v", movies, err)
	}
	docs, err := svc.SearchOnline("earth", media.TypeDocumentary)
	if err != nil || len(docs) != 1 || docs[0].SourceID != "11" || docs[0].MediaType != media.TypeDocumentary || docs[0].Description != "Nature documentary" {
		t.Fatalf("documentary search = %+v err=%v", docs, err)
	}
	series, err := svc.SearchOnline("severance", media.TypeSeries)
	if err != nil || len(series) != 1 || series[0].Title != "Severance" || series[0].Creator != "Apple TV+" ||
		series[0].Year != 2022 || series[0].Description != "Work-life balance" || series[0].CoverURL != "https://example.com/original.jpg" {
		t.Fatalf("series search = %+v err=%v", series, err)
	}
	anime, err := svc.SearchOnline("frieren", media.TypeAnime)
	if err != nil || len(anime) != 1 || anime[0].Title != "Frieren" || anime[0].Creator != "Madhouse" ||
		anime[0].EpisodesTotal != 28 || anime[0].Provider != "jikan" || len(anime[0].Genres) != 3 {
		t.Fatalf("anime search = %+v err=%v", anime, err)
	}
	if _, err := svc.SearchOnline("fail", media.TypeBook); err == nil {
		t.Fatal("expected provider error")
	}

	created, err := svc.CreateEntry(media.MediaEntryInput{
		Title: anime[0].Title, MediaType: media.TypeAnime, Status: media.StatusStarted, Creator: anime[0].Creator,
		Year: anime[0].Year, Description: anime[0].Description, CoverURL: anime[0].CoverURL, Genres: anime[0].Genres,
		EpisodesTotal: anime[0].EpisodesTotal, CurrentEpisode: 3, NotesMD: "My thoughts", Tags: []string{"anime"},
		Source: anime[0].Provider, SourceID: anime[0].SourceID, SourceURL: anime[0].SourceURL,
	})
	if err != nil {
		t.Fatal(err)
	}
	refreshed, err := svc.RefreshEntryMetadata(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.Description != "Updated elf mage journey" || refreshed.CoverURL != "https://example.com/webp-large2.webp" ||
		refreshed.Status != media.StatusStarted || refreshed.CurrentEpisode != 3 || refreshed.NotesMD != "My thoughts" || len(refreshed.Tags) != 1 {
		t.Fatalf("refreshed entry = %+v", refreshed)
	}
	detail, _ := svc.GetEntry(created.ID)
	if len(detail.History) < 2 || detail.History[0].Kind != "metadata" {
		t.Fatalf("refresh history = %+v", detail.History)
	}
	if _, err := svc.RefreshEntryMetadata(99); err == nil {
		t.Fatal("expected missing entry error")
	}
}
