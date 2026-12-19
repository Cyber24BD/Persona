package main

import (
	"persona/internal/app"
)

// DataService exposes the selective "Clear all data" danger zone to the UI.
type DataService struct {
	rt *app.Runtime
}

func NewDataService(rt *app.Runtime) *DataService {
	return &DataService{rt: rt}
}

// ClearCategories lists every data group with its current row count.
func (s *DataService) ClearCategories() ([]app.ClearCategory, error) {
	return s.rt.ClearCategories()
}

// ClearData permanently deletes the selected data groups.
func (s *DataService) ClearData(categories []string) (app.ClearResult, error) {
	res, err := s.rt.ClearData(categories)
	if err != nil {
		return res, err
	}
	hasModule := func(m string) bool {
		for _, v := range res.Modules {
			if v == m {
				return true
			}
		}
		return false
	}
	for _, m := range res.Modules {
		emitChanged(m, "cleared")
	}
	if hasModule("ai") {
		for _, name := range []string{"ai:providers", "ai:sessions", "ai:audit", "ai:tools"} {
			emit(name, map[string]any{"action": "cleared"})
		}
	}
	if hasModule("mcp") {
		emit("mcp:servers", map[string]any{"action": "cleared"})
		emit("mcp:calls", map[string]any{"action": "cleared"})
	}
	if hasModule("analysis") {
		emit("analysis:reports", map[string]any{"action": "cleared"})
	}
	return res, nil
}
