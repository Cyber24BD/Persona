package projects

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"persona/internal/modules/todos"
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

func normalizeCategory(raw string) (string, error) {
	cat := strings.TrimSpace(raw)
	if cat == "" {
		return "General", nil
	}
	if len(cat) > 60 {
		return "", errors.New("category is too long")
	}
	return cat, nil
}

func normalizeTags(raw []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, item := range raw {
		name := strings.TrimSpace(item)
		name = strings.TrimSpace(strings.TrimPrefix(name, "#"))
		if name == "" {
			continue
		}
		if len(name) > 40 {
			return nil, errors.New("tags must be 40 characters or fewer")
		}
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, name)
		if len(out) > 20 {
			return nil, errors.New("a project can have at most 20 tags")
		}
	}
	return out, nil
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
	if in.Category, err = normalizeCategory(in.Category); err != nil {
		return in, err
	}
	if in.Tags, err = normalizeTags(in.Tags); err != nil {
		return in, err
	}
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

const projectSelect = `SELECT p.id, p.name, p.description_md, p.category, p.color, p.icon, p.status, p.start_date, p.due_date, p.client_id, p.pinned, p.archived_at, p.created_at, p.updated_at,
	(SELECT COUNT(*) FROM project_collaborators pc WHERE pc.project_id = p.id),
	(SELECT COUNT(*) FROM project_updates pu WHERE pu.project_id = p.id)
	FROM projects p`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanProject(sc rowScanner) (Project, error) {
	var p Project
	var pinned int
	err := sc.Scan(&p.ID, &p.Name, &p.DescriptionMD, &p.Category, &p.Color, &p.Icon, &p.Status, &p.StartDate, &p.DueDate, &p.ClientID, &pinned, &p.ArchivedAt, &p.CreatedAt, &p.UpdatedAt, &p.CollaboratorCount, &p.UpdateCount)
	p.Pinned = pinned != 0
	if p.Tags == nil {
		p.Tags = []string{}
	}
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
		`INSERT INTO projects(name, description_md, category, color, icon, status, start_date, due_date, client_id, pinned, archived_at, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		clean.Name, clean.DescriptionMD, clean.Category, clean.Color, clean.Icon, clean.Status, clean.StartDate, clean.DueDate, clean.ClientID, boolInt(clean.Pinned), archivedAt, now, now,
	)
	if err != nil {
		return Project{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Project{}, err
	}
	if err := store.SetEntityTags(tx, "projects", id, clean.Tags); err != nil {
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
		where = append(where, "p.status != 'archived'")
	case "all":
	default:
		if !validStatus(status) {
			return nil, errors.New("status must be active, paused, completed, archived or all")
		}
		where = append(where, "p.status = ?")
		args = append(args, status)
	}
	if cat := strings.TrimSpace(filter.Category); cat != "" {
		where = append(where, "p.category = ? COLLATE NOCASE")
		args = append(args, cat)
	}
	if tag := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(filter.Tag), "#")); tag != "" {
		where = append(where, `EXISTS (SELECT 1 FROM tag_links tl JOIN tags t ON t.id = tl.tag_id
			WHERE tl.entity_module = 'projects' AND tl.entity_id = p.id AND t.name = ? COLLATE NOCASE)`)
		args = append(args, tag)
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		where = append(where, `(p.name LIKE ? OR p.description_md LIKE ? OR p.category LIKE ? OR EXISTS (
			SELECT 1 FROM tag_links tl JOIN tags t ON t.id = tl.tag_id
			WHERE tl.entity_module = 'projects' AND tl.entity_id = p.id AND t.name LIKE ?))`)
		like := "%" + q + "%"
		args = append(args, like, like, like, like)
	}
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += ` ORDER BY p.pinned DESC,
		CASE p.status WHEN 'active' THEN 0 WHEN 'paused' THEN 1 WHEN 'completed' THEN 2 ELSE 3 END,
		p.updated_at DESC, p.id DESC`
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
	tagsByID, err := store.EntityTagsForModule(s.db.DB(), "projects")
	if err != nil {
		return nil, err
	}
	for i := range out {
		if tags, ok := tagsByID[out[i].ID]; ok && tags != nil {
			out[i].Tags = tags
		} else {
			out[i].Tags = []string{}
		}
	}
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
	p, err := scanProject(s.db.DB().QueryRow(projectSelect+" WHERE p.id = ?", id))
	if err == sql.ErrNoRows {
		return Project{}, errors.New("project not found")
	}
	if err != nil {
		return Project{}, err
	}
	tags, err := store.EntityTags(s.db.DB(), "projects", id)
	if err != nil {
		return Project{}, err
	}
	if tags != nil {
		p.Tags = tags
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
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Project{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE projects SET name = ?, description_md = ?, category = ?, color = ?, icon = ?, status = ?, start_date = ?, due_date = ?, client_id = ?, pinned = ?, archived_at = ?, updated_at = ? WHERE id = ?`,
		clean.Name, clean.DescriptionMD, clean.Category, clean.Color, clean.Icon, clean.Status, clean.StartDate, clean.DueDate, clean.ClientID, boolInt(clean.Pinned), archivedAt, now, clean.ID,
	); err != nil {
		return Project{}, err
	}
	if err := store.SetEntityTags(tx, "projects", clean.ID, clean.Tags); err != nil {
		return Project{}, err
	}
	if err := store.LogActivity(tx, "projects", clean.ID, "updated", "Project updated", "user"); err != nil {
		return Project{}, err
	}
	if err := tx.Commit(); err != nil {
		return Project{}, err
	}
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
		Category:      p.Category,
		Tags:          p.Tags,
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
	if err := store.DeleteEntityTags(tx, "projects", id); err != nil {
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

// --- Collaborators ---

const collaboratorSelect = `SELECT id, project_id, name, role, email, created_at, updated_at FROM project_collaborators`

func scanCollaborator(sc rowScanner) (Collaborator, error) {
	var c Collaborator
	err := sc.Scan(&c.ID, &c.ProjectID, &c.Name, &c.Role, &c.Email, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func normalizeCollaboratorInput(in CollaboratorInput) (CollaboratorInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return in, errors.New("collaborator name is required")
	}
	if len(in.Name) > 120 {
		return in, errors.New("collaborator name is too long")
	}
	in.Role = strings.TrimSpace(in.Role)
	if len(in.Role) > 80 {
		return in, errors.New("collaborator role is too long")
	}
	in.Email = strings.TrimSpace(in.Email)
	if len(in.Email) > 160 {
		return in, errors.New("collaborator email is too long")
	}
	return in, nil
}

func (s *Service) getCollaborator(id int64) (Collaborator, error) {
	if id <= 0 {
		return Collaborator{}, errors.New("collaborator is required")
	}
	c, err := scanCollaborator(s.db.DB().QueryRow(collaboratorSelect+" WHERE id = ?", id))
	if err == sql.ErrNoRows {
		return Collaborator{}, errors.New("collaborator not found")
	}
	if err != nil {
		return Collaborator{}, err
	}
	return c, nil
}

// ListCollaborators returns the people linked to one project.
func (s *Service) ListCollaborators(projectID int64) ([]Collaborator, error) {
	if _, err := s.GetProject(projectID); err != nil {
		return nil, err
	}
	rows, err := s.db.DB().Query(collaboratorSelect+" WHERE project_id = ? ORDER BY id", projectID)
	if err != nil {
		return nil, err
	}
	out := []Collaborator{}
	for rows.Next() {
		c, err := scanCollaborator(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return out, nil
}

// CreateCollaborator adds a person to a project.
func (s *Service) CreateCollaborator(in CollaboratorInput) (Collaborator, error) {
	if _, err := s.GetProject(in.ProjectID); err != nil {
		return Collaborator{}, err
	}
	clean, err := normalizeCollaboratorInput(in)
	if err != nil {
		return Collaborator{}, err
	}
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO project_collaborators(project_id, name, role, email, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`,
		clean.ProjectID, clean.Name, clean.Role, clean.Email, now, now,
	)
	if err != nil {
		return Collaborator{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Collaborator{}, err
	}
	_ = store.LogActivity(s.db.DB(), "projects", clean.ProjectID, "collaborator_added", "Collaborator \""+clean.Name+"\" added", "user")
	return s.getCollaborator(id)
}

// UpdateCollaborator changes a collaborator's name, role or email.
func (s *Service) UpdateCollaborator(in CollaboratorInput) (Collaborator, error) {
	existing, err := s.getCollaborator(in.ID)
	if err != nil {
		return Collaborator{}, err
	}
	if in.ProjectID == 0 {
		in.ProjectID = existing.ProjectID
	}
	clean, err := normalizeCollaboratorInput(in)
	if err != nil {
		return Collaborator{}, err
	}
	if _, err := s.db.DB().Exec(
		`UPDATE project_collaborators SET name = ?, role = ?, email = ?, updated_at = ? WHERE id = ?`,
		clean.Name, clean.Role, clean.Email, nowRFC(), existing.ID,
	); err != nil {
		return Collaborator{}, err
	}
	_ = store.LogActivity(s.db.DB(), "projects", existing.ProjectID, "collaborator_updated", "Collaborator \""+clean.Name+"\" updated", "user")
	return s.getCollaborator(existing.ID)
}

// DeleteCollaborator removes a collaborator from a project.
func (s *Service) DeleteCollaborator(id int64) error {
	existing, err := s.getCollaborator(id)
	if err != nil {
		return err
	}
	if _, err := s.db.DB().Exec(`DELETE FROM project_collaborators WHERE id = ?`, existing.ID); err != nil {
		return err
	}
	_ = store.LogActivity(s.db.DB(), "projects", existing.ProjectID, "collaborator_removed", "Collaborator \""+existing.Name+"\" removed", "user")
	return nil
}

// --- Project updates ---

const projectUpdateSelect = `SELECT id, project_id, title, body_md, kind, update_date, author, created_at, updated_at FROM project_updates`

func scanProjectUpdate(sc rowScanner) (ProjectUpdate, error) {
	var u ProjectUpdate
	err := sc.Scan(&u.ID, &u.ProjectID, &u.Title, &u.BodyMD, &u.Kind, &u.UpdateDate, &u.Author, &u.CreatedAt, &u.UpdatedAt)
	return u, err
}

func normalizeUpdateKind(raw string) (string, error) {
	kind := strings.ToLower(strings.TrimSpace(raw))
	if kind == "" {
		kind = "update"
	}
	switch kind {
	case "update", "milestone", "risk", "decision":
		return kind, nil
	}
	return "", errors.New("update kind must be update, milestone, risk or decision")
}

func normalizeProjectUpdateInput(in ProjectUpdateInput) (ProjectUpdateInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return in, errors.New("update title is required")
	}
	if len(in.Title) > 200 {
		return in, errors.New("update title is too long")
	}
	var err error
	if in.Kind, err = normalizeUpdateKind(in.Kind); err != nil {
		return in, err
	}
	if in.UpdateDate, err = normalizeDate(in.UpdateDate); err != nil {
		return in, fmt.Errorf("update date: %w", err)
	}
	if in.UpdateDate == "" {
		in.UpdateDate = time.Now().UTC().Format("2006-01-02")
	}
	in.Author = strings.TrimSpace(in.Author)
	if len(in.Author) > 100 {
		return in, errors.New("author is too long")
	}
	in.BodyMD = strings.TrimSpace(in.BodyMD)
	return in, nil
}

func (s *Service) getProjectUpdate(id int64) (ProjectUpdate, error) {
	if id <= 0 {
		return ProjectUpdate{}, errors.New("update is required")
	}
	u, err := scanProjectUpdate(s.db.DB().QueryRow(projectUpdateSelect+" WHERE id = ?", id))
	if err == sql.ErrNoRows {
		return ProjectUpdate{}, errors.New("update not found")
	}
	if err != nil {
		return ProjectUpdate{}, err
	}
	return u, nil
}

// ListProjectUpdates returns the update timeline of a project, newest first.
func (s *Service) ListProjectUpdates(projectID int64) ([]ProjectUpdate, error) {
	if _, err := s.GetProject(projectID); err != nil {
		return nil, err
	}
	rows, err := s.db.DB().Query(projectUpdateSelect+" WHERE project_id = ? ORDER BY update_date DESC, id DESC", projectID)
	if err != nil {
		return nil, err
	}
	out := []ProjectUpdate{}
	for rows.Next() {
		u, err := scanProjectUpdate(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return out, nil
}

// CreateProjectUpdate adds a dated update entry to a project.
func (s *Service) CreateProjectUpdate(in ProjectUpdateInput) (ProjectUpdate, error) {
	if _, err := s.GetProject(in.ProjectID); err != nil {
		return ProjectUpdate{}, err
	}
	clean, err := normalizeProjectUpdateInput(in)
	if err != nil {
		return ProjectUpdate{}, err
	}
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO project_updates(project_id, title, body_md, kind, update_date, author, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		clean.ProjectID, clean.Title, clean.BodyMD, clean.Kind, clean.UpdateDate, clean.Author, now, now,
	)
	if err != nil {
		return ProjectUpdate{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return ProjectUpdate{}, err
	}
	_ = store.LogActivity(s.db.DB(), "projects", clean.ProjectID, "update_added", "Update \""+clean.Title+"\" added", "user")
	return s.getProjectUpdate(id)
}

// UpdateProjectUpdate edits one project update entry.
func (s *Service) UpdateProjectUpdate(in ProjectUpdateInput) (ProjectUpdate, error) {
	existing, err := s.getProjectUpdate(in.ID)
	if err != nil {
		return ProjectUpdate{}, err
	}
	if in.ProjectID == 0 {
		in.ProjectID = existing.ProjectID
	}
	clean, err := normalizeProjectUpdateInput(in)
	if err != nil {
		return ProjectUpdate{}, err
	}
	if _, err := s.db.DB().Exec(
		`UPDATE project_updates SET title = ?, body_md = ?, kind = ?, update_date = ?, author = ?, updated_at = ? WHERE id = ?`,
		clean.Title, clean.BodyMD, clean.Kind, clean.UpdateDate, clean.Author, nowRFC(), existing.ID,
	); err != nil {
		return ProjectUpdate{}, err
	}
	_ = store.LogActivity(s.db.DB(), "projects", existing.ProjectID, "update_edited", "Update \""+clean.Title+"\" edited", "user")
	return s.getProjectUpdate(existing.ID)
}

// DeleteProjectUpdate removes one project update entry.
func (s *Service) DeleteProjectUpdate(id int64) error {
	existing, err := s.getProjectUpdate(id)
	if err != nil {
		return err
	}
	if _, err := s.db.DB().Exec(`DELETE FROM project_updates WHERE id = ?`, existing.ID); err != nil {
		return err
	}
	_ = store.LogActivity(s.db.DB(), "projects", existing.ProjectID, "update_deleted", "Update \""+existing.Title+"\" deleted", "user")
	return nil
}

// --- Project tags and categories ---

// ListProjectTags returns project tags with usage counts, optionally filtered
// by a case-insensitive search string.
func (s *Service) ListProjectTags(search string) ([]TagCount, error) {
	query := `SELECT t.name, COUNT(DISTINCT tl.entity_id) AS cnt
		FROM tag_links tl
		JOIN tags t ON t.id = tl.tag_id
		JOIN projects p ON p.id = tl.entity_id
		WHERE tl.entity_module = 'projects'`
	args := []any{}
	if q := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(search), "#")); q != "" {
		query += ` AND t.name LIKE ?`
		args = append(args, "%"+q+"%")
	}
	query += ` GROUP BY t.id, t.name ORDER BY cnt DESC, t.name COLLATE NOCASE`
	rows, err := s.db.DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TagCount{}
	for rows.Next() {
		var t TagCount
		if err := rows.Scan(&t.Name, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// RelatedProjectTags returns tags that co-occur with the given tag on other
// projects, ordered by how often they appear together.
func (s *Service) RelatedProjectTags(tag string) ([]TagCount, error) {
	tag = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(tag), "#"))
	if tag == "" {
		return []TagCount{}, nil
	}
	rows, err := s.db.DB().Query(`SELECT t2.name, COUNT(DISTINCT tl2.entity_id) AS cnt
		FROM tag_links tl1
		JOIN tags t1 ON t1.id = tl1.tag_id
		JOIN tag_links tl2 ON tl2.entity_module = 'projects' AND tl2.entity_id = tl1.entity_id AND tl2.tag_id != tl1.tag_id
		JOIN tags t2 ON t2.id = tl2.tag_id
		JOIN projects p ON p.id = tl2.entity_id
		WHERE tl1.entity_module = 'projects' AND t1.name = ? COLLATE NOCASE AND t2.name != ? COLLATE NOCASE
		GROUP BY t2.id, t2.name
		ORDER BY cnt DESC, t2.name COLLATE NOCASE
		LIMIT 12`, tag, tag)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TagCount{}
	for rows.Next() {
		var t TagCount
		if err := rows.Scan(&t.Name, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListProjectCategories returns the distinct categories in use.
func (s *Service) ListProjectCategories() ([]string, error) {
	rows, err := s.db.DB().Query(`SELECT DISTINCT TRIM(category) AS c FROM projects WHERE TRIM(category) != '' ORDER BY c COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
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

// ProjectTimelineMeta returns the project metadata needed by the todos
// timeline (name, status, dates and color).
func (s *Service) ProjectTimelineMeta(projectID int64) (todos.ProjectTimelineMeta, error) {
	if projectID <= 0 {
		return todos.ProjectTimelineMeta{}, errors.New("project is required")
	}
	var m todos.ProjectTimelineMeta
	err := s.db.DB().QueryRow(
		`SELECT id, name, status, start_date, due_date, color FROM projects WHERE id = ?`, projectID,
	).Scan(&m.ID, &m.Name, &m.Status, &m.StartDate, &m.DueDate, &m.Color)
	if err == sql.ErrNoRows {
		return todos.ProjectTimelineMeta{}, errors.New("project not found")
	}
	if err != nil {
		return todos.ProjectTimelineMeta{}, err
	}
	return m, nil
}
