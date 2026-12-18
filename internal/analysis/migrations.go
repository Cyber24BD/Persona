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
}
