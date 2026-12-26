package bookmarks

import "persona/internal/store"

var migrations = []store.Migration{
	{
		Version: 1,
		Name:    "bookmarks: collections, bookmarks, highlights and link health",
		SQL: `
CREATE TABLE IF NOT EXISTS bookmark_collections (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	color TEXT NOT NULL DEFAULT '#4f46e5',
	icon TEXT NOT NULL DEFAULT 'folder',
	position INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_bookmark_collections_name ON bookmark_collections(name COLLATE NOCASE);

CREATE TABLE IF NOT EXISTS bookmarks (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	url TEXT NOT NULL,
	canonical_url TEXT NOT NULL DEFAULT '',
	title TEXT NOT NULL DEFAULT '',
	description TEXT NOT NULL DEFAULT '',
	notes_md TEXT NOT NULL DEFAULT '',
	site_name TEXT NOT NULL DEFAULT '',
	author TEXT NOT NULL DEFAULT '',
	favicon_url TEXT NOT NULL DEFAULT '',
	image_url TEXT NOT NULL DEFAULT '',
	domain TEXT NOT NULL DEFAULT '',
	content_type TEXT NOT NULL DEFAULT 'article',
	reading_time_min INTEGER NOT NULL DEFAULT 0,
	word_count INTEGER NOT NULL DEFAULT 0,
	content_text TEXT NOT NULL DEFAULT '',
	collection_id INTEGER REFERENCES bookmark_collections(id) ON DELETE SET NULL,
	favorite INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'unread',
	source TEXT NOT NULL DEFAULT 'manual',
	metadata_status TEXT NOT NULL DEFAULT 'pending',
	metadata_error TEXT NOT NULL DEFAULT '',
	fetched_at TEXT NOT NULL DEFAULT '',
	link_status TEXT NOT NULL DEFAULT 'unknown',
	link_status_code INTEGER NOT NULL DEFAULT 0,
	link_final_url TEXT NOT NULL DEFAULT '',
	link_checked_at TEXT NOT NULL DEFAULT '',
	opened_count INTEGER NOT NULL DEFAULT 0,
	last_opened_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_bookmarks_canonical ON bookmarks(canonical_url) WHERE canonical_url <> '';
CREATE INDEX IF NOT EXISTS idx_bookmarks_collection ON bookmarks(collection_id);
CREATE INDEX IF NOT EXISTS idx_bookmarks_status ON bookmarks(status, created_at);
CREATE INDEX IF NOT EXISTS idx_bookmarks_favorite ON bookmarks(favorite, created_at);
CREATE INDEX IF NOT EXISTS idx_bookmarks_domain ON bookmarks(domain);
CREATE INDEX IF NOT EXISTS idx_bookmarks_content_type ON bookmarks(content_type);
CREATE INDEX IF NOT EXISTS idx_bookmarks_link_status ON bookmarks(link_status, link_checked_at);
CREATE INDEX IF NOT EXISTS idx_bookmarks_updated ON bookmarks(updated_at);

CREATE TABLE IF NOT EXISTS bookmark_highlights (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	bookmark_id INTEGER NOT NULL REFERENCES bookmarks(id) ON DELETE CASCADE,
	quote TEXT NOT NULL,
	note TEXT NOT NULL DEFAULT '',
	color TEXT NOT NULL DEFAULT '#fbf0dc',
	position INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_bookmark_highlights_bookmark ON bookmark_highlights(bookmark_id, position, id);
`,
	},
	{
		Version: 2,
		Name:    "bookmarks: nested collections (subfolders)",
		SQL: `
ALTER TABLE bookmark_collections ADD COLUMN parent_id INTEGER REFERENCES bookmark_collections(id) ON DELETE CASCADE;
DROP INDEX IF EXISTS idx_bookmark_collections_name;
CREATE UNIQUE INDEX IF NOT EXISTS idx_bookmark_collections_parent_name ON bookmark_collections(COALESCE(parent_id, 0), name COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS idx_bookmark_collections_parent ON bookmark_collections(parent_id);
`,
	},
}
