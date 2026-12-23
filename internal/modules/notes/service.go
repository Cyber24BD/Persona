package notes

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"persona/internal/store"
)

const (
	defaultNotebookColor = "#b83a6b"
	maxTitleLen          = 300
	maxBodyLen           = 2_000_000
	maxNotebookNameLen   = 120
	maxLabelLen          = 300
)

// Service owns notebooks, notes, wiki links, attachments, brainstorm cards,
// full-text search and Markdown import/export.
type Service struct {
	db         *store.Store
	dataDir    string
	attachDir  string
	exportsDir string

	tasks    TaskCreator
	projects ProjectCreator
	skills   SkillCreator

	fetchAttachment func(int64) error

	ftsOnce sync.Once
	ftsOn   bool

	changedHook func(module, action string, id int64)

	obsStartOnce sync.Once
	obsStopOnce  sync.Once
	obsStopCh    chan struct{}
	obsSyncMu    sync.Mutex
}

// NewService builds the notes service. dataDir is Persona's data folder; note
// attachments live under <dataDir>/attachments/notes and exports under
// <dataDir>/exports.
func NewService(st *store.Store, dataDir string) *Service {
	return &Service{
		db:         st,
		dataDir:    dataDir,
		attachDir:  filepath.Join(dataDir, "attachments"),
		exportsDir: filepath.Join(dataDir, "exports"),
		obsStopCh:  make(chan struct{}),
	}
}

// SetChangedHook lets background Obsidian sync notify the UI shell of changes.
func (s *Service) SetChangedHook(fn func(module, action string, id int64)) { s.changedHook = fn }

// SetTaskCreator wires the todos module for idea conversion.
func (s *Service) SetTaskCreator(t TaskCreator) { s.tasks = t }

// SetProjectCreator wires the projects module for idea conversion.
func (s *Service) SetProjectCreator(p ProjectCreator) { s.projects = p }

// SetSkillCreator wires the skills module for idea conversion.
func (s *Service) SetSkillCreator(sk SkillCreator) { s.skills = sk }

// SetAttachmentFetcher wires Cloud Sync so missing attachment files (synced
// metadata placeholders) can be downloaded on demand before preview.
func (s *Service) SetAttachmentFetcher(fn func(int64) error) { s.fetchAttachment = fn }

func nowRFC() string { return time.Now().UTC().Format(time.RFC3339) }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func validHexColor(c string) bool {
	if !strings.HasPrefix(c, "#") {
		return false
	}
	rest := c[1:]
	if len(rest) != 3 && len(rest) != 6 {
		return false
	}
	for _, r := range rest {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func normTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	title = strings.ReplaceAll(title, "\r", " ")
	title = strings.ReplaceAll(title, "\n", " ")
	if len([]rune(title)) > maxTitleLen {
		return "", errors.New("note title is too long")
	}
	return title, nil
}

// --- Full-text search ---

var ftsDDL = []string{
	`CREATE VIRTUAL TABLE IF NOT EXISTS notes_fts USING fts5(title, body_md, content='notes', content_rowid='id', tokenize='unicode61 remove_diacritics 2')`,
	`CREATE TRIGGER IF NOT EXISTS notes_fts_ai AFTER INSERT ON notes BEGIN
		INSERT INTO notes_fts(rowid, title, body_md) VALUES (new.id, new.title, new.body_md);
	END`,
	`CREATE TRIGGER IF NOT EXISTS notes_fts_ad AFTER DELETE ON notes BEGIN
		INSERT INTO notes_fts(notes_fts, rowid, title, body_md) VALUES ('delete', old.id, old.title, old.body_md);
	END`,
	`CREATE TRIGGER IF NOT EXISTS notes_fts_au AFTER UPDATE OF title, body_md ON notes BEGIN
		INSERT INTO notes_fts(notes_fts, rowid, title, body_md) VALUES ('delete', old.id, old.title, old.body_md);
		INSERT INTO notes_fts(rowid, title, body_md) VALUES (new.id, new.title, new.body_md);
	END`,
}

// ensureFTS turns on FTS5 when the SQLite build supports it. Builds without
// the sqlite_fts5 tag fall back to LIKE search.
func (s *Service) ensureFTS() {
	s.ftsOnce.Do(func() {
		for _, stmt := range ftsDDL {
			if _, err := s.db.DB().Exec(stmt); err != nil {
				s.ftsOn = false
				return
			}
		}
		var indexed, total int
		if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM notes_fts`).Scan(&indexed); err != nil {
			s.ftsOn = false
			return
		}
		if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM notes`).Scan(&total); err != nil {
			s.ftsOn = false
			return
		}
		if indexed != total {
			if _, err := s.db.DB().Exec(`INSERT INTO notes_fts(notes_fts) VALUES('rebuild')`); err != nil {
				s.ftsOn = false
				return
			}
		}
		s.ftsOn = true
	})
}

