package projects

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"persona/internal/store"
)

const (
	defaultColor = "#4f46e5"
	defaultIcon  = "folder"
)

// CardStore is the part of the todos module that projects needs. It is wired
// by the app. A nil CardStore is allowed (for example in simple tests).
type CardStore interface {
	MoveCardsOnColumnDelete(fromColumnID, toColumnID int64) error
	MoveCardsOnBoardDelete(fromBoardID, toBoardID int64) error
	MarkColumnDone(columnID int64, done bool) error
	DeleteProjectCards(projectID int64) error
}

// Service owns projects, boards and columns.
type Service struct {
	db    *store.Store
	cards CardStore
}

// NewService builds the projects service.
func NewService(st *store.Store) *Service {
	return &Service{db: st}
}

// SetCardStore wires the todos module.
func (s *Service) SetCardStore(c CardStore) { s.cards = c }

func nowRFC() string { return time.Now().UTC().Format(time.RFC3339) }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func validStatus(status string) bool {
	switch status {
	case "active", "paused", "completed", "archived":
		return true
	}
	return false
}

func normalizeDate(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if _, err := time.Parse("2006-01-02", raw); err != nil {
		return "", errors.New("dates must use YYYY-MM-DD")
	}
	return raw, nil
}

func normalizeProjectInput(in ProjectInput) (ProjectInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return in, errors.New("project name is required")
	}
	if len(in.Name) > 200 {
		return in, errors.New("project name is too long")
	}
	if in.Color == "" {
		in.Color = defaultColor
	}
	if in.Icon == "" {
		in.Icon = defaultIcon
	}
	if in.Status == "" {
		in.Status = "active"
	}
	if !validStatus(in.Status) {
		return in, errors.New("status must be active, paused, completed or archived")
	}
	var err error
	if in.StartDate, err = normalizeDate(in.StartDate); err != nil {
		return in, fmt.Errorf("start date: %w", err)
	}
	if in.DueDate, err = normalizeDate(in.DueDate); err != nil {
		return in, fmt.Errorf("due date: %w", err)
	}
	if in.StartDate != "" && in.DueDate != "" && in.DueDate < in.StartDate {
		return in, errors.New("due date cannot be before the start date")
	}
	return in, nil
}

const projectSelect = `SELECT id, name, description_md, color, icon, status, start_date, due_date, client_id, pinned, archived_at, created_at, updated_at FROM projects`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanProject(sc rowScanner) (Project, error) {
	var p Project
	var pinned int
	err := sc.Scan(&p.ID, &p.Name, &p.DescriptionMD, &p.Color, &p.Icon, &p.Status, &p.StartDate, &p.DueDate, &p.ClientID, &pinned, &p.ArchivedAt, &p.CreatedAt, &p.UpdatedAt)
	p.Pinned = pinned != 0
	return p, err
}

