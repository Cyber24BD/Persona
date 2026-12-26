package app

import (
	"context"
	"encoding/json"
	"errors"

	"persona/internal/ai"
	"persona/internal/modules/bookmarks"
)

// registerBookmarkTools wires bookmark/collection/highlight operations into
// the shared AI and MCP tool registry.
func registerBookmarkTools(reg *ai.Registry, svc *bookmarks.Service) {
	if reg == nil || svc == nil {
		return
	}

	addRead(reg, "bookmarks_list", "bookmarks",
		"List bookmarks. Optional view (all, unread, reading, read, favorites, highlights, broken, pending, archived), collectionId, includeSubcollections, unfiled, tag, domain, contentType, search, sort (recent, oldest, title, domain, reading_time, last_opened, most_opened) and limit.",
		s(map[string]string{
			"view": tString, "collectionId": tInteger, "includeSubcollections": tBool, "unfiled": tBool, "tag": tString, "domain": tString,
			"contentType": tString, "search": tString, "sort": tString, "limit": tInteger,
		}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f bookmarks.BookmarkFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			if f.View == "" {
				f.View = "all"
			}
			return svc.ListBookmarks(f)
		})
	addRead(reg, "bookmarks_get", "bookmarks",
		"Get one bookmark with saved page text, highlights, tags, metadata and link-health details.",
		s(map[string]string{"id": tInteger}, "id"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.GetBookmark(id)
		})
	addRead(reg, "bookmarks_search", "bookmarks",
		"Full-text search bookmarks across titles, URLs, descriptions, notes and saved page text. Optional limit (default 20, max 50).",
		s(map[string]string{"query": tString, "limit": tInteger}, "query"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				Query string `json:"query"`
				Limit int    `json:"limit"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.Limit <= 0 || in.Limit > 50 {
				in.Limit = 20
			}
			return svc.ListBookmarks(bookmarks.BookmarkFilter{View: "all", Search: in.Query, Limit: in.Limit})
		})
	createBookmark := func(in bookmarks.BookmarkInput) (bookmarks.Bookmark, error) {
		if in.Source == "" {
			in.Source = "ai"
		}
		return svc.CreateBookmark(in)
	}
	addCreate(reg, "bookmarks_create", "bookmarks",
		"Save a link bookmark. URL is required and http/https only. Optional title, description, notesMd, collectionId, favorite, status (unread/reading/read/archived), contentType, tags. Fetch metadata afterwards with bookmarks_refresh_metadata.",
		s(map[string]string{
			"url": tString, "title": tString, "description": tString, "notesMd": tString, "collectionId": tInteger,
			"favorite": tBool, "status": tString, "contentType": tString, "tags": tTags,
		}, "url"),
		createBookmark, undoDelete(svc.DeleteBookmark))
	getBookmark := func(id int64) (bookmarks.Bookmark, error) {
		d, err := svc.GetBookmark(id)
		if err != nil {
			return bookmarks.Bookmark{}, err
		}
		return d.Bookmark, nil
	}
	addUpdate(reg, "bookmarks_update", "bookmarks",
		"Update a bookmark's editable fields (url, title, description, notesMd, collectionId, favorite, status, contentType, tags). Send id plus only the fields to change.",
		s(map[string]string{
			"id": tInteger, "url": tString, "title": tString, "description": tString, "notesMd": tString,
			"collectionId": tInteger, "favorite": tBool, "status": tString, "contentType": tString, "tags": tTags,
		}, "id"),
		svc.UpdateBookmark, getBookmark)
	addDelete(reg, "bookmarks_delete", "bookmarks",
		"Delete a bookmark and its highlights. Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"),
		svc.DeleteBookmark, getBookmark, createBookmark)

	reg.MustRegister(ai.Tool{
		Name: "bookmarks_set_status", Module: "bookmarks", Kind: ai.KindWrite,
		Description: "Set a bookmark's reading status: unread, reading, read or archived.",
		InputSchema: s(map[string]string{"id": tInteger, "status": tString}, "id", "status"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				ID     int64  `json:"id"`
				Status string `json:"status"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.ID <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.SetStatus(in.ID, in.Status)
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			b, err := getBookmark(id)
			if err != nil {
				return nil, err
			}
			return json.Marshal(b)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var prev bookmarks.Bookmark
			if err := json.Unmarshal(before, &prev); err != nil {
				return errors.New("cannot read the previous bookmark")
			}
			_, err := svc.SetStatus(prev.ID, prev.Status)
			return err
		},
	})

	reg.MustRegister(ai.Tool{
		Name: "bookmarks_favorite", Module: "bookmarks", Kind: ai.KindWrite,
		Description: "Mark or unmark a bookmark as favorite.",
		InputSchema: s(map[string]string{"id": tInteger, "favorite": tBool}, "id", "favorite"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				ID       int64 `json:"id"`
				Favorite bool  `json:"favorite"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.ID <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.SetFavorite(in.ID, in.Favorite)
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			b, err := getBookmark(id)
			if err != nil {
				return nil, err
			}
			return json.Marshal(b)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var prev bookmarks.Bookmark
			if err := json.Unmarshal(before, &prev); err != nil {
				return errors.New("cannot read the previous bookmark")
			}
			_, err := svc.SetFavorite(prev.ID, prev.Favorite)
			return err
		},
	})

	reg.MustRegister(ai.Tool{
		Name: "bookmarks_refresh_metadata", Module: "bookmarks", Kind: ai.KindWrite,
		Description: "Fetch and save fresh page metadata (title, description, image, favicon, readable text, reading time) for a bookmark. Use after bookmarks_create to fill details. Local/private network URLs are not fetched.",
		InputSchema: s(map[string]string{"id": tInteger}, "id"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.RefreshMetadata(id)
		},
	})

	reg.MustRegister(ai.Tool{
		Name: "bookmarks_check_link", Module: "bookmarks", Kind: ai.KindWrite,
		Description: "Check a bookmark's link health now (ok, redirect, broken or blocked) and save the HTTP status/final URL.",
		InputSchema: s(map[string]string{"id": tInteger}, "id"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.CheckBookmarkLink(id)
		},
	})

	addRead(reg, "bookmarks_summary", "bookmarks",
		"Bookmark dashboard: totals by status, favorites, highlights, broken/redirected/blocked links, pending metadata, total reading time, added counts, domains, tags and content types.",
		s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) { return svc.Summary() })

	// --- Collections ---
	addRead(reg, "bookmarks_collections_list", "bookmarks", "List bookmark collections with active bookmark counts.",
		s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) { return svc.ListCollections() })
	addRead(reg, "bookmarks_collections_get", "bookmarks", "Get one bookmark collection by id.",
		s(map[string]string{"id": tInteger}, "id"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.GetCollection(id)
		})
	addCreate(reg, "bookmarks_collections_create", "bookmarks",
		"Create a bookmark collection/folder. Optional parentId creates a subcollection, description, color (hex), icon name and position.",
		s(map[string]string{"name": tString, "description": tString, "color": tString, "icon": tString, "position": tInteger, "parentId": tInteger}, "name"),
		svc.CreateCollection, undoDelete(svc.DeleteCollection))
	addUpdate(reg, "bookmarks_collections_update", "bookmarks",
		"Update a bookmark collection or move it to another parent (set parentId to 0 for top level). Send id plus only the fields to change.",
		s(map[string]string{"id": tInteger, "name": tString, "description": tString, "color": tString, "icon": tString, "position": tInteger, "parentId": tInteger}, "id"),
		svc.UpdateCollection, svc.GetCollection)
	addDelete(reg, "bookmarks_collections_delete", "bookmarks",
		"Delete a bookmark collection and its nested subcollections; bookmarks inside stay and become unfiled. Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"),
		svc.DeleteCollection, svc.GetCollection, svc.CreateCollection)

	// --- Highlights ---
	addRead(reg, "bookmarks_list_highlights", "bookmarks", "List saved quotes/highlights for a bookmark.",
		s(map[string]string{"bookmarkId": tInteger}, "bookmarkId"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				BookmarkID int64 `json:"bookmarkId"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.BookmarkID <= 0 {
				return nil, errors.New("bookmarkId is required")
			}
			return svc.ListHighlights(in.BookmarkID)
		})
	addCreate(reg, "bookmarks_add_highlight", "bookmarks",
		"Save a quote/highlight and optional annotation on a bookmark. Optional color (hex) and position.",
		s(map[string]string{"bookmarkId": tInteger, "quote": tString, "note": tString, "color": tString, "position": tInteger}, "bookmarkId", "quote"),
		svc.AddHighlight, undoDelete(svc.DeleteHighlight))
	addUpdate(reg, "bookmarks_update_highlight", "bookmarks",
		"Update a bookmark highlight (quote, note, color, position). Send id plus only the fields to change.",
		s(map[string]string{"id": tInteger, "bookmarkId": tInteger, "quote": tString, "note": tString, "color": tString, "position": tInteger}, "id"),
		svc.UpdateHighlight, svc.GetHighlight)
	addDelete(reg, "bookmarks_delete_highlight", "bookmarks",
		"Delete a bookmark highlight. Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"),
		svc.DeleteHighlight, svc.GetHighlight, svc.AddHighlight)
}
