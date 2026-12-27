package search

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"persona/internal/store"
)

// Options controls a workspace search.
type Options struct {
	Module string `json:"module"`
	Limit  int    `json:"limit"`
}

// Hit is one ranked workspace result. Module is the public module key used by
// the UI: projects, todos, journal, goals, notes, habits or business.
type Hit struct {
	Module   string  `json:"module"`
	ID       int64   `json:"id"`
	Title    string  `json:"title"`
	Subtitle string  `json:"subtitle"`
	Date     string  `json:"date"`
	Snippet  string  `json:"snippet"`
	Score    float64 `json:"score"`
}

// Service owns the central search_docs index, its FTS5 virtual table and the
// source-sync triggers. It is safe for concurrent use and lazily initializes
// itself against the shared SQLite store.
type Service struct {
	st *store.Store
	mu sync.Mutex

	initialized  bool
	ftsChecked   bool
	ftsOn        bool
	epoch        uint64
	schemaCache  int
	sourceTables map[string]bool
}

// New creates a search service over the shared store. Nothing is read or
// written until Ensure or the first Search.
func New(st *store.Store) *Service {
	return &Service{st: st}
}

// FTSEnabled reports whether the service is currently using FTS5 (after
// Ensure/Search). When false, search transparently uses LIKE over search_docs.
func (s *Service) FTSEnabled() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ftsOn
}