// CreateProject creates a project with one board and three default columns.
func (s *Service) CreateProject(in ProjectInput) (Project, error) {
	clean, err := normalizeProjectInput(in)
	if err != nil {
		return Project{}, err
	}
	now := nowRFC()
	archivedAt := ""
	if clean.Status == "archived" {
		archivedAt = now
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Project{}, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec(
		`INSERT INTO projects(name, description_md, color, icon, status, start_date, due_date, client_id, pinned, archived_at, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		clean.Name, clean.DescriptionMD, clean.Color, clean.Icon, clean.Status, clean.StartDate, clean.DueDate, clean.ClientID, boolInt(clean.Pinned), archivedAt, now, now,
	)
	if err != nil {
		return Project{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Project{}, err
	}
	boardID, err := createBoardTx(tx, id, "Board", 0)
	if err != nil {
		return Project{}, err
	}
	if err := seedColumnsTx(tx, boardID); err != nil {
		return Project{}, err
	}
	if err := store.LogActivity(tx, "projects", id, "created", "Project created", "user"); err != nil {
		return Project{}, err
	}
	if err := tx.Commit(); err != nil {
		return Project{}, err
	}
	return s.GetProject(id)
}

func createBoardTx(tx store.DBTX, projectID int64, name string, position int) (int64, error) {
	res, err := tx.Exec(`INSERT INTO boards(project_id, name, position) VALUES(?, ?, ?)`, projectID, name, position)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func seedColumnsTx(tx store.DBTX, boardID int64) error {
	defaults := []struct {
		name string
		done bool
	}{
		{"To Do", false},
		{"Doing", false},
		{"Done", true},
	}
	for i, c := range defaults {
		if _, err := tx.Exec(
			`INSERT INTO board_columns(board_id, name, position, wip_limit, is_done) VALUES(?, ?, ?, 0, ?)`,
			boardID, c.name, i, boolInt(c.done),
		); err != nil {
			return err
		}
	}
	return nil
}

// ListProjects returns projects for the list screen.
func (s *Service) ListProjects(filter ProjectFilter) ([]Project, error) {
	query := projectSelect
	args := []any{}
	where := []string{}
	status := strings.TrimSpace(filter.Status)
	switch status {
	case "":
		where = append(where, "status != 'archived'")
	case "all":
	default:
		if !validStatus(status) {
			return nil, errors.New("status must be active, paused, completed, archived or all")
		}
		where = append(where, "status = ?")
		args = append(args, status)
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		where = append(where, "(name LIKE ? OR description_md LIKE ?)")
		like := "%" + q + "%"
		args = append(args, like, like)
	}
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += ` ORDER BY pinned DESC,
		CASE status WHEN 'active' THEN 0 WHEN 'paused' THEN 1 WHEN 'completed' THEN 2 ELSE 3 END,
		updated_at DESC, id DESC`
	rows, err := s.db.DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	out := []Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return out, nil
}

// CountByStatus returns the number of projects per status.
func (s *Service) CountByStatus() (map[string]int, error) {
	rows, err := s.db.DB().Query(`SELECT status, COUNT(*) FROM projects GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, rows.Err()
}

// GetProject returns one project.
func (s *Service) GetProject(id int64) (Project, error) {
	if id <= 0 {
		return Project{}, errors.New("project is required")
	}
	p, err := scanProject(s.db.DB().QueryRow(projectSelect+" WHERE id = ?", id))
	if err == sql.ErrNoRows {
		return Project{}, errors.New("project not found")
	}
	if err != nil {
		return Project{}, err
	}
	return p, nil
}

// UpdateProject updates every editable project field.
func (s *Service) UpdateProject(in ProjectInput) (Project, error) {
	if in.ID <= 0 {
		return Project{}, errors.New("project is required")
	}
	existing, err := s.GetProject(in.ID)
	if err != nil {
		return Project{}, err
	}
	clean, err := normalizeProjectInput(in)
	if err != nil {
		return Project{}, err
	}
	now := nowRFC()
	archivedAt := existing.ArchivedAt
	if clean.Status == "archived" {
		if archivedAt == "" {
			archivedAt = now
		}
	} else {
		archivedAt = ""
	}
	_, err = s.db.DB().Exec(
		`UPDATE projects SET name = ?, description_md = ?, color = ?, icon = ?, status = ?, start_date = ?, due_date = ?, client_id = ?, pinned = ?, archived_at = ?, updated_at = ? WHERE id = ?`,
		clean.Name, clean.DescriptionMD, clean.Color, clean.Icon, clean.Status, clean.StartDate, clean.DueDate, clean.ClientID, boolInt(clean.Pinned), archivedAt, now, clean.ID,
	)
	if err != nil {
		return Project{}, err
	}
	_ = store.LogActivity(s.db.DB(), "projects", clean.ID, "updated", "Project updated", "user")
	return s.GetProject(clean.ID)
}

// SetProjectStatus changes only the status (used for archive and restore).
func (s *Service) SetProjectStatus(id int64, status string) (Project, error) {
	p, err := s.GetProject(id)
	if err != nil {
		return Project{}, err
	}
	p.Status = status
	return s.UpdateProject(ProjectInput{
		ID:            p.ID,
		Name:          p.Name,
		DescriptionMD: p.DescriptionMD,
		Color:         p.Color,
		Icon:          p.Icon,
		Status:        p.Status,
		StartDate:     p.StartDate,
		DueDate:       p.DueDate,
		ClientID:      p.ClientID,
		Pinned:        p.Pinned,
	})
}

// DeleteProject deletes a project, its boards, columns and all of its tasks.
func (s *Service) DeleteProject(id int64) error {
	if _, err := s.GetProject(id); err != nil {
		return err
	}
	if s.cards != nil {
		if err := s.cards.DeleteProjectCards(id); err != nil {
			return err
		}
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM projects WHERE id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM activity_log WHERE entity_module = 'projects' AND entity_id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// GetBoard returns one board with its columns.
func (s *Service) GetBoard(boardID int64) (Board, error) {
	if boardID <= 0 {
		return Board{}, errors.New("board is required")
	}
	var b Board
	err := s.db.DB().QueryRow(`SELECT id, project_id, name, position FROM boards WHERE id = ?`, boardID).
		Scan(&b.ID, &b.ProjectID, &b.Name, &b.Position)
	if err == sql.ErrNoRows {
		return Board{}, errors.New("board not found")
	}
	if err != nil {
		return Board{}, err
	}
	cols, err := s.listColumns(b.ID)
	if err != nil {
		return Board{}, err
	}
	b.Columns = cols
	return b, nil
}

func (s *Service) listColumns(boardID int64) ([]Column, error) {
	rows, err := s.db.DB().Query(
		`SELECT id, board_id, name, position, wip_limit, is_done FROM board_columns WHERE board_id = ? ORDER BY position, id`,
		boardID,
	)
	if err != nil {
		return nil, err
	}
	out := []Column{}
	for rows.Next() {
		var c Column
		var done int
		if err := rows.Scan(&c.ID, &c.BoardID, &c.Name, &c.Position, &c.WIPLimit, &done); err != nil {
			_ = rows.Close()
			return nil, err
		}
		c.IsDone = done != 0
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return out, nil
}

// ListBoards returns all boards of a project, each with its columns.
func (s *Service) ListBoards(projectID int64) ([]Board, error) {
	if _, err := s.GetProject(projectID); err != nil {
		return nil, err
	}
	rows, err := s.db.DB().Query(`SELECT id, project_id, name, position FROM boards WHERE project_id = ? ORDER BY position, id`, projectID)
	if err != nil {
		return nil, err
	}
	boards := []Board{}
	for rows.Next() {
		var b Board
		if err := rows.Scan(&b.ID, &b.ProjectID, &b.Name, &b.Position); err != nil {
			_ = rows.Close()
			return nil, err
		}
		boards = append(boards, b)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	for i := range boards {
		cols, err := s.listColumns(boards[i].ID)
		if err != nil {
			return nil, err
		}
		boards[i].Columns = cols
	}
	return boards, nil
}

// CreateBoard adds a board with default columns to a project.
func (s *Service) CreateBoard(projectID int64, name string) (Board, error) {
	if _, err := s.GetProject(projectID); err != nil {
		return Board{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "New board"
	}
	if len(name) > 120 {
		return Board{}, errors.New("board name is too long")
	}
	var pos int
	if err := s.db.DB().QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM boards WHERE project_id = ?`, projectID).Scan(&pos); err != nil {
		return Board{}, err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Board{}, err
	}
	defer func() { _ = tx.Rollback() }()
	boardID, err := createBoardTx(tx, projectID, name, pos)
	if err != nil {
		return Board{}, err
	}
	if err := seedColumnsTx(tx, boardID); err != nil {
		return Board{}, err
	}
	if err := store.LogActivity(tx, "projects", projectID, "board_created", "Board \""+name+"\" added", "user"); err != nil {
		return Board{}, err
	}
	if err := tx.Commit(); err != nil {
		return Board{}, err
	}
	return s.GetBoard(boardID)
}

// UpdateBoard renames a board.
func (s *Service) UpdateBoard(boardID int64, name string) (Board, error) {
	b, err := s.GetBoard(boardID)
	if err != nil {
		return Board{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return Board{}, errors.New("board name is required")
	}
	if len(name) > 120 {
		return Board{}, errors.New("board name is too long")
	}
	if _, err := s.db.DB().Exec(`UPDATE boards SET name = ? WHERE id = ?`, name, boardID); err != nil {
		return Board{}, err
	}
	b.Name = name
	return b, nil
}

// DeleteBoard removes a board. Its cards move to another board of the project.
// The last board of a project cannot be deleted.
func (s *Service) DeleteBoard(boardID int64) error {
	b, err := s.GetBoard(boardID)
	if err != nil {
		return err
	}
	boards, err := s.ListBoards(b.ProjectID)
	if err != nil {
		return err
	}
	if len(boards) <= 1 {
		return errors.New("a project needs at least one board")
	}
	var target int64
	for _, other := range boards {
		if other.ID != b.ID {
			target = other.ID
			break
		}
	}
	if s.cards != nil {
		if err := s.cards.MoveCardsOnBoardDelete(b.ID, target); err != nil {
			return err
		}
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM boards WHERE id = ?`, b.ID); err != nil {
		return err
	}
	if err := store.LogActivity(tx, "projects", b.ProjectID, "board_deleted", "Board \""+b.Name+"\" deleted", "user"); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateColumn adds a column to the end of a board.
func (s *Service) CreateColumn(boardID int64, name string, wipLimit int) (Column, error) {
	b, err := s.GetBoard(boardID)
	if err != nil {
		return Column{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return Column{}, errors.New("column name is required")
	}
	if len(name) > 80 {
		return Column{}, errors.New("column name is too long")
	}
	if wipLimit < 0 {
		return Column{}, errors.New("WIP limit cannot be negative")
	}
	pos := len(b.Columns)
	res, err := s.db.DB().Exec(
		`INSERT INTO board_columns(board_id, name, position, wip_limit, is_done) VALUES(?, ?, ?, ?, 0)`,
		boardID, name, pos, wipLimit,
	)
	if err != nil {
		return Column{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Column{}, err
	}
	_ = store.LogActivity(s.db.DB(), "projects", b.ProjectID, "column_created", "Column \""+name+"\" added", "user")
	return s.getColumn(id)
}

func (s *Service) getColumn(id int64) (Column, error) {
	var c Column
	var done int
	err := s.db.DB().QueryRow(
		`SELECT id, board_id, name, position, wip_limit, is_done FROM board_columns WHERE id = ?`, id,
	).Scan(&c.ID, &c.BoardID, &c.Name, &c.Position, &c.WIPLimit, &done)
	if err == sql.ErrNoRows {
		return Column{}, errors.New("column not found")
	}
	if err != nil {
		return Column{}, err
	}
	c.IsDone = done != 0
	return c, nil
}

// UpdateColumn updates name, WIP limit and the done flag of a column.
// Cards in the column are marked done or open when the done flag changes.
func (s *Service) UpdateColumn(in ColumnInput) (Column, error) {
	col, err := s.getColumn(in.ID)
	if err != nil {
		return Column{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Column{}, errors.New("column name is required")
	}
	if len(name) > 80 {
		return Column{}, errors.New("column name is too long")
	}
	if in.WIPLimit < 0 {
		return Column{}, errors.New("WIP limit cannot be negative")
	}
	if col.IsDone != in.IsDone && s.cards != nil {
		if err := s.cards.MarkColumnDone(col.ID, in.IsDone); err != nil {
			return Column{}, err
		}
	}
	if _, err := s.db.DB().Exec(
		`UPDATE board_columns SET name = ?, wip_limit = ?, is_done = ? WHERE id = ?`,
		name, in.WIPLimit, boolInt(in.IsDone), col.ID,
	); err != nil {
		return Column{}, err
	}
	return s.getColumn(col.ID)
}

// DeleteColumn removes a column. Its cards move to the first other column of
// the board. The last column of a board cannot be deleted.
func (s *Service) DeleteColumn(columnID int64) error {
	col, err := s.getColumn(columnID)
	if err != nil {
		return err
	}
	b, err := s.GetBoard(col.BoardID)
	if err != nil {
		return err
	}
	if len(b.Columns) <= 1 {
		return errors.New("a board needs at least one column")
	}
	var target int64
	for _, other := range b.Columns {
		if other.ID != col.ID {
			target = other.ID
			break
		}
	}
	if s.cards != nil {
		if err := s.cards.MoveCardsOnColumnDelete(col.ID, target); err != nil {
			return err
		}
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM board_columns WHERE id = ?`, col.ID); err != nil {
		return err
	}
	if err := store.LogActivity(tx, "projects", b.ProjectID, "column_deleted", "Column \""+col.Name+"\" deleted", "user"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.reindexColumns(b.ID)
}

func (s *Service) reindexColumns(boardID int64) error {
	cols, err := s.listColumns(boardID)
	if err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for i, c := range cols {
		if _, err := tx.Exec(`UPDATE board_columns SET position = ? WHERE id = ?`, i, c.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ReorderColumns sets the column order of a board from the given ids.
// Columns missing from ids keep their relative order at the end.
func (s *Service) ReorderColumns(boardID int64, ids []int64) error {
	cols, err := s.listColumns(boardID)
	if err != nil {
		return err
	}
	known := map[int64]bool{}
	for _, c := range cols {
		known[c.ID] = true
	}
	order := []int64{}
	added := map[int64]bool{}
	for _, id := range ids {
		if known[id] && !added[id] {
			order = append(order, id)
			added[id] = true
		}
	}
	for _, c := range cols {
		if !added[c.ID] {
			order = append(order, c.ID)
		}
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for i, id := range order {
		if _, err := tx.Exec(`UPDATE board_columns SET position = ? WHERE id = ?`, i, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// --- Methods used by the todos module (ProjectDirectory) ---

// DefaultColumn returns the first column of the first board of a project.
func (s *Service) DefaultColumn(projectID int64) (boardID, columnID int64, isDone bool, err error) {
	if projectID <= 0 {
		return 0, 0, false, errors.New("project is required")
	}
	if _, err := s.GetProject(projectID); err != nil {
		return 0, 0, false, err
	}
	if err := s.db.DB().QueryRow(
		`SELECT b.id, c.id, c.is_done FROM boards b
		 JOIN board_columns c ON c.board_id = b.id
		 WHERE b.project_id = ? ORDER BY b.position, b.id, c.position, c.id LIMIT 1`,
		projectID,
	).Scan(&boardID, &columnID, &isDone); err != nil {
		if err == sql.ErrNoRows {
			return 0, 0, false, errors.New("project has no board column")
		}
		return 0, 0, false, err
	}
	return boardID, columnID, isDone, nil
}

// ColumnInfo returns where a column sits: its board, project and done flag.
func (s *Service) ColumnInfo(columnID int64) (boardID, projectID int64, isDone bool, err error) {
	if columnID <= 0 {
		return 0, 0, false, errors.New("column is required")
	}
	err = s.db.DB().QueryRow(
		`SELECT c.board_id, b.project_id, c.is_done FROM board_columns c
		 JOIN boards b ON b.id = c.board_id WHERE c.id = ?`,
		columnID,
	).Scan(&boardID, &projectID, &isDone)
	if err == sql.ErrNoRows {
		return 0, 0, false, errors.New("column not found")
	}
	return boardID, projectID, isDone, err
}

// FirstColumn returns the first column of a board.
func (s *Service) FirstColumn(boardID int64) (columnID int64, isDone bool, err error) {
	err = s.db.DB().QueryRow(
		`SELECT id, is_done FROM board_columns WHERE board_id = ? ORDER BY position, id LIMIT 1`, boardID,
	).Scan(&columnID, &isDone)
	if err == sql.ErrNoRows {
		return 0, false, errors.New("board has no column")
	}
	return columnID, isDone, err
}

// DoneColumn returns the first column marked as done on a board, if any.
func (s *Service) DoneColumn(boardID int64) (columnID int64, found bool, err error) {
	err = s.db.DB().QueryRow(
		`SELECT id FROM board_columns WHERE board_id = ? AND is_done = 1 ORDER BY position, id LIMIT 1`, boardID,
	).Scan(&columnID)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return columnID, true, nil
}

// ColumnDone reports whether a column is marked as a done column.
func (s *Service) ColumnDone(columnID int64) (bool, error) {
	var done bool
	err := s.db.DB().QueryRow(`SELECT is_done FROM board_columns WHERE id = ?`, columnID).Scan(&done)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return done, err
}

// ProjectMetas returns the names and colors of every project keyed by id.
func (s *Service) ProjectMetas() (map[int64]string, map[int64]string, error) {
	rows, err := s.db.DB().Query(`SELECT id, name, color FROM projects`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	names := map[int64]string{}
	colors := map[int64]string{}
	for rows.Next() {
		var id int64
		var name, color string
		if err := rows.Scan(&id, &name, &color); err != nil {
			return nil, nil, err
		}
		names[id] = name
		colors[id] = color
	}
	return names, colors, rows.Err()
}
