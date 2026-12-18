package whiteboards

import "persona/internal/store"

var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "whiteboards: boards, nodes, edges",
		SQL: `
CREATE TABLE IF NOT EXISTS whiteboards (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	title TEXT NOT NULL DEFAULT 'Untitled board',
	description TEXT NOT NULL DEFAULT '',
	background TEXT NOT NULL DEFAULT 'dots',
	accent TEXT NOT NULL DEFAULT '#4f46e5',
	pinned INTEGER NOT NULL DEFAULT 0,
	view_x REAL NOT NULL DEFAULT 0,
	view_y REAL NOT NULL DEFAULT 0,
	view_zoom REAL NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS whiteboard_nodes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	board_id INTEGER NOT NULL REFERENCES whiteboards(id) ON DELETE CASCADE,
	kind TEXT NOT NULL DEFAULT 'sticky',
	shape TEXT NOT NULL DEFAULT '',
	x REAL NOT NULL DEFAULT 0,
	y REAL NOT NULL DEFAULT 0,
	w REAL NOT NULL DEFAULT 220,
	h REAL NOT NULL DEFAULT 180,
	color TEXT NOT NULL DEFAULT '#fff3bf',
	title TEXT NOT NULL DEFAULT '',
	body TEXT NOT NULL DEFAULT '',
	linked_module TEXT NOT NULL DEFAULT '',
	linked_id INTEGER NOT NULL DEFAULT 0,
	linked_label TEXT NOT NULL DEFAULT '',
	linked_subtitle TEXT NOT NULL DEFAULT '',
	z INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_whiteboard_nodes_board ON whiteboard_nodes(board_id);
CREATE INDEX IF NOT EXISTS idx_whiteboard_nodes_link ON whiteboard_nodes(linked_module, linked_id);

CREATE TABLE IF NOT EXISTS whiteboard_edges (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	board_id INTEGER NOT NULL REFERENCES whiteboards(id) ON DELETE CASCADE,
	from_node_id INTEGER NOT NULL REFERENCES whiteboard_nodes(id) ON DELETE CASCADE,
	to_node_id INTEGER NOT NULL REFERENCES whiteboard_nodes(id) ON DELETE CASCADE,
	label TEXT NOT NULL DEFAULT '',
	color TEXT NOT NULL DEFAULT '#64748b',
	style TEXT NOT NULL DEFAULT 'solid',
	arrow_start INTEGER NOT NULL DEFAULT 0,
	arrow_end INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_whiteboard_edges_board ON whiteboard_edges(board_id);
CREATE INDEX IF NOT EXISTS idx_whiteboard_edges_from ON whiteboard_edges(from_node_id);
CREATE INDEX IF NOT EXISTS idx_whiteboard_edges_to ON whiteboard_edges(to_node_id);
`,
	},
}
