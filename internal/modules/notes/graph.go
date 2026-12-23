package notes

import (
	"strings"

	"persona/internal/store"
)

// Graph builds the knowledge graph of active notes, resolved wiki links,
// note-to-note entity links and unresolved wiki targets (shown as synthetic
// "missing" nodes with negative IDs). It also attaches tags, source metadata,
// incoming/outgoing counts and hub statistics for the graph view.
func (s *Service) Graph() (NoteGraph, error) {
	rows, err := s.db.DB().Query(
		`SELECT n.id, n.title, n.pinned, n.color, COALESCE(nb.name, ''), COALESCE(nb.color, ''),
		        n.source, n.updated_at
		 FROM notes n LEFT JOIN notebooks nb ON nb.id = n.notebook_id
		 WHERE n.archived_at = '' ORDER BY n.id`,
	)
	if err != nil {
		return NoteGraph{}, err
	}
	nodes := []GraphNode{}
	index := map[int64]int{}
	noteCount := 0
	for rows.Next() {
		var n GraphNode
		var pinned int
		var noteColor, nbColor string
		if err := rows.Scan(&n.ID, &n.Title, &pinned, &noteColor, &n.Notebook, &nbColor, &n.Source, &n.UpdatedAt); err != nil {
			_ = rows.Close()
			return NoteGraph{}, err
		}
		n.Pinned = pinned != 0
		n.Kind = "note"
		n.Tags = []string{}
		if noteColor != "" {
			n.Color = noteColor
		} else {
			n.Color = nbColor
		}
		index[n.ID] = len(nodes)
		nodes = append(nodes, n)
		noteCount++
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return NoteGraph{}, err
	}
	_ = rows.Close()

	// Load tags only after closing the node rows (single SQLite connection).
	if tags, err := store.EntityTagsForModule(s.db.DB(), "notes"); err == nil {
		for i := range nodes {
			if ts, ok := tags[nodes[i].ID]; ok {
				nodes[i].Tags = ts
			}
		}
	}

	type edgeAcc struct {
		from, to int64
		kind     string
		count    int
	}
	edges := []edgeAcc{}
	edgeIdx := map[[2]int64]int{}
	addEdge := func(from, to int64, kind string) {
		if from == to {
			return
		}
		key := [2]int64{from, to}
		if i, ok := edgeIdx[key]; ok {
			existing := edges[i].kind
			if existing != kind {
				switch {
				case existing == "mixed" || kind == "mixed":
					edges[i].kind = "mixed"
				case (existing == "wiki" && kind == "entity") || (existing == "entity" && kind == "wiki"):
					edges[i].kind = "mixed"
				}
			}
			edges[i].count++
			return
		}
		edgeIdx[key] = len(edges)
		edges = append(edges, edgeAcc{from: from, to: to, kind: kind, count: 1})
	}

	missingIndex := map[string]int64{}
	missingTitles := []string{}
	nextMissingID := int64(-1)
	missingIDFor := func(raw string) int64 {
		title := normalizeWikiTarget(raw)
		if title == "" {
			title = strings.TrimSpace(raw)
		}
		if title == "" {
			return 0
		}
		key := strings.ToLower(title)
		if id, ok := missingIndex[key]; ok {
			return id
		}
		id := nextMissingID
		nextMissingID--
		missingIndex[key] = id
		missingTitles = append(missingTitles, title)
		index[id] = len(nodes)
		nodes = append(nodes, GraphNode{
			ID:         id,
			Title:      title,
			Kind:       "missing",
			Unresolved: true,
			Tags:       []string{},
		})
		return id
	}

	linkRows, err := s.db.DB().Query(
		`SELECT from_note_id, kind, COALESCE(to_note_id, 0), to_module, to_id, to_title
		 FROM note_links ORDER BY from_note_id, id`,
	)
	if err != nil {
		return NoteGraph{}, err
	}
	unresolvedLinks := 0
	entityLinks := 0
	for linkRows.Next() {
		var from, toNote, toID int64
		var kind, toModule, toTitle string
		if err := linkRows.Scan(&from, &kind, &toNote, &toModule, &toID, &toTitle); err != nil {
			_ = linkRows.Close()
			return NoteGraph{}, err
		}
		if _, ok := index[from]; !ok {
			continue
		}
		switch kind {
		case "wiki":
			if toNote > 0 && toNote != from {
				if _, ok := index[toNote]; ok {
					addEdge(from, toNote, "wiki")
					continue
				}
			}
			// Unresolved or archived target: include as a missing ghost node.
			if mid := missingIDFor(toTitle); mid != 0 {
				addEdge(from, mid, "unresolved")
				unresolvedLinks++
			}
		case "entity":
			if strings.EqualFold(toModule, "notes") && toID > 0 && toID != from {
				if _, ok := index[toID]; ok {
					addEdge(from, toID, "entity")
					entityLinks++
				}
			}
		}
	}
	if err := linkRows.Err(); err != nil {
		_ = linkRows.Close()
		return NoteGraph{}, err
	}
	_ = linkRows.Close()

	outEdges := make([]GraphEdge, 0, len(edges))
	for _, e := range edges {
		fromIdx, okFrom := index[e.from]
		toIdx, okTo := index[e.to]
		if !okFrom || !okTo {
			continue
		}
		outEdges = append(outEdges, GraphEdge{From: e.from, To: e.to, Kind: e.kind, Count: e.count})
		nodes[fromIdx].Outgoing++
		nodes[fromIdx].Degree++
		nodes[toIdx].Incoming++
		nodes[toIdx].Degree++
	}

	backlinks := 0
	isolated := 0
	hubIdx := -1
	for i := range nodes {
		if nodes[i].Kind == "missing" {
			continue
		}
		backlinks += nodes[i].Incoming
		if nodes[i].Degree == 0 {
			isolated++
		}
		if hubIdx == -1 || nodes[i].Degree > nodes[hubIdx].Degree ||
			(nodes[i].Degree == nodes[hubIdx].Degree && nodes[i].ID < nodes[hubIdx].ID) {
			hubIdx = i
		}
	}
	graph := NoteGraph{
		Nodes:           nodes,
		Edges:           outEdges,
		Links:           len(outEdges),
		Isolated:        isolated,
		Notes:           noteCount,
		Missing:         len(missingTitles),
		UnresolvedLinks: unresolvedLinks,
		EntityLinks:     entityLinks,
		Backlinks:       backlinks,
	}
	if hubIdx >= 0 && nodes[hubIdx].Degree > 0 {
		graph.Hub = nodes[hubIdx]
	}
	return graph, nil
}
