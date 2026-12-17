package store

import (
	"database/sql"
	"fmt"
)

// Migration is one versioned SQL change owned by the core or by a module.
type Migration struct {
	Version int
	Name    string
	SQL     string
}

var coreMigrations = []Migration{
	{
		Version: 1,
		Name:    "core: settings, tags, attachments, activity",
		SQL: `
CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tags (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	color TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS tag_links (
	tag_id INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
	entity_module TEXT NOT NULL,
	entity_id INTEGER NOT NULL,
	PRIMARY KEY (tag_id, entity_module, entity_id)
);

CREATE INDEX IF NOT EXISTS idx_tag_links_entity ON tag_links(entity_module, entity_id);

CREATE TABLE IF NOT EXISTS attachments (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	owner_module TEXT NOT NULL,
	owner_id INTEGER NOT NULL,
	file_name TEXT NOT NULL,
	stored_name TEXT NOT NULL,
	mime TEXT NOT NULL DEFAULT '',
	size_bytes INTEGER NOT NULL DEFAULT 0,
	sha256 TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_attachments_owner ON attachments(owner_module, owner_id);

CREATE TABLE IF NOT EXISTS activity_log (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	entity_module TEXT NOT NULL,
	entity_id INTEGER NOT NULL,
	kind TEXT NOT NULL DEFAULT '',
	message TEXT NOT NULL DEFAULT '',
	actor TEXT NOT NULL DEFAULT 'user',
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_activity_entity ON activity_log(entity_module, entity_id);
`,
	},
}

const schemaMigrationsDDL = `
CREATE TABLE IF NOT EXISTS schema_migrations (
	module TEXT NOT NULL,
	version INTEGER NOT NULL,
	applied_at TEXT NOT NULL,
	PRIMARY KEY (module, version)
);
`

// MigrateCore applies the core table migrations.
func (s *Store) MigrateCore() error {
	return s.applyMigrations("core", coreMigrations)
}

// ApplyModuleMigrations applies a module's migrations. Each module is tracked
// independently in schema_migrations.
func (s *Store) ApplyModuleMigrations(module string, migrations []Migration) error {
	return s.applyMigrations(module, migrations)
}

func (s *Store) applyMigrations(module string, migrations []Migration) error {
	if _, err := s.db.Exec(schemaMigrationsDDL); err != nil {
		return fmt.Errorf("schema_migrations: %w", err)
	}
	var current int
	if err := s.db.QueryRow(
		`SELECT COALESCE(MAX(version), 0) FROM schema_migrations WHERE module = ?`, module,
	).Scan(&current); err != nil {
		return fmt.Errorf("read %s schema version: %w", module, err)
	}
	for _, m := range migrations {
		if m.Version <= current {
			continue
		}
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(m.SQL); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %s#%d (%s): %w", module, m.Version, m.Name, err)
		}
		if _, err := tx.Exec(
			`INSERT INTO schema_migrations(module, version, applied_at) VALUES(?, ?, ?)`,
			module, m.Version, now(),
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %s#%d: %w", module, m.Version, err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// AppliedMigrations returns the number of applied migrations across all modules.
func (s *Store) AppliedMigrations() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&n)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return n, err
}
