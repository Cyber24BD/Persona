package notes

import (
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const templateSelect = `SELECT id, name, description, icon, color, type, body_md, tags, built_in, position, created_at, updated_at FROM note_templates`

func scanTemplate(sc rowScanner) (NoteTemplate, error) {
	var t NoteTemplate
	var tagsRaw string
	var builtIn int
	err := sc.Scan(&t.ID, &t.Name, &t.Description, &t.Icon, &t.Color, &t.Type, &t.BodyMD, &tagsRaw, &builtIn, &t.Position, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return t, err
	}
	t.BuiltIn = builtIn != 0
	t.Tags = parseTemplateTags(tagsRaw)
	return t, nil
}

func parseTemplateTags(raw string) []string {
	out := []string{}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out
	}
	if strings.HasPrefix(raw, "[") {
		if err := json.Unmarshal([]byte(raw), &out); err == nil {
			if out == nil {
				out = []string{}
			}
			return out
		}
	}
	for _, part := range strings.Split(raw, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func encodeTemplateTags(tags []string) string {
	if tags == nil {
		tags = []string{}
	}
	b, _ := json.Marshal(tags)
	return string(b)
}

func cleanTemplateTags(tags []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if utf8.RuneCountInString(t) > 60 {
			return nil, errors.New("tag name is too long")
		}
		key := strings.ToLower(t)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, t)
		if len(out) >= 30 {
			break
		}
	}
	return out, nil
}

func normalizeTemplateInput(in NoteTemplateInput) (NoteTemplateInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return in, errors.New("template name is required")
	}
	if utf8.RuneCountInString(in.Name) > 120 {
		return in, errors.New("template name is too long")
	}
	in.Description = strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(in.Description) > 500 {
		return in, errors.New("template description is too long")
	}
	in.Icon = strings.TrimSpace(in.Icon)
	if in.Icon == "" {
		in.Icon = "file-text"
	}
	if utf8.RuneCountInString(in.Icon) > 40 {
		return in, errors.New("template icon name is too long")
	}
	in.Color = strings.TrimSpace(in.Color)
	if in.Color == "" {
		in.Color = defaultNotebookColor
	}
	if !validHexColor(in.Color) {
		return in, errors.New("template color must be a hex color")
	}
	in.Type = strings.ToLower(strings.TrimSpace(in.Type))
	if in.Type == "" {
		in.Type = "note"
	}
	if in.Type != "note" && in.Type != "brainstorm" {
		return in, errors.New("template type must be note or brainstorm")
	}
	if len(in.BodyMD) > maxBodyLen {
		return in, errors.New("template body is too long")
	}
	tags, err := cleanTemplateTags(in.Tags)
	if err != nil {
		return in, err
	}
	in.Tags = tags
	if in.Position < 0 {
		in.Position = 0
	}
	return in, nil
}

