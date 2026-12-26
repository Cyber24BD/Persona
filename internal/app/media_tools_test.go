package app

import (
	"context"
	"encoding/json"
	"testing"

	"persona/internal/ai"
	"persona/internal/modules/media"
)

func TestMediaToolsUndoSearchAndClearIntegration(t *testing.T) {
	rt := newClearRuntime(t)
	reg := ai.NewRegistry()
	registerMediaTools(reg, rt.Media)

	for _, name := range []string{"media_list", "media_get", "media_search", "media_search_online", "media_summary"} {
		if tool, ok := reg.Get(name); !ok || tool.Kind != ai.KindRead {
			t.Fatalf("read tool %s missing or wrong kind: %+v", name, tool)
		}
	}
	createTool, ok := reg.Get("media_create")
	if !ok || createTool.Kind != ai.KindWrite || createTool.Undo == nil {
		t.Fatalf("media_create incomplete: %+v", createTool)
	}
	ctx := context.Background()
	res, err := createTool.Handler(ctx, rawArg(t, map[string]any{
		"title": "UniqueMediaToken Book", "mediaType": "book", "status": "started", "creator": "Test Author",
		"pagesTotal": 200, "pagesCurrent": 40, "tags": []string{"reading"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	entry := res.(media.MediaEntry)
	if entry.ID <= 0 || entry.ProgressPercent != 20 || entry.StartedAt == "" {
		t.Fatalf("created entry = %+v", entry)
	}

	// Central workspace search indexes library entries.
	hits, err := rt.SearchAll("UniqueMediaToken", 10)
	if err != nil || len(hits) != 1 || hits[0].Module != "media" || hits[0].ID != entry.ID {
		t.Fatalf("workspace search = %+v err=%v", hits, err)
	}

	statusTool, ok := reg.Get("media_set_status")
	if !ok {
		t.Fatal("media_set_status missing")
	}
	if _, err := statusTool.Handler(ctx, rawArg(t, map[string]any{"id": entry.ID, "status": "dropped", "dropReason": "not for me"})); err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(media.MediaEntry{ID: entry.ID, Status: "dropped", DropReason: "not for me"})
	before := rawArg(t, media.MediaEntry{ID: entry.ID, Status: "started"})
	if err := statusTool.Undo(ctx, before, after); err != nil {
		t.Fatal(err)
	}
	restored, err := rt.Media.GetEntry(entry.ID)
	if err != nil || restored.Status != media.StatusStarted || restored.DroppedAt != "" {
		t.Fatalf("undo status = %+v err=%v", restored, err)
	}

	// Undo of create deletes the entry.
	undoAfter, _ := json.Marshal(entry)
	if err := createTool.Undo(ctx, nil, undoAfter); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Media.GetEntry(entry.ID); err == nil {
		t.Fatal("undo did not delete the entry")
	}

	// Clear Data category removes library rows and leaves the search index clean.
	rt2 := newClearRuntime(t)
	if _, err := rt2.Media.CreateEntry(media.MediaEntryInput{Title: "ClearMediaToken", MediaType: media.TypeMovie, Source: "itunes", SourceID: "99"}); err != nil {
		t.Fatal(err)
	}
	hits, err = rt2.SearchAll("ClearMediaToken", 10)
	if err != nil || len(hits) != 1 {
		t.Fatalf("initial search = %+v err=%v", hits, err)
	}
	cats, err := rt2.ClearCategories()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range cats {
		if c.Key == "media" {
			found = true
		}
	}
	if !found {
		t.Fatal("ClearCategories missing media category")
	}
	if _, err := rt2.ClearData([]string{"media"}); err != nil {
		t.Fatal(err)
	}
	if n := countTable(t, rt2, "media_entries"); n != 0 {
		t.Fatalf("media_entries after clear = %d", n)
	}
	hits, err = rt2.SearchAll("ClearMediaToken", 10)
	if err != nil || len(hits) != 0 {
		t.Fatalf("search after clear = %+v err=%v", hits, err)
	}
}