// ftsQuery turns free text into a safe FTS5 prefix query.
func ftsQuery(raw string) string {
	fields := strings.Fields(raw)
	parts := make([]string, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(strings.Trim(f, `"`))
		if f == "" {
			continue
		}
		parts = append(parts, `"`+strings.ReplaceAll(f, `"`, `""`)+`"*`)
	}
	return strings.Join(parts, " ")
}

// --- Notebooks ---

const notebookSelect = `SELECT nb.id, nb.name, nb.color, nb.position, nb.created_at, nb.updated_at,
	(SELECT COUNT(*) FROM notes n WHERE n.notebook_id = nb.id AND n.archived_at = '') FROM notebooks nb`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanNotebook(sc rowScanner) (Notebook, error) {
	var nb Notebook
	err := sc.Scan(&nb.ID, &nb.Name, &nb.Color, &nb.Position, &nb.CreatedAt, &nb.UpdatedAt, &nb.NoteCount)
	return nb, err
}

func normalizeNotebookInput(in NotebookInput) (NotebookInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return in, errors.New("notebook name is required")
	}
	if utf8.RuneCountInString(in.Name) > maxNotebookNameLen {
		return in, errors.New("notebook name is too long")
	}
	in.Color = strings.TrimSpace(in.Color)
	if in.Color == "" {
		in.Color = defaultNotebookColor
	}
	if !validHexColor(in.Color) {
		return in, errors.New("notebook color must be a hex color")
	}
	if in.Position < 0 {
		in.Position = 0
	}
	return in, nil
}

func (s *Service) getNotebook(id int64) (Notebook, error) {
	if id <= 0 {
		return Notebook{}, errors.New("notebook not found")
	}
	nb, err := scanNotebook(s.db.DB().QueryRow(notebookSelect+` WHERE nb.id = ?`, id))
	if err == sql.ErrNoRows {
		return Notebook{}, errors.New("notebook not found")
	}
	return nb, err
}

// ListNotebooks returns notebooks in display order with note counts.
func (s *Service) ListNotebooks() ([]Notebook, error) {
	rows, err := s.db.DB().Query(notebookSelect + ` ORDER BY nb.position, nb.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Notebook{}
	for rows.Next() {
		nb, err := scanNotebook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, nb)
	}
	return out, rows.Err()
}

// CreateNotebook creates a notebook.
func (s *Service) CreateNotebook(in NotebookInput) (Notebook, error) {
	in, err := normalizeNotebookInput(in)
	if err != nil {
		return Notebook{}, err
	}
	now := nowRFC()
	pos := in.Position
	if pos == 0 {
		_ = s.db.DB().QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM notebooks`).Scan(&pos)
	}
	res, err := s.db.DB().Exec(
		`INSERT INTO notebooks(name, color, position, created_at, updated_at) VALUES(?, ?, ?, ?, ?)`,
		in.Name, in.Color, pos, now, now,
	)
	if err != nil {
		return Notebook{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Notebook{}, err
	}
	return s.getNotebook(id)
}

