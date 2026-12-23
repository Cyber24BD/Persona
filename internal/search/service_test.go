package search

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"persona/internal/store"
)

const testTS = "2026-12-23T10:00:00Z"

const testSchemaSQL = `
CREATE TABLE IF NOT EXISTS projects (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	description_md TEXT NOT NULL DEFAULT '',
	category TEXT NOT NULL DEFAULT 'General',
	status TEXT NOT NULL DEFAULT 'active',
	start_date TEXT NOT NULL DEFAULT '',
	due_date TEXT NOT NULL DEFAULT '',
	client_id INTEGER NOT NULL DEFAULT 0,
	pinned INTEGER NOT NULL DEFAULT 0,
	archived_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS tasks (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	project_id INTEGER,
	title TEXT NOT NULL,
	description_md TEXT NOT NULL DEFAULT '',
	due_date TEXT NOT NULL DEFAULT '',
	priority INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'open',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	archived_at TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS journal_entries (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	entry_date TEXT NOT NULL,
	title TEXT NOT NULL DEFAULT '',
	gratitude TEXT NOT NULL DEFAULT '',
	highlights TEXT NOT NULL DEFAULT '',
	challenges TEXT NOT NULL DEFAULT '',
	reflection_md TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS goals (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	title TEXT NOT NULL,
	description_md TEXT NOT NULL DEFAULT '',
	category TEXT NOT NULL DEFAULT '',
	period TEXT NOT NULL DEFAULT 'custom',
	start_date TEXT NOT NULL DEFAULT '',
	target_date TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'active',
	progress INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS notes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	title TEXT NOT NULL DEFAULT '',
	body_md TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	archived_at TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS habits (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT 'build',
	notes TEXT NOT NULL DEFAULT '',
	archived_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS clients (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	company TEXT NOT NULL DEFAULT '',
	email TEXT NOT NULL DEFAULT '',
	phone TEXT NOT NULL DEFAULT '',
	address TEXT NOT NULL DEFAULT '',
	notes_md TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS invoices (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	number TEXT NOT NULL UNIQUE,
	issue_date TEXT NOT NULL,
	due_date TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'draft',
	notes_md TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
`

func newTestStore(t *testing.T, allTables bool) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "search.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if allTables {
		if _, err := st.DB().Exec(testSchemaSQL); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

func mustExec(t *testing.T, st *store.Store, query string, args ...any) int64 {
	t.Helper()
	res, err := st.DB().Exec(query, args...)
	if err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
	id, _ := res.LastInsertId()
	return id
}

func searchHits(t *testing.T, svc *Service, query string, opts Options) []Hit {
	t.Helper()
	hits, err := svc.Search(query, opts)
	if err != nil {
		t.Fatalf("search %q: %v", query, err)
	}
	return hits
}

func TestSearchRankedTitleAndSnippet(t *testing.T) {
	st := newTestStore(t, true)
	mustExec(t, st, `INSERT INTO projects(name, description_md, created_at, updated_at) VALUES(?, ?, ?, ?)`,
		"Design handbook", "general notes", testTS, "2026-12-20T10:00:00Z")
	mustExec(t, st, `INSERT INTO projects(name, description_md, created_at, updated_at) VALUES(?, ?, ?, ?)`,
		"Handbook", "mentions design deep in the body", testTS, "2026-12-22T10:00:00Z")

	svc := New(st)
	hits := searchHits(t, svc, "design", Options{})
	if len(hits) != 2 {
		t.Fatalf("got %d hits, want 2: %+v", len(hits), hits)
	}
	if hits[0].Module != "projects" || hits[0].Title != "Design handbook" {
		t.Fatalf("title match should rank first, got %+v", hits[0])
	}
	if hits[0].Score <= hits[1].Score && svc.FTSEnabled() {
		t.Fatalf("expected higher title score, got %+v", hits)
	}
	for _, h := range hits {
		if h.Snippet == "" {
			t.Errorf("missing snippet: %+v", h)
		}
		if strings.ContainsAny(h.Snippet, "\r\n") {
			t.Errorf("snippet has newline: %q", h.Snippet)
		}
	}
	if !strings.Contains(strings.ToLower(hits[0].Snippet), "general notes") &&
		!strings.Contains(strings.ToLower(hits[0].Snippet), "design") {
		t.Errorf("unexpected title snippet: %q", hits[0].Snippet)
	}
	if !strings.Contains(strings.ToLower(hits[1].Snippet), "design") {
		t.Errorf("body snippet should contain match: %q", hits[1].Snippet)
	}
}

