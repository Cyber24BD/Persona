package notes

// Graph builds the knowledge graph of active notes and resolved wiki links.
// Nodes are ordered by id; edges only include links between active notes.
func (s *Service) Graph() (NoteGraph, error) {
	rows, err := s.db.DB().Query(
		`SELECT n.id, n.title, n.pinned, n.color, COALESCE(nb.name, ''), COALESCE(nb.color, '')
		 FROM notes n LEFT JOIN notebooks nb ON nb.id = n.notebook_id
		 WHERE n.archived_at = '' ORDER BY n.id`,
	)
	if err != nil {
		return NoteGraph{}, err
	}
	nodes := []GraphNode{}
	index := map[int64]int{}
	for rows.Next() {
		var n GraphNode
		var pinned int
		var noteColor, nbColor string
		if err := rows.Scan(&n.ID, &n.Title, &pinned, &noteColor, &n.Notebook, &nbColor); err != nil {
			_ = rows.Close()
			return NoteGraph{}, err
		}
		n.Pinned = pinned != 0
		if noteColor != "" {
			n.Color = noteColor
		} else {
			n.Color = nbColor
		}
		index[n.ID] = len(nodes)
		nodes = append(nodes, n)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return NoteGraph{}, err
	}
	_ = rows.Close()

	rows, err = s.db.DB().Query(
		`SELECT from_note_id, to_note_id FROM note_links
		 WHERE kind = 'wiki' AND to_note_id IS NOT NULL ORDER BY from_note_id, to_note_id, id`,
	)
	if err != nil {
		return NoteGraph{}, err
	}
	edges := []GraphEdge{}
	seen := map[[2]int64]bool{}
	for rows.Next() {
		var from, to int64
		if err := rows.Scan(&from, &to); err != nil {
			_ = rows.Close()
			return NoteGraph{}, err
		}
		fromIdx, okFrom := index[from]
		toIdx, okTo := index[to]
		if !okFrom || !okTo || from == to {
			continue
		}
		key := [2]int64{from, to}
		if seen[key] {
			continue
		}
		seen[key] = true
		edges = append(edges, GraphEdge{From: from, To: to})
		nodes[fromIdx].Degree++
		nodes[toIdx].Degree++
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return NoteGraph{}, err
	}
	_ = rows.Close()

	isolated := 0
	for _, n := range nodes {
		if n.Degree == 0 {
			isolated++
		}
	}
	return NoteGraph{Nodes: nodes, Edges: edges, Links: len(edges), Isolated: isolated}, nil
}