// UpdateNotebook updates a notebook's name, color and position.
func (s *Service) UpdateNotebook(in NotebookInput) (Notebook, error) {
	if in.ID <= 0 {
		return Notebook{}, errors.New("notebook is required")
	}
	if _, err := s.getNotebook(in.ID); err != nil {
		return Notebook{}, err
	}
	in, err := normalizeNotebookInput(in)
	if err != nil {
		return Notebook{}, err
	}
	now := nowRFC()
	if _, err := s.db.DB().Exec(
		`UPDATE notebooks SET name = ?, color = ?, position = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.Color, in.Position, now, in.ID,
	); err != nil {
		return Notebook{}, err
	}
	return s.getNotebook(in.ID)
}

// DeleteNotebook deletes a notebook; its notes stay and become un-filed.
func (s *Service) DeleteNotebook(id int64) error {
	if _, err := s.getNotebook(id); err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`UPDATE notes SET notebook_id = NULL WHERE notebook_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM notebooks WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// --- Notes ---

const noteSelect = `SELECT n.id, n.title, n.body_md, COALESCE(n.notebook_id, 0), n.pinned, n.color, n.type,
	n.created_at, n.updated_at, n.archived_at, n.source, n.source_ref,
	COALESCE(nb.name, ''), COALESCE(nb.color, ''),
	(SELECT COUNT(*) FROM attachments a WHERE a.owner_module = 'notes' AND a.owner_id = n.id),
	(SELECT COUNT(*) FROM brainstorm_cards c WHERE c.note_id = n.id)
	FROM notes n LEFT JOIN notebooks nb ON nb.id = n.notebook_id`

func scanNote(sc rowScanner) (Note, error) {
	var n Note
	var pinned int
	err := sc.Scan(
		&n.ID, &n.Title, &n.BodyMD, &n.NotebookID, &pinned, &n.Color, &n.Type,
		&n.CreatedAt, &n.UpdatedAt, &n.ArchivedAt, &n.Source, &n.SourceRef,
		&n.NotebookName, &n.NotebookColor, &n.AttachmentCount, &n.CardCount,
	)
	n.Pinned = pinned != 0
	n.Tags = []string{}
	if err == nil {
		n.Excerpt = excerptOf(n.BodyMD, 160)
		n.WordCount = wordCount(n.BodyMD)
	}
	return n, err
}

func wordCount(md string) int {
	return len(strings.Fields(md))
}

var mdNoise = strings.NewReplacer(
	"```", " ", "#", " ", "*", " ", "_", " ", "`", " ", ">", " ", "|", " ", "~", " ",
)

// excerptOf turns Markdown into a one-line plain-text preview.
func excerptOf(md string, limit int) string {
	// Drop fenced code blocks from the preview.
	var b strings.Builder
	inCode := false
	for _, line := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inCode = !inCode
			continue
		}
		if inCode {
			continue
		}
		if trimmed == "" {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			continue
		}
		// Strip simple markdown markers and wiki brackets.
		line = mdNoise.Replace(trimmed)
		line = strings.NewReplacer("[[", "", "]]", "", "[", "", "]", "", "(", " ", ")", " ").Replace(line)
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(line)
	}
	text := strings.TrimSpace(b.String())
	runes := []rune(text)
	if len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return text
}

func (s *Service) noteExists(id int64) error {
	var one int
	err := s.db.DB().QueryRow(`SELECT 1 FROM notes WHERE id = ?`, id).Scan(&one)
	if err == sql.ErrNoRows {
		return errors.New("note not found")
	}
	return err
}

func (s *Service) getNoteRow(id int64) (Note, error) {
	if id <= 0 {
		return Note{}, errors.New("note not found")
	}
	n, err := scanNote(s.db.DB().QueryRow(noteSelect+` WHERE n.id = ?`, id))
	if err == sql.ErrNoRows {
		return Note{}, errors.New("note not found")
	}
	if err != nil {
		return Note{}, err
	}
	tags, err := store.EntityTags(s.db.DB(), "notes", id)
	if err != nil {
		return Note{}, err
	}
	n.Tags = tags
	if err := s.backlinkCount(&n); err != nil {
		return Note{}, err
	}
	return n, nil
}

func (s *Service) backlinkCount(n *Note) error {
	return s.db.DB().QueryRow(
		`SELECT COUNT(DISTINCT nl.from_note_id) FROM note_links nl JOIN notes src ON src.id = nl.from_note_id
		 WHERE src.archived_at = '' AND nl.from_note_id != ?
		   AND ((nl.kind = 'wiki' AND nl.to_note_id = ?)
		     OR (nl.kind = 'entity' AND nl.to_module = 'notes' AND nl.to_id = ?))`,
		n.ID, n.ID, n.ID,
	).Scan(&n.BacklinkCount)
}

