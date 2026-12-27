package search

import (
	"fmt"
	"strings"
)

const (
	// Internal module keys stored in search_docs. Clients and invoices share the
	// public "business" module but need separate rows because their IDs can
	// collide under UNIQUE(module, entity_id).
	internalBusinessClient  = "business_client"
	internalBusinessInvoice = "business_invoice"
)

const createSearchDocsSQL = `
CREATE TABLE IF NOT EXISTS search_docs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	module TEXT NOT NULL,
	entity_id INTEGER NOT NULL,
	title TEXT NOT NULL DEFAULT '',
	body TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL DEFAULT '',
	UNIQUE(module, entity_id)
);
CREATE INDEX IF NOT EXISTS idx_search_docs_module_updated ON search_docs(module, updated_at DESC);
`

const createSearchFTSSQL = `
CREATE VIRTUAL TABLE IF NOT EXISTS search_fts USING fts5(
	title,
	body,
	content='search_docs',
	content_rowid='id',
	tokenize='unicode61 remove_diacritics 2'
)
`

var ftsTriggerDDL = []string{
	`CREATE TRIGGER IF NOT EXISTS search_fts_ai AFTER INSERT ON search_docs BEGIN
		INSERT INTO search_fts(rowid, title, body) VALUES (new.id, new.title, new.body);
	END`,
	`CREATE TRIGGER IF NOT EXISTS search_fts_ad AFTER DELETE ON search_docs BEGIN
		INSERT INTO search_fts(search_fts, rowid, title, body) VALUES ('delete', old.id, old.title, old.body);
	END`,
	`CREATE TRIGGER IF NOT EXISTS search_fts_au AFTER UPDATE ON search_docs BEGIN
		INSERT INTO search_fts(search_fts, rowid, title, body) VALUES ('delete', old.id, old.title, old.body);
		INSERT INTO search_fts(rowid, title, body) VALUES (new.id, new.title, new.body);
	END`,
}

var ftsTriggerNames = []string{"search_fts_ai", "search_fts_ad", "search_fts_au"}

// sourceDef describes one indexed source table and how to copy its columns
// into search_docs.
type sourceDef struct {
	table      string
	module     string // internal module key stored in search_docs
	titleCol   string
	bodyCols   []string
	updatedCol string
}

var sourceDefs = []sourceDef{
	{
		table: "projects", module: "projects", titleCol: "name",
		bodyCols: []string{"description_md", "category", "status", "due_date"}, updatedCol: "updated_at",
	},
	{
		table: "tasks", module: "todos", titleCol: "title",
		bodyCols: []string{"description_md"}, updatedCol: "updated_at",
	},
	{
		table: "journal_entries", module: "journal", titleCol: "title",
		bodyCols: []string{"gratitude", "highlights", "challenges", "reflection_md"}, updatedCol: "updated_at",
	},
	{
		table: "goals", module: "goals", titleCol: "title",
		bodyCols: []string{"description_md", "category", "status", "target_date"}, updatedCol: "updated_at",
	},
	{
		table: "notes", module: "notes", titleCol: "title",
		bodyCols: []string{"body_md"}, updatedCol: "updated_at",
	},
	{
		table: "bookmarks", module: "bookmarks", titleCol: "title",
		bodyCols: []string{"url", "site_name", "description", "notes_md", "content_text"}, updatedCol: "updated_at",
	},
	{
		table: "media_entries", module: "media", titleCol: "title",
		bodyCols: []string{"creator", "description", "notes_md", "genres", "media_type", "status"}, updatedCol: "updated_at",
	},
	{
		table: "habits", module: "habits", titleCol: "name",
		bodyCols: []string{"notes"}, updatedCol: "updated_at",
	},
	{
		// clients has no archived_at column in the current schema.
		table: "clients", module: internalBusinessClient, titleCol: "name",
		bodyCols: []string{"company", "email", "phone", "address", "notes_md"}, updatedCol: "updated_at",
	},
	{
		// invoices uses notes_md (not notes).
		table: "invoices", module: internalBusinessInvoice, titleCol: "number",
		bodyCols: []string{"notes_md"}, updatedCol: "updated_at",
	},
	{
		table: "finance_transactions", module: "money", titleCol: "merchant",
		bodyCols: []string{"notes_md", "kind", "date", "currency"}, updatedCol: "updated_at",
	},
}

