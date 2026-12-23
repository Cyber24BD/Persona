package analysis

import "persona/internal/store"

var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "analysis: progress reports",
		SQL: `
CREATE TABLE IF NOT EXISTS reports (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	kind TEXT NOT NULL,
	period_start TEXT NOT NULL,
	period_end TEXT NOT NULL,
	title TEXT NOT NULL DEFAULT '',
	currency TEXT NOT NULL DEFAULT 'USD',
	stats_json TEXT NOT NULL DEFAULT '{}',
	summary_md TEXT NOT NULL DEFAULT '',
	ai_summary INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	UNIQUE(kind, period_start)
);

CREATE INDEX IF NOT EXISTS idx_reports_created ON reports(id DESC);
`,
	},
	{
		Version: 2,
		Name:    "analysis: weekly review drafts",
		SQL: `
CREATE TABLE IF NOT EXISTS weekly_reviews (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	week_start TEXT NOT NULL UNIQUE,
	week_end TEXT NOT NULL,
	rating INTEGER NOT NULL DEFAULT 0,
	wins TEXT NOT NULL DEFAULT '',
	challenges TEXT NOT NULL DEFAULT '',
	lessons TEXT NOT NULL DEFAULT '',
	next_focus TEXT NOT NULL DEFAULT '',
	habit_plan TEXT NOT NULL DEFAULT '',
	goal_plan TEXT NOT NULL DEFAULT '',
	gratitude TEXT NOT NULL DEFAULT '',
	stats_json TEXT NOT NULL DEFAULT '{}',
	summary_md TEXT NOT NULL DEFAULT '',
	report_id INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_weekly_reviews_week ON weekly_reviews(week_start DESC);
`,
	},
}