func normalizeNoteInput(in NoteInput) (NoteInput, error) {
	title, err := normTitle(in.Title)
	if err != nil {
		return in, err
	}
	in.Title = title
	if len(in.BodyMD) > maxBodyLen {
		return in, errors.New("note body is too long")
	}
	in.Type = strings.ToLower(strings.TrimSpace(in.Type))
	if in.Type == "" {
		in.Type = "note"
	}
	if in.Type != "note" && in.Type != "brainstorm" {
		return in, errors.New("note type must be note or brainstorm")
	}
	in.Color = strings.TrimSpace(in.Color)
	if in.Color != "" && !validHexColor(in.Color) {
		return in, errors.New("note color must be a hex color")
	}
	if in.NotebookID < 0 {
		in.NotebookID = 0
	}
	// Clean tag names.
	seen := map[string]bool{}
	tags := make([]string, 0, len(in.Tags))
	for _, t := range in.Tags {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if len([]rune(t)) > 60 {
			return in, errors.New("tag name is too long")
		}
		key := strings.ToLower(t)
		if seen[key] {
			continue
		}
		seen[key] = true
		tags = append(tags, t)
	}
	in.Tags = tags
	return in, nil
}

var wikiRe = regexp.MustCompile(`\[\[([^\[\]\n]+?)\]\]`)

// normalizeWikiTarget turns Obsidian-style wiki link syntax into the note title
// used for resolution: it drops aliases (|), headings/block refs (#, ^), .md
// suffixes, folder prefixes and non-note embeds (images, PDFs, audio, canvas).
func normalizeWikiTarget(raw string) string {
	t := strings.TrimSpace(raw)
	if i := strings.IndexAny(t, "|#^"); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	if len(t) > 3 && strings.EqualFold(t[len(t)-3:], ".md") {
		t = strings.TrimSpace(t[:len(t)-3])
	}
	if i := strings.LastIndex(t, "/"); i >= 0 {
		t = strings.TrimSpace(t[i+1:])
	}
	switch strings.ToLower(filepath.Ext(t)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".pdf",
		".mp3", ".wav", ".ogg", ".m4a", ".mp4", ".webm", ".mov", ".canvas",
		".zip", ".csv", ".xlsx", ".docx":
		return ""
	}
	return t
}

// wikiTargets extracts unique normalized wiki link targets from a Markdown body.
func wikiTargets(body string) []string {
	matches := wikiRe.FindAllStringSubmatch(body, -1)
	out := []string{}
	seen := map[string]bool{}
	for _, m := range matches {
		target := normalizeWikiTarget(m[1])
		if target == "" {
			continue
		}
		key := strings.ToLower(target)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, target)
	}
	return out
}

// syncWikiLinksTx replaces the wiki links of one note and resolves targets by
// title. Unresolved links are kept so they resolve when the note is created.
func syncWikiLinksTx(tx store.DBTX, noteID int64, body string, now string) error {
	if _, err := tx.Exec(`DELETE FROM note_links WHERE from_note_id = ? AND kind = 'wiki'`, noteID); err != nil {
		return err
	}
	for _, target := range wikiTargets(body) {
		var toID int64
		var toTitle string
		err := tx.QueryRow(
			`SELECT id, title FROM notes WHERE lower(title) = lower(?) AND archived_at = '' AND id != ? ORDER BY id LIMIT 1`,
			target, noteID,
		).Scan(&toID, &toTitle)
		if err == sql.ErrNoRows {
			toID = 0
			toTitle = target
		} else if err != nil {
			return err
		}
		var toNote any
		toModule := ""
		if toID > 0 {
			toNote = toID
			toModule = "notes"
		}
		if _, err := tx.Exec(
			`INSERT INTO note_links(from_note_id, kind, to_note_id, to_module, to_id, to_title, created_at)
			 VALUES(?, 'wiki', ?, ?, ?, ?, ?)`,
			noteID, toNote, toModule, toID, toTitle, now,
		); err != nil {
			return err
		}
	}
	return nil
}