func TestSearchMultiWordPrefixSpecialAndEmpty(t *testing.T) {
	st := newTestStore(t, true)
	mustExec(t, st, `INSERT INTO notes(title, body_md, created_at, updated_at) VALUES(?, ?, ?, ?)`,
		"Flower gardening guide", "Growing tomatoes in spring", testTS, testTS)
	mustExec(t, st, `INSERT INTO notes(title, body_md, created_at, updated_at) VALUES(?, ?, ?, ?)`,
		"Mixed symbols", "a b c d", testTS, testTS)
	svc := New(st)

	hits := searchHits(t, svc, "flow gar", Options{Module: "notes"})
	if len(hits) != 1 || hits[0].Title != "Flower gardening guide" {
		t.Fatalf("multi-word prefix search = %+v", hits)
	}
	// Queries containing FTS syntax characters must never error.
	for _, q := range []string{`a"b (c) -d`, `"unterminated`, `NEAR(foo bar)`, `*`, `()`, `---`} {
		if _, err := svc.Search(q, Options{}); err != nil {
			t.Fatalf("special query %q errored: %v", q, err)
		}
	}
	hits = searchHits(t, svc, `a"b (c) -d`, Options{Module: "notes"})
	if len(hits) != 1 || hits[0].Title != "Mixed symbols" {
		t.Fatalf("special char query should match safe tokens, got %+v", hits)
	}
	if empty, err := svc.Search("   ", Options{}); err != nil || len(empty) != 0 {
		t.Fatalf("blank search = %+v, err = %v", empty, err)
	}
	if none := searchHits(t, svc, "zzzz-no-match", Options{}); len(none) != 0 {
		t.Fatalf("no-match search = %+v", none)
	}
}

