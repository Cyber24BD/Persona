package goals

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"persona/internal/store"
)

const (
	dateLayout  = "2006-01-02"
	maxTitleLen = 200
	maxDescLen  = 100000
	moduleName  = "goals"
)

// Service owns goals, milestones, progress, categories and tags.
type Service struct {
	db *store.Store
}

// NewService creates a goals service over the shared store.
func NewService(st *store.Store) *Service {
	return &Service{db: st}
}

const goalSelect = `SELECT g.id, g.title, g.description_md, g.category, g.period, g.start_date, g.target_date,
	g.status, g.progress, g.color, g.created_at, g.updated_at,
	(SELECT COUNT(*) FROM goal_milestones gm WHERE gm.goal_id = g.id),
	(SELECT COUNT(*) FROM goal_milestones gm WHERE gm.goal_id = g.id AND gm.done = 1)
	FROM goals g`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanGoal(sc rowScanner) (Goal, error) {
	var g Goal
	var total, done int
	if err := sc.Scan(
		&g.ID, &g.Title, &g.DescriptionMD, &g.Category, &g.Period, &g.StartDate, &g.TargetDate,
		&g.Status, &g.Progress, &g.Color, &g.CreatedAt, &g.UpdatedAt, &total, &done,
	); err != nil {
		return Goal{}, err
	}
	g.MilestoneTotal = total
	g.MilestoneDone = done
	g.Milestones = []Milestone{}
	if total > 0 {
		g.Progress = int(math.Round(float64(done) * 100 / float64(total)))
	}
	g.Tags = []string{}
	return g, nil
}

// ListGoals returns goals with optional status, category, period, tag and
// search filters. Effective progress is derived from milestones when present.
func (s *Service) ListGoals(filter GoalFilter) ([]Goal, error) {
	where := []string{"1=1"}
	args := []any{}
	switch status := strings.ToLower(strings.TrimSpace(filter.Status)); status {
	case "", "current":
		where = append(where, "g.status != 'archived'")
	case "all":
	default:
		if !validStatus(status) {
			return nil, errors.New("status must be active, completed, paused, archived or all")
		}
		where = append(where, "g.status = ?")
		args = append(args, status)
	}
	if cat := strings.TrimSpace(filter.Category); cat != "" {
		where = append(where, "g.category = ? COLLATE NOCASE")
		args = append(args, cat)
	}
	if period := strings.ToLower(strings.TrimSpace(filter.Period)); period != "" {
		if !validPeriod(period) {
			return nil, errors.New("period must be year, quarter, month or custom")
		}
		where = append(where, "g.period = ?")
		args = append(args, period)
	}
	if tag := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(filter.Tag), "#")); tag != "" {
		where = append(where, `EXISTS (SELECT 1 FROM tag_links tl JOIN tags t ON t.id = tl.tag_id
			WHERE tl.entity_module = 'goals' AND tl.entity_id = g.id AND t.name = ? COLLATE NOCASE)`)
		args = append(args, tag)
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		where = append(where, `(g.title LIKE ? ESCAPE '\' OR g.description_md LIKE ? ESCAPE '\' OR g.category LIKE ? ESCAPE '\')`)
		like := "%" + escapeLike(q) + "%"
		args = append(args, like, like, like)
	}
	query := goalSelect + ` WHERE ` + strings.Join(where, " AND ") + ` ORDER BY
		CASE g.status WHEN 'active' THEN 0 WHEN 'paused' THEN 1 WHEN 'completed' THEN 2 ELSE 3 END,
		CASE WHEN g.target_date = '' THEN 1 ELSE 0 END, g.target_date, g.id DESC`
	rows, err := s.db.DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	out := []Goal{}
	for rows.Next() {
		g, err := scanGoal(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	tagMap, err := store.EntityTagsForModule(s.db.DB(), moduleName)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if tags := tagMap[out[i].ID]; len(tags) > 0 {
			out[i].Tags = tags
		}
	}
	return out, nil
}

