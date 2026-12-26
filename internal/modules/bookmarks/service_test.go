package bookmarks_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"persona/internal/modules"
	"persona/internal/modules/bookmarks"
	"persona/internal/store"
)

func newEnv(t *testing.T) (*bookmarks.Service, *store.Store, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(dir, "data")
	svc := bookmarks.NewService(st, dataDir)
	reg := modules.NewRegistry(bookmarks.NewModule(svc))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	if err := reg.StartAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	return svc, st, dataDir
}

func TestBookmarkCRUDCollectionsTagsDuplicatesAndFilters(t *testing.T) {
	svc, _, _ := newEnv(t)

	col, err := svc.CreateCollection(bookmarks.CollectionInput{Name: "Reading", Description: "Read later", Color: "#0f7a7a", Icon: "book-open"})
	if err != nil {
		t.Fatal(err)
	}
	if col.ID <= 0 || col.BookmarkCount != 0 {
		t.Fatalf("collection = %+v", col)
	}
	if _, err := svc.CreateCollection(bookmarks.CollectionInput{Name: "reading"}); err == nil {
		t.Fatal("expected duplicate collection name error")
	}

	b, err := svc.CreateBookmark(bookmarks.BookmarkInput{
		URL: "https://www.Example.com/Path/?utm_source=x&b=2&a=1#frag", Title: "Example guide",
		Description: "Useful article", NotesMD: "My notes", CollectionID: col.ID, Favorite: true, Status: "reading",
		Tags: []string{"Tech", "#tech", "News"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if b.Domain != "example.com" || b.CanonicalURL != "https://example.com/Path?a=1&b=2" {
		t.Fatalf("canonical/domain = %q / %q", b.CanonicalURL, b.Domain)
	}
	if !b.Favorite || b.Status != "reading" || b.CollectionID != col.ID || len(b.Tags) != 2 {
		t.Fatalf("bookmark = %+v", b)
	}
	if b.ContentType != "article" {
		t.Fatalf("content type = %q", b.ContentType)
	}
	// Tracking parameters and fragments are ignored for duplicate detection.
	if _, err := svc.CreateBookmark(bookmarks.BookmarkInput{URL: "https://example.com/Path?b=2&a=1&utm_campaign=z"}); !errors.Is(err, bookmarks.ErrDuplicate) {
		t.Fatalf("duplicate error = %v", err)
	}
	if _, err := svc.CreateBookmark(bookmarks.BookmarkInput{URL: "javascript:alert(1)"}); err == nil {
		t.Fatal("expected invalid scheme error")
	}
	if _, err := svc.CreateBookmark(bookmarks.BookmarkInput{URL: "example.org"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateBookmark(bookmarks.BookmarkInput{URL: "not a url"}); err == nil {
		t.Fatal("expected malformed URL error")
	}

	detail, err := svc.GetBookmark(b.ID)
	if err != nil || detail.Title != "Example guide" || len(detail.Highlights) != 0 {
		t.Fatalf("detail = %+v err=%v", detail, err)
	}

	upd, err := svc.UpdateBookmark(bookmarks.BookmarkInput{
		ID: b.ID, URL: b.URL, Title: "Updated guide", Description: "Updated", NotesMD: "More notes",
		CollectionID: col.ID, Favorite: false, Status: "read", Tags: []string{"Tech"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if upd.Title != "Updated guide" || upd.Status != "read" || len(upd.Tags) != 1 { // Tags reconciled by shared tags helper.
		t.Fatalf("updated = %+v", upd)
	}

	list, err := svc.ListBookmarks(bookmarks.BookmarkFilter{View: "read"})
	if err != nil || len(list) != 1 || list[0].ID != b.ID {
		t.Fatalf("read filter = %+v err=%v", list, err)
	}
	list, _ = svc.ListBookmarks(bookmarks.BookmarkFilter{CollectionID: col.ID})
	if len(list) != 1 {
		t.Fatalf("collection filter = %+v", list)
	}
	list, _ = svc.ListBookmarks(bookmarks.BookmarkFilter{Tag: "tech"})
	if len(list) != 1 {
		t.Fatalf("tag filter = %+v", list)
	}
	list, _ = svc.ListBookmarks(bookmarks.BookmarkFilter{Search: "useful", View: "all"})
	if len(list) != 0 { // description was replaced with "Updated"
		t.Fatalf("stale description search = %+v", list)
	}
	list, _ = svc.ListBookmarks(bookmarks.BookmarkFilter{Search: "More notes", View: "all"})
	if len(list) != 1 {
		t.Fatalf("notes search = %+v", list)
	}
	list, _ = svc.ListBookmarks(bookmarks.BookmarkFilter{Sort: "title"})
	if len(list) != 2 || list[0].Domain == "" {
		t.Fatalf("sort title = %+v", list)
	}

	if err := svc.DeleteCollection(col.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := svc.GetBookmark(b.ID)
	if got.CollectionID != 0 {
		t.Fatalf("collection not cleared: %+v", got)
	}
	if err := svc.DeleteBookmark(b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetBookmark(b.ID); err == nil {
		t.Fatal("deleted bookmark still exists")
	}
}

func TestNestedCollectionsHierarchyFiltersAndDelete(t *testing.T) {
	svc, _, _ := newEnv(t)
	root, err := svc.CreateCollection(bookmarks.CollectionInput{Name: "Reading", Color: "#0f7a7a"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := svc.CreateCollection(bookmarks.CollectionInput{Name: "AI", ParentID: root.ID, Color: "#4f46e5"})
	if err != nil {
		t.Fatal(err)
	}
	grand, err := svc.CreateCollection(bookmarks.CollectionInput{Name: "Papers", ParentID: child.ID, Icon: "book-open"})
	if err != nil {
		t.Fatal(err)
	}
	if root.ParentID != 0 || child.ParentID != root.ID || grand.ParentID != child.ID {
		t.Fatalf("parents = root:%d child:%d grand:%d", root.ParentID, child.ParentID, grand.ParentID)
	}
	// Same name is allowed under a different parent, but not among siblings.
	otherAI, err := svc.CreateCollection(bookmarks.CollectionInput{Name: "AI"})
	if err != nil {
		t.Fatalf("same name under different parent should work: %v", err)
	}
	if _, err := svc.CreateCollection(bookmarks.CollectionInput{Name: "ai", ParentID: root.ID}); err == nil {
		t.Fatal("expected duplicate sibling name error")
	}
	if _, err := svc.CreateCollection(bookmarks.CollectionInput{Name: "Bad", ParentID: 99999}); err == nil {
		t.Fatal("expected missing parent error")
	}
	if _, err := svc.UpdateCollection(bookmarks.CollectionInput{ID: root.ID, Name: "Reading", ParentID: root.ID}); err == nil {
		t.Fatal("expected self-parent error")
	}
	if _, err := svc.UpdateCollection(bookmarks.CollectionInput{ID: root.ID, Name: "Reading", ParentID: child.ID}); err == nil {
		t.Fatal("expected cycle error")
	}

	b1, err := svc.CreateBookmark(bookmarks.BookmarkInput{URL: "https://example.com/root", CollectionID: root.ID})
	if err != nil {
		t.Fatal(err)
	}
	b2, err := svc.CreateBookmark(bookmarks.BookmarkInput{URL: "https://example.com/child", CollectionID: child.ID})
	if err != nil {
		t.Fatal(err)
	}
	b3, err := svc.CreateBookmark(bookmarks.BookmarkInput{URL: "https://example.com/grand", CollectionID: grand.ID})
	if err != nil {
		t.Fatal(err)
	}
	cols, err := svc.ListCollections()
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]bookmarks.Collection{}
	for _, c := range cols {
		byID[c.ID] = c
	}
	if byID[root.ID].BookmarkCount != 1 || byID[root.ID].TotalBookmarkCount != 3 {
		t.Fatalf("root counts = %+v", byID[root.ID])
	}
	if byID[child.ID].BookmarkCount != 1 || byID[child.ID].TotalBookmarkCount != 2 {
		t.Fatalf("child counts = %+v", byID[child.ID])
	}
	if byID[grand.ID].TotalBookmarkCount != 1 {
		t.Fatalf("grand counts = %+v", byID[grand.ID])
	}

	direct, err := svc.ListBookmarks(bookmarks.BookmarkFilter{CollectionID: root.ID})
	if err != nil || len(direct) != 1 || direct[0].ID != b1.ID {
		t.Fatalf("direct filter = %+v err=%v", direct, err)
	}
	recursive, err := svc.ListBookmarks(bookmarks.BookmarkFilter{CollectionID: root.ID, IncludeSubcollections: true})
	if err != nil || len(recursive) != 3 {
		t.Fatalf("recursive filter = %+v err=%v", recursive, err)
	}

	// Moving a subcollection to another parent keeps counts accurate.
	moved, err := svc.UpdateCollection(bookmarks.CollectionInput{ID: grand.ID, Name: "Papers", ParentID: otherAI.ID, Icon: "book-open"})
	if err != nil || moved.ParentID != otherAI.ID {
		t.Fatalf("move = %+v err=%v", moved, err)
	}
	cols, _ = svc.ListCollections()
	byID = map[int64]bookmarks.Collection{}
	for _, c := range cols {
		byID[c.ID] = c
	}
	if byID[root.ID].TotalBookmarkCount != 2 || byID[child.ID].TotalBookmarkCount != 1 || byID[otherAI.ID].TotalBookmarkCount != 1 {
		t.Fatalf("counts after move root=%+v child=%+v other=%+v", byID[root.ID], byID[child.ID], byID[otherAI.ID])
	}

	// Deleting a parent removes its nested subtree but leaves bookmarks saved
	// and unfiled.
	if err := svc.DeleteCollection(root.ID); err != nil {
		t.Fatal(err)
	}
	cols, _ = svc.ListCollections()
	if len(cols) != 2 {
		t.Fatalf("collections after subtree delete = %+v", cols)
	}
	for _, c := range cols {
		if c.ID == root.ID || c.ID == child.ID {
			t.Fatalf("subtree collection still exists: %+v", c)
		}
	}
	for _, b := range []bookmarks.Bookmark{b1, b2} {
		got, err := svc.GetBookmark(b.ID)
		if err != nil || got.CollectionID != 0 {
			t.Fatalf("bookmark %d after delete = %+v err=%v", b.ID, got, err)
		}
	}
	movedBookmark, err := svc.GetBookmark(b3.ID)
	if err != nil || movedBookmark.CollectionID != grand.ID {
		t.Fatalf("moved bookmark after delete = %+v err=%v", movedBookmark, err)
	}
}

func TestHighlightsOpenTrackingBulkAndSummary(t *testing.T) {
	svc, _, _ := newEnv(t)
	col, err := svc.CreateCollection(bookmarks.CollectionInput{Name: "Work", Color: "#2856b8"})
	if err != nil {
		t.Fatal(err)
	}
	ids := []int64{}
	for i, url := range []string{"https://github.com/acme/app", "https://youtube.com/watch?v=abc123", "https://example.net/story"} {
		b, err := svc.CreateBookmark(bookmarks.BookmarkInput{URL: url, Title: fmt.Sprintf("Item %d", i+1), Status: "unread"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, b.ID)
	}
	if _, err := svc.GetBookmark(ids[0]); err != nil {
		t.Fatal(err)
	}

	h, err := svc.AddHighlight(bookmarks.HighlightInput{BookmarkID: ids[0], Quote: "Important quote", Note: "Think about this", Color: "#fbe7ef"})
	if err != nil {
		t.Fatal(err)
	}
	if h.ID <= 0 || h.Color != "#fbe7ef" {
		t.Fatalf("highlight = %+v", h)
	}
	h, err = svc.UpdateHighlight(bookmarks.HighlightInput{ID: h.ID, BookmarkID: ids[0], Quote: "Edited quote", Note: "Updated note", Color: "#fbf0dc"})
	if err != nil || h.Quote != "Edited quote" {
		t.Fatalf("update highlight = %+v err=%v", h, err)
	}
	if _, err := svc.AddHighlight(bookmarks.HighlightInput{BookmarkID: 99999, Quote: "x"}); err == nil {
		t.Fatal("expected missing bookmark highlight error")
	}

	opened, err := svc.RecordOpen(ids[0])
	if err != nil || opened.Status != "reading" || opened.OpenedCount != 1 || opened.LastOpenedAt == "" || opened.HighlightCount != 1 {
		t.Fatalf("opened = %+v err=%v", opened, err)
	}
	if _, err := svc.SetFavorite(ids[0], true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetStatus(ids[1], "archived"); err != nil {
		t.Fatal(err)
	}

	summary, err := svc.Summary()
	if err != nil {
		t.Fatal(err)
	}
	if summary.Total != 3 || summary.Reading != 1 || summary.Archived != 1 || summary.Favorites != 1 || summary.Highlights != 1 || summary.Collections != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	if len(summary.Domains) < 2 || len(summary.ContentTypes) == 0 {
		t.Fatalf("summary facets = %+v", summary)
	}
	if len(summary.Tags) != 0 {
		t.Fatalf("unexpected tags: %+v", summary.Tags)
	}

	bul, err := svc.BulkUpdateBookmarks(bookmarks.BulkInput{IDs: ids, Action: "favorite"})
	if err != nil || bul.Updated != 3 {
		t.Fatalf("bulk favorite = %+v err=%v", bul, err)
	}
	bul, err = svc.BulkUpdateBookmarks(bookmarks.BulkInput{IDs: ids[:2], Action: "unarchive"})
	if err != nil || bul.Updated != 2 {
		t.Fatalf("bulk unarchive = %+v err=%v", bul, err)
	}
	bul, err = svc.BulkUpdateBookmarks(bookmarks.BulkInput{IDs: ids[:2], Action: "collection", CollectionID: col.ID})
	if err != nil || bul.Updated != 2 {
		t.Fatalf("bulk collection = %+v err=%v", bul, err)
	}
	bul, err = svc.BulkUpdateBookmarks(bookmarks.BulkInput{IDs: ids[:1], Action: "add_tag", Tag: "reading"})
	if err != nil || bul.Updated != 1 {
		t.Fatalf("bulk add tag = %+v err=%v", bul, err)
	}
	tagged, _ := svc.GetBookmark(ids[0])
	if len(tagged.Tags) != 1 || tagged.Tags[0] != "reading" {
		t.Fatalf("bulk tag result = %+v", tagged.Tags)
	}
	bul, err = svc.BulkUpdateBookmarks(bookmarks.BulkInput{IDs: ids[:1], Action: "remove_tag", Tag: "READING"})
	if err != nil || bul.Updated != 1 {
		t.Fatalf("bulk remove tag = %+v err=%v", bul, err)
	}
	bul, err = svc.BulkUpdateBookmarks(bookmarks.BulkInput{IDs: ids[:1], Action: "delete"})
	if err != nil || bul.Deleted != 1 {
		t.Fatalf("bulk delete = %+v err=%v", bul, err)
	}
	if _, err := svc.GetBookmark(ids[0]); err == nil {
		t.Fatal("bulk deleted bookmark still present")
	}
	// Deleting a bookmark cascades its highlights.
	if err := svc.DeleteHighlight(h.ID); err == nil {
		t.Fatal("expected highlight to be removed with its bookmark")
	}
	h2, err := svc.AddHighlight(bookmarks.HighlightInput{BookmarkID: ids[1], Quote: "Another quote"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteHighlight(h2.ID); err != nil {
		t.Fatal(err)
	}
}

func TestMetadataFetchLinkChecksAndSSRFGuard(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><html><head>
			<meta property="og:title" content="Open Graph Title">
			<meta name='description' content='A useful description'>
			<meta property="og:site_name" content="Demo Site">
			<meta name="author" content="Ada">
			<meta property="og:image" content="/hero.png">
			<meta property="og:type" content="article">
			<link rel="canonical" href="/page">
			<link rel="icon" href="/favicon.png">
			<title>Fallback Title</title>
		</head><body><nav>Ignore me</nav><article><h1>Heading</h1><p>Alpha beta gamma delta. `+strings.Repeat("word ", 230)+`</p></article></body></html>`)
	})
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/page", http.StatusFound)
	})
	mux.HandleFunc("/missing", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	mux.HandleFunc("/forbidden", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusForbidden)
	})

	svc, _, _ := newEnv(t)

	// SSRF guard blocks private/loopback addresses by default.
	if _, err := svc.PreviewMetadata(server.URL + "/page"); err == nil || !strings.Contains(strings.ToLower(err.Error()), "blocked") {
		t.Fatalf("expected private host block, got %v", err)
	}
	svc.SetAllowPrivateHosts(true)

	preview, err := svc.PreviewMetadata(server.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	if preview.Title != "Open Graph Title" || preview.Description != "A useful description" || preview.SiteName != "Demo Site" ||
		preview.Author != "Ada" || !strings.HasSuffix(preview.ImageURL, "/hero.png") || !strings.HasSuffix(preview.FaviconURL, "/favicon.png") {
		t.Fatalf("preview = %+v", preview)
	}
	if preview.LinkStatus != "ok" || preview.LinkStatusCode != 200 || preview.WordCount < 200 || preview.ReadingTimeMin < 1 {
		t.Fatalf("preview link/read = %+v", preview)
	}
	if !strings.Contains(preview.ContentText, "Alpha beta gamma") || strings.Contains(preview.ContentText, "Ignore me") {
		t.Fatalf("content text = %q", preview.ContentText)
	}

	b, err := svc.CreateBookmark(bookmarks.BookmarkInput{URL: server.URL + "/page"})
	if err != nil {
		t.Fatal(err)
	}
	if b.MetadataStatus != "pending" {
		t.Fatalf("new bookmark metadata status = %q", b.MetadataStatus)
	}
	refreshed, err := svc.RefreshMetadata(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.Title != "Open Graph Title" || refreshed.MetadataStatus != "ok" || refreshed.LinkStatus != "ok" ||
		refreshed.WordCount < 200 || refreshed.ReadingTimeMin < 1 || refreshed.FetchedAt == "" {
		t.Fatalf("refreshed = %+v", refreshed)
	}
	detail, _ := svc.GetBookmark(b.ID)
	if !strings.Contains(detail.ContentText, "Alpha beta gamma") {
		t.Fatalf("saved content text missing: %q", detail.ContentText)
	}

	broken, _ := svc.CreateBookmark(bookmarks.BookmarkInput{URL: server.URL + "/missing"})
	brokenRefresh, err := svc.RefreshMetadata(broken.ID)
	if err != nil {
		t.Fatal(err)
	}
	if brokenRefresh.MetadataStatus != "error" || brokenRefresh.LinkStatus != "broken" || brokenRefresh.MetadataError == "" {
		t.Fatalf("broken metadata = %+v", brokenRefresh)
	}
	blocked, _ := svc.CreateBookmark(bookmarks.BookmarkInput{URL: server.URL + "/forbidden"})
	blockedBookmark, err := svc.CheckBookmarkLink(blocked.ID)
	if err != nil {
		t.Fatal(err)
	}
	if blockedBookmark.LinkStatus != "blocked" || blockedBookmark.LinkStatusCode != 403 || blockedBookmark.LinkCheckedAt == "" {
		t.Fatalf("blocked link = %+v", blockedBookmark)
	}
	redirect, _ := svc.CreateBookmark(bookmarks.BookmarkInput{URL: server.URL + "/redirect"})
	redirectBookmark, err := svc.CheckBookmarkLink(redirect.ID)
	if err != nil {
		t.Fatal(err)
	}
	if redirectBookmark.LinkStatus != "redirect" || !strings.HasSuffix(redirectBookmark.LinkFinalURL, "/page") {
		t.Fatalf("redirect link = %+v", redirectBookmark)
	}

	all, err := svc.CheckBookmarks(nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if all.Checked != 4 || all.Broken < 1 || all.Blocked != 1 || all.Redirect < 1 || all.Ok < 1 || len(all.Bookmarks) != 4 {
		t.Fatalf("check all = %+v", all)
	}
}

func TestImportExportRoundTrip(t *testing.T) {
	svc, _, _ := newEnv(t)
	htmlContent := `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<DL><p>
<DT><H3>Reading List</H3>
<DL><p>
<DT><A HREF="https://example.com/alpha" ADD_DATE="1700000000" TAGS="tech,news">Alpha</A>
<DD>Alpha description
<DT><A HREF="https://example.com/beta">Beta</A>
</DL><p>
<DT><A HREF="https://example.com/alpha?utm_source=test">Duplicate alpha</A>
<DT><A HREF="javascript:alert(1)">Bad</A>
</DL><p>`
	res, err := svc.ImportBookmarks("html", htmlContent, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 2 || res.Duplicates != 1 || res.Skipped != 1 || res.CollectionsCreated != 1 {
		t.Fatalf("html import = %+v", res)
	}
	cols, _ := svc.ListCollections()
	if len(cols) != 1 || cols[0].Name != "Reading List" || cols[0].BookmarkCount != 2 {
		t.Fatalf("collections = %+v", cols)
	}
	list, _ := svc.ListBookmarks(bookmarks.BookmarkFilter{Tag: "tech"})
	if len(list) != 1 || list[0].Title != "Alpha" || len(list[0].Tags) != 2 {
		t.Fatalf("imported tag search = %+v", list)
	}

	urls, err := svc.ImportBookmarks("urls", "https://example.org/one | One\nhttps://example.org/two\nhttps://example.com/alpha\n", 0)
	if err != nil {
		t.Fatal(err)
	}
	if urls.Imported != 2 || urls.Duplicates != 1 {
		t.Fatalf("url import = %+v", urls)
	}

	// JSON archive including a highlight; export and restore into a fresh DB.
	jsonContent := `{"collections":[{"name":"Archive","color":"#6d3fc0"}],"bookmarks":[
		{"url":"https://example.net/json","title":"JSON item","description":"Saved in JSON","collection":"Archive","tags":["json"],"favorite":true,"status":"reading",
		 "highlights":[{"quote":"A saved quote","note":"Annotation","color":"#fbe7ef"}]}
	]}`
	jres, err := svc.ImportBookmarks("json", jsonContent, 0)
	if err != nil || jres.Imported != 1 || jres.HighlightsImported != 1 {
		t.Fatalf("json import = %+v err=%v", jres, err)
	}

	exportRes, err := svc.ExportBookmarks("html")
	if err != nil {
		t.Fatal(err)
	}
	if exportRes.Count != 5 || !strings.HasSuffix(exportRes.FileName, ".html") {
		t.Fatalf("html export = %+v", exportRes)
	}
	exportedHTML, err := os.ReadFile(exportRes.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(exportedHTML), "<!DOCTYPE NETSCAPE-Bookmark-file-1>") ||
		!strings.Contains(string(exportedHTML), "<H3>Reading List</H3>") ||
		!strings.Contains(string(exportedHTML), "HREF=\"https://example.net/json\"") {
		t.Fatalf("exported html = %s", string(exportedHTML))
	}

	jsonExport, err := svc.ExportBookmarks("json")
	if err != nil {
		t.Fatal(err)
	}
	jsonData, err := os.ReadFile(jsonExport.Path)
	if err != nil {
		t.Fatal(err)
	}
	if jsonExport.Count != 5 || !strings.Contains(string(jsonData), "A saved quote") || !strings.Contains(string(jsonData), "Archive") {
		t.Fatalf("exported json = %s", string(jsonData))
	}
	svc2, _, _ := newEnv(t)
	restored, err := svc2.ImportBookmarks("json", string(jsonData), 0)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Imported != 5 || restored.HighlightsImported != 1 || restored.CollectionsCreated < 2 {
		t.Fatalf("restored = %+v", restored)
	}
	restoredCols, _ := svc2.ListCollections()
	if len(restoredCols) < 2 {
		t.Fatalf("restored collections = %+v", restoredCols)
	}
	restoredList, _ := svc2.ListBookmarks(bookmarks.BookmarkFilter{View: "highlights"})
	if len(restoredList) != 1 || restoredList[0].HighlightCount != 1 {
		t.Fatalf("restored highlights = %+v", restoredList)
	}
}
