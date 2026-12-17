package projects

import "persona/internal/store"

var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "projects: projects, boards, board_columns",
		SQL: `
CREATE TABLE IF NOT EXISTS projects (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	description_md TEXT NOT NULL DEFAULT '',
	color TEXT NOT NULL DEFAULT '#4f46e5',
	icon TEXT NOT NULL DEFAULT 'folder',
	status TEXT NOT NULL DEFAULT 'active',
	start_date TEXT NOT NULL DEFAULT '',
	due_date TEXT NOT NULL DEFAULT '',
	client_id INTEGER NOT NULL DEFAULT 0,
	pinned INTEGER NOT NULL DEFAULT 0,
	archived_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_projects_status ON projects(status);

CREATE TABLE IF NOT EXISTS boards (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	position INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_boards_project ON boards(project_id, position);

CREATE TABLE IF NOT EXISTS board_columns (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	board_id INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	position INTEGER NOT NULL DEFAULT 0,
	wip_limit INTEGER NOT NULL DEFAULT 0,
	is_done INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_columns_board ON board_columns(board_id, position);
`,
	},
}