func TestTriggersKeepIndexFreshForAllSources(t *testing.T) {
	st := newTestStore(t, true)
	svc := New(st)

	type sourceCase struct {
		table    string
		module   string
		subtitle string
		insert   func(tokenTitle, tokenBody string) int64
		update   func(id int64, tokenTitle, tokenBody string)
		del      func(id int64)
	}

	cases := []sourceCase{
		{
			table: "projects", module: "projects", subtitle: "Project",
			insert: func(title, body string) int64 {
				return mustExec(t, st, `INSERT INTO projects(name, description_md, created_at, updated_at) VALUES(?, ?, ?, ?)`, title, body, testTS, testTS)
			},
			update: func(id int64, title, body string) {
				mustExec(t, st, `UPDATE projects SET name = ?, description_md = ?, updated_at = ? WHERE id = ?`, title, body, "2026-12-23T11:00:00Z", id)
			},
			del: func(id int64) { mustExec(t, st, `DELETE FROM projects WHERE id = ?`, id) },
		},
		{
			table: "tasks", module: "todos", subtitle: "Todo",
			insert: func(title, body string) int64 {
				return mustExec(t, st, `INSERT INTO tasks(title, description_md, created_at, updated_at) VALUES(?, ?, ?, ?)`, title, body, testTS, testTS)
			},
			update: func(id int64, title, body string) {
				mustExec(t, st, `UPDATE tasks SET title = ?, description_md = ?, updated_at = ? WHERE id = ?`, title, body, "2026-12-23T11:00:00Z", id)
			},
			del: func(id int64) { mustExec(t, st, `DELETE FROM tasks WHERE id = ?`, id) },
		},
		{
			table: "journal_entries", module: "journal", subtitle: "Journal",
			insert: func(title, body string) int64 {
				return mustExec(t, st, `INSERT INTO journal_entries(entry_date, title, gratitude, created_at, updated_at) VALUES(?, ?, ?, ?, ?)`,
					"2026-12-21", title, body, testTS, testTS)
			},
			update: func(id int64, title, body string) {
				mustExec(t, st, `UPDATE journal_entries SET title = ?, gratitude = ?, updated_at = ? WHERE id = ?`, title, body, "2026-12-23T11:00:00Z", id)
			},
			del: func(id int64) { mustExec(t, st, `DELETE FROM journal_entries WHERE id = ?`, id) },
		},
		{
			table: "goals", module: "goals", subtitle: "Goal",
			insert: func(title, body string) int64 {
				return mustExec(t, st, `INSERT INTO goals(title, description_md, created_at, updated_at) VALUES(?, ?, ?, ?)`, title, body, testTS, testTS)
			},
			update: func(id int64, title, body string) {
				mustExec(t, st, `UPDATE goals SET title = ?, description_md = ?, updated_at = ? WHERE id = ?`, title, body, "2026-12-23T11:00:00Z", id)
			},
			del: func(id int64) { mustExec(t, st, `DELETE FROM goals WHERE id = ?`, id) },
		},
		{
			table: "notes", module: "notes", subtitle: "Note",
			insert: func(title, body string) int64 {
				return mustExec(t, st, `INSERT INTO notes(title, body_md, created_at, updated_at) VALUES(?, ?, ?, ?)`, title, body, testTS, testTS)
			},
			update: func(id int64, title, body string) {
				mustExec(t, st, `UPDATE notes SET title = ?, body_md = ?, updated_at = ? WHERE id = ?`, title, body, "2026-12-23T11:00:00Z", id)
			},
			del: func(id int64) { mustExec(t, st, `DELETE FROM notes WHERE id = ?`, id) },
		},
		{
			table: "habits", module: "habits", subtitle: "Habit",
			insert: func(title, body string) int64 {
				return mustExec(t, st, `INSERT INTO habits(name, notes, created_at, updated_at) VALUES(?, ?, ?, ?)`, title, body, testTS, testTS)
			},
			update: func(id int64, title, body string) {
				mustExec(t, st, `UPDATE habits SET name = ?, notes = ?, updated_at = ? WHERE id = ?`, title, body, "2026-12-23T11:00:00Z", id)
			},
			del: func(id int64) { mustExec(t, st, `DELETE FROM habits WHERE id = ?`, id) },
		},
		{
			table: "clients", module: "business", subtitle: "Client",
			insert: func(title, body string) int64 {
				return mustExec(t, st, `INSERT INTO clients(name, company, notes_md, created_at, updated_at) VALUES(?, ?, ?, ?, ?)`, title, "Acme", body, testTS, testTS)
			},
			update: func(id int64, title, body string) {
				mustExec(t, st, `UPDATE clients SET name = ?, notes_md = ?, updated_at = ? WHERE id = ?`, title, body, "2026-12-23T11:00:00Z", id)
			},
			del: func(id int64) { mustExec(t, st, `DELETE FROM clients WHERE id = ?`, id) },
		},
		{
			table: "invoices", module: "business", subtitle: "Invoice",
			insert: func(title, body string) int64 {
				return mustExec(t, st, `INSERT INTO invoices(number, issue_date, status, notes_md, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`,
					title, "2026-12-21", "draft", body, testTS, testTS)
			},
			update: func(id int64, title, body string) {
				mustExec(t, st, `UPDATE invoices SET number = ?, notes_md = ?, updated_at = ? WHERE id = ?`, title, body, "2026-12-23T11:00:00Z", id)
			},
			del: func(id int64) { mustExec(t, st, `DELETE FROM invoices WHERE id = ?`, id) },
		},
	}

	for i, tc := range cases {
		oldTitle := fmt.Sprintf("zq%soldtitle%d", tc.table, i)
		oldBody := fmt.Sprintf("zq%soldbody%d", tc.table, i)
		newTitle := fmt.Sprintf("zx%snewtitle%d", tc.table, i)
		newBody := fmt.Sprintf("zx%snewbody%d", tc.table, i)

		id := tc.insert(oldTitle, oldBody)
		for _, token := range []string{oldTitle, oldBody} {
			hits := searchHits(t, svc, token, Options{Module: tc.module})
			if len(hits) != 1 {
				t.Fatalf("%s insert: token %q -> %+v", tc.table, token, hits)
			}
			if !strings.HasPrefix(hits[0].Subtitle, tc.subtitle) {
				t.Errorf("%s subtitle = %q, want prefix %q", tc.table, hits[0].Subtitle, tc.subtitle)
			}
			if hits[0].Module != tc.module {
				t.Errorf("%s module = %q, want %q", tc.table, hits[0].Module, tc.module)
			}
			if hits[0].ID != id {
				t.Errorf("%s hit id = %d, want %d", tc.table, hits[0].ID, id)
			}
		}

		tc.update(id, newTitle, newBody)
		for _, token := range []string{oldTitle, oldBody} {
			if hits := searchHits(t, svc, token, Options{}); len(hits) != 0 {
				t.Fatalf("%s update: stale token %q still returned %+v", tc.table, token, hits)
			}
		}
		for _, token := range []string{newTitle, newBody} {
			if hits := searchHits(t, svc, token, Options{}); len(hits) != 1 {
				t.Fatalf("%s update: token %q -> %+v", tc.table, token, hits)
			}
		}

		tc.del(id)
		if hits := searchHits(t, svc, newTitle, Options{}); len(hits) != 0 {
			t.Fatalf("%s delete: token %q still returned %+v", tc.table, newTitle, hits)
		}
	}
}

