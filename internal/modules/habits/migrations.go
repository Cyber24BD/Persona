package habits

import "persona/internal/store"

var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "habits: habits and habit logs",
		SQL: `
CREATE TABLE IF NOT EXISTS habits (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	icon TEXT NOT NULL DEFAULT 'flame',
	color TEXT NOT NULL DEFAULT '#157f52',
	kind TEXT NOT NULL DEFAULT 'build',
	target_type TEXT NOT NULL DEFAULT 'check',
	unit TEXT NOT NULL DEFAULT '',
	target_value REAL NOT NULL DEFAULT 0,
	times_per_week INTEGER NOT NULL DEFAULT 0,
	reminder_time TEXT NOT NULL DEFAULT '',
	reminder_fired_date TEXT NOT NULL DEFAULT '',
	start_date TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	archived_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_habits_active ON habits(archived_at);

CREATE TABLE IF NOT EXISTS habit_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	habit_id INTEGER NOT NULL REFERENCES habits(id) ON DELETE CASCADE,
	date TEXT NOT NULL,
	value REAL NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT '',
	mood INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	UNIQUE(habit_id, date)
);

CREATE INDEX IF NOT EXISTS idx_habit_logs_habit_date ON habit_logs(habit_id, date);
`,
	},
}
