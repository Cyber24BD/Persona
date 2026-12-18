package skills

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"persona/internal/store"
)

const (
	dateLayout      = "2006-01-02"
	defaultColor    = "#6d3fc0"
	defaultIcon     = "graduation-cap"
	defaultCategory = "General"
	maxNameLen      = 200
	maxCategoryLen  = 80
	maxDescLen      = 20000
	maxLogNoteLen   = 2000
	maxGoalTitleLen = 300
	maxResourceNote = 4000
	maxURLLen       = 2000
)

// Service owns skills, progress logs, goals, resources and certificates.
type Service struct {
	db              *store.Store
	dataDir         string
	attachDir       string
	fetchAttachment func(int64) error
}

// NewService builds the skills service. dataDir is Persona's data folder;
// certificate attachments live under <dataDir>/attachments/skills.
func NewService(st *store.Store, dataDir string) *Service {
	return &Service{
		db:        st,
		dataDir:   dataDir,
		attachDir: filepath.Join(dataDir, "attachments"),
	}
}

// SetAttachmentFetcher wires Cloud Sync so missing certificate attachment
// files can be downloaded on demand before preview.
func (s *Service) SetAttachmentFetcher(fn func(int64) error) { s.fetchAttachment = fn }

func nowRFC() string { return time.Now().UTC().Format(time.RFC3339) }

func todayLocal() string { return time.Now().Format(dateLayout) }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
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

func normDate(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if _, err := time.Parse(dateLayout, raw); err != nil {
		return "", errors.New("date must use YYYY-MM-DD")
	}
	return raw, nil
}

func normalizeSkillInput(in SkillInput) (SkillInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return in, errors.New("skill name is required")
	}
	if utf8.RuneCountInString(in.Name) > maxNameLen {
		return in, errors.New("skill name is too long")
	}
	in.Category = strings.TrimSpace(in.Category)
	if in.Category == "" {
		in.Category = defaultCategory
	}
	if utf8.RuneCountInString(in.Category) > maxCategoryLen {
		return in, errors.New("category is too long")
	}
	in.DescriptionMD = strings.TrimSpace(in.DescriptionMD)
	if utf8.RuneCountInString(in.DescriptionMD) > maxDescLen {
		return in, errors.New("description is too long")
	}
	in.Color = strings.TrimSpace(in.Color)
	if in.Color == "" {
		in.Color = defaultColor
	}
	if !validHexColor(in.Color) {
		return in, errors.New("color must be a hex color")
	}
	in.Icon = strings.TrimSpace(in.Icon)
	if in.Icon == "" {
		in.Icon = defaultIcon
	}
	if len(in.Icon) > 40 {
		return in, errors.New("icon name is too long")
	}
	in.Status = strings.ToLower(strings.TrimSpace(in.Status))
	if in.Status == "" {
		in.Status = "learning"
	}
	switch in.Status {
	case "learning", "practicing", "proficient", "paused", "archived":
	default:
		return in, errors.New("status must be learning, practicing, proficient, paused or archived")
	}
	if in.Progress < 0 || in.Progress > 100 {
		return in, errors.New("progress must be between 0 and 100")
	}
	if in.Level < 0 || in.Level > 10 {
		return in, errors.New("level must be between 0 and 10")
	}
	sd, err := normDate(in.StartDate)
	if err != nil {
		return in, fmt.Errorf("start date: %w", err)
	}
	in.StartDate = sd
	td, err := normDate(in.TargetDate)
	if err != nil {
		return in, fmt.Errorf("target date: %w", err)
	}
	in.TargetDate = td
	if in.StartDate != "" && in.TargetDate != "" && in.TargetDate < in.StartDate {
		return in, errors.New("target date cannot be before start date")
	}
	return in, nil
}

const skillSelect = `SELECT id, name, category, description_md, color, icon, status, progress, level,
	start_date, target_date, archived_at, created_at, updated_at FROM skills`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSkill(sc rowScanner) (Skill, error) {
	var sk Skill
	err := sc.Scan(
		&sk.ID, &sk.Name, &sk.Category, &sk.DescriptionMD, &sk.Color, &sk.Icon, &sk.Status,
		&sk.Progress, &sk.Level, &sk.StartDate, &sk.TargetDate, &sk.ArchivedAt,
		&sk.CreatedAt, &sk.UpdatedAt,
	)
	return sk, err
}