func TestBackfillAndArchivedFilters(t *testing.T) {
	st := newTestStore(t, true)
	token := "zarchtoken"
	// Active rows.
	mustExec(t, st, `INSERT INTO projects(name, created_at, updated_at) VALUES(?, ?, ?)`, "Active "+token, testTS, testTS)
	mustExec(t, st, `INSERT INTO tasks(title, status, created_at, updated_at) VALUES(?, 'open', ?, ?)`, "Active "+token, testTS, testTS)
	mustExec(t, st, `INSERT INTO notes(title, created_at, updated_at) VALUES(?, ?, ?)`, "Active "+token, testTS, testTS)
	mustExec(t, st, `INSERT INTO habits(name, created_at, updated_at) VALUES(?, ?, ?)`, "Active "+token, testTS, testTS)
	mustExec(t, st, `INSERT INTO goals(title, status, created_at, updated_at) VALUES(?, 'active', ?, ?)`, "Active "+token, testTS, testTS)
	// Archived rows (created before the first Ensure, so backfill must preserve
	// them in search_docs while queries filter them out).
	mustExec(t, st, `INSERT INTO projects(name, archived_at, created_at, updated_at) VALUES(?, ?, ?, ?)`, "Archived "+token, testTS, testTS, testTS)
	mustExec(t, st, `INSERT INTO tasks(title, status, archived_at, created_at, updated_at) VALUES(?, 'open', ?, ?, ?)`, "Archived "+token, testTS, testTS, testTS)
	mustExec(t, st, `INSERT INTO notes(title, archived_at, created_at, updated_at) VALUES(?, ?, ?, ?)`, "Archived "+token, testTS, testTS, testTS)
	mustExec(t, st, `INSERT INTO habits(name, archived_at, created_at, updated_at) VALUES(?, ?, ?, ?)`, "Archived "+token, testTS, testTS, testTS)
	mustExec(t, st, `INSERT INTO goals(title, status, created_at, updated_at) VALUES(?, 'archived', ?, ?)`, "Archived "+token, testTS, testTS)

	svc := New(st)
	hits := searchHits(t, svc, token, Options{})
	if len(hits) != 5 {
		t.Fatalf("got %d active hits, want 5: %+v", len(hits), hits)
	}
	for _, h := range hits {
		if strings.HasPrefix(h.Title, "Archived") {
			t.Errorf("archived hit leaked: %+v", h)
		}
	}
	for _, mod := range []string{"projects", "todos", "notes", "habits", "goals"} {
		filtered := searchHits(t, svc, token, Options{Module: mod})
		if len(filtered) != 1 {
			t.Errorf("module %s returned %d hits, want 1 active: %+v", mod, len(filtered), filtered)
		}
	}
	// Updating an archived row must keep it indexed but still excluded.
	mustExec(t, st, `UPDATE notes SET archived_at = '', updated_at = ? WHERE title LIKE 'Archived%'`, "2026-12-23T12:00:00Z")
	if got := len(searchHits(t, svc, token, Options{Module: "notes"})); got != 2 {
		t.Fatalf("unarchived note should appear, got %d", got)
	}
}

