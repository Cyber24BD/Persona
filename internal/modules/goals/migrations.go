package goals

import "persona/internal/store"

var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "goals: goals and milestones",
		SQL: `
CREATE TABLE IF NOT EXISTS goals (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	title TEXT NOT NULL,
	description_md TEXT NOT NULL DEFAULT '',
	category TEXT NOT NULL DEFAULT '',
	period TEXT NOT NULL DEFAULT 'custom',
	start_date TEXT NOT NULL DEFAULT '',
	target_date TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'active',
	progress INTEGER NOT NULL DEFAULT 0,
	color TEXT NOT NULL DEFAULT '#4f46e5',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS goal_milestones (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	goal_id INTEGER NOT NULL REFERENCES goals(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	done INTEGER NOT NULL DEFAULT 0,
	due_date TEXT NOT NULL DEFAULT '',
	position INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_goals_status ON goals(status);
CREATE INDEX IF NOT EXISTS idx_goal_milestones_goal ON goal_milestones(goal_id);
`,
	},
	{
		Version: 2,
		Name:    "goals: analytics indexes for due dates and milestones",
		SQL: `
CREATE INDEX IF NOT EXISTS idx_goals_status_target ON goals(status, target_date);
CREATE INDEX IF NOT EXISTS idx_goals_updated ON goals(updated_at);
CREATE INDEX IF NOT EXISTS idx_goal_milestones_goal_done ON goal_milestones(goal_id, done);
`,
	},
}
