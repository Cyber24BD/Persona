package schedule

import "persona/internal/store"

var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "schedule: calendar books, ICS subscriptions, events, links",
		SQL: `
CREATE TABLE IF NOT EXISTS calendar_books (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	color TEXT NOT NULL DEFAULT '#0f7a7a',
	visible INTEGER NOT NULL DEFAULT 1,
	kind TEXT NOT NULL DEFAULT 'local',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS ics_subscriptions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	book_id INTEGER NOT NULL UNIQUE REFERENCES calendar_books(id) ON DELETE CASCADE,
	url TEXT NOT NULL,
	refresh_minutes INTEGER NOT NULL DEFAULT 60,
	etag TEXT NOT NULL DEFAULT '',
	last_synced_at TEXT NOT NULL DEFAULT '',
	last_error TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	book_id INTEGER NOT NULL REFERENCES calendar_books(id) ON DELETE CASCADE,
	uid TEXT NOT NULL DEFAULT '',
	source TEXT NOT NULL DEFAULT 'local',
	title TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	location TEXT NOT NULL DEFAULT '',
	start_at TEXT NOT NULL,
	end_at TEXT NOT NULL,
	all_day INTEGER NOT NULL DEFAULT 0,
	color TEXT NOT NULL DEFAULT '',
	rrule TEXT NOT NULL DEFAULT '',
	rrule_until TEXT NOT NULL DEFAULT '',
	reminder_minutes_json TEXT NOT NULL DEFAULT '[]',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	UNIQUE(book_id, uid)
);

CREATE INDEX IF NOT EXISTS idx_events_book_start ON events(book_id, start_at);
CREATE INDEX IF NOT EXISTS idx_events_start ON events(start_at);

CREATE TABLE IF NOT EXISTS event_links (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	event_id INTEGER NOT NULL REFERENCES events(id) ON DELETE CASCADE,
	module TEXT NOT NULL,
	entity_id INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_event_links_event ON event_links(event_id);
CREATE INDEX IF NOT EXISTS idx_event_links_entity ON event_links(module, entity_id);

CREATE TABLE IF NOT EXISTS event_reminder_fires (
	event_id INTEGER NOT NULL REFERENCES events(id) ON DELETE CASCADE,
	occurrence_start TEXT NOT NULL,
	minutes INTEGER NOT NULL DEFAULT 0,
	fired_at TEXT NOT NULL,
	PRIMARY KEY (event_id, occurrence_start, minutes)
);

CREATE INDEX IF NOT EXISTS idx_event_reminder_fires_fired ON event_reminder_fires(fired_at);

INSERT INTO calendar_books(name, color, visible, kind, created_at, updated_at)
SELECT 'Personal', '#0f7a7a', 1, 'local', strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
WHERE NOT EXISTS (SELECT 1 FROM calendar_books);
`,
	},
	{
		Version: 2,
		Name:    "schedule: event categories",
		SQL: `
ALTER TABLE events ADD COLUMN category TEXT NOT NULL DEFAULT 'General';
CREATE INDEX IF NOT EXISTS idx_events_category ON events(category);
`,
	},
	{
		Version: 3,
		Name:    "schedule: two-way calendar sync accounts",
		SQL: `
CREATE TABLE IF NOT EXISTS calendar_accounts (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	provider TEXT NOT NULL,
	name TEXT NOT NULL,
	book_id INTEGER NOT NULL UNIQUE REFERENCES calendar_books(id) ON DELETE CASCADE,
	calendar_id TEXT NOT NULL DEFAULT '',
	server_url TEXT NOT NULL DEFAULT '',
	username TEXT NOT NULL DEFAULT '',
	sync_enabled INTEGER NOT NULL DEFAULT 1,
	refresh_minutes INTEGER NOT NULL DEFAULT 15,
	color TEXT NOT NULL DEFAULT '',
	last_synced_at TEXT NOT NULL DEFAULT '',
	last_error TEXT NOT NULL DEFAULT '',
	sync_token TEXT NOT NULL DEFAULT '',
	delta_token TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS calendar_event_map (
	account_id INTEGER NOT NULL REFERENCES calendar_accounts(id) ON DELETE CASCADE,
	event_id INTEGER NOT NULL,
	remote_id TEXT NOT NULL,
	remote_etag TEXT NOT NULL DEFAULT '',
	remote_updated_at TEXT NOT NULL DEFAULT '',
	local_hash TEXT NOT NULL DEFAULT '',
	last_synced_at TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (account_id, event_id),
	UNIQUE(account_id, remote_id)
);

CREATE INDEX IF NOT EXISTS idx_calendar_event_map_event ON calendar_event_map(event_id);
`,
	},
}