func TestBusinessFilterAndSubtitles(t *testing.T) {
	st := newTestStore(t, true)
	clientID := mustExec(t, st, `INSERT INTO clients(name, company, notes_md, created_at, updated_at) VALUES(?, ?, ?, ?, ?)`,
		"Acme Design Studio", "Acme", "sharedtoken", testTS, testTS)
	invoiceID := mustExec(t, st, `INSERT INTO invoices(number, issue_date, due_date, status, notes_md, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		"INV-2026-0001", "2026-12-01", "2026-12-15", "sent", "sharedtoken", testTS, testTS)
	svc := New(st)

	hits := searchHits(t, svc, "sharedtoken", Options{Module: "business"})
	if len(hits) != 2 {
		t.Fatalf("business filter got %+v", hits)
	}
	var sawClient, sawInvoice bool
	for _, h := range hits {
		if h.Module != "business" {
			t.Errorf("public module = %q, want business", h.Module)
		}
		switch h.Title {
		case "Acme Design Studio":
			sawClient = true
			if h.ID != clientID {
				t.Errorf("client id = %d, want %d", h.ID, clientID)
			}
			if h.Subtitle != "Client · Acme" {
				t.Errorf("client subtitle = %q", h.Subtitle)
			}
		case "INV-2026-0001":
			sawInvoice = true
			if h.ID != invoiceID {
				t.Errorf("invoice id = %d, want %d", h.ID, invoiceID)
			}
			if h.Subtitle != "Invoice · INV-2026-0001 · sent" {
				t.Errorf("invoice subtitle = %q", h.Subtitle)
			}
			if h.Date != "2026-12-15" {
				t.Errorf("invoice date = %q", h.Date)
			}
		default:
			t.Errorf("unexpected business hit: %+v", h)
		}
	}
	if !sawClient || !sawInvoice {
		t.Fatalf("business hits missing client/invoice: %+v", hits)
	}
	if hits := searchHits(t, svc, "sharedtoken", Options{Module: "projects"}); len(hits) != 0 {
		t.Fatalf("projects filter should be empty, got %+v", hits)
	}
	if hits := searchHits(t, svc, "sharedtoken", Options{Module: "unknown"}); len(hits) != 0 {
		t.Fatalf("unknown filter should be empty, got %+v", hits)
	}
}

func TestLimitSnippetAndBulkSingleConnection(t *testing.T) {
	st := newTestStore(t, true)
	tx, err := st.DB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 500; i++ {
		if _, err := tx.Exec(`INSERT INTO notes(title, body_md, created_at, updated_at) VALUES(?, ?, ?, ?)`,
			fmt.Sprintf("Bulk note %d", i),
			fmt.Sprintf("bulkneedle **bold**\nline <b>html</b> item %d", i),
			testTS, fmt.Sprintf("2026-12-23T10:%02d:%02dZ", i/60, i%60)); err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	svc := New(st)
	start := time.Now()
	if err := svc.Ensure(); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 20*time.Second {
		t.Fatalf("bulk ensure took too long: %v", elapsed)
	}
	var docs int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM search_docs WHERE module = 'notes'`).Scan(&docs); err != nil {
		t.Fatal(err)
	}
	if docs != 500 {
		t.Fatalf("backfilled %d docs, want 500", docs)
	}

	hits := searchHits(t, svc, "bulkneedle", Options{})
	if len(hits) != 20 {
		t.Fatalf("default limit got %d hits, want 20", len(hits))
	}
	if got := len(searchHits(t, svc, "bulkneedle", Options{Limit: 2})); got != 2 {
		t.Fatalf("limit 2 got %d", got)
	}
	if got := len(searchHits(t, svc, "bulkneedle", Options{Limit: 500, Module: "notes"})); got != 50 {
		t.Fatalf("limit cap got %d, want 50", got)
	}
	snippet := hits[0].Snippet
	if snippet == "" {
		t.Fatal("expected non-empty snippet")
	}
	if strings.ContainsAny(snippet, "\r\n") || strings.Contains(snippet, "<b>") || strings.Contains(snippet, "**") {
		t.Errorf("snippet was not cleaned: %q", snippet)
	}
	if !strings.Contains(strings.ToLower(snippet), "bulkneedle") {
		t.Errorf("snippet should include match: %q", snippet)
	}
	if n := len([]rune(snippet)); n > 160 {
		t.Errorf("snippet too long (%d runes): %q", n, snippet)
	}
}