// Ensure creates/repairs the search schema, triggers and index from source
// tables. It is cheap on subsequent calls: a sqlite_master read plus a store
// epoch check. If the database was restored/replaced (missing tables or new
// store epoch), the index is rebuilt.
func (s *Service) Ensure() error {
	if s == nil || s.st == nil {
		return errors.New("search is not configured")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ensureLocked()
}

func readSchema(db *sql.DB) (tables, triggers map[string]bool, err error) {
	rows, err := db.Query(`SELECT type, name FROM sqlite_master WHERE type IN ('table', 'trigger')`)
	if err != nil {
		return nil, nil, err
	}
	tables = map[string]bool{}
	triggers = map[string]bool{}
	for rows.Next() {
		var typ, name string
		if err := rows.Scan(&typ, &name); err != nil {
			_ = rows.Close()
			return nil, nil, err
		}
		if typ == "table" {
			tables[name] = true
		} else {
			triggers[name] = true
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, nil, err
	}
	return tables, triggers, nil
}

func ftsTableUsable(db *sql.DB) bool {
	rows, err := db.Query(`SELECT rowid FROM search_fts LIMIT 1`)
	if err != nil {
		return false
	}
	err = rows.Err()
	closeErr := rows.Close()
	return err == nil && closeErr == nil
}

func schemaVersion(db *sql.DB) (int, error) {
	var v int
	if err := db.QueryRow(`PRAGMA schema_version`).Scan(&v); err != nil {
		return 0, err
	}
	return v, nil
}

func dropFTSTriggers(db *sql.DB) {
	for _, name := range ftsTriggerNames {
		_, _ = db.Exec(`DROP TRIGGER IF EXISTS ` + name)
	}
}

func sameTableSet(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func (s *Service) ensureLocked() error {
	db := s.st.DB()
	if db == nil {
		return errors.New("search database is not available")
	}

	// Cheap fast path: once the schema, triggers and index are known-good, only
	// a schema change (DDL bumps PRAGMA schema_version) or a restored/reopened
	// database (new store epoch) requires another sqlite_master scan.
	epoch := s.st.Epoch()
	if s.initialized && s.ftsChecked && s.epoch == epoch && s.schemaCache != 0 {
		if sv, err := schemaVersion(db); err == nil && sv == s.schemaCache {
			return nil
		}
	}

	tables, triggers, err := readSchema(db)
	if err != nil {
		return fmt.Errorf("search schema check: %w", err)
	}

	// Probe FTS5 availability once. Builds without sqlite_fts5 fail here and
	// transparently use LIKE over search_docs instead.
	if !s.ftsChecked {
		s.ftsChecked = true
		if tables["search_fts"] {
			s.ftsOn = ftsTableUsable(db)
		} else {
			_, createErr := db.Exec(createSearchFTSSQL)
			s.ftsOn = createErr == nil
			if s.ftsOn {
				tables["search_fts"] = true
			}
		}
	}

	existingSources := map[string]bool{}
	for _, def := range sourceDefs {
		if tables[def.table] {
			existingSources[def.table] = true
		}
	}

	needs := !s.initialized || s.epoch != epoch || !tables["search_docs"]
	if !needs && !sameTableSet(s.sourceTables, existingSources) {
		// A source table appeared or disappeared; rebuild to add/remove its docs.
		needs = true
	}
	if !needs {
		for _, def := range sourceDefs {
			if !tables[def.table] {
				continue
			}
			for _, name := range def.triggerNames() {
				if !triggers[name] {
					needs = true
					break
				}
			}
			if needs {
				break
			}
		}
	}
	if !needs {
		if s.ftsOn {
			if !tables["search_fts"] {
				needs = true
			} else {
				for _, name := range ftsTriggerNames {
					if !triggers[name] {
						needs = true
						break
					}
				}
			}
		} else {
			// Plain build: make sure stale FTS triggers from an FTS-built DB
			// cannot break writes to search_docs.
			for _, name := range ftsTriggerNames {
				if triggers[name] {
					needs = true
					break
				}
			}
		}
	}
	if !needs {
		sv, err := schemaVersion(db)
		if err != nil {
			return fmt.Errorf("search schema version: %w", err)
		}
		s.sourceTables = existingSources
		s.epoch = epoch
		s.schemaCache = sv
		return nil
	}

	if _, err := db.Exec(createSearchDocsSQL); err != nil {
		return fmt.Errorf("create search_docs: %w", err)
	}

	if s.ftsOn && !tables["search_fts"] {
		if _, err := db.Exec(createSearchFTSSQL); err != nil {
			s.ftsOn = false
		} else {
			tables["search_fts"] = true
		}
	}
	// Drop FTS maintenance triggers during the full rebuild: backfilling tens
	// of thousands of rows would otherwise update the FTS index twice (once per
	// row through triggers, then again with the final 'rebuild').
	if s.ftsOn {
		dropFTSTriggers(db)
	}
	if !s.ftsOn {
		dropFTSTriggers(db)
		if tables["search_fts"] {
			// A backup made by an FTS-enabled build may contain the virtual
			// table; drop it when possible so writes/backups stay healthy.
			_, _ = db.Exec(`DROP TABLE IF EXISTS search_fts`)
		}
	}

	for _, def := range sourceDefs {
		if !tables[def.table] {
			continue
		}
		for _, stmt := range def.triggerDDL() {
			if _, err := db.Exec(stmt); err != nil {
				return fmt.Errorf("create %s search triggers: %w", def.table, err)
			}
		}
	}

	// Rebuild search_docs from source tables in one transaction. The FTS index
	// is rebuilt once afterwards and its triggers are then restored.
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("search rebuild begin: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM search_docs`); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("clear search_docs: %w", err)
	}
	for _, def := range sourceDefs {
		if !tables[def.table] {
			continue
		}
		if _, err := tx.Exec(def.backfillSQL()); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("backfill %s: %w", def.table, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("search rebuild commit: %w", err)
	}

	if s.ftsOn {
		if _, err := db.Exec(`INSERT INTO search_fts(search_fts) VALUES('rebuild')`); err != nil {
			// Keep working through LIKE if FTS rebuild fails.
			s.ftsOn = false
			dropFTSTriggers(db)
			_, _ = db.Exec(`DROP TABLE IF EXISTS search_fts`)
		} else {
			for _, stmt := range ftsTriggerDDL {
				if _, err := db.Exec(stmt); err != nil {
					s.ftsOn = false
					dropFTSTriggers(db)
					_, _ = db.Exec(`DROP TABLE IF EXISTS search_fts`)
					break
				}
			}
		}
	}

	sv, err := schemaVersion(db)
	if err != nil {
		return fmt.Errorf("search schema version: %w", err)
	}
	s.initialized = true
	s.epoch = epoch
	s.schemaCache = sv
	s.sourceTables = existingSources
	return nil
}

func normalizeModule(raw string) (string, bool) {
	m := strings.ToLower(strings.TrimSpace(raw))
	switch m {
	case "", "all":
		return "", true
	case "projects", "todos", "journal", "goals", "notes", "bookmarks", "media", "habits", "business", "money":
		return m, true
	default:
		return "", false
	}
}

func moduleQueryClause(module string) (string, any) {
	switch module {
	case "":
		return "", nil
	case "business":
		return " AND d.module IN ('business_client', 'business_invoice')", nil
	default:
		return " AND d.module = ?", module
	}
}

func archivedFilterSQL(sourceTables map[string]bool) string {
	clauses := make([]string, 0, 5)
	if sourceTables["projects"] {
		clauses = append(clauses, `(d.module != 'projects' OR NOT EXISTS (
			SELECT 1 FROM projects p WHERE p.id = d.entity_id AND p.archived_at != ''))`)
	}
	if sourceTables["tasks"] {
		clauses = append(clauses, `(d.module != 'todos' OR NOT EXISTS (
			SELECT 1 FROM tasks t WHERE t.id = d.entity_id AND t.archived_at != ''))`)
	}
	if sourceTables["notes"] {
		clauses = append(clauses, `(d.module != 'notes' OR NOT EXISTS (
			SELECT 1 FROM notes n WHERE n.id = d.entity_id AND n.archived_at != ''))`)
	}
	if sourceTables["bookmarks"] {
		clauses = append(clauses, `(d.module != 'bookmarks' OR NOT EXISTS (
			SELECT 1 FROM bookmarks b WHERE b.id = d.entity_id AND b.status = 'archived'))`)
	}
	if sourceTables["habits"] {
		clauses = append(clauses, `(d.module != 'habits' OR NOT EXISTS (
			SELECT 1 FROM habits h WHERE h.id = d.entity_id AND h.archived_at != ''))`)
	}
	if sourceTables["goals"] {
		clauses = append(clauses, `(d.module != 'goals' OR NOT EXISTS (
			SELECT 1 FROM goals g WHERE g.id = d.entity_id AND g.status = 'archived'))`)
	}
	return strings.Join(clauses, " AND ")
}

type candidate struct {
	docID          int64
	internalModule string
	entityID       int64
	title          string
	body           string
	updatedAt      string
	score          float64
}

func candidateLimit(limit int) int {
	n := limit*4 + 20
	if n < 60 {
		n = 60
	}
	if n > 260 {
		n = 260
	}
	if n < limit {
		n = limit
	}
	return n
}

func (s *Service) queryFTSCandidates(db *sql.DB, terms []string, module, archivedSQL string, limit int) ([]candidate, error) {
	q := `SELECT d.id, d.module, d.entity_id, d.title, d.body, d.updated_at,
		bm25(search_fts, 10.0, 1.0) AS rank
		FROM search_fts JOIN search_docs d ON d.id = search_fts.rowid
		WHERE search_fts MATCH ?`
	args := []any{ftsQuery(terms)}
	if clause, arg := moduleQueryClause(module); clause != "" {
		q += clause
		if arg != nil {
			args = append(args, arg)
		}
	}
	if archivedSQL != "" {
		q += " AND " + archivedSQL
	}
	q += ` ORDER BY rank ASC, d.updated_at DESC, d.id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	out := []candidate{}
	for rows.Next() {
		var c candidate
		var rank float64
		if err := rows.Scan(&c.docID, &c.internalModule, &c.entityID, &c.title, &c.body, &c.updatedAt, &rank); err != nil {
			_ = rows.Close()
			return nil, err
		}
		c.score = -rank
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) queryLikeCandidates(db *sql.DB, terms []string, module, archivedSQL string, limit int) ([]candidate, error) {
	titleLike := "%" + escapeLike(terms[0]) + "%"
	q := `SELECT d.id, d.module, d.entity_id, d.title, d.body, d.updated_at,
		CASE WHEN d.title LIKE ? ESCAPE '\' THEN 0 ELSE 1 END AS title_rank
		FROM search_docs d WHERE 1 = 1`
	args := []any{titleLike}
	if clause, arg := moduleQueryClause(module); clause != "" {
		q += clause
		if arg != nil {
			args = append(args, arg)
		}
	}
	for _, term := range terms {
		like := "%" + escapeLike(term) + "%"
		q += ` AND (d.title LIKE ? ESCAPE '\' OR d.body LIKE ? ESCAPE '\')`
		args = append(args, like, like)
	}
	if archivedSQL != "" {
		q += " AND " + archivedSQL
	}
	q += ` ORDER BY title_rank ASC, d.updated_at DESC, d.id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	out := []candidate{}
	for rows.Next() {
		var c candidate
		var titleRank int
		if err := rows.Scan(&c.docID, &c.internalModule, &c.entityID, &c.title, &c.body, &c.updatedAt, &titleRank); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if titleRank == 0 {
			c.score = 2.0
		} else {
			c.score = 1.0
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return out, nil
}

// Search returns unified ranked hits across the workspace. A blank query
// returns an empty slice. limit defaults to 20 and is capped at 50.
func (s *Service) Search(query string, opts Options) ([]Hit, error) {
	if s == nil || s.st == nil {
		return nil, errors.New("search is not configured")
	}
	raw := strings.TrimSpace(query)
	if raw == "" {
		return []Hit{}, nil
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	module, ok := normalizeModule(opts.Module)
	if !ok {
		return []Hit{}, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureLocked(); err != nil {
		return nil, err
	}

	db := s.st.DB()
	terms := queryTerms(raw)
	likeTerms := terms
	if len(likeTerms) == 0 {
		likeTerms = []string{raw}
	}
	highlightTerms := terms
	if len(highlightTerms) == 0 {
		highlightTerms = []string{raw}
	}
	archivedSQL := archivedFilterSQL(s.sourceTables)
	candLimit := candidateLimit(limit)

	var cands []candidate
	usedFTS := false
	if s.ftsOn && len(terms) > 0 {
		if got, err := s.queryFTSCandidates(db, terms, module, archivedSQL, candLimit); err == nil {
			cands = got
			usedFTS = true
		}
		// FTS errors fall through to LIKE below.
	}
	if !usedFTS {
		got, err := s.queryLikeCandidates(db, likeTerms, module, archivedSQL, candLimit)
		if err != nil {
			return nil, err
		}
		cands = got
	}

	out := make([]Hit, 0, limit)
	for _, c := range cands {
		if len(out) >= limit {
			break
		}
		hit, include, err := s.enrichCandidate(c, highlightTerms)
		if err != nil {
			return nil, err
		}
		if include {
			out = append(out, hit)
		}
	}
	return out, nil
}

func missingTableError(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "no such table")
}

// enrichCandidate reads live metadata/subtitle from the owning source table
// and filters archived/deleted rows. It is called after all candidate rows are
// closed, which keeps the single SQLite connection safe.
func (s *Service) enrichCandidate(c candidate, terms []string) (Hit, bool, error) {
	db := s.st.DB()
	hit := Hit{
		Module: c.internalModule,
		ID:     c.entityID,
		Title:  c.title,
		Date:   "",
		Score:  c.score,
	}
	var subtitle, date, liveTitle string

	switch c.internalModule {
	case "projects":
		var status, due string
		err := db.QueryRow(`SELECT name, status, due_date FROM projects WHERE id = ? AND archived_at = ''`, c.entityID).
			Scan(&liveTitle, &status, &due)
		if err != nil {
			return Hit{}, false, ignoreMissing(err)
		}
		subtitle = "Project"
		if status != "" {
			subtitle += " · " + status
		}
		if due != "" {
			subtitle += " · due " + due
		}
		date = due
	case "todos":
		var due, projectName string
		err := db.QueryRow(`SELECT t.title, t.due_date, COALESCE(p.name, '')
			FROM tasks t LEFT JOIN projects p ON p.id = t.project_id
			WHERE t.id = ? AND t.archived_at = ''`, c.entityID).
			Scan(&liveTitle, &due, &projectName)
		if err != nil {
			return Hit{}, false, ignoreMissing(err)
		}
		subtitle = "Todo"
		if projectName != "" {
			subtitle = "Task · " + projectName
		}
		if due != "" {
			subtitle += " · due " + due
		}
		date = due
	case "journal":
		var entryDate string
		err := db.QueryRow(`SELECT title, entry_date FROM journal_entries WHERE id = ?`, c.entityID).
			Scan(&liveTitle, &entryDate)
		if err != nil {
			return Hit{}, false, ignoreMissing(err)
		}
		if strings.TrimSpace(liveTitle) == "" {
			liveTitle = "Journal entry"
		}
		subtitle = "Journal"
		if entryDate != "" {
			subtitle += " · " + entryDate
		}
		date = entryDate
	case "goals":
		var status, category, targetDate string
		err := db.QueryRow(`SELECT title, status, category, target_date FROM goals
			WHERE id = ? AND status != 'archived'`, c.entityID).
			Scan(&liveTitle, &status, &category, &targetDate)
		if err != nil {
			return Hit{}, false, ignoreMissing(err)
		}
		subtitle = "Goal"
		if status != "" {
			subtitle += " · " + status
		}
		if category != "" {
			subtitle += " · " + category
		}
		date = targetDate
	case "notes":
		var updated string
		err := db.QueryRow(`SELECT title, updated_at FROM notes WHERE id = ? AND archived_at = ''`, c.entityID).
			Scan(&liveTitle, &updated)
		if err != nil {
			return Hit{}, false, ignoreMissing(err)
		}
		if strings.TrimSpace(liveTitle) == "" {
			liveTitle = "Untitled note"
		}
		subtitle = "Note"
		date = updated
	case "bookmarks":
		var domain, status, updated string
		err := db.QueryRow(`SELECT title, domain, status, updated_at FROM bookmarks WHERE id = ?`, c.entityID).
			Scan(&liveTitle, &domain, &status, &updated)
		if err != nil {
			return Hit{}, false, ignoreMissing(err)
		}
		if status == "archived" {
			return Hit{}, false, nil
		}
		if strings.TrimSpace(liveTitle) == "" {
			liveTitle = domain
		}
		if strings.TrimSpace(liveTitle) == "" {
			liveTitle = "Bookmark"
		}
		subtitle = "Bookmark"
		if domain != "" {
			subtitle += " · " + domain
		}
		date = updated
	case "media":
		var mediaType, creator, status, updated string
		var year int
		err := db.QueryRow(`SELECT title, media_type, creator, year, status, updated_at FROM media_entries WHERE id = ?`, c.entityID).
			Scan(&liveTitle, &mediaType, &creator, &year, &status, &updated)
		if err != nil {
			return Hit{}, false, ignoreMissing(err)
		}
		subtitle = "Library · " + mediaType
		if status != "" {
			subtitle += " · " + status
		}
		if creator != "" {
			subtitle += " · " + creator
		}
		if year > 0 {
			subtitle += " · " + strconv.Itoa(year)
		}
		date = updated
	case "habits":
		var kind string
		err := db.QueryRow(`SELECT name, kind FROM habits WHERE id = ? AND archived_at = ''`, c.entityID).
			Scan(&liveTitle, &kind)
		if err != nil {
			return Hit{}, false, ignoreMissing(err)
		}
		subtitle = "Habit"
		if kind == "avoid" {
			subtitle = "Quit habit"
		}
	case internalBusinessClient:
		hit.Module = "business"
		var company string
		err := db.QueryRow(`SELECT name, company FROM clients WHERE id = ?`, c.entityID).
			Scan(&liveTitle, &company)
		if err != nil {
			return Hit{}, false, ignoreMissing(err)
		}
		subtitle = "Client"
		if company != "" {
			subtitle += " · " + company
		}
	case "money":
		var kind, note, currency string
		var amount float64
		err := db.QueryRow(`SELECT merchant, notes_md, kind, amount, currency, date FROM finance_transactions WHERE id = ?`, c.entityID).
			Scan(&liveTitle, &note, &kind, &amount, &currency, &date)
		if err != nil {
			return Hit{}, false, ignoreMissing(err)
		}
		note = strings.TrimSpace(note)
		if strings.TrimSpace(liveTitle) == "" {
			liveTitle = note
		}
		if strings.TrimSpace(liveTitle) == "" {
			liveTitle = "Transaction"
		}
		c.body = strings.TrimSpace(note + " " + kind + " " + currency)
		subtitle = "Money · " + kind + " · " + strconv.FormatFloat(amount, 'f', 2, 64) + " " + currency
	case internalBusinessInvoice:
		hit.Module = "business"
		var status, issueDate, dueDate string
		err := db.QueryRow(`SELECT number, status, issue_date, due_date FROM invoices WHERE id = ?`, c.entityID).
			Scan(&liveTitle, &status, &issueDate, &dueDate)
		if err != nil {
			return Hit{}, false, ignoreMissing(err)
		}
		subtitle = "Invoice"
		if liveTitle != "" {
			subtitle += " · " + liveTitle
		}
		if status != "" {
			subtitle += " · " + status
		}
		if dueDate != "" {
			date = dueDate
		} else {
			date = issueDate
		}
	default:
		return Hit{}, false, nil
	}

	if strings.TrimSpace(liveTitle) != "" {
		hit.Title = liveTitle
	}
	hit.Subtitle = subtitle
	hit.Date = date
	hit.Snippet = makeSnippet(hit.Title, c.body, terms)
	return hit, true, nil
}

func ignoreMissing(err error) error {
	if err == sql.ErrNoRows || missingTableError(err) {
		return nil
	}
	return err
}