func (s *Service) rawSkill(id int64) (Skill, error) {
	if id <= 0 {
		return Skill{}, errors.New("skill not found")
	}
	sk, err := scanSkill(s.db.DB().QueryRow(skillSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return Skill{}, errors.New("skill not found")
	}
	return sk, err
}

func (s *Service) skillExists(id int64) error {
	_, err := s.rawSkill(id)
	return err
}

func (s *Service) fillDerived(sk *Skill) error {
	sk.Tags = []string{}
	sk.LogCount = 0
	sk.TotalMinutes = 0
	sk.LastLogDate = ""
	sk.LastLogMinutes = 0
	sk.GoalCount = 0
	sk.GoalDoneCount = 0
	sk.ResourceCount = 0
	sk.CertificateCount = 0
	if err := s.db.DB().QueryRow(
		`SELECT COUNT(*), COALESCE(SUM(minutes), 0) FROM skill_logs WHERE skill_id = ?`, sk.ID,
	).Scan(&sk.LogCount, &sk.TotalMinutes); err != nil {
		return err
	}
	err := s.db.DB().QueryRow(
		`SELECT date, minutes FROM skill_logs WHERE skill_id = ? ORDER BY date DESC, id DESC LIMIT 1`, sk.ID,
	).Scan(&sk.LastLogDate, &sk.LastLogMinutes)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if err := s.db.DB().QueryRow(
		`SELECT COUNT(*), COALESCE(SUM(done), 0) FROM skill_goals WHERE skill_id = ?`, sk.ID,
	).Scan(&sk.GoalCount, &sk.GoalDoneCount); err != nil {
		return err
	}
	if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM skill_resources WHERE skill_id = ?`, sk.ID).Scan(&sk.ResourceCount); err != nil {
		return err
	}
	if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM skill_certificates WHERE skill_id = ?`, sk.ID).Scan(&sk.CertificateCount); err != nil {
		return err
	}
	return nil
}

func (s *Service) getSkill(id int64) (Skill, error) {
	sk, err := s.rawSkill(id)
	if err != nil {
		return Skill{}, err
	}
	if err := s.fillDerived(&sk); err != nil {
		return Skill{}, err
	}
	tags, err := store.EntityTags(s.db.DB(), "skills", id)
	if err != nil {
		return Skill{}, err
	}
	if tags != nil {
		sk.Tags = tags
	}
	return sk, nil
}

