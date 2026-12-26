package app

import (
	"context"
	"encoding/json"
	"errors"

	"persona/internal/ai"
	"persona/internal/modules/media"
)

// registerMediaTools wires the personal library (books, movies, series, anime,
// documentaries and learning) into the shared AI/MCP tool registry.
func registerMediaTools(reg *ai.Registry, svc *media.Service) {
	if reg == nil || svc == nil {
		return
	}
	addRead(reg, "media_list", "media",
		"List watch/read library entries. Optional section (read, watch, learn, all), mediaType (book, movie, series, anime, documentary, learning), status (wishlist, started, completed, dropped), favoriteOnly, tag, search, sort (recent, updated, title, year, rating, completed) and limit.",
		s(map[string]string{
			"section": tString, "mediaType": tString, "status": tString, "favoriteOnly": tBool,
			"tag": tString, "search": tString, "sort": tString, "limit": tInteger,
		}),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var f media.MediaFilter
			if err := decodeArgs(raw, &f); err != nil {
				return nil, err
			}
			return svc.ListEntries(f)
		})
	addRead(reg, "media_get", "media", "Get one library entry with progress fields and its status/progress history timeline.",
		s(map[string]string{"id": tInteger}, "id"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.GetEntry(id)
		})
	addRead(reg, "media_search", "media", "Search the personal library by title, creator, description, notes or genres.",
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
			return svc.ListEntries(media.MediaFilter{Search: in.Query, Limit: in.Limit})
		})
	addRead(reg, "media_search_online", "media",
		"Search online metadata providers before adding something. mediaType book/learning use Google Books, movie/documentary use iTunes, series uses TVmaze, anime uses Jikan/MyAnimeList. Returns title, creator, year, description, cover, genres and page/season/episode totals. Add a chosen result with media_create (copy source, sourceId, sourceUrl).",
		s(map[string]string{"query": tString, "mediaType": tString}, "query", "mediaType"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				Query     string `json:"query"`
				MediaType string `json:"mediaType"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return svc.SearchOnline(in.Query, in.MediaType)
		})
	addRead(reg, "media_summary", "media",
		"Library dashboard: totals by status, favorites, pages read, completed this year and counts by media type.",
		s(map[string]string{}),
		func(ctx context.Context, raw json.RawMessage) (any, error) { return svc.Summary() })

	addCreate(reg, "media_create", "media",
		"Add a book, movie, series, anime, documentary or learning item to the library. status: wishlist, started, completed or dropped. Use pagesTotal/pagesCurrent for books/learning, seasonsTotal/episodesTotal/currentSeason/currentEpisode for series/anime, durationMinutes for movies/documentaries. Optional creator, year, description, coverUrl, genres, rating 0-5, favorite, tags, notesMd, dropReason and source/sourceId/sourceUrl from media_search_online.",
		s(map[string]string{
			"title": tString, "mediaType": tString, "status": tString, "creator": tString, "year": tInteger,
			"description": tString, "coverUrl": tString, "genres": tTags, "rating": tInteger, "favorite": tBool,
			"tags": tTags, "notesMd": tString, "pagesTotal": tInteger, "pagesCurrent": tInteger,
			"seasonsTotal": tInteger, "episodesTotal": tInteger, "currentSeason": tInteger, "currentEpisode": tInteger,
			"durationMinutes": tInteger, "dropReason": tString, "source": tString, "sourceId": tString, "sourceUrl": tString,
		}, "title", "mediaType"),
		svc.CreateEntry, undoDelete(svc.DeleteEntry))
	getMedia := func(id int64) (media.MediaEntry, error) {
		d, err := svc.GetEntry(id)
		if err != nil {
			return media.MediaEntry{}, err
		}
		return d.MediaEntry, nil
	}
	addUpdate(reg, "media_update", "media",
		"Update a library entry. Send id plus only the fields to change. Status transitions manage started/completed/dropped dates automatically.",
		s(map[string]string{
			"id": tInteger, "title": tString, "mediaType": tString, "status": tString, "creator": tString, "year": tInteger,
			"description": tString, "coverUrl": tString, "genres": tTags, "rating": tInteger, "favorite": tBool,
			"tags": tTags, "notesMd": tString, "pagesTotal": tInteger, "pagesCurrent": tInteger,
			"seasonsTotal": tInteger, "episodesTotal": tInteger, "currentSeason": tInteger, "currentEpisode": tInteger,
			"durationMinutes": tInteger, "dropReason": tString, "source": tString, "sourceId": tString, "sourceUrl": tString,
		}, "id"),
		svc.UpdateEntry, getMedia)
	reg.MustRegister(ai.Tool{
		Name: "media_set_status", Module: "media", Kind: ai.KindWrite,
		Description: "Change a library entry status: wishlist, started, completed or dropped. Optional dropReason (for example why you dropped it after page/season/episode).",
		InputSchema: s(map[string]string{"id": tInteger, "status": tString, "dropReason": tString}, "id", "status"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				ID         int64  `json:"id"`
				Status     string `json:"status"`
				DropReason string `json:"dropReason"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			if in.ID <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.SetStatus(in.ID, in.Status, in.DropReason)
		},
		Snapshot: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			e, err := getMedia(id)
			if err != nil {
				return nil, err
			}
			return json.Marshal(e)
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var prev media.MediaEntry
			if err := json.Unmarshal(before, &prev); err != nil {
				return errors.New("cannot read the previous entry")
			}
			_, err := svc.SetStatus(prev.ID, prev.Status, prev.DropReason)
			return err
		},
	})
	reg.MustRegister(ai.Tool{
		Name: "media_refresh_metadata", Module: "media", Kind: ai.KindWrite,
		Description: "Refresh title, creator, year, description, cover, genres and totals from the entry's online source provider (Google Books, iTunes, TVmaze or Jikan). Keeps status, progress, notes, rating and tags.",
		InputSchema: s(map[string]string{"id": tInteger}, "id"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			id := idFrom(raw)
			if id <= 0 {
				return nil, errors.New("id is required")
			}
			return svc.RefreshEntryMetadata(id)
		},
	})
	addDelete(reg, "media_delete", "media",
		"Delete a library entry and its history. Always asks approval.",
		s(map[string]string{"id": tInteger}, "id"),
		svc.DeleteEntry, getMedia, svc.CreateEntry)
}
