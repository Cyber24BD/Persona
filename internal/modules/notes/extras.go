package notes

import (
	"archive/zip"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const maxAttachmentBytes = 25 * 1024 * 1024 // 25 MB per file

var errNoteAttachmentTooLarge = errors.New("attachment is larger than the 25 MB limit")

// --- Attachments ---

func (s *Service) attachmentNoteDir() string {
	return filepath.Join(s.attachDir, "notes")
}

// noteAttachmentPath resolves one stored attachment inside the notes
// attachment folder. stored_name comes from the database and may be tampered
// through a backup/sync row, so only its base name is used.
func noteAttachmentPath(dir, stored string) string {
	stored = strings.TrimSpace(strings.ReplaceAll(stored, "\\", "/"))
	if stored == "" {
		return ""
	}
	base := filepath.Base(stored)
	if base == "" || base == "." || base == ".." || base == "/" || base == string(filepath.Separator) {
		return ""
	}
	return filepath.Join(dir, base)
}

// readNoteAttachmentFile reads a stored attachment with a hard 25 MB cap so a
// tampered or externally placed file cannot allocate unbounded memory.
func readNoteAttachmentFile(dir, stored string) ([]byte, error) {
	path := noteAttachmentPath(dir, stored)
	if path == "" {
		return nil, os.ErrNotExist
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, statErr := f.Stat(); statErr == nil && info.IsDir() {
		return nil, os.ErrNotExist
	} else if statErr == nil && info.Size() > maxAttachmentBytes {
		return nil, errNoteAttachmentTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(f, maxAttachmentBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxAttachmentBytes {
		return nil, errNoteAttachmentTooLarge
	}
	return data, nil
}

func sanitizeExt(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if len(ext) > 12 {
		return ""
	}
	for _, r := range ext {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.') {
			return ""
		}
	}
	return ext
}

func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func decodeBase64Payload(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if i := strings.Index(raw, ";base64,"); i >= 0 {
		raw = raw[i+len(";base64,"):]
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, errors.New("attachment content is not valid base64")
	}
	return data, nil
}

// AddAttachment stores a file under the data folder and links it to a note.
// contentBase64 may be plain base64 or a data URL.
func (s *Service) AddAttachment(noteID int64, fileName, mime, contentBase64 string) (Attachment, error) {
	if _, err := s.getNoteRow(noteID); err != nil {
		return Attachment{}, err
	}
	fileName = filepath.Base(strings.TrimSpace(fileName))
	if fileName == "" || fileName == "." || fileName == string(filepath.Separator) {
		fileName = "attachment"
	}
	if utf8.RuneCountInString(fileName) > 255 {
		fileName = string([]rune(fileName)[:255])
	}
	data, err := decodeBase64Payload(contentBase64)
	if err != nil {
		return Attachment{}, err
	}
	if len(data) == 0 {
		return Attachment{}, errors.New("attachment is empty")
	}
	if len(data) > maxAttachmentBytes {
		return Attachment{}, errors.New("attachment is larger than the 25 MB limit")
	}
	mime = strings.TrimSpace(mime)
	if mime == "" {
		mime = http.DetectContentType(data)
	}
	if len(mime) > 120 {
		mime = mime[:120]
	}
	stored, err := randomHex(16)
	if err != nil {
		return Attachment{}, err
	}
	stored += sanitizeExt(fileName)
	dir := s.attachmentNoteDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Attachment{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, stored), data, 0o600); err != nil {
		return Attachment{}, err
	}
	sum := sha256.Sum256(data)
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO attachments(owner_module, owner_id, file_name, stored_name, mime, size_bytes, sha256, created_at)
		 VALUES('notes', ?, ?, ?, ?, ?, ?, ?)`,
		noteID, fileName, stored, mime, int64(len(data)), hex.EncodeToString(sum[:]), now,
	)
	if err != nil {
		_ = os.Remove(filepath.Join(dir, stored))
		return Attachment{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Attachment{}, err
	}
	return Attachment{
		ID:        id,
		NoteID:    noteID,
		FileName:  fileName,
		Mime:      mime,
		SizeBytes: int64(len(data)),
		CreatedAt: now,
	}, nil
}

// GetAttachmentData returns the bytes of a note attachment as base64 for
// preview.
func (s *Service) GetAttachmentData(id int64) (AttachmentData, error) {
	if id <= 0 {
		return AttachmentData{}, errors.New("attachment not found")
	}
	var out AttachmentData
	var stored string
	err := s.db.DB().QueryRow(
		`SELECT id, file_name, stored_name, mime FROM attachments WHERE id = ? AND owner_module = 'notes'`, id,
	).Scan(&out.ID, &out.FileName, &stored, &out.Mime)
	if err == sql.ErrNoRows {
		return AttachmentData{}, errors.New("attachment not found")
	}
	if err != nil {
		return AttachmentData{}, err
	}
	var data []byte
	var readErr error
	if strings.TrimSpace(stored) != "" {
		data, readErr = readNoteAttachmentFile(s.attachmentNoteDir(), stored)
	} else {
		readErr = os.ErrNotExist
	}
	if readErr != nil {
		if errors.Is(readErr, errNoteAttachmentTooLarge) {
			return AttachmentData{}, readErr
		}
		if s.fetchAttachment == nil {
			return AttachmentData{}, errors.New("attachment file is missing")
		}
		if err := s.fetchAttachment(id); err != nil {
			return AttachmentData{}, err
		}
		if err := s.db.DB().QueryRow(
			`SELECT stored_name FROM attachments WHERE id = ? AND owner_module = 'notes'`, id,
		).Scan(&stored); err != nil || strings.TrimSpace(stored) == "" {
			return AttachmentData{}, errors.New("attachment file is missing")
		}
		data, err = readNoteAttachmentFile(s.attachmentNoteDir(), stored)
		if err != nil {
			if errors.Is(err, errNoteAttachmentTooLarge) {
				return AttachmentData{}, err
			}
			return AttachmentData{}, errors.New("attachment file is missing")
		}
	}
	out.Base64 = base64.StdEncoding.EncodeToString(data)
	return out, nil
}

// DeleteAttachment removes an attachment row and its stored file.
func (s *Service) DeleteAttachment(id int64) error {
	if id <= 0 {
		return errors.New("attachment not found")
	}
	var stored string
	err := s.db.DB().QueryRow(
		`SELECT stored_name FROM attachments WHERE id = ? AND owner_module = 'notes'`, id,
	).Scan(&stored)
	if err == sql.ErrNoRows {
		return errors.New("attachment not found")
	}
	if err != nil {
		return err
	}
	if _, err := s.db.DB().Exec(`DELETE FROM attachments WHERE id = ? AND owner_module = 'notes'`, id); err != nil {
		return err
	}
	if path := noteAttachmentPath(s.attachmentNoteDir(), stored); path != "" {
		_ = os.Remove(path)
	}
	return nil
}

// --- Markdown import / export ---

// splitMarkdownTitle pulls a leading "# Heading" (or the file name) as the
// note title and returns the remaining body.
func splitMarkdownTitle(fileName, content string) (string, string) {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")
	lines := strings.Split(content, "\n")
	title := ""
	bodyStart := 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "# ") {
			title = strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
			bodyStart = i + 1
		} else {
			bodyStart = i
		}
		break
	}
	if title == "" {
		base := filepath.Base(strings.TrimSpace(fileName))
		base = strings.TrimSuffix(base, filepath.Ext(base))
		title = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(base, "_", " "), "-", " "))
	}
	body := strings.TrimLeft(strings.Join(lines[bodyStart:], "\n"), "\n")
	return title, body
}

// ImportMarkdown creates one note per Markdown file. Markdown content is read
// by the UI from picked files; files that fail are skipped with an error.
func (s *Service) ImportMarkdown(files []ImportFile, notebookID int64) (ImportResult, error) {
	if len(files) == 0 {
		return ImportResult{}, errors.New("no files to import")
	}
	if notebookID > 0 {
		if _, err := s.getNotebook(notebookID); err != nil {
			return ImportResult{}, err
		}
	}
	result := ImportResult{Notes: []Note{}, Skipped: []string{}}
	for _, f := range files {
		if len(f.Content) > maxBodyLen {
			return result, fmt.Errorf("%s: file is too large", f.FileName)
		}
		title, body := splitMarkdownTitle(f.FileName, f.Content)
		tags := append([]string{"imported"}, parseFrontmatterTags(f.Content)...)
		n, err := s.CreateNote(NoteInput{
			Title:      title,
			BodyMD:     body,
			NotebookID: notebookID,
			Type:       "note",
			Tags:       tags,
		})
		if err != nil {
			return result, fmt.Errorf("%s: %w", f.FileName, err)
		}
		result.Notes = append(result.Notes, n)
		result.Imported++
	}
	return result, nil
}

var filenameCleaner = strings.NewReplacer(
	"/", "-", "\\", "-", ":", "-", "*", "-", "?", "-", "\"", "-", "<", "-", ">", "-", "|", "-",
)

func safeFileName(title, fallback string) string {
	name := strings.TrimSpace(filenameCleaner.Replace(title))
	name = strings.Join(strings.Fields(name), " ")
	runes := []rune(name)
	if len(runes) > 80 {
		name = strings.TrimSpace(string(runes[:80]))
	}
	if name == "" || name == "." || name == ".." {
		return fallback
	}
	return name
}

func noteMarkdown(n Note, cards []BrainstormCard) string {
	var b strings.Builder
	title := n.Title
	if title == "" {
		title = "Untitled note"
	}
	b.WriteString("# ")
	b.WriteString(title)
	b.WriteString("\n\n")
	body := strings.TrimSpace(n.BodyMD)
	b.WriteString(body)
	if len(cards) > 0 {
		if body != "" {
			b.WriteString("\n\n")
		}
		b.WriteString("## Ideas\n\n")
		for _, c := range cards {
			text := strings.TrimSpace(strings.ReplaceAll(c.Text, "\n", " "))
			if text != "" {
				b.WriteString("- ")
				b.WriteString(text)
				b.WriteString("\n")
			}
		}
	}
	b.WriteString("\n")
	return b.String()
}

func (s *Service) ensureExportsDir() (string, error) {
	if err := os.MkdirAll(s.exportsDir, 0o700); err != nil {
		return "", err
	}
	return s.exportsDir, nil
}

// ExportAllMarkdown writes every active note to one zip of .md files inside
// <data dir>/exports.
func (s *Service) ExportAllMarkdown() (ExportResult, error) {
	dir, err := s.ensureExportsDir()
	if err != nil {
		return ExportResult{}, err
	}
	notes, err := s.ListNotes(NoteFilter{View: "all"})
	if err != nil {
		return ExportResult{}, err
	}
	stamp := time.Now().Format("20060102-150405")
	fileName := "persona-notes-" + stamp + ".zip"
	fullPath := filepath.Join(dir, fileName)
	f, err := os.Create(fullPath)
	if err != nil {
		return ExportResult{}, err
	}
	zw := zip.NewWriter(f)
	used := map[string]int{}
	count := 0
	for _, n := range notes {
		base := safeFileName(n.Title, fmt.Sprintf("untitled-%d", n.ID))
		used[base]++
		name := base
		if used[base] > 1 {
			name = fmt.Sprintf("%s-%d", base, used[base])
		}
		cards := []BrainstormCard{}
		if n.Type == "brainstorm" {
			cards, _ = s.ListCards(n.ID)
		}
		w, err := zw.Create(name + ".md")
		if err != nil {
			_ = zw.Close()
			_ = f.Close()
			_ = os.Remove(fullPath)
			return ExportResult{}, err
		}
		if _, err := io.WriteString(w, noteMarkdown(n, cards)); err != nil {
			_ = zw.Close()
			_ = f.Close()
			_ = os.Remove(fullPath)
			return ExportResult{}, err
		}
		count++
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		return ExportResult{}, err
	}
	if err := f.Close(); err != nil {
		return ExportResult{}, err
	}
	return ExportResult{Path: fullPath, FileName: fileName, Count: count}, nil
}

// ExportNoteMarkdown writes one note as a .md file inside <data dir>/exports.
func (s *Service) ExportNoteMarkdown(id int64) (ExportResult, error) {
	detail, err := s.GetNote(id)
	if err != nil {
		return ExportResult{}, err
	}
	dir, err := s.ensureExportsDir()
	if err != nil {
		return ExportResult{}, err
	}
	stamp := time.Now().Format("20060102-150405")
	base := safeFileName(detail.Note.Title, fmt.Sprintf("untitled-%d", detail.Note.ID))
	fileName := stamp + "-" + base + ".md"
	fullPath := filepath.Join(dir, fileName)
	if err := os.WriteFile(fullPath, []byte(noteMarkdown(detail.Note, detail.Cards)), 0o600); err != nil {
		return ExportResult{}, err
	}
	return ExportResult{Path: fullPath, FileName: fileName, Count: 1}, nil
}

// --- Brainstorm cards ---

const cardSelect = `SELECT id, note_id, text, color, x, y, converted_to_module, converted_to_id, created_at, updated_at FROM brainstorm_cards`

func scanCard(sc rowScanner) (BrainstormCard, error) {
	var c BrainstormCard
	err := sc.Scan(&c.ID, &c.NoteID, &c.Text, &c.Color, &c.X, &c.Y, &c.ConvertedToModule, &c.ConvertedToID, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func (s *Service) getCard(id int64) (BrainstormCard, error) {
	if id <= 0 {
		return BrainstormCard{}, errors.New("idea card not found")
	}
	c, err := scanCard(s.db.DB().QueryRow(cardSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return BrainstormCard{}, errors.New("idea card not found")
	}
	return c, err
}

func normCardColor(raw string) (string, error) {
	c := strings.TrimSpace(raw)
	if c == "" {
		return "#fbe7ef", nil
	}
	if !validHexColor(c) {
		return "", errors.New("idea color must be a hex color")
	}
	return c, nil
}

func normCardText(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if utf8.RuneCountInString(text) > 4000 {
		return "", errors.New("idea text is too long")
	}
	return text, nil
}

func clampPos(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 20000 {
		return 20000
	}
	return v
}

// ListCards returns the idea cards of a brainstorm note.
func (s *Service) ListCards(noteID int64) ([]BrainstormCard, error) {
	if err := s.noteExists(noteID); err != nil {
		return nil, err
	}
	rows, err := s.db.DB().Query(cardSelect+` WHERE note_id = ? ORDER BY id`, noteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BrainstormCard{}
	for rows.Next() {
		c, err := scanCard(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreateCard adds an idea card to a brainstorm note.
func (s *Service) CreateCard(noteID int64, text, color string, x, y float64) (BrainstormCard, error) {
	if _, err := s.getNoteRow(noteID); err != nil {
		return BrainstormCard{}, err
	}
	text, err := normCardText(text)
	if err != nil {
		return BrainstormCard{}, err
	}
	color, err = normCardColor(color)
	if err != nil {
		return BrainstormCard{}, err
	}
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO brainstorm_cards(note_id, text, color, x, y, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		noteID, text, color, clampPos(x), clampPos(y), now, now,
	)
	if err != nil {
		return BrainstormCard{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return BrainstormCard{}, err
	}
	return s.getCard(id)
}

// UpdateCard updates the text, color and position of an idea card.
func (s *Service) UpdateCard(in CardInput) (BrainstormCard, error) {
	if in.ID <= 0 {
		return BrainstormCard{}, errors.New("idea card is required")
	}
	if _, err := s.getCard(in.ID); err != nil {
		return BrainstormCard{}, err
	}
	text, err := normCardText(in.Text)
	if err != nil {
		return BrainstormCard{}, err
	}
	color, err := normCardColor(in.Color)
	if err != nil {
		return BrainstormCard{}, err
	}
	now := nowRFC()
	if _, err := s.db.DB().Exec(
		`UPDATE brainstorm_cards SET text = ?, color = ?, x = ?, y = ?, updated_at = ? WHERE id = ?`,
		text, color, clampPos(in.X), clampPos(in.Y), now, in.ID,
	); err != nil {
		return BrainstormCard{}, err
	}
	return s.getCard(in.ID)
}

// MoveCard updates only the position of an idea card (used after dragging).
func (s *Service) MoveCard(id int64, x, y float64) (BrainstormCard, error) {
	c, err := s.getCard(id)
	if err != nil {
		return BrainstormCard{}, err
	}
	now := nowRFC()
	if _, err := s.db.DB().Exec(
		`UPDATE brainstorm_cards SET x = ?, y = ?, updated_at = ? WHERE id = ?`,
		clampPos(x), clampPos(y), now, id,
	); err != nil {
		return BrainstormCard{}, err
	}
	c.X, c.Y, c.UpdatedAt = clampPos(x), clampPos(y), now
	return c, nil
}

// DeleteCard removes an idea card.
func (s *Service) DeleteCard(id int64) error {
	if _, err := s.getCard(id); err != nil {
		return err
	}
	_, err := s.db.DB().Exec(`DELETE FROM brainstorm_cards WHERE id = ?`, id)
	return err
}

// ideaTitle derives a short record title from an idea card's text.
func ideaTitle(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		line = strings.TrimLeft(line, "#-*+>0123456789. )")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		runes := []rune(line)
		if len(runes) > 120 {
			return strings.TrimSpace(string(runes[:120])) + "…"
		}
		return line
	}
	return ""
}

// ConvertCard turns an idea card into a note, task, project or skill and
// records the link on the card.
func (s *Service) ConvertCard(cardID int64, target string) (ConvertResult, error) {
	card, err := s.getCard(cardID)
	if err != nil {
		return ConvertResult{}, err
	}
	if card.ConvertedToModule != "" {
		return ConvertResult{}, fmt.Errorf("idea was already converted to %s #%d", card.ConvertedToModule, card.ConvertedToID)
	}
	text := strings.TrimSpace(card.Text)
	if text == "" {
		return ConvertResult{}, errors.New("idea text is required before converting")
	}
	title := ideaTitle(text)
	if title == "" {
		title = "Untitled idea"
	}
	target = strings.ToLower(strings.TrimSpace(target))
	var module string
	var toID int64
	switch target {
	case "note":
		note, err := s.getNoteRow(card.NoteID)
		if err != nil {
			return ConvertResult{}, err
		}
		created, err := s.CreateNote(NoteInput{
			Title:      title,
			BodyMD:     text,
			NotebookID: note.NotebookID,
			Type:       "note",
		})
		if err != nil {
			return ConvertResult{}, err
		}
		module, toID = "notes", created.ID
	case "task":
		if s.tasks == nil {
			return ConvertResult{}, errors.New("todos module is not available")
		}
		id, err := s.tasks.CreateTaskFromIdea(title, text)
		if err != nil {
			return ConvertResult{}, err
		}
		module, toID = "todos", id
	case "project":
		if s.projects == nil {
			return ConvertResult{}, errors.New("projects module is not available")
		}
		id, err := s.projects.CreateProjectFromIdea(title, text)
		if err != nil {
			return ConvertResult{}, err
		}
		module, toID = "projects", id
	case "skill":
		if s.skills == nil {
			return ConvertResult{}, errors.New("converting to a skill is available once the Skills module is installed (M5)")
		}
		id, err := s.skills.CreateSkillFromIdea(title, text)
		if err != nil {
			return ConvertResult{}, err
		}
		module, toID = "skills", id
	default:
		return ConvertResult{}, errors.New("target must be note, task, project or skill")
	}
	now := nowRFC()
	if _, err := s.db.DB().Exec(
		`UPDATE brainstorm_cards SET converted_to_module = ?, converted_to_id = ?, updated_at = ? WHERE id = ?`,
		module, toID, now, card.ID,
	); err != nil {
		return ConvertResult{}, err
	}
	updated, err := s.getCard(card.ID)
	if err != nil {
		return ConvertResult{}, err
	}
	return ConvertResult{Card: updated, ToModule: module, ToID: toID}, nil
}