// resolveIncomingWikiLinksTx resolves unresolved wiki links that point to a
// note title (called after a note is created or renamed).
func resolveIncomingWikiLinksTx(tx store.DBTX, noteID int64, title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil
	}
	_, err := tx.Exec(
		`UPDATE note_links SET to_note_id = ?, to_module = 'notes', to_id = ?, to_title = ?
		 WHERE kind = 'wiki' AND to_note_id IS NULL AND lower(to_title) = lower(?) AND from_note_id != ?`,
		noteID, noteID, title, title, noteID,
	)
	return err
}

func (s *Service) listNotesQuery(filter NoteFilter, limit int) ([]Note, error) {
	where := []string{"n.archived_at = ''"}
	args := []any{}
	order := ` ORDER BY n.pinned DESC, n.updated_at DESC, n.id DESC`
	search := strings.TrimSpace(filter.Search)

	if search != "" {
		s.ensureFTS()
		if s.ftsOn {
			q := ftsQuery(search)
			if q != "" {
				rows, err := s.db.DB().Query(
					noteSelect+` JOIN notes_fts f ON f.rowid = n.id WHERE notes_fts MATCH ? ORDER BY bm25(notes_fts), n.updated_at DESC`,
					q,
				)
				if err == nil {
					defer rows.Close()
					out := []Note{}
					for rows.Next() {
						n, err := scanNote(rows)
						if err != nil {
							return nil, err
						}
						out = append(out, n)
					}
					if err := rows.Err(); err != nil {
						return nil, err
					}
					return s.enrichNotes(out)
				}
				// Fall through to LIKE on FTS errors.
			}
		}
		for _, tok := range strings.Fields(search) {
			tok = strings.Trim(strings.TrimSpace(tok), `"`)
			if tok == "" {
				continue
			}
			like := "%" + tok + "%"
			where = append(where, "(n.title LIKE ? OR n.body_md LIKE ?)")
			args = append(args, like, like)
		}
	} else {
		switch strings.ToLower(strings.TrimSpace(filter.View)) {
		case "", "all":
		case "pinned":
			where = append(where, "n.pinned = 1")
		case "recent":
			order = ` ORDER BY n.updated_at DESC, n.id DESC`
		case "brainstorm":
			where = append(where, "n.type = 'brainstorm'")
		default:
			return nil, errors.New("unknown note view: " + filter.View)
		}
		if filter.NoNotebook {
			where = append(where, "n.notebook_id IS NULL")
		} else if filter.NotebookID > 0 {
			where = append(where, "n.notebook_id = ?")
			args = append(args, filter.NotebookID)
		}
		if t := strings.ToLower(strings.TrimSpace(filter.Type)); t != "" {
			if t != "note" && t != "brainstorm" {
				return nil, errors.New("note type must be note or brainstorm")
			}
			where = append(where, "n.type = ?")
			args = append(args, t)
		}
		if tag := strings.TrimSpace(filter.Tag); tag != "" {
			where = append(where, `EXISTS (SELECT 1 FROM tag_links tl JOIN tags tg ON tg.id = tl.tag_id
				WHERE tl.entity_module = 'notes' AND tl.entity_id = n.id AND lower(tg.name) = lower(?))`)
			args = append(args, tag)
		}
	}
	query := noteSelect + " WHERE " + strings.Join(where, " AND ") + order
	if limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", limit)
	}
	rows, err := s.db.DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Note{}
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return s.enrichNotes(out)
}

func (s *Service) enrichNotes(list []Note) ([]Note, error) {
	if len(list) == 0 {
		return list, nil
	}
	tags, err := store.EntityTagsForModule(s.db.DB(), "notes")
	if err != nil {
		return nil, err
	}
	for i := range list {
		if t, ok := tags[list[i].ID]; ok {
			list[i].Tags = t
		}
	}
	return list, nil
}

// ListNotes returns notes for the middle list pane and search.
func (s *Service) ListNotes(filter NoteFilter) ([]Note, error) {
	return s.listNotesQuery(filter, 0)
}

// SearchNotes returns notes matching a full-text query.
func (s *Service) SearchNotes(query string, limit int) ([]Note, error) {
	if limit <= 0 {
		limit = 20
	}
	return s.listNotesQuery(NoteFilter{Search: query, View: "all"}, limit)
}