// ListSkills returns skills matching the filter, including derived counts,
// minutes totals and recent log info.
func (s *Service) ListSkills(filter SkillFilter) ([]Skill, error) {
	status := strings.ToLower(strings.TrimSpace(filter.Status))
	category := strings.ToLower(strings.TrimSpace(filter.Category))
	search := strings.ToLower(strings.TrimSpace(filter.Search))

	where := []string{}
	args := []any{}
	includeArchived := filter.IncludeArchived || status == "archived"
	if !includeArchived {
		where = append(where, "archived_at = ''")
	}
	if status != "" {
		where = append(where, "LOWER(status) = ?")
		args = append(args, status)
	}
	if category != "" {
		where = append(where, "LOWER(category) = ?")
		args = append(args, category)
	}
	if search != "" {
		like := "%" + search + "%"
		where = append(where, "(LOWER(name) LIKE ? OR LOWER(category) LIKE ? OR LOWER(description_md) LIKE ?)")
		args = append(args, like, like, like)
	}
	query := skillSelect
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY CASE WHEN archived_at = '' THEN 0 ELSE 1 END, id"
	rows, err := s.db.DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	out := []Skill{}
	for rows.Next() {
		sk, err := scanSkill(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, sk)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	tagsByID, err := store.EntityTagsForModule(s.db.DB(), "skills")
	if err != nil {
		return nil, err
	}
	for i := range out {
		if err := s.fillDerived(&out[i]); err != nil {
			return nil, err
		}
		if tags, ok := tagsByID[out[i].ID]; ok && tags != nil {
			out[i].Tags = tags
		}
	}
	return out, nil
}

// CreateSkill creates a skill with its tags.
func (s *Service) CreateSkill(in SkillInput) (Skill, error) {
	in, err := normalizeSkillInput(in)
	if err != nil {
		return Skill{}, err
	}
	now := nowRFC()
	archivedAt := ""
	if in.Status == "archived" {
		archivedAt = now
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Skill{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO skills(name, category, description_md, color, icon, status, progress, level,
		 start_date, target_date, archived_at, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Name, in.Category, in.DescriptionMD, in.Color, in.Icon, in.Status, in.Progress, in.Level,
		in.StartDate, in.TargetDate, archivedAt, now, now,
	)
	if err != nil {
		return Skill{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Skill{}, err
	}
	if err := store.SetEntityTags(tx, "skills", id, in.Tags); err != nil {
		return Skill{}, err
	}
	if err := tx.Commit(); err != nil {
		return Skill{}, err
	}
	_ = store.LogActivity(s.db.DB(), "skills", id, "created", "Skill created", "user")
	return s.getSkill(id)
}

// UpdateSkill replaces the editable fields and tags of a skill.
func (s *Service) UpdateSkill(in SkillInput) (Skill, error) {
	if in.ID <= 0 {
		return Skill{}, errors.New("skill is required")
	}
	existing, err := s.rawSkill(in.ID)
	if err != nil {
		return Skill{}, err
	}
	in, err = normalizeSkillInput(in)
	if err != nil {
		return Skill{}, err
	}
	now := nowRFC()
	archivedAt := existing.ArchivedAt
	if in.Status == "archived" {
		if archivedAt == "" {
			archivedAt = now
		}
	} else {
		archivedAt = ""
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Skill{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE skills SET name = ?, category = ?, description_md = ?, color = ?, icon = ?, status = ?,
		 progress = ?, level = ?, start_date = ?, target_date = ?, archived_at = ?, updated_at = ?
		 WHERE id = ?`,
		in.Name, in.Category, in.DescriptionMD, in.Color, in.Icon, in.Status, in.Progress, in.Level,
		in.StartDate, in.TargetDate, archivedAt, now, in.ID,
	); err != nil {
		return Skill{}, err
	}
	if err := store.SetEntityTags(tx, "skills", in.ID, in.Tags); err != nil {
		return Skill{}, err
	}
	if err := tx.Commit(); err != nil {
		return Skill{}, err
	}
	_ = store.LogActivity(s.db.DB(), "skills", in.ID, "updated", "Skill updated", "user")
	return s.getSkill(in.ID)
}

// SetSkillArchived archives or restores a skill.
func (s *Service) SetSkillArchived(id int64, archived bool) (Skill, error) {
	existing, err := s.rawSkill(id)
	if err != nil {
		return Skill{}, err
	}
	now := nowRFC()
	archivedAt := ""
	status := existing.Status
	if archived {
		archivedAt = now
		status = "archived"
	} else if status == "archived" {
		status = "learning"
	}
	if _, err := s.db.DB().Exec(
		`UPDATE skills SET archived_at = ?, status = ?, updated_at = ? WHERE id = ?`,
		archivedAt, status, now, id,
	); err != nil {
		return Skill{}, err
	}
	kind := "restored"
	message := "Skill restored"
	if archived {
		kind = "archived"
		message = "Skill archived"
	}
	_ = store.LogActivity(s.db.DB(), "skills", id, kind, message, "user")
	return s.getSkill(id)
}

// DeleteSkill removes a skill with its logs, goals, resources, certificates,
// certificate attachments, tags and activity.
func (s *Service) DeleteSkill(id int64) error {
	if _, err := s.rawSkill(id); err != nil {
		return err
	}
	rows, err := s.db.DB().Query(
		`SELECT a.stored_name FROM attachments a
		 JOIN skill_certificates c ON a.owner_module = 'skills' AND a.owner_id = c.id
		 WHERE c.skill_id = ?`, id,
	)
	if err != nil {
		return err
	}
	stored := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return err
		}
		stored = append(stored, name)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	queries := []string{
		`DELETE FROM attachments WHERE owner_module = 'skills' AND owner_id IN (SELECT id FROM skill_certificates WHERE skill_id = ?)`,
		`DELETE FROM skill_certificates WHERE skill_id = ?`,
		`DELETE FROM skill_resources WHERE skill_id = ?`,
		`DELETE FROM skill_goals WHERE skill_id = ?`,
		`DELETE FROM skill_logs WHERE skill_id = ?`,
		`DELETE FROM tag_links WHERE entity_module = 'skills' AND entity_id = ?`,
		`DELETE FROM activity_log WHERE entity_module = 'skills' AND entity_id = ?`,
		`DELETE FROM skills WHERE id = ?`,
	}
	for _, q := range queries {
		if _, err := tx.Exec(q, id); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for _, name := range stored {
		s.removeAttachmentFile(name)
	}
	return nil
}

// --- Progress logs ---

const logSelect = `SELECT id, skill_id, date, minutes, progress_delta, note, created_at FROM skill_logs`

func scanLog(sc rowScanner) (SkillLog, error) {
	var l SkillLog
	err := sc.Scan(&l.ID, &l.SkillID, &l.Date, &l.Minutes, &l.ProgressDelta, &l.Note, &l.CreatedAt)
	return l, err
}

func (s *Service) getLog(id int64) (SkillLog, error) {
	if id <= 0 {
		return SkillLog{}, errors.New("progress log not found")
	}
	l, err := scanLog(s.db.DB().QueryRow(logSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return SkillLog{}, errors.New("progress log not found")
	}
	return l, err
}

func (s *Service) listLogs(skillID int64) ([]SkillLog, error) {
	rows, err := s.db.DB().Query(logSelect+` WHERE skill_id = ? ORDER BY date DESC, id DESC`, skillID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SkillLog{}
	for rows.Next() {
		l, err := scanLog(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// LogProgress records practice minutes and/or a progress change, then updates
// the skill's progress. The stored delta is the effective change after
// clamping progress to 0..100.
func (s *Service) LogProgress(in SkillLogInput) (SkillLog, error) {
	sk, err := s.rawSkill(in.SkillID)
	if err != nil {
		return SkillLog{}, err
	}
	if sk.ArchivedAt != "" {
		return SkillLog{}, errors.New("restore the skill before logging progress")
	}
	date, err := normDate(in.Date)
	if err != nil {
		return SkillLog{}, err
	}
	if date == "" {
		date = todayLocal()
	}
	if date > todayLocal() {
		return SkillLog{}, errors.New("cannot log a future date")
	}
	if in.Minutes < 0 || in.Minutes > 10000 {
		return SkillLog{}, errors.New("minutes must be between 0 and 10000")
	}
	if in.ProgressDelta < -100 || in.ProgressDelta > 100 {
		return SkillLog{}, errors.New("progress change must be between -100 and 100")
	}
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > maxLogNoteLen {
		return SkillLog{}, errors.New("note is too long")
	}

	tx, err := s.db.DB().Begin()
	if err != nil {
		return SkillLog{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var cur int
	if err := tx.QueryRow(`SELECT progress FROM skills WHERE id = ?`, in.SkillID).Scan(&cur); err != nil {
		return SkillLog{}, err
	}
	newProgress := clampInt(cur+in.ProgressDelta, 0, 100)
	applied := newProgress - cur
	now := nowRFC()
	res, err := tx.Exec(
		`INSERT INTO skill_logs(skill_id, date, minutes, progress_delta, note, created_at) VALUES(?, ?, ?, ?, ?, ?)`,
		in.SkillID, date, in.Minutes, applied, note, now,
	)
	if err != nil {
		return SkillLog{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return SkillLog{}, err
	}
	if _, err := tx.Exec(`UPDATE skills SET progress = ?, updated_at = ? WHERE id = ?`, newProgress, now, in.SkillID); err != nil {
		return SkillLog{}, err
	}
	if err := tx.Commit(); err != nil {
		return SkillLog{}, err
	}
	_ = store.LogActivity(s.db.DB(), "skills", in.SkillID, "logged", fmt.Sprintf("Progress logged for %s", date), "user")
	return s.getLog(id)
}

// DeleteSkillLog removes one progress log and reverses its effective progress
// change on the skill.
func (s *Service) DeleteSkillLog(id int64) error {
	if id <= 0 {
		return errors.New("progress log not found")
	}
	var skillID int64
	var delta int
	err := s.db.DB().QueryRow(`SELECT skill_id, progress_delta FROM skill_logs WHERE id = ?`, id).Scan(&skillID, &delta)
	if err == sql.ErrNoRows {
		return errors.New("progress log not found")
	}
	if err != nil {
		return err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM skill_logs WHERE id = ?`, id); err != nil {
		return err
	}
	if delta != 0 {
		if _, err := tx.Exec(
			`UPDATE skills SET progress = MAX(0, MIN(100, progress - ?)), updated_at = ? WHERE id = ?`,
			delta, now, skillID,
		); err != nil {
			return err
		}
	} else if _, err := tx.Exec(`UPDATE skills SET updated_at = ? WHERE id = ?`, now, skillID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_ = store.LogActivity(s.db.DB(), "skills", skillID, "log_deleted", "Progress log removed", "user")
	return nil
}

// --- Goals ---

const goalSelect = `SELECT id, skill_id, title, done, due_date, position, created_at, updated_at FROM skill_goals`

func scanGoal(sc rowScanner) (SkillGoal, error) {
	var g SkillGoal
	var done int
	err := sc.Scan(&g.ID, &g.SkillID, &g.Title, &done, &g.DueDate, &g.Position, &g.CreatedAt, &g.UpdatedAt)
	g.Done = done != 0
	return g, err
}

func (s *Service) getGoal(id int64) (SkillGoal, error) {
	if id <= 0 {
		return SkillGoal{}, errors.New("goal not found")
	}
	g, err := scanGoal(s.db.DB().QueryRow(goalSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return SkillGoal{}, errors.New("goal not found")
	}
	return g, err
}

func (s *Service) listGoals(skillID int64) ([]SkillGoal, error) {
	rows, err := s.db.DB().Query(goalSelect+` WHERE skill_id = ? ORDER BY position, id`, skillID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SkillGoal{}
	for rows.Next() {
		g, err := scanGoal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func normalizeGoalInput(in SkillGoalInput) (SkillGoalInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return in, errors.New("goal title is required")
	}
	if utf8.RuneCountInString(in.Title) > maxGoalTitleLen {
		return in, errors.New("goal title is too long")
	}
	d, err := normDate(in.DueDate)
	if err != nil {
		return in, fmt.Errorf("due date: %w", err)
	}
	in.DueDate = d
	return in, nil
}

// CreateGoal adds a goal to a skill.
func (s *Service) CreateGoal(in SkillGoalInput) (SkillGoal, error) {
	if err := s.skillExists(in.SkillID); err != nil {
		return SkillGoal{}, err
	}
	in, err := normalizeGoalInput(in)
	if err != nil {
		return SkillGoal{}, err
	}
	if in.Position <= 0 {
		var maxPos sql.NullInt64
		if err := s.db.DB().QueryRow(`SELECT MAX(position) FROM skill_goals WHERE skill_id = ?`, in.SkillID).Scan(&maxPos); err != nil {
			return SkillGoal{}, err
		}
		if maxPos.Valid {
			in.Position = int(maxPos.Int64) + 1
		} else {
			in.Position = 1
		}
	}
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO skill_goals(skill_id, title, done, due_date, position, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		in.SkillID, in.Title, boolInt(in.Done), in.DueDate, in.Position, now, now,
	)
	if err != nil {
		return SkillGoal{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return SkillGoal{}, err
	}
	_ = store.LogActivity(s.db.DB(), "skills", in.SkillID, "goal_added", "Goal added", "user")
	return s.getGoal(id)
}

// UpdateGoal updates a goal's title, done flag, due date and position.
func (s *Service) UpdateGoal(in SkillGoalInput) (SkillGoal, error) {
	existing, err := s.getGoal(in.ID)
	if err != nil {
		return SkillGoal{}, err
	}
	if in.SkillID > 0 && in.SkillID != existing.SkillID {
		return SkillGoal{}, errors.New("goal does not belong to that skill")
	}
	in.SkillID = existing.SkillID
	in, err = normalizeGoalInput(in)
	if err != nil {
		return SkillGoal{}, err
	}
	if in.Position < 0 {
		in.Position = 0
	}
	if _, err := s.db.DB().Exec(
		`UPDATE skill_goals SET title = ?, done = ?, due_date = ?, position = ?, updated_at = ? WHERE id = ?`,
		in.Title, boolInt(in.Done), in.DueDate, in.Position, nowRFC(), in.ID,
	); err != nil {
		return SkillGoal{}, err
	}
	return s.getGoal(in.ID)
}

// SetGoalDone marks a goal done or not done.
func (s *Service) SetGoalDone(id int64, done bool) (SkillGoal, error) {
	if _, err := s.getGoal(id); err != nil {
		return SkillGoal{}, err
	}
	if _, err := s.db.DB().Exec(`UPDATE skill_goals SET done = ?, updated_at = ? WHERE id = ?`, boolInt(done), nowRFC(), id); err != nil {
		return SkillGoal{}, err
	}
	return s.getGoal(id)
}

// DeleteGoal removes a goal.
func (s *Service) DeleteGoal(id int64) error {
	g, err := s.getGoal(id)
	if err != nil {
		return err
	}
	if _, err := s.db.DB().Exec(`DELETE FROM skill_goals WHERE id = ?`, id); err != nil {
		return err
	}
	_ = store.LogActivity(s.db.DB(), "skills", g.SkillID, "goal_deleted", "Goal removed", "user")
	return nil
}
