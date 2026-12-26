package app

import (
	"context"
	"encoding/json"
	"testing"

	"persona/internal/ai"
	"persona/internal/modules/bookmarks"
)

func TestBookmarkToolsClearAndSearchIntegration(t *testing.T) {
	rt := newClearRuntime(t)
	reg := ai.NewRegistry()
	registerBookmarkTools(reg, rt.Bookmarks)

	for _, name := range []string{
		"bookmarks_list", "bookmarks_get", "bookmarks_search", "bookmarks_summary",
		"bookmarks_collections_list", "bookmarks_list_highlights",
	} {
		if tool, ok := reg.Get(name); !ok || tool.Kind != ai.KindRead {
			t.Fatalf("read tool %s missing or wrong kind: %+v", name, tool)
		}
	}
	createTool, ok := reg.Get("bookmarks_create")
	if !ok || createTool.Kind != ai.KindWrite || createTool.Undo == nil {
		t.Fatalf("bookmarks_create incomplete: %+v", createTool)
	}
	ctx := context.Background()
	res, err := createTool.Handler(ctx, rawArg(t, map[string]any{
		"url": "https://example.com/bookmark-tool", "title": "Tool Bookmark", "description": "Integration search token zephyrmark",
		"tags": []string{"ai"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	b, ok := res.(bookmarks.Bookmark)
	if !ok || b.ID <= 0 || b.Source != "ai" {
		t.Fatalf("create result = %#v", res)
	}

	// Search index and clear-data integration.
	hits, err := rt.SearchAll("zephyrmark", 10)
	if err != nil || len(hits) != 1 || hits[0].Module != "bookmarks" || hits[0].ID != b.ID {
		t.Fatalf("workspace search = %+v err=%v", hits, err)
	}
	if _, err := rt.ClearData([]string{"bookmarks"}); err != nil {
		t.Fatal(err)
	}
	if n := countTable(t, rt, "bookmarks"); n != 0 {
		t.Fatalf("bookmarks rows after clear = %d", n)
	}
	hits, err = rt.SearchAll("zephyrmark", 10)
	if err != nil || len(hits) != 0 {
		t.Fatalf("search after clear = %+v err=%v", hits, err)
	}

	// Undo of create deletes the bookmark.
	if _, err := createTool.Handler(ctx, rawArg(t, map[string]any{"url": "https://example.org/undo", "title": "Undo Me"})); err != nil {
		t.Fatal(err)
	}
	res, err = createTool.Handler(ctx, rawArg(t, map[string]any{"url": "https://example.org/undo-two", "title": "Undo Me Two"}))
	if err != nil {
		t.Fatal(err)
	}
	b2 := res.(bookmarks.Bookmark)
	after, err := json.Marshal(b2)
	if err != nil {
		t.Fatal(err)
	}
	if err := createTool.Undo(ctx, nil, after); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Bookmarks.GetBookmark(b2.ID); err == nil {
		t.Fatal("undo did not delete created bookmark")
	}

	colTool, ok := reg.Get("bookmarks_collections_create")
	if !ok {
		t.Fatal("collection create tool missing")
	}
	cres, err := colTool.Handler(ctx, rawArg(t, map[string]any{"name": "Reading", "color": "#0f7a7a"}))
	if err != nil {
		t.Fatal(err)
	}
	col := cres.(bookmarks.Collection)
	if col.ID <= 0 {
		t.Fatalf("collection = %+v", col)
	}
}
