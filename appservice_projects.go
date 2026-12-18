package main

import (
	"persona/internal/app"
	"persona/internal/modules/business"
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
	Project       projects.Project         `json:"project"`
	Boards        []projects.Board         `json:"boards"`
	Board         projects.Board           `json:"board"`
	Columns       []ColumnCards            `json:"columns"`
	Activities    []store.Activity         `json:"activities"`
	Collaborators []projects.Collaborator  `json:"collaborators"`
	Updates       []projects.ProjectUpdate `json:"updates"`
	Client        business.Client          `json:"client"`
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
	if s.rt.Business != nil && list[0].ClientID > 0 {
		if c, err := s.rt.Business.GetClient(list[0].ClientID); err == nil {
			list[0].ClientName = c.Name
		}
	}
	return list[0]
}

func (s *ProjectsService) enrichAll(list []projects.Project) []projects.Project {
	stats, _ := s.rt.Todos.ProjectStats()
	list = applyProjectStats(stats, list)
	needsClients := false
	for _, p := range list {
		if p.ClientID > 0 {
			needsClients = true
			break
		}
	}
	if !needsClients || s.rt.Business == nil {
		return list
	}
	clients, err := s.rt.Business.ListClients(business.ClientFilter{})
	if err != nil {
		return list
	}
	names := map[int64]string{}
	for _, c := range clients {
		names[c.ID] = c.Name
	}
	for i := range list {
		if name, ok := names[list[i].ClientID]; ok {
			list[i].ClientName = name
		}
	}
	return list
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
	collaborators, err := s.rt.Projects.ListCollaborators(projectID)
	if err != nil {
		return ProjectWorkspace{}, err
	}
	if collaborators == nil {
		collaborators = []projects.Collaborator{}
	}
	updates, err := s.rt.Projects.ListProjectUpdates(projectID)
	if err != nil {
		return ProjectWorkspace{}, err
	}
	if updates == nil {
		updates = []projects.ProjectUpdate{}
	}
	var client business.Client
	if p.ClientID > 0 && s.rt.Business != nil {
		if c, err := s.rt.Business.GetClient(p.ClientID); err == nil {
			client = c
		}
	}
	return ProjectWorkspace{
		Project:       p,
		Boards:        boards,
		Board:         selected,
		Columns:       columns,
		Activities:    acts,
		Collaborators: collaborators,
		Updates:       updates,
		Client:        client,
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

// --- Collaborators ---

// ListCollaborators returns the people linked to a project.
func (s *ProjectsService) ListCollaborators(projectID int64) ([]projects.Collaborator, error) {
	return s.rt.Projects.ListCollaborators(projectID)
}

// AddCollaborator adds a collaborator to a project.
func (s *ProjectsService) AddCollaborator(in projects.CollaboratorInput) (projects.Collaborator, error) {
	c, err := s.rt.Projects.CreateCollaborator(in)
	if err != nil {
		return projects.Collaborator{}, err
	}
	emitChanged("projects", "collaborator_added", c.ProjectID)
	return c, nil
}

// UpdateCollaborator updates a collaborator.
func (s *ProjectsService) UpdateCollaborator(in projects.CollaboratorInput) (projects.Collaborator, error) {
	c, err := s.rt.Projects.UpdateCollaborator(in)
	if err != nil {
		return projects.Collaborator{}, err
	}
	emitChanged("projects", "collaborator_updated", c.ProjectID)
	return c, nil
}

// RemoveCollaborator removes a collaborator from a project.
func (s *ProjectsService) RemoveCollaborator(id int64) error {
	if err := s.rt.Projects.DeleteCollaborator(id); err != nil {
		return err
	}
	emitChanged("projects", "collaborator_removed")
	return nil
}

// --- Project updates ---

// ListProjectUpdates returns the update timeline of a project.
func (s *ProjectsService) ListProjectUpdates(projectID int64) ([]projects.ProjectUpdate, error) {
	return s.rt.Projects.ListProjectUpdates(projectID)
}

// AddProjectUpdate adds an update entry to a project.
func (s *ProjectsService) AddProjectUpdate(in projects.ProjectUpdateInput) (projects.ProjectUpdate, error) {
	u, err := s.rt.Projects.CreateProjectUpdate(in)
	if err != nil {
		return projects.ProjectUpdate{}, err
	}
	emitChanged("projects", "update_added", u.ProjectID)
	return u, nil
}

// UpdateProjectUpdate edits an update entry.
func (s *ProjectsService) UpdateProjectUpdate(in projects.ProjectUpdateInput) (projects.ProjectUpdate, error) {
	u, err := s.rt.Projects.UpdateProjectUpdate(in)
	if err != nil {
		return projects.ProjectUpdate{}, err
	}
	emitChanged("projects", "update_edited", u.ProjectID)
	return u, nil
}

// DeleteProjectUpdate removes an update entry.
func (s *ProjectsService) DeleteProjectUpdate(id int64) error {
	if err := s.rt.Projects.DeleteProjectUpdate(id); err != nil {
		return err
	}
	emitChanged("projects", "update_deleted")
	return nil
}

// --- Tags and categories ---

// ListProjectTags returns project tags with usage counts, filtered by search.
func (s *ProjectsService) ListProjectTags(search string) ([]projects.TagCount, error) {
	return s.rt.Projects.ListProjectTags(search)
}

// RelatedProjectTags returns tags that often appear together with a tag.
func (s *ProjectsService) RelatedProjectTags(tag string) ([]projects.TagCount, error) {
	return s.rt.Projects.RelatedProjectTags(tag)
}

// ListProjectCategories returns the distinct project categories in use.
func (s *ProjectsService) ListProjectCategories() ([]string, error) {
	return s.rt.Projects.ListProjectCategories()
}