func (s *Service) getTemplate(id int64) (NoteTemplate, error) {
	if id <= 0 {
		return NoteTemplate{}, errors.New("template not found")
	}
	t, err := scanTemplate(s.db.DB().QueryRow(templateSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return NoteTemplate{}, errors.New("template not found")
	}
	return t, err
}

// ListNoteTemplates returns built-in and custom note templates.
func (s *Service) ListNoteTemplates() ([]NoteTemplate, error) {
	rows, err := s.db.DB().Query(templateSelect + ` ORDER BY position ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NoteTemplate{}
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SaveNoteTemplate creates or updates a note template.
func (s *Service) SaveNoteTemplate(in NoteTemplateInput) (NoteTemplate, error) {
	if in.ID < 0 {
		return NoteTemplate{}, errors.New("template id is invalid")
	}
	in, err := normalizeTemplateInput(in)
	if err != nil {
		return NoteTemplate{}, err
	}
	if in.ID > 0 {
		existing, err := s.getTemplate(in.ID)
		if err != nil {
			return NoteTemplate{}, err
		}
		if existing.BuiltIn {
			return NoteTemplate{}, errors.New("built-in templates cannot be edited; duplicate it into a custom template instead")
		}
	}
	var dup int
	if err := s.db.DB().QueryRow(
		`SELECT COUNT(*) FROM note_templates WHERE name = ? COLLATE NOCASE AND id != ?`, in.Name, in.ID,
	).Scan(&dup); err != nil {
		return NoteTemplate{}, err
	}
	if dup > 0 {
		return NoteTemplate{}, errors.New("a template with this name already exists")
	}
	now := nowRFC()
	tags := encodeTemplateTags(in.Tags)
	if in.ID == 0 {
		res, err := s.db.DB().Exec(
			`INSERT INTO note_templates(name, description, icon, color, type, body_md, tags, built_in, position, created_at, updated_at)
			 VALUES(?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?)`,
			in.Name, in.Description, in.Icon, in.Color, in.Type, in.BodyMD, tags, in.Position, now, now,
		)
		if err != nil {
			return NoteTemplate{}, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return NoteTemplate{}, err
		}
		return s.getTemplate(id)
	}
	res, err := s.db.DB().Exec(
		`UPDATE note_templates SET name = ?, description = ?, icon = ?, color = ?, type = ?, body_md = ?, tags = ?, position = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.Description, in.Icon, in.Color, in.Type, in.BodyMD, tags, in.Position, now, in.ID,
	)
	if err != nil {
		return NoteTemplate{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return NoteTemplate{}, errors.New("template not found")
	}
	return s.getTemplate(in.ID)
}

// DeleteNoteTemplate removes a custom note template. Built-in templates are
// shipped with the app and stay read-only.
func (s *Service) DeleteNoteTemplate(id int64) error {
	if id <= 0 {
		return errors.New("template not found")
	}
	tpl, err := s.getTemplate(id)
	if err != nil {
		return err
	}
	if tpl.BuiltIn {
		return errors.New("built-in templates cannot be deleted")
	}
	res, err := s.db.DB().Exec(`DELETE FROM note_templates WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("template not found")
	}
	return nil
}

var templateTokenRe = regexp.MustCompile(`(?i)\{\{\s*(title|date|time|datetime|week_start|weekday)\s*\}\}`)

// RenderNoteTemplateText replaces {{title}}, {{date}}, {{time}}, {{datetime}},
// {{week_start}} and {{weekday}} placeholders with local values.
func RenderNoteTemplateText(body, title string, now time.Time) string {
	if !strings.Contains(body, "{{") {
		return body
	}
	if title == "" {
		title = "Untitled note"
	}
	weekday := now.Weekday()
	offset := (int(weekday) + 6) % 7
	weekStart := now.AddDate(0, 0, -offset)
	return templateTokenRe.ReplaceAllStringFunc(body, func(token string) string {
		m := templateTokenRe.FindStringSubmatch(token)
		if len(m) < 2 {
			return token
		}
		switch strings.ToLower(m[1]) {
		case "title":
			return title
		case "date":
			return now.Format("2006-01-02")
		case "time":
			return now.Format("15:04")
		case "datetime":
			return now.Format("2006-01-02 15:04")
		case "week_start":
			return weekStart.Format("2006-01-02")
		case "weekday":
			return now.Format("Monday")
		}
		return token
	})
}

// CreateNoteFromTemplate creates a note using a template's body, tags, type
// and rendered placeholders.
func (s *Service) CreateNoteFromTemplate(in ApplyNoteTemplateInput) (Note, error) {
	tpl, err := s.getTemplate(in.TemplateID)
	if err != nil {
		return Note{}, err
	}
	now := time.Now()
	titleSeed := strings.TrimSpace(in.Title)
	if titleSeed == "" {
		titleSeed = tpl.Name
	}
	title := strings.TrimSpace(RenderNoteTemplateText(titleSeed, tpl.Name, now))
	body := RenderNoteTemplateText(tpl.BodyMD, title, now)
	tags := make([]string, 0, len(tpl.Tags)+len(in.Tags))
	tags = append(tags, tpl.Tags...)
	tags = append(tags, in.Tags...)
	return s.CreateNote(NoteInput{
		Title:      title,
		BodyMD:     body,
		NotebookID: in.NotebookID,
		Type:       tpl.Type,
		Tags:       tags,
	})
}

// parseFrontmatterTags reads simple YAML frontmatter tags from an Obsidian or
// Markdown file. It supports `tags: [a, b]`, `tags: a, b` and YAML list items.
func parseFrontmatterTags(content string) []string {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")
	if !strings.HasPrefix(content, "---\n") {
		return []string{}
	}
	rest := content[4:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return []string{}
	}
	front := rest[:end]
	lines := strings.Split(front, "\n")
	out := []string{}
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)
		if !strings.HasPrefix(lower, "tags:") && !strings.HasPrefix(lower, "tag:") {
			continue
		}
		val := strings.TrimSpace(trimmed[strings.Index(trimmed, ":")+1:])
		if val != "" {
			if strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]") {
				val = strings.TrimSuffix(strings.TrimPrefix(val, "["), "]")
			}
			for _, part := range strings.FieldsFunc(val, func(r rune) bool { return r == ',' || r == ' ' }) {
				if p := strings.Trim(strings.TrimSpace(part), `"'`); p != "" {
					out = append(out, p)
				}
			}
			continue
		}
		// YAML list form:
		// tags:
		//   - one
		//   - two
		for j := i + 1; j < len(lines); j++ {
			item := strings.TrimSpace(lines[j])
			if !strings.HasPrefix(item, "-") {
				break
			}
			if p := strings.Trim(strings.TrimSpace(strings.TrimPrefix(item, "-")), `"'`); p != "" {
				out = append(out, p)
			}
		}
	}
	clean, err := cleanTemplateTags(out)
	if err != nil {
		return []string{}
	}
	return clean
}
