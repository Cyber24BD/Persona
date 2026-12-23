package todos

import "persona/internal/store"

var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "todos: tasks, checklist items, comments",
		SQL: `
CREATE TABLE IF NOT EXISTS tasks (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
	board_id INTEGER REFERENCES boards(id) ON DELETE SET NULL,
	column_id INTEGER REFERENCES board_columns(id) ON DELETE SET NULL,
	title TEXT NOT NULL,
	description_md TEXT NOT NULL DEFAULT '',
	due_date TEXT NOT NULL DEFAULT '',
	due_time TEXT NOT NULL DEFAULT '',
	reminder_at TEXT NOT NULL DEFAULT '',
	reminder_fired_at TEXT NOT NULL DEFAULT '',
	priority INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'open',
	repeat_rule TEXT NOT NULL DEFAULT 'none',
	completed_at TEXT NOT NULL DEFAULT '',
	position INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	archived_at TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_tasks_project ON tasks(project_id);
CREATE INDEX IF NOT EXISTS idx_tasks_board ON tasks(board_id);
CREATE INDEX IF NOT EXISTS idx_tasks_column ON tasks(column_id, position);
CREATE INDEX IF NOT EXISTS idx_tasks_due ON tasks(due_date, status);
CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status, archived_at);

CREATE TABLE IF NOT EXISTS task_checklist_items (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	done INTEGER NOT NULL DEFAULT 0,
	position INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_checklist_task ON task_checklist_items(task_id, position);

CREATE TABLE IF NOT EXISTS task_comments (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
	body TEXT NOT NULL,
	actor TEXT NOT NULL DEFAULT 'user',
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_comments_task ON task_comments(task_id);
`,
	},
	{
		Version: 2,
		Name:    "todos: analytics indexes for completed and created dates",
		SQL: `
CREATE INDEX IF NOT EXISTS idx_tasks_completed_range ON tasks(status, archived_at, completed_at);
CREATE INDEX IF NOT EXISTS idx_tasks_created_range ON tasks(archived_at, created_at);
CREATE INDEX IF NOT EXISTS idx_tasks_open_due ON tasks(status, archived_at, due_date);
`,
	},
	{
		Version: 3,
		Name:    "todos: task start dates and dependencies",
		SQL: `
ALTER TABLE tasks ADD COLUMN start_date TEXT NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS task_dependencies (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  depends_on_task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  created_at TEXT NOT NULL,
  UNIQUE(task_id, depends_on_task_id),
  CHECK (task_id != depends_on_task_id)
);
CREATE INDEX IF NOT EXISTS idx_task_dependencies_task ON task_dependencies(task_id);
CREATE INDEX IF NOT EXISTS idx_task_dependencies_depends ON task_dependencies(depends_on_task_id);
CREATE INDEX IF NOT EXISTS idx_tasks_project_archived ON tasks(project_id, archived_at);
`,
	},
}
