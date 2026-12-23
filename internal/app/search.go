package app

import (
	"strings"
	"unicode/utf8"

	"persona/internal/modules/business"
	"persona/internal/modules/goals"
	"persona/internal/modules/journal"
	"persona/internal/modules/projects"
	"persona/internal/modules/todos"
)

// SearchHit is one workspace result from universal search.
type SearchHit struct {
	Module   string `json:"module"`
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Date     string `json:"date"`
}

// SearchAll searches projects, todos, journal entries, notes, habits and
// clients with the owning modules' services. It is read-only and returns at
// most limit hits (default 20, max 50).
func (rt *Runtime) SearchAll(query string, limit int) ([]SearchHit, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return []SearchHit{}, nil
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	perModule := 5
	if limit < perModule {
		perModule = limit
	}
	out := []SearchHit{}
	add := func(h SearchHit) bool {
		if len(out) >= limit {
			return false
		}
		out = append(out, h)
		return true
	}
	lower := strings.ToLower(q)
	contains := func(values ...string) bool {
		for _, v := range values {
			if strings.Contains(strings.ToLower(v), lower) {
				return true
			}
		}
		return false
	}

	if rt.Projects != nil {
		if list, err := rt.Projects.ListProjects(projects.ProjectFilter{Status: "all", Search: q}); err == nil {
			n := 0
			for _, p := range list {
				if n >= perModule {
					break
				}
				sub := "Project"
				if p.Status != "" {
					sub += " · " + p.Status
				}
				if p.DueDate != "" {
					sub += " · due " + p.DueDate
				}
				if !add(SearchHit{Module: "projects", ID: p.ID, Title: p.Name, Subtitle: sub, Date: p.DueDate}) {
					break
				}
				n++
			}
		}
	}

	if rt.Todos != nil {
		if list, err := rt.Todos.ListTasks(todos.TaskFilter{View: "all", Search: q}); err == nil {
			n := 0
			for _, t := range list {
				if n >= perModule {
					break
				}
				sub := "Todo"
				if t.ProjectName != "" {
					sub = "Task · " + t.ProjectName
				}
				if t.DueDate != "" {
					sub += " · due " + t.DueDate
				}
				if !add(SearchHit{Module: "todos", ID: t.ID, Title: t.Title, Subtitle: sub, Date: t.DueDate}) {
					break
				}
				n++
			}
		}
	}

	if rt.Journal != nil {
		if list, err := rt.Journal.ListEntries(journal.EntryFilter{Search: q, Limit: perModule}); err == nil {
			for _, e := range list {
				title := e.Title
				if title == "" {
					title = "Journal entry"
				}
				sub := "Journal · " + e.Date
				if e.Excerpt != "" {
					sub += " · " + truncateRunes(e.Excerpt, 60)
				}
				if !add(SearchHit{Module: "journal", ID: e.ID, Title: title, Subtitle: sub, Date: e.Date}) {
					break
				}
			}
		}
	}

	if rt.Goals != nil {
		if list, err := rt.Goals.ListGoals(goals.GoalFilter{Status: "all", Search: q}); err == nil {
			n := 0
			for _, g := range list {
				if n >= perModule {
					break
				}
				sub := "Goal · " + g.Status
				if g.Category != "" {
					sub += " · " + g.Category
				}
				if !add(SearchHit{Module: "goals", ID: g.ID, Title: g.Title, Subtitle: sub, Date: g.TargetDate}) {
					break
				}
				n++
			}
		}
	}

	if rt.Notes != nil {
		if list, err := rt.Notes.SearchNotes(q, perModule); err == nil {
			for _, n := range list {
				title := n.Title
				if title == "" {
					title = "Untitled note"
				}
				sub := "Note"
				if n.Excerpt != "" {
					sub += " · " + truncateRunes(n.Excerpt, 60)
				}
				if !add(SearchHit{Module: "notes", ID: n.ID, Title: title, Subtitle: sub, Date: n.UpdatedAt}) {
					break
				}
			}
		}
	}

	if rt.Habits != nil {
		if list, err := rt.Habits.ListHabits(false); err == nil {
			n := 0
			for _, h := range list {
				if n >= perModule {
					break
				}
				if !contains(h.Name, h.Notes) {
					continue
				}
				sub := "Habit"
				if h.Kind == "avoid" {
					sub = "Quit habit"
				}
				if !add(SearchHit{Module: "habits", ID: h.ID, Title: h.Name, Subtitle: sub}) {
					break
				}
				n++
			}
		}
	}

	if rt.Business != nil {
		if list, err := rt.Business.ListClients(business.ClientFilter{Search: q}); err == nil {
			n := 0
			for _, c := range list {
				if n >= perModule {
					break
				}
				sub := "Client"
				if c.Company != "" {
					sub += " · " + c.Company
				}
				if !add(SearchHit{Module: "business", ID: c.ID, Title: c.Name, Subtitle: sub}) {
					break
				}
				n++
			}
		}
	}

	return out, nil
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max]) + "…"
}