func sqlString(v string) string {
	return "'" + strings.ReplaceAll(v, "'", "''") + "'"
}

func coalesceCol(prefix, col string) string {
	return "COALESCE(" + prefix + col + ", '')"
}

func bodySQL(prefix string, cols []string) string {
	if len(cols) == 0 {
		return "''"
	}
	parts := make([]string, 0, len(cols))
	for _, col := range cols {
		parts = append(parts, coalesceCol(prefix, col))
	}
	return "TRIM(" + strings.Join(parts, " || ' ' || ") + ")"
}

func (d sourceDef) indexedCols() []string {
	cols := make([]string, 0, 1+len(d.bodyCols))
	cols = append(cols, d.titleCol)
	cols = append(cols, d.bodyCols...)
	return cols
}

func (d sourceDef) updateCols() []string {
	cols := d.indexedCols()
	cols = append(cols, d.updatedCol)
	return cols
}

func (d sourceDef) triggerNames() []string {
	return []string{
		"search_sync_" + d.table + "_ai",
		"search_sync_" + d.table + "_au",
		"search_sync_" + d.table + "_ad",
	}
}

// triggerDDL returns the source-table triggers that keep search_docs in sync.
// We use UPDATE + conditional INSERT instead of ON CONFLICT/UPSERT because
// SQLite does not allow UPSERT clauses inside triggers and INSERT OR REPLACE
// would change the search_docs rowid (breaking the external-content FTS row).
func (d sourceDef) triggerDDL() []string {
	names := d.triggerNames()
	mod := sqlString(d.module)
	newTitle := coalesceCol("new.", d.titleCol)
	newBody := bodySQL("new.", d.bodyCols)
	newUpdated := coalesceCol("new.", d.updatedCol)
	syncBody := fmt.Sprintf(`
		UPDATE search_docs SET title = %s, body = %s, updated_at = %s
		 WHERE module = %s AND entity_id = new.id;
		INSERT INTO search_docs(module, entity_id, title, body, updated_at)
		SELECT %s, new.id, %s, %s, %s
		 WHERE NOT EXISTS (SELECT 1 FROM search_docs WHERE module = %s AND entity_id = new.id);`,
		newTitle, newBody, newUpdated, mod,
		mod, newTitle, newBody, newUpdated, mod,
	)
	insertTrigger := fmt.Sprintf(
		"CREATE TRIGGER IF NOT EXISTS %s AFTER INSERT ON %s BEGIN%s\nEND",
		names[0], d.table, syncBody,
	)
	updateTrigger := fmt.Sprintf(
		"CREATE TRIGGER IF NOT EXISTS %s AFTER UPDATE OF %s ON %s BEGIN%s\nEND",
		names[1], strings.Join(d.updateCols(), ", "), d.table, syncBody,
	)
	deleteTrigger := fmt.Sprintf(
		`CREATE TRIGGER IF NOT EXISTS %s AFTER DELETE ON %s BEGIN
			DELETE FROM search_docs WHERE module = %s AND entity_id = old.id;
		END`,
		names[2], d.table, mod,
	)
	return []string{insertTrigger, updateTrigger, deleteTrigger}
}

func (d sourceDef) deleteDocsSQL() string {
	return fmt.Sprintf(`DELETE FROM search_docs WHERE module = %s`, sqlString(d.module))
}

func (d sourceDef) backfillSQL() string {
	return fmt.Sprintf(
		`INSERT INTO search_docs(module, entity_id, title, body, updated_at)
		 SELECT %s, id, %s, %s, %s FROM %s`,
		sqlString(d.module),
		coalesceCol("", d.titleCol),
		bodySQL("", d.bodyCols),
		coalesceCol("", d.updatedCol),
		d.table,
	)
}
