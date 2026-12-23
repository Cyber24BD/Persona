package app

import (
	"context"
	"encoding/json"

	"persona/internal/ai"
	"persona/internal/search"
)

// registerSearchTools wires the universal workspace search into the AI/MCP
// tool registry. The caller (BuildTools wiring in app.Start) should pass the
// shared search.Service used by Runtime.SearchAll so lazy indexing is reused.
func registerSearchTools(reg *ai.Registry, svc *search.Service) {
	if reg == nil || svc == nil {
		return
	}
	addRead(reg, "search_all", "search",
		"Search the whole workspace with ranked full-text results across projects, todos, journal entries, goals, notes, habits and business clients/invoices. query is required; module optionally filters to projects, todos, journal, goals, notes, habits or business; limit defaults to 20 (max 50). Returns hits with module, id, title, subtitle, date, plain-text snippet and score.",
		s(map[string]string{"query": tString, "module": tString, "limit": tInteger}, "query"),
		func(ctx context.Context, raw json.RawMessage) (any, error) {
			var in struct {
				Query  string `json:"query"`
				Module string `json:"module"`
				Limit  int    `json:"limit"`
			}
			if err := decodeArgs(raw, &in); err != nil {
				return nil, err
			}
			return svc.Search(in.Query, search.Options{Module: in.Module, Limit: in.Limit})
		})
}
