package main

import (
	"persona/internal/app"
	"persona/internal/modules/projects"
	"persona/internal/modules/todos"
	"persona/internal/store"
)

// ProjectsService exposes projects, boards and columns to the Wails frontend.
type ProjectsService struct {
	rt *app.Runtime
}

func NewProjectsService(rt *app.Runtime) *ProjectsService {
	return &ProjectsService{rt: rt}
}

// ColumnCards is one board column with its cards.
type ColumnCards struct {
	Column projects.Column `json:"column"`
	Cards  []todos.Task    `json:"cards"`
}

// ProjectWorkspace is the full project detail payload.
type ProjectWorkspace struct {
	Project    projects.Project `json:"project"`
	Boards     []projects.Board `json:"boards"`
	Board      projects.Board   `json:"board"`
	Columns    []ColumnCards    `json:"columns"`
	Activities []store.Activity `json:"activities"`
}

func applyProjectStats(stats map[int64]todos.ProjectStats, list []projects.Project) []projects.Project {
	for i := range list {
		if st, ok := stats[list[i].ID]; ok {
			list[i].TaskCount = st.Total
			list[i].DoneCount = st.Done
			list[i].OpenCount = st.Open
			if st.Total > 0 {
				list[i].Progress = int(float64(st.Done)*100/float64(st.Total) + 0.5)
			}
		}
	}
	return list
}

func (s *ProjectsService) enrich(p projects.Project) projects.Project {
	stats, _ := s.rt.Todos.ProjectStats()
	list := applyProjectStats(stats, []projects.Project{p})
	return list[0]
}

func (s *ProjectsService) enrichAll(list []projects.Project) []projects.Project {
	stats, _ := s.rt.Todos.ProjectStats()
	return applyProjectStats(stats, list)
}

// ListProjects returns projects with task counts and progress.
func (s *ProjectsService) ListProjects(filter projects.ProjectFilter) ([]projects.Project, error) {
	list, err := s.rt.Projects.ListProjects(filter)
	if err != nil {
		return nil, err
	}
	return s.enrichAll(list), nil
}

// GetProject returns one project with task counts and progress.
func (s *ProjectsService) GetProject(id int64) (projects.Project, error) {
	p, err := s.rt.Projects.GetProject(id)
	if err != nil {
		return projects.Project{}, err
	}
	return s.enrich(p), nil
}

// CreateProject creates a project with a default board.
func (s *ProjectsService) CreateProject(in projects.ProjectInput) (projects.Project, error) {
	p, err := s.rt.Projects.CreateProject(in)
	if err != nil {
		return projects.Project{}, err
	}
	emitChanged("projects", "created", p.ID)
	return s.enrich(p), nil
}

// UpdateProject updates a project.
func (s *ProjectsService) UpdateProject(in projects.ProjectInput) (projects.Project, error) {
	p, err := s.rt.Projects.UpdateProject(in)
	if err != nil {
		return projects.Project{}, err
	}
	emitChanged("projects", "updated", p.ID)
	return s.enrich(p), nil
}

// SetProjectStatus changes the status of a project (archive or restore).
func (s *ProjectsService) SetProjectStatus(id int64, status string) (projects.Project, error) {
	p, err := s.rt.Projects.SetProjectStatus(id, status)
	if err != nil {
		return projects.Project{}, err
	}
	emitChanged("projects", "status", p.ID)
	return s.enrich(p), nil
}

// DeleteProject deletes a project and all of its cards.
func (s *ProjectsService) DeleteProject(id int64) error {
	if err := s.rt.Projects.DeleteProject(id); err != nil {
		return err
	}
	emitChanged("projects", "deleted", id)
	emitChanged("todos", "deleted")
	return nil
}

