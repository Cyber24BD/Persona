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
	{
		Version: 2,
		Name:    "notes: templates, Obsidian vaults and note source mapping",
		SQL: `
ALTER TABLE notes ADD COLUMN source TEXT NOT NULL DEFAULT '';
ALTER TABLE notes ADD COLUMN source_ref TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_notes_source_ref ON notes(source_ref) WHERE source_ref <> '';
CREATE INDEX IF NOT EXISTS idx_notes_source ON notes(source);

CREATE TABLE IF NOT EXISTS note_templates (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	icon TEXT NOT NULL DEFAULT 'file-text',
	color TEXT NOT NULL DEFAULT '#b83a6b',
	type TEXT NOT NULL DEFAULT 'note',
	body_md TEXT NOT NULL DEFAULT '',
	tags TEXT NOT NULL DEFAULT '[]',
	built_in INTEGER NOT NULL DEFAULT 0,
	position INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_note_templates_name ON note_templates(name COLLATE NOCASE);

INSERT OR IGNORE INTO note_templates(name, description, icon, color, type, body_md, tags, built_in, position, created_at, updated_at) VALUES
('Daily Journal', 'A calm daily check-in with mood, highlights, gratitude and reflection.', 'book-open', '#b83a6b', 'note', '# {{title}}

**Date:** {{date}} · **Week of** {{week_start}}

## Mood & energy
- Mood (1-5):
- Energy (1-5):

## Highlights
-

## Gratitude
-

## Reflection
What mattered today? What do you want to carry into tomorrow?', '["journal","daily"]', 1, 1, strftime('%Y-%m-%dT%H:%M:%SZ','now'), strftime('%Y-%m-%dT%H:%M:%SZ','now'));
INSERT OR IGNORE INTO note_templates(name, description, icon, color, type, body_md, tags, built_in, position, created_at, updated_at) VALUES
('Meeting Notes', 'Attendees, agenda, decisions and action items for a meeting.', 'users', '#2856b8', 'note', '# {{title}}

**Date:** {{date}} · {{time}}
**Attendees:**
-

## Agenda
1.

## Notes
-

## Decisions
-

## Action items
- [ ] Owner - task (due )', '["meeting","work"]', 1, 2, strftime('%Y-%m-%dT%H:%M:%SZ','now'), strftime('%Y-%m-%dT%H:%M:%SZ','now'));
INSERT OR IGNORE INTO note_templates(name, description, icon, color, type, body_md, tags, built_in, position, created_at, updated_at) VALUES
('Project Plan', 'Goal, scope, milestones, risks and next steps for a project.', 'folder-kanban', '#4f46e5', 'note', '# {{title}}

**Started:** {{date}}

## Goal
What does success look like?

## Scope
- In scope:
- Out of scope:

## Milestones
- [ ] Milestone 1 - due
- [ ] Milestone 2 - due

## Risks & unknowns
-

## Next steps
- [ ] ', '["project","plan"]', 1, 3, strftime('%Y-%m-%dT%H:%M:%SZ','now'), strftime('%Y-%m-%dT%H:%M:%SZ','now'));
INSERT OR IGNORE INTO note_templates(name, description, icon, color, type, body_md, tags, built_in, position, created_at, updated_at) VALUES
('Weekly Review', 'Look back on wins, challenges and lessons, then plan next week.', 'calendar-check', '#0f7a7a', 'note', '# {{title}}

**Week of:** {{week_start}} to {{date}}

## Wins
-

## Challenges
-

## Lessons
-

## Next week focus
1.

## Habits & goals
-

## Gratitude
-', '["weekly","review"]', 1, 4, strftime('%Y-%m-%dT%H:%M:%SZ','now'), strftime('%Y-%m-%dT%H:%M:%SZ','now'));
INSERT OR IGNORE INTO note_templates(name, description, icon, color, type, body_md, tags, built_in, position, created_at, updated_at) VALUES
('Book Notes', 'Capture the core ideas, quotes and actions from a book.', 'book', '#a35f05', 'note', '# {{title}}

**Author:**
**Finished:** {{date}}
**Rating:** /5

## Summary
-

## Key ideas
-

## Quotes
> 

## Actions
- [ ] ', '["book","reading"]', 1, 5, strftime('%Y-%m-%dT%H:%M:%SZ','now'), strftime('%Y-%m-%dT%H:%M:%SZ','now'));
INSERT OR IGNORE INTO note_templates(name, description, icon, color, type, body_md, tags, built_in, position, created_at, updated_at) VALUES
('Decision Log', 'Record a decision, the options considered, rationale and review date.', 'scale', '#6d3fc0', 'note', '# {{title}}

**Date:** {{date}}
**Status:** proposed

## Context
Why is this decision needed?

## Options considered
| Option | Pros | Cons |
|---|---|---|
| A |  |  |
| B |  |  |

## Decision
-

## Consequences
-

## Review on
- [ ] Revisit this decision on ', '["decision"]', 1, 6, strftime('%Y-%m-%dT%H:%M:%SZ','now'), strftime('%Y-%m-%dT%H:%M:%SZ','now'));
INSERT OR IGNORE INTO note_templates(name, description, icon, color, type, body_md, tags, built_in, position, created_at, updated_at) VALUES
('Brainstorm Board', 'A blank sticky-note board for collecting ideas.', 'lightbulb', '#b83a6b', 'brainstorm', '', '["ideas"]', 1, 7, strftime('%Y-%m-%dT%H:%M:%SZ','now'), strftime('%Y-%m-%dT%H:%M:%SZ','now'));

CREATE TABLE IF NOT EXISTS obsidian_vaults (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	path TEXT NOT NULL,
	enabled INTEGER NOT NULL DEFAULT 1,
	push_local INTEGER NOT NULL DEFAULT 0,
	last_sync_at TEXT NOT NULL DEFAULT '',
	last_error TEXT NOT NULL DEFAULT '',
	last_stats_json TEXT NOT NULL DEFAULT '{}',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_obsidian_vaults_path ON obsidian_vaults(path);

CREATE TABLE IF NOT EXISTS obsidian_files (
	vault_id INTEGER NOT NULL REFERENCES obsidian_vaults(id) ON DELETE CASCADE,
	rel_path TEXT NOT NULL,
	note_id INTEGER NOT NULL,
	last_file_hash TEXT NOT NULL DEFAULT '',
	last_note_hash TEXT NOT NULL DEFAULT '',
	last_title TEXT NOT NULL DEFAULT '',
	last_file_mod_time TEXT NOT NULL DEFAULT '',
	synced_at TEXT NOT NULL,
	PRIMARY KEY (vault_id, rel_path)
);
CREATE INDEX IF NOT EXISTS idx_obsidian_files_note ON obsidian_files(note_id);
CREATE INDEX IF NOT EXISTS idx_obsidian_files_vault_note ON obsidian_files(vault_id, note_id);
`,
	},
}
