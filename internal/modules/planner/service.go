package planner

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"persona/internal/store"
)

const (
	dateLayout  = "2006-01-02"
	maxTitleLen = 200
	maxNotesLen = 4000
	minBlockMin = 5
)

var kindColors = map[string]string{
	"focus":    "#4f46e5",
	"task":     "#2856b8",
	"break":    "#a35f05",
	"admin":    "#0f7a7a",
	"personal": "#b83a6b",
	"block":    "#6d3fc0",
}

// Service owns daily planner time blocks.
type Service struct {
	db    *store.Store
	tasks TaskDirectory
}

// NewService builds the planner service.
func NewService(st *store.Store) *Service { return &Service{db: st} }

// SetTaskDirectory wires the todos module for task titles and completion.
func (s *Service) SetTaskDirectory(d TaskDirectory) { s.tasks = d }

func nowRFC() string { return time.Now().UTC().Format(time.RFC3339) }

func todayLocal() string { return time.Now().Format(dateLayout) }

func normDate(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return todayLocal(), nil
	}
	if _, err := time.Parse(dateLayout, raw); err != nil {
		return "", errors.New("date must use YYYY-MM-DD")
	}
	return raw, nil
}

func validHex(c string) bool {
	if len(c) != 7 || c[0] != '#' {
		return false
	}
	for _, r := range c[1:] {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func normKind(raw string) string {
	k := strings.ToLower(strings.TrimSpace(raw))
	switch k {
	case "focus", "task", "break", "admin", "personal", "block":
		return k
	default:
		return "block"
	}
}

func normalizeInput(in BlockInput) (BlockInput, error) {
	date, err := normDate(in.Date)
	if err != nil {
		return in, err
	}
	in.Date = date
	if in.StartMin < 0 {
		in.StartMin = 0
	}
	if in.EndMin > 1440 {
		in.EndMin = 1440
	}
	if in.StartMin >= 1440 {
		return in, errors.New("start time must be before midnight")
	}
	if in.EndMin <= in.StartMin {
		return in, errors.New("end time must be after the start time")
	}
	if in.EndMin-in.StartMin < minBlockMin {
		return in, fmt.Errorf("a block must be at least %d minutes", minBlockMin)
	}
	in.Title = strings.TrimSpace(in.Title)
	if utf8.RuneCountInString(in.Title) > maxTitleLen {
		return in, errors.New("block title is too long")
	}
	if len(in.NotesMD) > maxNotesLen {
		return in, errors.New("block notes are too long")
	}
	in.Kind = normKind(in.Kind)
	in.Color = strings.TrimSpace(in.Color)
	if in.Color == "" {
		in.Color = kindColors[in.Kind]
	}
	if !validHex(in.Color) {
		return in, errors.New("block color must be a hex color")
	}
	if in.TaskID < 0 {
		in.TaskID = 0
	}
	return in, nil
}

const blockSelect = `SELECT id, date, start_min, end_min, title, notes_md, kind, color, task_id, done, created_at, updated_at FROM planner_blocks`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanBlock(sc rowScanner) (Block, error) {
	var b Block
	var done int
	err := sc.Scan(&b.ID, &b.Date, &b.StartMin, &b.EndMin, &b.Title, &b.NotesMD, &b.Kind, &b.Color, &b.TaskID, &done, &b.CreatedAt, &b.UpdatedAt)
	b.Done = done != 0
	return b, err
}

func (s *Service) getBlock(id int64) (Block, error) {
	if id <= 0 {
		return Block{}, errors.New("block not found")
	}
	b, err := scanBlock(s.db.DB().QueryRow(blockSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return Block{}, errors.New("block not found")
	}
	if err != nil {
		return Block{}, err
	}
	return b, nil
}

// GetBlock returns one time block with its linked task metadata.
func (s *Service) GetBlock(id int64) (Block, error) {
	b, err := s.getBlock(id)
	if err != nil {
		return Block{}, err
	}
	list := []Block{b}
	_ = s.enrichTasks(list)
	return list[0], nil
}

func (s *Service) enrichTasks(blocks []Block) error {
	if s.tasks == nil {
		return nil
	}
	cache := map[int64]TaskBrief{}
	for i := range blocks {
		id := blocks[i].TaskID
		if id <= 0 {
			continue
		}
		brief, ok := cache[id]
		if !ok {
			if fetched, err := s.tasks.TaskBrief(id); err == nil {
				brief = fetched
				cache[id] = fetched
			}
		}
		if brief.ID > 0 {
			if strings.TrimSpace(blocks[i].Title) == "" {
				blocks[i].Title = brief.Title
			}
			blocks[i].TaskProjectName = brief.ProjectName
			blocks[i].TaskProjectColor = brief.ProjectColor
		}
	}
	return nil
}

// ListDay returns all blocks for a date ordered by start time.
func (s *Service) ListDay(date string) (DayPlan, error) {
	date, err := normDate(date)
	if err != nil {
		return DayPlan{}, err
	}
	rows, err := s.db.DB().Query(blockSelect+` WHERE date = ? ORDER BY start_min, end_min, id`, date)
	if err != nil {
		return DayPlan{}, err
	}
	out := DayPlan{Date: date, Blocks: []Block{}, FreeMin: 1440, Earliest: -1, Latest: -1}
	for rows.Next() {
		b, err := scanBlock(rows)
		if err != nil {
			_ = rows.Close()
			return DayPlan{}, err
		}
		out.Blocks = append(out.Blocks, b)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return DayPlan{}, err
	}
	_ = rows.Close()
	if err := s.enrichTasks(out.Blocks); err != nil {
		return out, err
	}
	for _, b := range out.Blocks {
		out.BlockCount++
		out.PlannedMin += b.EndMin - b.StartMin
		if b.Done {
			out.DoneCount++
		}
		if b.TaskID > 0 {
			out.TaskBlockCnt++
		}
		if out.Earliest == -1 || b.StartMin < out.Earliest {
			out.Earliest = b.StartMin
		}
		if b.EndMin > out.Latest {
			out.Latest = b.EndMin
		}
	}
	if out.PlannedMin > 1440 {
		out.PlannedMin = 1440
	}
	out.FreeMin = 1440 - out.PlannedMin
	if out.FreeMin < 0 {
		out.FreeMin = 0
	}
	return out, nil
}

func formatMinutes(min int) string {
	return fmt.Sprintf("%02d:%02d", min/60, min%60)
}

func (s *Service) checkOverlap(date string, startMin, endMin int, excludeID int64) error {
	var other Block
	err := s.db.DB().QueryRow(
		blockSelect+` WHERE date = ? AND id != ? AND start_min < ? AND end_min > ? LIMIT 1`,
		date, excludeID, endMin, startMin,
	).Scan(&other.ID, &other.Date, &other.StartMin, &other.EndMin, &other.Title, &other.NotesMD, &other.Kind, &other.Color, &other.TaskID, new(int), &other.CreatedAt, &other.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	label := strings.TrimSpace(other.Title)
	if label == "" {
		label = "another block"
	}
	return fmt.Errorf("overlaps \"%s\" (%s–%s)", label, formatMinutes(other.StartMin), formatMinutes(other.EndMin))
}

func (s *Service) validateTaskLink(in *BlockInput) error {
	if in.TaskID <= 0 {
		return nil
	}
	if s.tasks == nil {
		return nil
	}
	brief, err := s.tasks.TaskBrief(in.TaskID)
	if err != nil {
		return errors.New("linked task not found")
	}
	if strings.TrimSpace(in.Title) == "" {
		in.Title = brief.Title
	}
	return nil
}

func (s *Service) insertBlock(in BlockInput) (Block, error) {
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO planner_blocks(date, start_min, end_min, title, notes_md, kind, color, task_id, done, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Date, in.StartMin, in.EndMin, in.Title, in.NotesMD, in.Kind, in.Color, in.TaskID, boolInt(in.Done), now, now,
	)
	if err != nil {
		return Block{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Block{}, err
	}
	_ = store.LogActivity(s.db.DB(), "planner", id, "created", "Time block created", "user")
	return s.getBlock(id)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// CreateBlock validates and adds a time block.
func (s *Service) CreateBlock(in BlockInput) (Block, error) {
	if in.ID != 0 {
		return Block{}, errors.New("new blocks must not include an id")
	}
	in, err := normalizeInput(in)
	if err != nil {
		return Block{}, err
	}
	if err := s.validateTaskLink(&in); err != nil {
		return Block{}, err
	}
	if err := s.checkOverlap(in.Date, in.StartMin, in.EndMin, 0); err != nil {
		return Block{}, err
	}
	block, err := s.insertBlock(in)
	if err != nil {
		return Block{}, err
	}
	if block.TaskID > 0 && block.Done {
		if err := s.syncTaskDone(block.TaskID, true); err != nil {
			return Block{}, err
		}
	}
	return block, nil
}

// UpdateBlock changes a time block, keeping overlap validation.
func (s *Service) UpdateBlock(in BlockInput) (Block, error) {
	if in.ID <= 0 {
		return Block{}, errors.New("block is required")
	}
	cur, err := s.getBlock(in.ID)
	if err != nil {
		return Block{}, err
	}
	in, err = normalizeInput(in)
	if err != nil {
		return Block{}, err
	}
	if err := s.validateTaskLink(&in); err != nil {
		return Block{}, err
	}
	if err := s.checkOverlap(in.Date, in.StartMin, in.EndMin, in.ID); err != nil {
		return Block{}, err
	}
	now := nowRFC()
	done := in.Done
	if in.TaskID != cur.TaskID {
		done = in.Done
	}
	if _, err := s.db.DB().Exec(
		`UPDATE planner_blocks SET date = ?, start_min = ?, end_min = ?, title = ?, notes_md = ?, kind = ?, color = ?, task_id = ?, done = ?, updated_at = ? WHERE id = ?`,
		in.Date, in.StartMin, in.EndMin, in.Title, in.NotesMD, in.Kind, in.Color, in.TaskID, boolInt(done), now, in.ID,
	); err != nil {
		return Block{}, err
	}
	if in.TaskID > 0 && in.TaskID == cur.TaskID && done != cur.Done {
		if err := s.syncTaskDone(in.TaskID, done); err != nil {
			// Keep the block change but surface the task sync error.
			return Block{}, err
		}
	} else if in.TaskID > 0 && done {
		if err := s.syncTaskDone(in.TaskID, true); err != nil {
			return Block{}, err
		}
	}
	_ = store.LogActivity(s.db.DB(), "planner", in.ID, "updated", "Time block updated", "user")
	return s.getBlock(in.ID)
}

func (s *Service) syncTaskDone(taskID int64, done bool) error {
	if taskID <= 0 || s.tasks == nil {
		return nil
	}
	if done {
		return s.tasks.CompleteTask(taskID)
	}
	return s.tasks.UncompleteTask(taskID)
}

// DeleteBlock removes one time block. Linked tasks stay in the todos module.
func (s *Service) DeleteBlock(id int64) error {
	if _, err := s.getBlock(id); err != nil {
		return err
	}
	if _, err := s.db.DB().Exec(`DELETE FROM planner_blocks WHERE id = ?`, id); err != nil {
		return err
	}
	_ = store.LogActivity(s.db.DB(), "planner", id, "deleted", "Time block deleted", "user")
	return nil
}

// SetDone marks a block complete and syncs its linked task when present.
func (s *Service) SetDone(id int64, done bool) (Block, error) {
	b, err := s.getBlock(id)
	if err != nil {
		return Block{}, err
	}
	if b.Done == done {
		return b, nil
	}
	if b.TaskID > 0 {
		if err := s.syncTaskDone(b.TaskID, done); err != nil {
			return Block{}, err
		}
	}
	now := nowRFC()
	if _, err := s.db.DB().Exec(`UPDATE planner_blocks SET done = ?, updated_at = ? WHERE id = ?`, boolInt(done), now, id); err != nil {
		return Block{}, err
	}
	b.Done = done
	b.UpdatedAt = now
	return b, nil
}

// ListOpenTasks returns the unscheduled task sidebar list from the wired todos
// module. It returns an empty slice when no directory is wired.
func (s *Service) ListOpenTasks() ([]TaskBrief, error) {
	if s.tasks == nil {
		return []TaskBrief{}, nil
	}
	list, err := s.tasks.ListOpenTasks()
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []TaskBrief{}
	}
	return list, nil
}

// ListForDate is an alias kept for Wails-friendly naming.
func (s *Service) ListForDate(date string) (DayPlan, error) { return s.ListDay(date) }