// GetGoal returns one goal with milestones and tags.
func (s *Service) GetGoal(id int64) (Goal, error) {
	if id <= 0 {
		return Goal{}, errors.New("goal not found")
	}
	g, err := scanGoal(s.db.DB().QueryRow(goalSelect+` WHERE g.id = ?`, id))
	if err == sql.ErrNoRows {
		return Goal{}, errors.New("goal not found")
	}
	if err != nil {
		return Goal{}, err
	}
	tags, err := store.EntityTags(s.db.DB(), moduleName, g.ID)
	if err != nil {
		return Goal{}, err
	}
	if tags != nil {
		g.Tags = tags
	}
	// Hydrate milestones after the main row is read (single-connection store).
	rows, err := s.db.DB().Query(`SELECT id, goal_id, title, done, due_date, position FROM goal_milestones WHERE goal_id = ? ORDER BY position, id`, id)
	if err != nil {
		return Goal{}, err
	}
	milestones := []Milestone{}
	for rows.Next() {
		var m Milestone
		var done int
		if err := rows.Scan(&m.ID, &m.GoalID, &m.Title, &done, &m.DueDate, &m.Position); err != nil {
			_ = rows.Close()
			return Goal{}, err
		}
		m.Done = done != 0
		milestones = append(milestones, m)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return Goal{}, err
	}
	_ = rows.Close()
	g.Milestones = milestones
	return g, nil
}

