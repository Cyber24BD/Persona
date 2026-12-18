package main

import (
	"persona/internal/app"
	"persona/internal/modules/whiteboards"
)

// WhiteboardService exposes planning whiteboards, nodes, connectors and
// templates to the Wails frontend.
type WhiteboardService struct {
	rt *app.Runtime
}

func NewWhiteboardService(rt *app.Runtime) *WhiteboardService {
	return &WhiteboardService{rt: rt}
}

func emitWhiteboardChanged(action string, id int64) {
	emitChanged("whiteboards", action, id)
}

// ListWhiteboards returns library cards with preview content.
func (s *WhiteboardService) ListWhiteboards(filter whiteboards.WhiteboardFilter) ([]whiteboards.WhiteboardSummary, error) {
	return s.rt.Whiteboards.ListWhiteboards(filter)
}

// GetWhiteboard returns a board with all nodes and connectors.
func (s *WhiteboardService) GetWhiteboard(id int64) (whiteboards.WhiteboardDetail, error) {
	return s.rt.Whiteboards.GetWhiteboard(id)
}

// CreateWhiteboard creates a board, optionally from a template.
func (s *WhiteboardService) CreateWhiteboard(in whiteboards.WhiteboardInput) (whiteboards.WhiteboardDetail, error) {
	d, err := s.rt.Whiteboards.CreateWhiteboard(in)
	if err != nil {
		return whiteboards.WhiteboardDetail{}, err
	}
	emitWhiteboardChanged("created", d.ID)
	return d, nil
}

// UpdateWhiteboard updates board metadata.
func (s *WhiteboardService) UpdateWhiteboard(in whiteboards.WhiteboardInput) (whiteboards.Whiteboard, error) {
	b, err := s.rt.Whiteboards.UpdateWhiteboard(in)
	if err != nil {
		return whiteboards.Whiteboard{}, err
	}
	emitWhiteboardChanged("updated", b.ID)
	return b, nil
}

// DeleteWhiteboard deletes a board and its content.
func (s *WhiteboardService) DeleteWhiteboard(id int64) error {
	if err := s.rt.Whiteboards.DeleteWhiteboard(id); err != nil {
		return err
	}
	emitWhiteboardChanged("deleted", id)
	return nil
}

// SetWhiteboardPinned pins or unpins a board.
func (s *WhiteboardService) SetWhiteboardPinned(id int64, pinned bool) (whiteboards.Whiteboard, error) {
	b, err := s.rt.Whiteboards.SetWhiteboardPinned(id, pinned)
	if err != nil {
		return whiteboards.Whiteboard{}, err
	}
	emitWhiteboardChanged("pinned", b.ID)
	return b, nil
}

// UpdateWhiteboardView stores the last viewport position.
func (s *WhiteboardService) UpdateWhiteboardView(id int64, x, y, zoom float64) error {
	return s.rt.Whiteboards.UpdateWhiteboardView(id, x, y, zoom)
}

// DuplicateWhiteboard copies a board with its nodes and connectors.
func (s *WhiteboardService) DuplicateWhiteboard(id int64) (whiteboards.WhiteboardDetail, error) {
	d, err := s.rt.Whiteboards.DuplicateWhiteboard(id)
	if err != nil {
		return whiteboards.WhiteboardDetail{}, err
	}
	emitWhiteboardChanged("duplicated", d.ID)
	return d, nil
}

// ListWhiteboardTemplates returns the built-in planning templates.
func (s *WhiteboardService) ListWhiteboardTemplates() []whiteboards.TemplateInfo {
	return s.rt.Whiteboards.ListWhiteboardTemplates()
}

// ApplyTemplate inserts a template into an existing board.
func (s *WhiteboardService) ApplyTemplate(boardID int64, templateID string, originX, originY float64) (whiteboards.WhiteboardDetail, error) {
	d, err := s.rt.Whiteboards.ApplyTemplate(boardID, templateID, originX, originY)
	if err != nil {
		return whiteboards.WhiteboardDetail{}, err
	}
	emitWhiteboardChanged("template_applied", boardID)
	return d, nil
}

// CreateNode adds a node to a board.
func (s *WhiteboardService) CreateNode(in whiteboards.NodeInput) (whiteboards.Node, error) {
	n, err := s.rt.Whiteboards.CreateNode(in)
	if err != nil {
		return whiteboards.Node{}, err
	}
	emitWhiteboardChanged("node_created", in.BoardID)
	return n, nil
}

// UpdateNode updates a node.
func (s *WhiteboardService) UpdateNode(in whiteboards.NodeInput) (whiteboards.Node, error) {
	n, err := s.rt.Whiteboards.UpdateNode(in)
	if err != nil {
		return whiteboards.Node{}, err
	}
	emitWhiteboardChanged("node_updated", n.BoardID)
	return n, nil
}

// DeleteNode removes a node and its connectors.
func (s *WhiteboardService) DeleteNode(id int64) error {
	if err := s.rt.Whiteboards.DeleteNode(id); err != nil {
		return err
	}
	emitWhiteboardChanged("node_deleted", id)
	return nil
}

// DeleteNodes removes several nodes in one call.
func (s *WhiteboardService) DeleteNodes(boardID int64, ids []int64) error {
	if err := s.rt.Whiteboards.DeleteNodes(boardID, ids); err != nil {
		return err
	}
	emitWhiteboardChanged("nodes_deleted", boardID)
	return nil
}

// MoveNodes moves or resizes several nodes in one transaction.
func (s *WhiteboardService) MoveNodes(boardID int64, moves []whiteboards.NodeMove) error {
	return s.rt.Whiteboards.MoveNodes(boardID, moves)
}

// CreateEdge adds a connector between two nodes.
func (s *WhiteboardService) CreateEdge(in whiteboards.EdgeInput) (whiteboards.Edge, error) {
	e, err := s.rt.Whiteboards.CreateEdge(in)
	if err != nil {
		return whiteboards.Edge{}, err
	}
	emitWhiteboardChanged("edge_created", in.BoardID)
	return e, nil
}

// UpdateEdge updates a connector.
func (s *WhiteboardService) UpdateEdge(in whiteboards.EdgeInput) (whiteboards.Edge, error) {
	e, err := s.rt.Whiteboards.UpdateEdge(in)
	if err != nil {
		return whiteboards.Edge{}, err
	}
	emitWhiteboardChanged("edge_updated", e.BoardID)
	return e, nil
}

// DeleteEdge removes a connector.
func (s *WhiteboardService) DeleteEdge(id int64) error {
	if err := s.rt.Whiteboards.DeleteEdge(id); err != nil {
		return err
	}
	emitWhiteboardChanged("edge_deleted", id)
	return nil
}

// RestoreWhiteboard replaces board content from an undo/redo snapshot.
func (s *WhiteboardService) RestoreWhiteboard(boardID int64, nodes []whiteboards.Node, edges []whiteboards.Edge) (whiteboards.WhiteboardDetail, error) {
	d, err := s.rt.Whiteboards.RestoreWhiteboard(boardID, nodes, edges)
	if err != nil {
		return whiteboards.WhiteboardDetail{}, err
	}
	emitWhiteboardChanged("restored", boardID)
	return d, nil
}
