package notes

import "persona/internal/store"

var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "notes: notebooks, notes, links, brainstorm cards",
		SQL: `
CREATE TABLE IF NOT EXISTS notebooks (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	color TEXT NOT NULL DEFAULT '#b83a6b',
	position INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS notes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	title TEXT NOT NULL DEFAULT '',
	body_md TEXT NOT NULL DEFAULT '',
	notebook_id INTEGER REFERENCES notebooks(id) ON DELETE SET NULL,
	pinned INTEGER NOT NULL DEFAULT 0,
	color TEXT NOT NULL DEFAULT '',
	type TEXT NOT NULL DEFAULT 'note',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	archived_at TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_notes_notebook ON notes(notebook_id);
CREATE INDEX IF NOT EXISTS idx_notes_updated ON notes(updated_at);
CREATE INDEX IF NOT EXISTS idx_notes_type ON notes(type, archived_at);

CREATE TABLE IF NOT EXISTS note_links (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	from_note_id INTEGER NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
	kind TEXT NOT NULL DEFAULT 'wiki',
	to_note_id INTEGER REFERENCES notes(id) ON DELETE SET NULL,
	to_module TEXT NOT NULL DEFAULT '',
	to_id INTEGER NOT NULL DEFAULT 0,
	to_title TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_note_links_from ON note_links(from_note_id);
CREATE INDEX IF NOT EXISTS idx_note_links_to ON note_links(to_note_id);
CREATE INDEX IF NOT EXISTS idx_note_links_entity ON note_links(to_module, to_id);

CREATE TABLE IF NOT EXISTS brainstorm_cards (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	note_id INTEGER NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
	text TEXT NOT NULL DEFAULT '',
	color TEXT NOT NULL DEFAULT '#fbe7ef',
	x REAL NOT NULL DEFAULT 0,
	y REAL NOT NULL DEFAULT 0,
	converted_to_module TEXT NOT NULL DEFAULT '',
	converted_to_id INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_brainstorm_note ON brainstorm_cards(note_id, id);
`,
	},
}
