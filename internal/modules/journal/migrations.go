package journal

import "persona/internal/store"

var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "journal: daily entries",
		SQL: `
CREATE TABLE IF NOT EXISTS journal_entries (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	entry_date TEXT NOT NULL,
	title TEXT NOT NULL DEFAULT '',
	mood INTEGER NOT NULL DEFAULT 0,
	energy INTEGER NOT NULL DEFAULT 0,
	gratitude TEXT NOT NULL DEFAULT '',
	highlights TEXT NOT NULL DEFAULT '',
	challenges TEXT NOT NULL DEFAULT '',
	reflection_md TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_journal_entries_date ON journal_entries(entry_date);
CREATE INDEX IF NOT EXISTS idx_journal_entries_updated ON journal_entries(updated_at DESC);
`,
	},
	{
		Version: 2,
		Name:    "journal: analytics covering index",
		SQL: `
CREATE INDEX IF NOT EXISTS idx_journal_entries_range ON journal_entries(entry_date, mood, energy);
`,
	},
}