func TestMissingSourceTableTolerance(t *testing.T) {
	// Only the projects table exists.
	st, err := store.Open(filepath.Join(t.TempDir(), "partial.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if _, err := st.DB().Exec(`CREATE TABLE projects (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		description_md TEXT NOT NULL DEFAULT '',
		category TEXT NOT NULL DEFAULT 'General',
		status TEXT NOT NULL DEFAULT 'active',
		start_date TEXT NOT NULL DEFAULT '',
		due_date TEXT NOT NULL DEFAULT '',
		client_id INTEGER NOT NULL DEFAULT 0,
		pinned INTEGER NOT NULL DEFAULT 0,
		archived_at TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	mustExec(t, st, `INSERT INTO projects(name, description_md, created_at, updated_at) VALUES(?, ?, ?, ?)`,
		"Only project", "partialtok body", testTS, testTS)
	svc := New(st)
	if hits := searchHits(t, svc, "partialtok", Options{}); len(hits) != 1 || hits[0].Module != "projects" {
		t.Fatalf("partial schema search = %+v", hits)
	}
	// No source tables at all must still not error.
	empty, err := store.Open(filepath.Join(t.TempDir(), "empty.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = empty.Close() })
	emptySvc := New(empty)
	if hits := searchHits(t, emptySvc, "anything", Options{}); len(hits) != 0 {
		t.Fatalf("empty schema search = %+v", hits)
	}
}

func TestRebuildAfterSearchTablesDropped(t *testing.T) {
	st := newTestStore(t, true)
	mustExec(t, st, `INSERT INTO projects(name, description_md, created_at, updated_at) VALUES(?, ?, ?, ?)`,
		"Initial project", "beforetok", testTS, testTS)
	svc := New(st)
	if hits := searchHits(t, svc, "beforetok", Options{}); len(hits) != 1 {
		t.Fatalf("initial search = %+v", hits)
	}

	// Simulate a restored/old database that lacks the central search tables
	// and triggers, while the cached Service instance is reused.
	for _, def := range sourceDefs {
		for _, name := range def.triggerNames() {
			if _, err := st.DB().Exec(`DROP TRIGGER IF EXISTS ` + name); err != nil {
				t.Fatal(err)
			}
		}
	}
	dropFTSTriggers(st.DB())
	if _, err := st.DB().Exec(`DROP TABLE IF EXISTS search_fts`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`DROP TABLE IF EXISTS search_docs`); err != nil {
		t.Fatal(err)
	}
	mustExec(t, st, `INSERT INTO projects(name, description_md, created_at, updated_at) VALUES(?, ?, ?, ?)`,
		"After drop project", "aftertok", testTS, testTS)

	if hits := searchHits(t, svc, "aftertok", Options{}); len(hits) != 1 {
		t.Fatalf("search after drop = %+v", hits)
	}
	if hits := searchHits(t, svc, "beforetok", Options{}); len(hits) != 1 {
		t.Fatalf("old row was not re-backed after rebuild: %+v", hits)
	}
}

func TestEnsureFastPathAndSchemaChangeDetection(t *testing.T) {
	st := newTestStore(t, true)
	mustExec(t, st, `INSERT INTO notes(title, body_md, created_at, updated_at) VALUES(?, ?, ?, ?)`,
		"Fast path note", "pathtoken", testTS, testTS)
	svc := New(st)
	if err := svc.Ensure(); err != nil {
		t.Fatal(err)
	}
	initialSchema := svc.schemaCache
	if initialSchema == 0 {
		t.Fatal("expected cached schema version after Ensure")
	}

	// Mutate the derived index directly: a repeated Ensure that takes the fast
	// path must not rebuild it from source.
	mustExec(t, st, `UPDATE search_docs SET title = 'Sentinel' WHERE module = 'notes'`)
	for i := 0; i < 25; i++ {
		if err := svc.Ensure(); err != nil {
			t.Fatal(err)
		}
	}
	var title string
	if err := st.DB().QueryRow(`SELECT title FROM search_docs WHERE module = 'notes'`).Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != "Sentinel" {
		t.Fatalf("repeated Ensure rebuilt search_docs unexpectedly: title=%q", title)
	}
	if svc.schemaCache != initialSchema {
		t.Fatalf("schema cache changed without DDL: %d -> %d", initialSchema, svc.schemaCache)
	}

	// DDL (here a dropped source trigger) changes PRAGMA schema_version, so the
	// cache is invalidated, the trigger is recreated and the index is rebuilt.
	mustExec(t, st, `DROP TRIGGER search_sync_notes_au`)
	if err := svc.Ensure(); err != nil {
		t.Fatal(err)
	}
	if err := st.DB().QueryRow(`SELECT title FROM search_docs WHERE module = 'notes'`).Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != "Fast path note" {
		t.Fatalf("schema change did not rebuild index: title=%q", title)
	}
	var trigger int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='trigger' AND name='search_sync_notes_au'`).Scan(&trigger); err != nil {
		t.Fatal(err)
	}
	if trigger != 1 {
		t.Fatalf("missing trigger was not recreated (n=%d)", trigger)
	}
	if svc.schemaCache == initialSchema {
		t.Fatal("expected schema cache to refresh after DDL")
	}
}

func TestLargeDatasetEnsureAndSearch(t *testing.T) {
	st := newTestStore(t, true)
	const count = 12000
	tx, err := st.DB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	stmt, err := tx.Prepare(`INSERT INTO notes(title, body_md, created_at, updated_at) VALUES(?, ?, ?, ?)`)
	if err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	for i := 0; i < count; i++ {
		if _, err := stmt.Exec(
			fmt.Sprintf("Large dataset note %d", i),
			fmt.Sprintf("largetoken body for item %d with some searchable words", i),
			testTS, testTS,
		); err != nil {
			_ = stmt.Close()
			_ = tx.Rollback()
			t.Fatal(err)
		}
	}
	if err := stmt.Close(); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	svc := New(st)
	start := time.Now()
	if err := svc.Ensure(); err != nil {
		t.Fatal(err)
	}
	ensureElapsed := time.Since(start)
	if ensureElapsed > 25*time.Second {
		t.Fatalf("12000-doc ensure took too long: %v", ensureElapsed)
	}
	var docs int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM search_docs WHERE module = 'notes'`).Scan(&docs); err != nil {
		t.Fatal(err)
	}
	if docs != count {
		t.Fatalf("backfilled %d docs, want %d", docs, count)
	}

	searchStart := time.Now()
	for i := 0; i < 20; i++ {
		hits, err := svc.Search("largetoken", Options{Limit: 20})
		if err != nil {
			t.Fatal(err)
		}
		if len(hits) != 20 {
			t.Fatalf("search %d returned %d hits, want 20", i, len(hits))
		}
	}
	searchElapsed := time.Since(searchStart)
	if searchElapsed > 10*time.Second {
		t.Fatalf("20 searches over 12000 docs took too long: %v", searchElapsed)
	}
	t.Logf("12000 docs: ensure=%v, 20 searches=%v (fts=%v)", ensureElapsed, searchElapsed, svc.FTSEnabled())
}

func TestRebuildAfterStoreReplaceDatabase(t *testing.T) {
	st := newTestStore(t, true)
	mustExec(t, st, `INSERT INTO projects(name, created_at, updated_at) VALUES(?, ?, ?)`, "Original", testTS, testTS)
	svc := New(st)
	if hits := searchHits(t, svc, "restoredtok", Options{}); len(hits) != 0 {
		t.Fatalf("unexpected restored token before restore: %+v", hits)
	}

	// Build an older backup database without search tables, then restore it into
	// the same Store pointer while the Service stays cached.
	restoredPath := filepath.Join(t.TempDir(), "restored.db")
	oldStore, err := store.Open(filepath.Join(t.TempDir(), "old.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := oldStore.DB().Exec(testSchemaSQL); err != nil {
		_ = oldStore.Close()
		t.Fatal(err)
	}
	mustExec(t, oldStore, `INSERT INTO projects(name, description_md, created_at, updated_at) VALUES(?, ?, ?, ?)`,
		"Restored project", "restoredtok body", testTS, testTS)
	escaped := strings.ReplaceAll(filepath.ToSlash(restoredPath), "'", "''")
	if _, err := oldStore.DB().Exec(`VACUUM INTO '` + escaped + `'`); err != nil {
		_ = oldStore.Close()
		t.Fatal(err)
	}
	_ = oldStore.Close()
	if _, err := os.Stat(restoredPath); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceDatabase(restoredPath); err != nil {
		t.Fatal(err)
	}
	if hits := searchHits(t, svc, "restoredtok", Options{}); len(hits) != 1 || hits[0].Title != "Restored project" {
		t.Fatalf("search after ReplaceDatabase = %+v", hits)
	}
	if hits := searchHits(t, svc, "Original", Options{}); len(hits) != 0 {
		t.Fatalf("old row survived restored database: %+v", hits)
	}
}
