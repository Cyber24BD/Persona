package focus

import "persona/internal/store"

var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "focus: sessions",
		SQL: `
CREATE TABLE IF NOT EXISTS focus_sessions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	label TEXT NOT NULL DEFAULT '',
	task_id INTEGER NOT NULL DEFAULT 0,
	project_id INTEGER NOT NULL DEFAULT 0,
	planner_block_id INTEGER NOT NULL DEFAULT 0,
	habit_id INTEGER NOT NULL DEFAULT 0,
	planned_min INTEGER NOT NULL DEFAULT 25,
	break_min INTEGER NOT NULL DEFAULT 5,
	focus_seconds INTEGER NOT NULL DEFAULT 0,
	state TEXT NOT NULL DEFAULT 'running',
	started_at TEXT NOT NULL,
	ended_at TEXT NOT NULL DEFAULT '',
	paused_at TEXT NOT NULL DEFAULT '',
	time_entry_id INTEGER NOT NULL DEFAULT 0,
	time_log_error TEXT NOT NULL DEFAULT '',
	habit_logged INTEGER NOT NULL DEFAULT 0,
	habit_log_error TEXT NOT NULL DEFAULT '',
	break_due_at TEXT NOT NULL DEFAULT '',
	break_fired_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_focus_sessions_state_started ON focus_sessions(state, started_at);
CREATE INDEX IF NOT EXISTS idx_focus_sessions_task ON focus_sessions(task_id);
CREATE INDEX IF NOT EXISTS idx_focus_sessions_planner_block ON focus_sessions(planner_block_id);
CREATE INDEX IF NOT EXISTS idx_focus_sessions_started ON focus_sessions(started_at);
CREATE INDEX IF NOT EXISTS idx_focus_sessions_created ON focus_sessions(created_at);
`,
	},
	{
		Version: 2,
		Name:    "focus: streak, project and break reminder indexes",
		SQL: `
CREATE INDEX IF NOT EXISTS idx_focus_sessions_state_created ON focus_sessions(state, created_at);
CREATE INDEX IF NOT EXISTS idx_focus_sessions_project ON focus_sessions(project_id);
CREATE INDEX IF NOT EXISTS idx_focus_sessions_break_due ON focus_sessions(break_due_at)
  WHERE state = 'completed' AND break_fired_at = '' AND break_due_at <> '';
`,
	},
}
