package planner

import "persona/internal/store"

var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "planner: daily time blocks",
		SQL: `
CREATE TABLE IF NOT EXISTS planner_blocks (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	date TEXT NOT NULL,
	start_min INTEGER NOT NULL,
	end_min INTEGER NOT NULL,
	title TEXT NOT NULL DEFAULT '',
	notes_md TEXT NOT NULL DEFAULT '',
	kind TEXT NOT NULL DEFAULT 'block',
	color TEXT NOT NULL DEFAULT '#4f46e5',
	task_id INTEGER NOT NULL DEFAULT 0,
	done INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_planner_blocks_date ON planner_blocks(date, start_min, end_min);
CREATE INDEX IF NOT EXISTS idx_planner_blocks_task ON planner_blocks(task_id);
`,
	},
}