// CreateGoal creates a goal with optional initial tags.
func (s *Service) CreateGoal(in GoalInput) (Goal, error) {
	in.ID = 0
	in, err := normalizeGoalInput(in)
	if err != nil {
		return Goal{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Goal{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO goals(title, description_md, category, period, start_date, target_date, status, progress, color, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Title, in.DescriptionMD, in.Category, in.Period, in.StartDate, in.TargetDate, in.Status, in.Progress, in.Color, now, now,
	)
	if err != nil {
		return Goal{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Goal{}, err
	}
	if err := store.SetEntityTags(tx, moduleName, id, in.Tags); err != nil {
		return Goal{}, err
	}
	if err := store.LogActivity(tx, moduleName, id, "created", "Goal created", "user"); err != nil {
		return Goal{}, err
	}
	if err := tx.Commit(); err != nil {
		return Goal{}, err
	}
	return s.GetGoal(id)
}

// UpdateGoal updates every editable field of a goal.
func (s *Service) UpdateGoal(in GoalInput) (Goal, error) {
	if in.ID <= 0 {
		return Goal{}, errors.New("goal is required")
	}
	if _, err := s.GetGoal(in.ID); err != nil {
		return Goal{}, err
	}
	in, err := normalizeGoalInput(in)
	if err != nil {
		return Goal{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Goal{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE goals SET title = ?, description_md = ?, category = ?, period = ?, start_date = ?, target_date = ?,
		 status = ?, progress = ?, color = ?, updated_at = ? WHERE id = ?`,
		in.Title, in.DescriptionMD, in.Category, in.Period, in.StartDate, in.TargetDate, in.Status, in.Progress, in.Color, now, in.ID,
	); err != nil {
		return Goal{}, err
	}
	if err := store.SetEntityTags(tx, moduleName, in.ID, in.Tags); err != nil {
		return Goal{}, err
	}
	if err := store.LogActivity(tx, moduleName, in.ID, "updated", "Goal updated", "user"); err != nil {
		return Goal{}, err
	}
	if err := tx.Commit(); err != nil {
		return Goal{}, err
	}
	return s.GetGoal(in.ID)
}

// DeleteGoal deletes a goal with its milestones, tags and activity.
func (s *Service) DeleteGoal(id int64) error {
	if _, err := s.GetGoal(id); err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM goal_milestones WHERE goal_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM tag_links WHERE entity_module = 'goals' AND entity_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM activity_log WHERE entity_module = 'goals' AND entity_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM goals WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// SetGoalProgress manually sets a goal's progress (ignored visually when
// milestones exist, since milestone progress takes over).
func (s *Service) SetGoalProgress(id int64, progress int) (Goal, error) {
	if progress < 0 || progress > 100 {
		return Goal{}, errors.New("progress must be between 0 and 100")
	}
	cur, err := s.GetGoal(id)
	if err != nil {
		return Goal{}, err
	}
	cur.Progress = progress
	cur.Milestones = nil
	// Update only the progress column through UpdateGoal would clear tags in
	// the UI snapshot; call UpdateGoal with the existing values to keep tags.
	return s.UpdateGoal(GoalInput{
		ID: cur.ID, Title: cur.Title, DescriptionMD: cur.DescriptionMD, Category: cur.Category, Period: cur.Period,
		StartDate: cur.StartDate, TargetDate: cur.TargetDate, Status: cur.Status, Progress: progress,
		Color: cur.Color, Tags: cur.Tags,
	})
}

// GetMilestone returns one milestone by id.
func (s *Service) GetMilestone(id int64) (Milestone, error) {
	if id <= 0 {
		return Milestone{}, errors.New("milestone not found")
	}
	var m Milestone
	var done int
	err := s.db.DB().QueryRow(`SELECT id, goal_id, title, done, due_date, position FROM goal_milestones WHERE id = ?`, id).
		Scan(&m.ID, &m.GoalID, &m.Title, &done, &m.DueDate, &m.Position)
	if err == sql.ErrNoRows {
		return Milestone{}, errors.New("milestone not found")
	}
	if err != nil {
		return Milestone{}, err
	}
	m.Done = done != 0
	return m, nil
}

// AddMilestone appends or inserts a milestone on a goal.
func (s *Service) AddMilestone(in MilestoneInput) (Milestone, error) {
	if in.GoalID <= 0 {
		return Milestone{}, errors.New("goal is required")
	}
	if _, err := s.GetGoal(in.GoalID); err != nil {
		return Milestone{}, err
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return Milestone{}, errors.New("milestone title is required")
	}
	if utf8.RuneCountInString(in.Title) > maxTitleLen {
		return Milestone{}, errors.New("milestone title is too long")
	}
	in.DueDate = strings.TrimSpace(in.DueDate)
	if in.DueDate != "" {
		if err := validateDate(in.DueDate); err != nil {
			return Milestone{}, fmt.Errorf("due date: %w", err)
		}
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Milestone{}, err
	}
	defer func() { _ = tx.Rollback() }()
	position := in.Position
	if position <= 0 {
		if err := tx.QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM goal_milestones WHERE goal_id = ?`, in.GoalID).Scan(&position); err != nil {
			return Milestone{}, err
		}
	}
	res, err := tx.Exec(`INSERT INTO goal_milestones(goal_id, title, done, due_date, position) VALUES(?, ?, ?, ?, ?)`,
		in.GoalID, in.Title, boolInt(in.Done), in.DueDate, position)
	if err != nil {
		return Milestone{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Milestone{}, err
	}
	if err := syncGoalStatusTx(tx, in.GoalID); err != nil {
		return Milestone{}, err
	}
	if err := store.LogActivity(tx, moduleName, in.GoalID, "milestone", "Milestone added: "+in.Title, "user"); err != nil {
		return Milestone{}, err
	}
	if err := tx.Commit(); err != nil {
		return Milestone{}, err
	}
	return s.GetMilestone(id)
}

// UpdateMilestone edits a milestone and keeps the parent goal's completion
// state in step with all-done/all-open milestones.
func (s *Service) UpdateMilestone(in MilestoneInput) (Milestone, error) {
	if in.ID <= 0 {
		return Milestone{}, errors.New("milestone is required")
	}
	cur, err := s.GetMilestone(in.ID)
	if err != nil {
		return Milestone{}, err
	}
	if in.GoalID <= 0 {
		in.GoalID = cur.GoalID
	}
	if in.GoalID != cur.GoalID {
		return Milestone{}, errors.New("a milestone cannot move to another goal")
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return Milestone{}, errors.New("milestone title is required")
	}
	if utf8.RuneCountInString(in.Title) > maxTitleLen {
		return Milestone{}, errors.New("milestone title is too long")
	}
	in.DueDate = strings.TrimSpace(in.DueDate)
	if in.DueDate != "" {
		if err := validateDate(in.DueDate); err != nil {
			return Milestone{}, fmt.Errorf("due date: %w", err)
		}
	}
	position := in.Position
	if position <= 0 {
		position = cur.Position
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Milestone{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`UPDATE goal_milestones SET title = ?, done = ?, due_date = ?, position = ? WHERE id = ?`,
		in.Title, boolInt(in.Done), in.DueDate, position, in.ID); err != nil {
		return Milestone{}, err
	}
	if err := syncGoalStatusTx(tx, in.GoalID); err != nil {
		return Milestone{}, err
	}
	if in.Done != cur.Done {
		kind := "milestone_done"
		msg := "Milestone completed: " + in.Title
		if !in.Done {
			kind = "milestone_open"
			msg = "Milestone reopened: " + in.Title
		}
		if err := store.LogActivity(tx, moduleName, in.GoalID, kind, msg, "user"); err != nil {
			return Milestone{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Milestone{}, err
	}
	return s.GetMilestone(in.ID)
}

// DeleteMilestone removes one milestone and updates goal completion state.
func (s *Service) DeleteMilestone(id int64) error {
	cur, err := s.GetMilestone(id)
	if err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM goal_milestones WHERE id = ?`, id); err != nil {
		return err
	}
	if err := syncGoalStatusTx(tx, cur.GoalID); err != nil {
		return err
	}
	if err := store.LogActivity(tx, moduleName, cur.GoalID, "milestone", "Milestone removed: "+cur.Title, "user"); err != nil {
		return err
	}
	return tx.Commit()
}

// Summary computes dashboard totals, due-soon/overdue counts, average
// progress and category breakdown. today is local YYYY-MM-DD, empty = now.
func (s *Service) Summary(today string) (Summary, error) {
	today = strings.TrimSpace(today)
	if today == "" {
		today = time.Now().Format(dateLayout)
	}
	if err := validateDate(today); err != nil {
		return Summary{}, err
	}
	base, err := time.ParseInLocation(dateLayout, today, time.Local)
	if err != nil {
		return Summary{}, err
	}
	soon := base.AddDate(0, 0, 30).Format(dateLayout)
	goalsList, err := s.ListGoals(GoalFilter{Status: "all"})
	if err != nil {
		return Summary{}, err
	}
	out := Summary{ByCategory: []CategoryCount{}}
	cats := map[string]int{}
	activeProgress := 0
	for _, g := range goalsList {
		out.Total++
		switch g.Status {
		case "active":
			out.Active++
			activeProgress += g.Progress
			if g.TargetDate != "" {
				if g.TargetDate < today {
					out.Overdue++
				} else if g.TargetDate <= soon {
					out.DueSoon++
				}
			}
		case "completed":
			out.Completed++
		case "paused":
			out.Paused++
		case "archived":
			out.Archived++
		}
		if g.Status != "archived" {
			cat := strings.TrimSpace(g.Category)
			if cat == "" {
				cat = "Uncategorized"
			}
			cats[cat]++
		}
	}
	if out.Active > 0 {
		out.AverageProgress = int(math.Round(float64(activeProgress) / float64(out.Active)))
	}
	names := make([]string, 0, len(cats))
	for name := range cats {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		out.ByCategory = append(out.ByCategory, CategoryCount{Category: name, Count: cats[name]})
	}
	return out, nil
}

func syncGoalStatusTx(tx *sql.Tx, goalID int64) error {
	var total, done int
	if err := tx.QueryRow(`SELECT COUNT(*), COALESCE(SUM(done), 0) FROM goal_milestones WHERE goal_id = ?`, goalID).Scan(&total, &done); err != nil {
		return err
	}
	if total == 0 {
		return nil
	}
	if done == total {
		_, err := tx.Exec(`UPDATE goals SET status = 'completed', progress = 100, updated_at = ? WHERE id = ? AND status != 'archived'`, time.Now().UTC().Format(time.RFC3339), goalID)
		return err
	}
	if done < total {
		_, err := tx.Exec(`UPDATE goals SET status = 'active' WHERE id = ? AND status = 'completed'`, goalID)
		return err
	}
	return nil
}

func normalizeGoalInput(in GoalInput) (GoalInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return in, errors.New("goal title is required")
	}
	if utf8.RuneCountInString(in.Title) > maxTitleLen {
		return in, errors.New("goal title is too long")
	}
	in.DescriptionMD = strings.TrimSpace(in.DescriptionMD)
	if utf8.RuneCountInString(in.DescriptionMD) > maxDescLen {
		return in, errors.New("description is too long")
	}
	in.Category = strings.TrimSpace(in.Category)
	if utf8.RuneCountInString(in.Category) > 60 {
		return in, errors.New("category is too long")
	}
	in.Period = strings.ToLower(strings.TrimSpace(in.Period))
	if in.Period == "" {
		in.Period = "custom"
	}
	if !validPeriod(in.Period) {
		return in, errors.New("period must be year, quarter, month or custom")
	}
	in.Status = strings.ToLower(strings.TrimSpace(in.Status))
	if in.Status == "" {
		in.Status = "active"
	}
	if !validStatus(in.Status) {
		return in, errors.New("status must be active, completed, paused or archived")
	}
	in.StartDate = strings.TrimSpace(in.StartDate)
	in.TargetDate = strings.TrimSpace(in.TargetDate)
	if in.StartDate != "" {
		if err := validateDate(in.StartDate); err != nil {
			return in, fmt.Errorf("start date: %w", err)
		}
	}
	if in.TargetDate != "" {
		if err := validateDate(in.TargetDate); err != nil {
			return in, fmt.Errorf("target date: %w", err)
		}
	}
	if in.StartDate != "" && in.TargetDate != "" && in.TargetDate < in.StartDate {
		return in, errors.New("target date cannot be before start date")
	}
	if in.Progress < 0 || in.Progress > 100 {
		return in, errors.New("progress must be between 0 and 100")
	}
	if in.Status == "completed" {
		in.Progress = 100
	}
	in.Color = strings.TrimSpace(in.Color)
	if in.Color == "" {
		in.Color = "#4f46e5"
	}
	if !strings.HasPrefix(in.Color, "#") || (len(in.Color) != 4 && len(in.Color) != 7) {
		return in, errors.New("color must be a hex color")
	}
	seen := map[string]bool{}
	tags := make([]string, 0, len(in.Tags))
	for _, raw := range in.Tags {
		t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "#"))
		if t == "" {
			continue
		}
		if utf8.RuneCountInString(t) > 60 {
			return in, errors.New("tag name is too long")
		}
		key := strings.ToLower(t)
		if seen[key] {
			continue
		}
		seen[key] = true
		tags = append(tags, t)
		if len(tags) > 30 {
			return in, errors.New("too many tags")
		}
	}
	in.Tags = tags
	return in, nil
}

func validStatus(s string) bool {
	switch s {
	case "active", "completed", "paused", "archived":
		return true
	}
	return false
}

func validPeriod(p string) bool {
	switch p {
	case "year", "quarter", "month", "custom":
		return true
	}
	return false
}

func validateDate(date string) error {
	if _, err := time.Parse(dateLayout, date); err != nil {
		return errors.New("date must use YYYY-MM-DD")
	}
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