// GetWorkspace returns the project detail: boards, the selected board with its
// columns and cards, and the activity list.
func (s *ProjectsService) GetWorkspace(projectID, boardID int64) (ProjectWorkspace, error) {
	p, err := s.rt.Projects.GetProject(projectID)
	if err != nil {
		return ProjectWorkspace{}, err
	}
	p = s.enrich(p)
	boards, err := s.rt.Projects.ListBoards(projectID)
	if err != nil {
		return ProjectWorkspace{}, err
	}
	selected := projects.Board{}
	if boardID > 0 {
		for _, b := range boards {
			if b.ID == boardID {
				selected = b
				break
			}
		}
	}
	if selected.ID == 0 && len(boards) > 0 {
		selected = boards[0]
	}
	columns := []ColumnCards{}
	if selected.ID > 0 {
		cards, err := s.rt.Todos.ListTasks(todos.TaskFilter{View: "board", BoardID: selected.ID})
		if err != nil {
			return ProjectWorkspace{}, err
		}
		byCol := map[int64][]todos.Task{}
		for _, c := range cards {
			byCol[c.ColumnID] = append(byCol[c.ColumnID], c)
		}
		for _, col := range selected.Columns {
			list := byCol[col.ID]
			if list == nil {
				list = []todos.Task{}
			}
			columns = append(columns, ColumnCards{Column: col, Cards: list})
		}
	}
	acts, err := s.rt.Store.ListActivity("projects", projectID, 20)
	if err != nil {
		return ProjectWorkspace{}, err
	}
	if acts == nil {
		acts = []store.Activity{}
	}
	if boards == nil {
		boards = []projects.Board{}
	}
	return ProjectWorkspace{
		Project:    p,
		Boards:     boards,
		Board:      selected,
		Columns:    columns,
		Activities: acts,
	}, nil
}

// CreateBoard adds a board to a project.
func (s *ProjectsService) CreateBoard(projectID int64, name string) (projects.Board, error) {
	b, err := s.rt.Projects.CreateBoard(projectID, name)
	if err != nil {
		return projects.Board{}, err
	}
	emitChanged("projects", "board_created", projectID)
	return b, nil
}

// UpdateBoard renames a board.
func (s *ProjectsService) UpdateBoard(boardID int64, name string) (projects.Board, error) {
	b, err := s.rt.Projects.UpdateBoard(boardID, name)
	if err != nil {
		return projects.Board{}, err
	}
	emitChanged("projects", "board_updated", b.ProjectID)
	return b, nil
}

// DeleteBoard removes a board and moves its cards to another board.
func (s *ProjectsService) DeleteBoard(boardID int64) error {
	b, err := s.rt.Projects.GetBoard(boardID)
	if err != nil {
		return err
	}
	if err := s.rt.Projects.DeleteBoard(boardID); err != nil {
		return err
	}
	emitChanged("projects", "board_deleted", b.ProjectID)
	emitChanged("todos", "moved")
	return nil
}

// CreateColumn adds a column to a board.
func (s *ProjectsService) CreateColumn(boardID int64, name string, wipLimit int) (projects.Column, error) {
	c, err := s.rt.Projects.CreateColumn(boardID, name, wipLimit)
	if err != nil {
		return projects.Column{}, err
	}
	emitChanged("projects", "column_created")
	return c, nil
}

// UpdateColumn updates a column.
func (s *ProjectsService) UpdateColumn(in projects.ColumnInput) (projects.Column, error) {
	c, err := s.rt.Projects.UpdateColumn(in)
	if err != nil {
		return projects.Column{}, err
	}
	emitChanged("projects", "column_updated")
	emitChanged("todos", "column_updated")
	return c, nil
}

// DeleteColumn removes a column and moves its cards to another column.
func (s *ProjectsService) DeleteColumn(id int64) error {
	if err := s.rt.Projects.DeleteColumn(id); err != nil {
		return err
	}
	emitChanged("projects", "column_deleted")
	emitChanged("todos", "moved")
	return nil
}

// ReorderColumns sets the column order of a board.
func (s *ProjectsService) ReorderColumns(boardID int64, ids []int64) error {
	if err := s.rt.Projects.ReorderColumns(boardID, ids); err != nil {
		return err
	}
	emitChanged("projects", "columns_reordered")
	return nil
}
