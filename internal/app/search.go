package app

import (
	"sync"

	"persona/internal/search"
	"persona/internal/store"
)

// SearchHit is one workspace result from universal search.
type SearchHit struct {
	Module   string  `json:"module"`
	ID       int64   `json:"id"`
	Title    string  `json:"title"`
	Subtitle string  `json:"subtitle"`
	Date     string  `json:"date"`
	Snippet  string  `json:"snippet"`
	Score    float64 `json:"score"`
}

// Runtime does not carry a search field (app.go owns the Runtime shape), so
// search services are cached per Store pointer. The Service itself is lazy and
// re-checks the database on every call, which means a backup restore that
// replaces the Store's database handle transparently rebuilds the index.
var (
	searchServicesMu sync.Mutex
	searchServices   = map[*store.Store]*search.Service{}
)

func searchServiceFor(st *store.Store) *search.Service {
	if st == nil {
		return nil
	}
	searchServicesMu.Lock()
	defer searchServicesMu.Unlock()
	svc := searchServices[st]
	if svc == nil {
		svc = search.New(st)
		searchServices[st] = svc
	}
	return svc
}

// SearchAll searches projects, todos, journal entries, goals, notes, bookmarks,
// habits, business clients and invoices through the shared full-text index. It
// is read-only and returns at most limit hits (default 20, max 50).
func (rt *Runtime) SearchAll(query string, limit int) ([]SearchHit, error) {
	return rt.SearchAllFiltered(query, "", limit)
}

// SearchAllFiltered is SearchAll with an optional module filter:
// projects, todos, journal, goals, notes, bookmarks, habits or business
// (empty/all means every module).
func (rt *Runtime) SearchAllFiltered(query, module string, limit int) ([]SearchHit, error) {
	if rt == nil || rt.Store == nil {
		return []SearchHit{}, nil
	}
	svc := searchServiceFor(rt.Store)
	if svc == nil {
		return []SearchHit{}, nil
	}
	hits, err := svc.Search(query, search.Options{Module: module, Limit: limit})
	if err != nil {
		return nil, err
	}
	out := make([]SearchHit, 0, len(hits))
	for _, h := range hits {
		out = append(out, SearchHit{
			Module:   h.Module,
			ID:       h.ID,
			Title:    h.Title,
			Subtitle: h.Subtitle,
			Date:     h.Date,
			Snippet:  h.Snippet,
			Score:    h.Score,
		})
	}
	return out, nil
}
