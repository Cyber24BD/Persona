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
	{
		Version: 2,
		Name:    "habits: quit plan, slips and resisted urges",
		SQL: `
ALTER TABLE habits ADD COLUMN quit_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE habits ADD COLUMN harm_per_slip REAL NOT NULL DEFAULT 1;
ALTER TABLE habits ADD COLUMN harm_per_minute REAL NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS habit_slips (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	habit_id INTEGER NOT NULL REFERENCES habits(id) ON DELETE CASCADE,
	date TEXT NOT NULL,
	time TEXT NOT NULL DEFAULT '',
	amount REAL NOT NULL DEFAULT 1,
	duration_min REAL NOT NULL DEFAULT 0,
	severity INTEGER NOT NULL DEFAULT 3,
	trigger TEXT NOT NULL DEFAULT '',
	mood_before INTEGER NOT NULL DEFAULT 0,
	mood_after INTEGER NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_habit_slips_habit_date ON habit_slips(habit_id, date);

CREATE TABLE IF NOT EXISTS habit_urges (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	habit_id INTEGER NOT NULL REFERENCES habits(id) ON DELETE CASCADE,
	date TEXT NOT NULL,
	time TEXT NOT NULL DEFAULT '',
	intensity INTEGER NOT NULL DEFAULT 3,
	trigger TEXT NOT NULL DEFAULT '',
	note TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_habit_urges_habit_date ON habit_urges(habit_id, date);
`,
	},
	{
		Version: 3,
		Name:    "habits: analytics indexes for dates and slips",
		SQL: `
CREATE INDEX IF NOT EXISTS idx_habit_logs_date_habit_value ON habit_logs(date, habit_id, value);
CREATE INDEX IF NOT EXISTS idx_habit_slips_date_habit ON habit_slips(date, habit_id);
CREATE INDEX IF NOT EXISTS idx_habit_urges_date_habit ON habit_urges(date, habit_id);
`,
	},
}