// GetNoteByTitle finds the first active note with the given title
// (case-insensitive). Used when following wiki links.
func (s *Service) GetNoteByTitle(title string) (Note, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Note{}, errors.New("note not found")
	}
	var id int64
	err := s.db.DB().QueryRow(
		`SELECT id FROM notes WHERE lower(title) = lower(?) AND archived_at = '' ORDER BY id LIMIT 1`, title,
	).Scan(&id)
	if err == sql.ErrNoRows {
		return Note{}, errors.New("note not found")
	}
	if err != nil {
		return Note{}, err
	}
	return s.getNoteRow(id)
}

func (s *Service) listLinks(noteID int64) ([]NoteLink, error) {
	rows, err := s.db.DB().Query(
		`SELECT nl.id, nl.from_note_id, nl.kind, COALESCE(nl.to_note_id, 0), nl.to_module, nl.to_id, nl.to_title, nl.created_at,
			COALESCE((SELECT target.title FROM notes target WHERE target.id = nl.to_note_id), '')
		 FROM note_links nl WHERE nl.from_note_id = ? ORDER BY nl.kind, nl.id`,
		noteID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NoteLink{}
	for rows.Next() {
		var l NoteLink
		var targetTitle string
		if err := rows.Scan(&l.ID, &l.FromNoteID, &l.Kind, &l.ToNoteID, &l.ToModule, &l.ToID, &l.Label, &l.CreatedAt, &targetTitle); err != nil {
			return nil, err
		}
		if targetTitle != "" {
			l.Label = targetTitle
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) listBacklinks(noteID int64, title string) ([]Backlink, error) {
	rows, err := s.db.DB().Query(
		`SELECT n.id, n.title, n.body_md, n.updated_at, nl.kind, nl.to_title
		 FROM note_links nl JOIN notes n ON n.id = nl.from_note_id
		 WHERE n.archived_at = '' AND nl.from_note_id != ?
		   AND ((nl.kind = 'wiki' AND nl.to_note_id = ?)
		     OR (nl.kind = 'entity' AND nl.to_module = 'notes' AND nl.to_id = ?))
		 ORDER BY n.updated_at DESC, n.id DESC`,
		noteID, noteID, noteID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Backlink{}
	seen := map[int64]bool{}
	for rows.Next() {
		var b Backlink
		var body, targetTitle string
		if err := rows.Scan(&b.NoteID, &b.Title, &body, &b.UpdatedAt, &b.Kind, &targetTitle); err != nil {
			return nil, err
		}
		if seen[b.NoteID] {
			continue
		}
		seen[b.NoteID] = true
		b.Excerpt = excerptOf(body, 140)
		if b.Kind == "wiki" {
			b.Context = backlinkContext(body, title, targetTitle, 200)
		}
		if b.Context == "" {
			b.Context = b.Excerpt
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// backlinkContext returns the Markdown line that contains the link to title,
// which gives much better backlink snippets than a generic note excerpt.
func backlinkContext(body, title, linkTarget string, limit int) string {
	targets := []string{}
	for _, t := range []string{title, linkTarget} {
		if n := normalizeWikiTarget(t); n != "" {
			targets = append(targets, strings.ToLower(n))
			targets = append(targets, strings.ToLower(strings.TrimSpace(t)))
		}
	}
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n"), "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.Contains(trimmed, "[[") {
			continue
		}
		lower := strings.ToLower(trimmed)
		for _, t := range targets {
			if t != "" && strings.Contains(lower, t) {
				if utf8.RuneCountInString(trimmed) > limit {
					trimmed = string([]rune(trimmed)[:limit]) + "…"
				}
				return trimmed
			}
		}
	}
	return ""
}

func (s *Service) listAttachments(noteID int64) ([]Attachment, error) {
	rows, err := s.db.DB().Query(
		`SELECT id, owner_id, file_name, stored_name, mime, size_bytes, created_at FROM attachments
		 WHERE owner_module = 'notes' AND owner_id = ? ORDER BY id`,
		noteID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Attachment{}
	for rows.Next() {
		var a Attachment
		var stored string
		if err := rows.Scan(&a.ID, &a.NoteID, &a.FileName, &stored, &a.Mime, &a.SizeBytes, &a.CreatedAt); err != nil {
			return nil, err
		}
		path := noteAttachmentPath(s.attachmentNoteDir(), stored)
		if path == "" {
			a.Pending = true
		} else if info, statErr := os.Stat(path); statErr != nil || info.IsDir() {
			a.Pending = true
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetNote returns the full note detail payload.
func (s *Service) GetNote(id int64) (NoteDetail, error) {
	n, err := s.getNoteRow(id)
	if err != nil {
		return NoteDetail{}, err
	}
	links, err := s.listLinks(id)
	if err != nil {
		return NoteDetail{}, err
	}
	backlinks, err := s.listBacklinks(id, n.Title)
	if err != nil {
		return NoteDetail{}, err
	}
	attachments, err := s.listAttachments(id)
	if err != nil {
		return NoteDetail{}, err
	}
	cards := []BrainstormCard{}
	if n.Type == "brainstorm" {
		cards, err = s.ListCards(id)
		if err != nil {
			return NoteDetail{}, err
		}
	}
	return NoteDetail{
		Note:        n,
		Links:       links,
		Backlinks:   backlinks,
		Attachments: attachments,
		Cards:       cards,
	}, nil
}

// CreateNote creates a note or brainstorm board.
func (s *Service) CreateNote(in NoteInput) (Note, error) {
	in, err := normalizeNoteInput(in)
	if err != nil {
		return Note{}, err
	}
	if in.NotebookID > 0 {
		if _, err := s.getNotebook(in.NotebookID); err != nil {
			return Note{}, err
		}
	}
	s.ensureFTS()
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Note{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO notes(title, body_md, notebook_id, pinned, color, type, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Title, in.BodyMD, nullID(in.NotebookID), boolInt(in.Pinned), in.Color, in.Type, now, now,
	)
	if err != nil {
		return Note{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Note{}, err
	}
	if err := store.SetEntityTags(tx, "notes", id, in.Tags); err != nil {
		return Note{}, err
	}
	if err := syncWikiLinksTx(tx, id, in.BodyMD, now); err != nil {
		return Note{}, err
	}
	if err := resolveIncomingWikiLinksTx(tx, id, in.Title); err != nil {
		return Note{}, err
	}
	if err := store.LogActivity(tx, "notes", id, "created", "Note created", "user"); err != nil {
		return Note{}, err
	}
	if err := tx.Commit(); err != nil {
		return Note{}, err
	}
	return s.getNoteRow(id)
}

// UpdateNote updates every editable field of a note and refreshes its wiki
// links, tags and full-text index.
func (s *Service) UpdateNote(in NoteInput) (Note, error) {
	if in.ID <= 0 {
		return Note{}, errors.New("note is required")
	}
	cur, err := s.getNoteRow(in.ID)
	if err != nil {
		return Note{}, err
	}
	// Keep the existing type when the caller leaves it empty.
	if strings.TrimSpace(in.Type) == "" {
		in.Type = cur.Type
	}
	in, err = normalizeNoteInput(in)
	if err != nil {
		return Note{}, err
	}
	if in.NotebookID > 0 {
		if _, err := s.getNotebook(in.NotebookID); err != nil {
			return Note{}, err
		}
	}
	s.ensureFTS()
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Note{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE notes SET title = ?, body_md = ?, notebook_id = ?, pinned = ?, color = ?, type = ?, updated_at = ? WHERE id = ?`,
		in.Title, in.BodyMD, nullID(in.NotebookID), boolInt(in.Pinned), in.Color, in.Type, now, in.ID,
	); err != nil {
		return Note{}, err
	}
	if err := store.SetEntityTags(tx, "notes", in.ID, in.Tags); err != nil {
		return Note{}, err
	}
	if err := syncWikiLinksTx(tx, in.ID, in.BodyMD, now); err != nil {
		return Note{}, err
	}
	if err := resolveIncomingWikiLinksTx(tx, in.ID, in.Title); err != nil {
		return Note{}, err
	}
	if err := tx.Commit(); err != nil {
		return Note{}, err
	}
	return s.getNoteRow(in.ID)
}

// SetNotePinned pins or unpins a note.
func (s *Service) SetNotePinned(id int64, pinned bool) (Note, error) {
	if _, err := s.getNoteRow(id); err != nil {
		return Note{}, err
	}
	now := nowRFC()
	if _, err := s.db.DB().Exec(`UPDATE notes SET pinned = ?, updated_at = ? WHERE id = ?`, boolInt(pinned), now, id); err != nil {
		return Note{}, err
	}
	return s.getNoteRow(id)
}

// DeleteNote deletes a note, its cards, links, tags and attachment files.
func (s *Service) DeleteNote(id int64) error {
	cur, err := s.getNoteRow(id)
	if err != nil {
		return err
	}
	// Collect attachment files before deleting rows.
	rows, err := s.db.DB().Query(
		`SELECT stored_name FROM attachments WHERE owner_module = 'notes' AND owner_id = ?`, id,
	)
	if err != nil {
		return err
	}
	stored := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			_ = rows.Close()
			return err
		}
		stored = append(stored, name)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE note_links SET to_note_id = NULL, to_module = '', to_id = 0, to_title = ?
		 WHERE kind = 'wiki' AND to_note_id = ? AND from_note_id != ?`,
		cur.Title, id, id,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(
		`UPDATE note_links SET to_note_id = NULL, to_module = '', to_id = 0 WHERE to_module = 'notes' AND to_id = ? AND from_note_id != ?`,
		id, id,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM attachments WHERE owner_module = 'notes' AND owner_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM tag_links WHERE entity_module = 'notes' AND entity_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM activity_log WHERE entity_module = 'notes' AND entity_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM brainstorm_cards WHERE note_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM notes WHERE id = ?`, id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for _, name := range stored {
		if path := noteAttachmentPath(filepath.Join(s.attachDir, "notes"), name); path != "" {
			_ = os.Remove(path)
		}
	}
	return nil
}

// AddNoteLink links a note to another record (notes, projects, todos, skills,
// business, schedule). label is the display name stored with the link.
func (s *Service) AddNoteLink(noteID int64, toModule string, toID int64, label string) (NoteLink, error) {
	if _, err := s.getNoteRow(noteID); err != nil {
		return NoteLink{}, err
	}
	toModule = strings.ToLower(strings.TrimSpace(toModule))
	if toID <= 0 {
		return NoteLink{}, errors.New("linked record is required")
	}
	switch toModule {
	case "notes", "projects", "todos", "skills", "business", "schedule":
	default:
		return NoteLink{}, errors.New("unsupported link module")
	}
	label = strings.TrimSpace(label)
	if utf8.RuneCountInString(label) > maxLabelLen {
		return NoteLink{}, errors.New("link label is too long")
	}
	if label == "" {
		label = fmt.Sprintf("%s #%d", toModule, toID)
	}
	if toModule == "notes" {
		if toID == noteID {
			return NoteLink{}, errors.New("a note cannot link to itself")
		}
		target, err := s.getNoteRow(toID)
		if err != nil {
			return NoteLink{}, err
		}
		label = target.Title
		if label == "" {
			label = "Untitled note"
		}
	}
	var toNote any
	if toModule == "notes" {
		toNote = toID
	}
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO note_links(from_note_id, kind, to_note_id, to_module, to_id, to_title, created_at)
		 VALUES(?, 'entity', ?, ?, ?, ?, ?)`,
		noteID, toNote, toModule, toID, label, now,
	)
	if err != nil {
		return NoteLink{}, err
	}
	linkID, err := res.LastInsertId()
	if err != nil {
		return NoteLink{}, err
	}
	links, err := s.listLinks(noteID)
	if err != nil {
		return NoteLink{}, err
	}
	for _, l := range links {
		if l.ID == linkID {
			return l, nil
		}
	}
	return NoteLink{}, errors.New("link was not saved")
}

// DeleteNoteLink removes one outgoing link.
func (s *Service) DeleteNoteLink(linkID int64) error {
	res, err := s.db.DB().Exec(`DELETE FROM note_links WHERE id = ?`, linkID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("link not found")
	}
	return nil
}

func nullID(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}
