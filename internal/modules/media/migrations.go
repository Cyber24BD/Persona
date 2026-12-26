package media

import "persona/internal/store"

var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "media: watch/read library entries and history",
		SQL: `
CREATE TABLE IF NOT EXISTS media_entries (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	title TEXT NOT NULL,
	media_type TEXT NOT NULL DEFAULT 'book',
	status TEXT NOT NULL DEFAULT 'wishlist',
	creator TEXT NOT NULL DEFAULT '',
	year INTEGER NOT NULL DEFAULT 0,
	description TEXT NOT NULL DEFAULT '',
	cover_url TEXT NOT NULL DEFAULT '',
	genres TEXT NOT NULL DEFAULT '[]',
	rating INTEGER NOT NULL DEFAULT 0,
	favorite INTEGER NOT NULL DEFAULT 0,
	notes_md TEXT NOT NULL DEFAULT '',
	pages_total INTEGER NOT NULL DEFAULT 0,
	pages_current INTEGER NOT NULL DEFAULT 0,
	seasons_total INTEGER NOT NULL DEFAULT 0,
	episodes_total INTEGER NOT NULL DEFAULT 0,
	current_season INTEGER NOT NULL DEFAULT 0,
	current_episode INTEGER NOT NULL DEFAULT 0,
	duration_minutes INTEGER NOT NULL DEFAULT 0,
	drop_reason TEXT NOT NULL DEFAULT '',
	source TEXT NOT NULL DEFAULT '',
	source_id TEXT NOT NULL DEFAULT '',
	source_url TEXT NOT NULL DEFAULT '',
	started_at TEXT NOT NULL DEFAULT '',
	completed_at TEXT NOT NULL DEFAULT '',
	dropped_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_media_type_status ON media_entries(media_type, status);
CREATE INDEX IF NOT EXISTS idx_media_status_updated ON media_entries(status, updated_at);
CREATE INDEX IF NOT EXISTS idx_media_completed ON media_entries(completed_at);
CREATE INDEX IF NOT EXISTS idx_media_dropped ON media_entries(dropped_at);
CREATE INDEX IF NOT EXISTS idx_media_favorite ON media_entries(favorite, created_at);
CREATE INDEX IF NOT EXISTS idx_media_year ON media_entries(year);
CREATE INDEX IF NOT EXISTS idx_media_source ON media_entries(source, source_id);

CREATE TABLE IF NOT EXISTS media_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	entry_id INTEGER NOT NULL REFERENCES media_entries(id) ON DELETE CASCADE,
	kind TEXT NOT NULL DEFAULT 'status',
	from_status TEXT NOT NULL DEFAULT '',
	to_status TEXT NOT NULL DEFAULT '',
	message TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_media_events_entry ON media_events(entry_id, id DESC);
`,
	},
}
