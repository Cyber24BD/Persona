package whiteboards

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"persona/internal/store"
)

const (
	defaultAccent     = "#4f46e5"
	defaultEdgeColor  = "#64748b"
	maxTitleLen       = 160
	maxDescriptionLen = 1000
	maxNodeTitleLen   = 300
	maxNodeBodyLen    = 8000
	maxLinkLabelLen   = 300
	maxEdgeLabelLen   = 200
	minZoom           = 0.1
	maxZoom           = 4.0
	maxCoord          = 1_000_000.0
	maxNodeSize       = 8000.0
)

var validBackgrounds = map[string]bool{"dots": true, "grid": true, "plain": true}
var validNodeKinds = map[string]bool{
	"sticky": true, "text": true, "shape": true, "frame": true, "card": true, "chart": true, "embed": true,
}
var validShapes = map[string]bool{
	"round": true, "rect": true, "pill": true, "ellipse": true, "circle": true, "diamond": true, "hexagon": true,
	"triangle": true, "parallelogram": true, "trapezoid": true, "process": true, "terminator": true, "delay": true,
	"document": true, "cylinder": true, "cloud": true, "callout": true, "note": true,
	"arrow_right": true, "arrow_left": true, "arrow_up": true, "arrow_down": true, "arrow_double": true,
	"chevron_right": true, "chevron_left": true, "chevron_up": true, "chevron_down": true,
	"star5": true, "burst": true, "shield": true, "heart": true, "lightning": true,
}
var validChartTypes = map[string]bool{
	"bar": true, "hbar": true, "line": true, "area": true, "pie": true, "donut": true, "progress": true, "funnel": true,
}
var validEmbedTypes = map[string]bool{"image": true, "iframe": true}
var validEdgeStyles = map[string]bool{"solid": true, "dashed": true, "dotted": true}
var validLinkModules = map[string]bool{
	"projects": true, "todos": true, "habits": true, "skills": true, "notes": true, "schedule": true,
	"business": true, "business_client": true, "business_deal": true, "business_invoice": true, "business_product": true,
}

// Service owns whiteboards, nodes, connectors and templates.
type Service struct {
	db  *store.Store
	dir LinkDirectory
}

// NewService builds the whiteboards service.
func NewService(st *store.Store) *Service { return &Service{db: st} }

// SetLinkDirectory wires the Persona modules so linked cards show fresh labels.
func (s *Service) SetLinkDirectory(d LinkDirectory) { s.dir = d }

func nowRFC() string { return time.Now().UTC().Format(time.RFC3339) }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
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

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func clamp(v, lo, hi float64) float64 {
	if !finite(v) {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func cleanLine(raw string, max int) string {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.Join(strings.Fields(s), " ")
	return truncateRunes(s, max)
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max])
}

func likePattern(search string) string {
	search = strings.ToLower(strings.TrimSpace(search))
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + replacer.Replace(search) + "%"
}

// --- Whiteboards ---

const boardSelect = `SELECT b.id, b.title, b.description, b.background, b.accent, b.pinned,
	b.view_x, b.view_y, b.view_zoom, b.created_at, b.updated_at,
	(SELECT COUNT(*) FROM whiteboard_nodes n WHERE n.board_id = b.id),
	(SELECT COUNT(*) FROM whiteboard_edges e WHERE e.board_id = b.id),
	(SELECT COUNT(*) FROM whiteboard_nodes n WHERE n.board_id = b.id AND n.linked_module <> '')
	FROM whiteboards b`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanBoard(sc rowScanner) (Whiteboard, error) {
	var b Whiteboard
	var pinned int
	err := sc.Scan(&b.ID, &b.Title, &b.Description, &b.Background, &b.Accent, &pinned,
		&b.ViewX, &b.ViewY, &b.ViewZoom, &b.CreatedAt, &b.UpdatedAt,
		&b.NodeCount, &b.EdgeCount, &b.LinkCount)
	b.Pinned = pinned != 0
	return b, err
}

func normalizeBoardInput(in WhiteboardInput) (WhiteboardInput, error) {
	in.Title = cleanLine(in.Title, maxTitleLen)
	if in.Title == "" {
		in.Title = "Untitled board"
	}
	in.Description = truncateRunes(strings.TrimSpace(in.Description), maxDescriptionLen)
	in.Background = strings.ToLower(strings.TrimSpace(in.Background))
	if in.Background == "" {
		in.Background = "dots"
	}
	if !validBackgrounds[in.Background] {
		return in, errors.New("background must be dots, grid or plain")
	}
	in.Accent = strings.TrimSpace(in.Accent)
	if in.Accent == "" {
		in.Accent = defaultAccent
	}
	if !validHexColor(in.Accent) {
		return in, errors.New("accent must be a hex color")
	}
	in.Template = strings.ToLower(strings.TrimSpace(in.Template))
	return in, nil
}

func (s *Service) getBoard(id int64) (Whiteboard, error) {
	if id <= 0 {
		return Whiteboard{}, errors.New("board not found")
	}
	b, err := scanBoard(s.db.DB().QueryRow(boardSelect+` WHERE b.id = ?`, id))
	if err == sql.ErrNoRows {
		return Whiteboard{}, errors.New("board not found")
	}
	return b, err
}

func (s *Service) boardExists(id int64) (bool, error) {
	if id <= 0 {
		return false, nil
	}
	var one int
	err := s.db.DB().QueryRow(`SELECT 1 FROM whiteboards WHERE id = ?`, id).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) touchBoard(id int64, at string) error {
	_, err := s.db.DB().Exec(`UPDATE whiteboards SET updated_at = ? WHERE id = ?`, at, id)
	return err
}

func (s *Service) touchBoardTx(tx *sql.Tx, id int64, at string) error {
	_, err := tx.Exec(`UPDATE whiteboards SET updated_at = ? WHERE id = ?`, at, id)
	return err
}

// ListWhiteboards returns library cards with preview content.
func (s *Service) ListWhiteboards(filter WhiteboardFilter) ([]WhiteboardSummary, error) {
	clauses := []string{}
	args := []any{}
	if strings.TrimSpace(filter.Search) != "" {
		pat := likePattern(filter.Search)
		clauses = append(clauses, `(LOWER(b.title) LIKE ? ESCAPE '\' OR LOWER(b.description) LIKE ? ESCAPE '\')`)
		args = append(args, pat, pat)
	}
	if filter.PinnedOnly {
		clauses = append(clauses, `b.pinned = 1`)
	}
	q := boardSelect
	if len(clauses) > 0 {
		q += " WHERE " + strings.Join(clauses, " AND ")
	}
	q += ` ORDER BY b.pinned DESC, b.updated_at DESC, b.id DESC`
	rows, err := s.db.DB().Query(q, args...)
	if err != nil {
		return nil, err
	}
	boards := []Whiteboard{}
	for rows.Next() {
		b, err := scanBoard(rows)
		if err != nil {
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

	out := make([]WhiteboardSummary, 0, len(boards))
	for _, b := range boards {
		nodes, err := s.listNodes(b.ID, 48)
		if err != nil {
			return nil, err
		}
		edges, err := s.listEdges(b.ID, 72)
		if err != nil {
			return nil, err
		}
		out = append(out, WhiteboardSummary{Whiteboard: b, PreviewNodes: nodes, PreviewEdges: edges})
	}
	return out, nil
}

// GetWhiteboard returns a board with all of its nodes and edges.
func (s *Service) GetWhiteboard(id int64) (WhiteboardDetail, error) {
	b, err := s.getBoard(id)
	if err != nil {
		return WhiteboardDetail{}, err
	}
	nodes, err := s.listNodes(id, 0)
	if err != nil {
		return WhiteboardDetail{}, err
	}
	edges, err := s.listEdges(id, 0)
	if err != nil {
		return WhiteboardDetail{}, err
	}
	return WhiteboardDetail{Whiteboard: b, Nodes: nodes, Edges: edges}, nil
}

// CreateWhiteboard creates a board, optionally seeded from a template.
func (s *Service) CreateWhiteboard(in WhiteboardInput) (WhiteboardDetail, error) {
	in, err := normalizeBoardInput(in)
	if err != nil {
		return WhiteboardDetail{}, err
	}
	var tpl templateDef
	seed := false
	if in.Template != "" && in.Template != "blank" {
		def, ok := templateByID(in.Template)
		if !ok {
			return WhiteboardDetail{}, errors.New("template not found")
		}
		tpl = def
		seed = true
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return WhiteboardDetail{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO whiteboards(title, description, background, accent, pinned, view_x, view_y, view_zoom, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, 0, 0, 1, ?, ?)`,
		in.Title, in.Description, in.Background, in.Accent, boolInt(in.Pinned), now, now,
	)
	if err != nil {
		return WhiteboardDetail{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return WhiteboardDetail{}, err
	}
	if seed {
		if err := s.seedTemplateTx(tx, id, tpl, 0, 0); err != nil {
			return WhiteboardDetail{}, err
		}
		if err := s.touchBoardTx(tx, id, now); err != nil {
			return WhiteboardDetail{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return WhiteboardDetail{}, err
	}
	return s.GetWhiteboard(id)
}

// UpdateWhiteboard updates board metadata.
func (s *Service) UpdateWhiteboard(in WhiteboardInput) (Whiteboard, error) {
	if in.ID <= 0 {
		return Whiteboard{}, errors.New("board is required")
	}
	if _, err := s.getBoard(in.ID); err != nil {
		return Whiteboard{}, err
	}
	in, err := normalizeBoardInput(in)
	if err != nil {
		return Whiteboard{}, err
	}
	if _, err := s.db.DB().Exec(
		`UPDATE whiteboards SET title = ?, description = ?, background = ?, accent = ?, pinned = ?, updated_at = ? WHERE id = ?`,
		in.Title, in.Description, in.Background, in.Accent, boolInt(in.Pinned), nowRFC(), in.ID,
	); err != nil {
		return Whiteboard{}, err
	}
	return s.getBoard(in.ID)
}

// DeleteWhiteboard removes a board with its nodes and edges.
func (s *Service) DeleteWhiteboard(id int64) error {
	if _, err := s.getBoard(id); err != nil {
		return err
	}
	_, err := s.db.DB().Exec(`DELETE FROM whiteboards WHERE id = ?`, id)
	return err
}

// SetWhiteboardPinned pins or unpins a board.
func (s *Service) SetWhiteboardPinned(id int64, pinned bool) (Whiteboard, error) {
	if _, err := s.getBoard(id); err != nil {
		return Whiteboard{}, err
	}
	if _, err := s.db.DB().Exec(`UPDATE whiteboards SET pinned = ?, updated_at = ? WHERE id = ?`, boolInt(pinned), nowRFC(), id); err != nil {
		return Whiteboard{}, err
	}
	return s.getBoard(id)
}

// UpdateWhiteboardView stores the last viewport without changing modified time.
func (s *Service) UpdateWhiteboardView(id int64, x, y, zoom float64) error {
	if id <= 0 {
		return errors.New("board is required")
	}
	if !finite(x) {
		x = 0
	}
	if !finite(y) {
		y = 0
	}
	if !finite(zoom) || zoom <= 0 {
		zoom = 1
	}
	x = clamp(x, -maxCoord, maxCoord)
	y = clamp(y, -maxCoord, maxCoord)
	zoom = clamp(zoom, minZoom, maxZoom)
	res, err := s.db.DB().Exec(`UPDATE whiteboards SET view_x = ?, view_y = ?, view_zoom = ? WHERE id = ?`, x, y, zoom, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("board not found")
	}
	return nil
}

// DuplicateWhiteboard copies a board, its nodes and its connectors.
func (s *Service) DuplicateWhiteboard(id int64) (WhiteboardDetail, error) {
	src, err := s.GetWhiteboard(id)
	if err != nil {
		return WhiteboardDetail{}, err
	}
	title := cleanLine(src.Title+" copy", maxTitleLen)
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return WhiteboardDetail{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO whiteboards(title, description, background, accent, pinned, view_x, view_y, view_zoom, created_at, updated_at)
		 VALUES(?, ?, ?, ?, 0, ?, ?, ?, ?, ?)`,
		title, src.Description, src.Background, src.Accent, src.ViewX, src.ViewY, src.ViewZoom, now, now,
	)
	if err != nil {
		return WhiteboardDetail{}, err
	}
	newID, err := res.LastInsertId()
	if err != nil {
		return WhiteboardDetail{}, err
	}
	idMap := make(map[int64]int64, len(src.Nodes))
	for _, n := range src.Nodes {
		newNodeID, err := s.insertNodeTx(tx, NodeInput{
			BoardID: newID, Kind: n.Kind, Shape: n.Shape, X: n.X, Y: n.Y, W: n.W, H: n.H,
			Color: n.Color, Title: n.Title, Body: n.Body, LinkedModule: n.LinkedModule, LinkedID: n.LinkedID,
			LinkedLabel: n.LinkedLabel, LinkedSubtitle: n.LinkedSubtitle, Z: n.Z,
		}, now, false)
		if err != nil {
			return WhiteboardDetail{}, err
		}
		idMap[n.ID] = newNodeID
	}
	for _, e := range src.Edges {
		from, okFrom := idMap[e.FromNodeID]
		to, okTo := idMap[e.ToNodeID]
		if !okFrom || !okTo {
			continue
		}
		if _, err := s.insertEdgeTx(tx, EdgeInput{
			BoardID: newID, FromNodeID: from, ToNodeID: to, Label: e.Label, Color: e.Color,
			Style: e.Style, ArrowStart: e.ArrowStart, ArrowEnd: e.ArrowEnd,
		}, now, false); err != nil {
			return WhiteboardDetail{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return WhiteboardDetail{}, err
	}
	return s.GetWhiteboard(newID)
}

// ListWhiteboardTemplates returns the built-in templates.
func (s *Service) ListWhiteboardTemplates() []TemplateInfo {
	out := make([]TemplateInfo, 0, len(templateDefs))
	for _, t := range templateDefs {
		info := t.Info
		info.NodeCount = len(t.Nodes)
		info.EdgeCount = len(t.Edges)
		out = append(out, info)
	}
	return out
}

// ApplyTemplate adds a template's nodes and connectors to an existing board.
func (s *Service) ApplyTemplate(boardID int64, templateID string, originX, originY float64) (WhiteboardDetail, error) {
	if _, err := s.getBoard(boardID); err != nil {
		return WhiteboardDetail{}, err
	}
	id := strings.ToLower(strings.TrimSpace(templateID))
	if id == "" || id == "blank" {
		return WhiteboardDetail{}, errors.New("choose a template with content")
	}
	def, ok := templateByID(id)
	if !ok {
		return WhiteboardDetail{}, errors.New("template not found")
	}
	if !finite(originX) {
		originX = 0
	}
	if !finite(originY) {
		originY = 0
	}
	originX = clamp(originX, -maxCoord, maxCoord)
	originY = clamp(originY, -maxCoord, maxCoord)
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return WhiteboardDetail{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.seedTemplateTx(tx, boardID, def, originX, originY); err != nil {
		return WhiteboardDetail{}, err
	}
	if err := s.touchBoardTx(tx, boardID, now); err != nil {
		return WhiteboardDetail{}, err
	}
	if err := tx.Commit(); err != nil {
		return WhiteboardDetail{}, err
	}
	return s.GetWhiteboard(boardID)
}

// --- Nodes ---

const nodeSelect = `SELECT id, board_id, kind, shape, x, y, w, h, color, title, body,
	linked_module, linked_id, linked_label, linked_subtitle, z, created_at, updated_at
	FROM whiteboard_nodes`

func scanNode(sc rowScanner) (Node, error) {
	var n Node
	err := sc.Scan(&n.ID, &n.BoardID, &n.Kind, &n.Shape, &n.X, &n.Y, &n.W, &n.H, &n.Color,
		&n.Title, &n.Body, &n.LinkedModule, &n.LinkedID, &n.LinkedLabel, &n.LinkedSubtitle,
		&n.Z, &n.CreatedAt, &n.UpdatedAt)
	return n, err
}

func (s *Service) decorateNode(n *Node) {
	if n.LinkedModule == "" || n.LinkedID <= 0 {
		return
	}
	if s.dir == nil {
		return
	}
	label, subtitle, ok := s.dir.DescribeLink(n.LinkedModule, n.LinkedID)
	if ok {
		if label != "" {
			n.LinkedLabel = label
		}
		n.LinkedSubtitle = subtitle
		n.LinkedMissing = false
		return
	}
	n.LinkedMissing = true
	if strings.TrimSpace(n.LinkedLabel) == "" {
		n.LinkedLabel = "Deleted record"
	}
}

func (s *Service) listNodes(boardID int64, limit int) ([]Node, error) {
	q := nodeSelect + ` WHERE board_id = ? ORDER BY z, id`
	args := []any{boardID}
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.DB().Query(q, args...)
	if err != nil {
		return nil, err
	}
	out := []Node{}
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	// Resolve linked record labels only after closing the cursor: the store
	// uses one connection, so directory lookups inside the loop would deadlock.
	for i := range out {
		s.decorateNode(&out[i])
	}
	return out, nil
}

func (s *Service) getNode(id int64) (Node, error) {
	if id <= 0 {
		return Node{}, errors.New("node not found")
	}
	n, err := scanNode(s.db.DB().QueryRow(nodeSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return Node{}, errors.New("node not found")
	}
	if err != nil {
		return Node{}, err
	}
	s.decorateNode(&n)
	return n, nil
}

func defaultNodeColor(kind string) string {
	switch kind {
	case "sticky":
		return "#fff3bf"
	case "text":
		return "#1f2937"
	case "shape":
		return "#dbeafe"
	case "frame":
		return "#e0e7ff"
	case "chart":
		return "#4f46e5"
	case "card", "embed":
		return "#ffffff"
	}
	return "#ffffff"
}

func defaultNodeSize(kind string) (float64, float64) {
	switch kind {
	case "sticky":
		return 220, 180
	case "text":
		return 280, 90
	case "shape":
		return 220, 140
	case "frame":
		return 720, 480
	case "chart":
		return 380, 264
	case "embed":
		return 420, 280
	case "card":
		return 300, 130
	}
	return 220, 160
}

func validEmbedURL(raw string) bool {
	u := strings.ToLower(strings.TrimSpace(raw))
	return u == "" || strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")
}

func normalizeNodeInput(in NodeInput) (NodeInput, error) {
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	if in.Kind == "" {
		in.Kind = "sticky"
	}
	if !validNodeKinds[in.Kind] {
		return in, errors.New("node kind must be sticky, text, shape, frame, card, chart or embed")
	}
	in.Shape = strings.ToLower(strings.TrimSpace(in.Shape))
	switch in.Kind {
	case "shape":
		if in.Shape == "" {
			in.Shape = "round"
		}
		if !validShapes[in.Shape] {
			return in, errors.New("shape is not supported")
		}
	case "chart":
		if in.Shape == "" {
			in.Shape = "bar"
		}
		if !validChartTypes[in.Shape] {
			return in, errors.New("chart type must be bar, hbar, line, area, pie, donut, progress or funnel")
		}
	case "embed":
		if in.Shape == "" {
			in.Shape = "image"
		}
		if !validEmbedTypes[in.Shape] {
			return in, errors.New("embed type must be image or iframe")
		}
	case "frame":
		in.Shape = "rect"
	default:
		in.Shape = ""
	}
	in.X = clamp(in.X, -maxCoord, maxCoord)
	in.Y = clamp(in.Y, -maxCoord, maxCoord)
	defW, defH := defaultNodeSize(in.Kind)
	minW, minH := 80.0, 60.0
	if in.Kind == "frame" {
		minW, minH = 240, 160
	}
	if !finite(in.W) || in.W <= 0 {
		in.W = defW
	}
	if !finite(in.H) || in.H <= 0 {
		in.H = defH
	}
	in.W = clamp(in.W, minW, maxNodeSize)
	in.H = clamp(in.H, minH, maxNodeSize)

	in.Color = strings.TrimSpace(in.Color)
	if in.Color == "" {
		in.Color = defaultNodeColor(in.Kind)
	}
	if !validHexColor(in.Color) {
		return in, errors.New("node color must be a hex color")
	}
	in.Title = cleanLine(in.Title, maxNodeTitleLen)
	in.Body = truncateRunes(strings.TrimSpace(in.Body), maxNodeBodyLen)
	if in.Kind == "embed" && !validEmbedURL(in.Body) {
		return in, errors.New("embed URL must start with http:// or https://")
	}

	in.LinkedModule = strings.ToLower(strings.TrimSpace(in.LinkedModule))
	in.LinkedLabel = cleanLine(in.LinkedLabel, maxLinkLabelLen)
	in.LinkedSubtitle = cleanLine(in.LinkedSubtitle, maxLinkLabelLen)
	if in.LinkedModule == "" {
		in.LinkedID = 0
		in.LinkedLabel = ""
		in.LinkedSubtitle = ""
	} else {
		if !validLinkModules[in.LinkedModule] {
			return in, errors.New("linked module is not supported")
		}
		if in.LinkedID < 0 {
			in.LinkedID = 0
		}
		if in.LinkedID == 0 {
			in.LinkedModule = ""
			in.LinkedLabel = ""
			in.LinkedSubtitle = ""
		}
	}
	in.Z = int(clamp(float64(in.Z), -10000, 10000))
	return in, nil
}

func (s *Service) insertNodeTx(tx *sql.Tx, in NodeInput, at string, withID bool) (int64, error) {
	n, err := normalizeNodeInput(in)
	if err != nil {
		return 0, err
	}
	if withID {
		if n.ID <= 0 {
			return 0, errors.New("node id is required")
		}
		_, err = tx.Exec(
			`INSERT INTO whiteboard_nodes(id, board_id, kind, shape, x, y, w, h, color, title, body,
			 linked_module, linked_id, linked_label, linked_subtitle, z, created_at, updated_at)
			 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			n.ID, n.BoardID, n.Kind, n.Shape, n.X, n.Y, n.W, n.H, n.Color, n.Title, n.Body,
			n.LinkedModule, n.LinkedID, n.LinkedLabel, n.LinkedSubtitle, n.Z, at, at,
		)
		return n.ID, err
	}
	res, err := tx.Exec(
		`INSERT INTO whiteboard_nodes(board_id, kind, shape, x, y, w, h, color, title, body,
		 linked_module, linked_id, linked_label, linked_subtitle, z, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.BoardID, n.Kind, n.Shape, n.X, n.Y, n.W, n.H, n.Color, n.Title, n.Body,
		n.LinkedModule, n.LinkedID, n.LinkedLabel, n.LinkedSubtitle, n.Z, at, at,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Service) nodeOnBoard(id, boardID int64) (bool, error) {
	if id <= 0 || boardID <= 0 {
		return false, nil
	}
	var one int
	err := s.db.DB().QueryRow(`SELECT 1 FROM whiteboard_nodes WHERE id = ? AND board_id = ?`, id, boardID).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// CreateNode adds a node to a board.
func (s *Service) CreateNode(in NodeInput) (Node, error) {
	ok, err := s.boardExists(in.BoardID)
	if err != nil {
		return Node{}, err
	}
	if !ok {
		return Node{}, errors.New("board not found")
	}
	n, err := normalizeNodeInput(in)
	if err != nil {
		return Node{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Node{}, err
	}
	defer func() { _ = tx.Rollback() }()
	id, err := s.insertNodeTx(tx, n, now, false)
	if err != nil {
		return Node{}, err
	}
	if err := s.touchBoardTx(tx, n.BoardID, now); err != nil {
		return Node{}, err
	}
	if err := tx.Commit(); err != nil {
		return Node{}, err
	}
	return s.getNode(id)
}

// UpdateNode updates a node's content, style, link and geometry.
func (s *Service) UpdateNode(in NodeInput) (Node, error) {
	cur, err := s.getNode(in.ID)
	if err != nil {
		return Node{}, err
	}
	in.BoardID = cur.BoardID
	if strings.TrimSpace(in.Kind) == "" {
		in.Kind = cur.Kind
	}
	if strings.TrimSpace(in.Shape) == "" && cur.Shape != "" {
		in.Shape = cur.Shape
	}
	if strings.TrimSpace(in.Color) == "" {
		in.Color = cur.Color
	}
	n, err := normalizeNodeInput(in)
	if err != nil {
		return Node{}, err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Node{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE whiteboard_nodes SET kind = ?, shape = ?, x = ?, y = ?, w = ?, h = ?, color = ?,
		 title = ?, body = ?, linked_module = ?, linked_id = ?, linked_label = ?, linked_subtitle = ?,
		 z = ?, updated_at = ? WHERE id = ? AND board_id = ?`,
		n.Kind, n.Shape, n.X, n.Y, n.W, n.H, n.Color, n.Title, n.Body,
		n.LinkedModule, n.LinkedID, n.LinkedLabel, n.LinkedSubtitle, n.Z, now, cur.ID, cur.BoardID,
	); err != nil {
		return Node{}, err
	}
	if err := s.touchBoardTx(tx, cur.BoardID, now); err != nil {
		return Node{}, err
	}
	if err := tx.Commit(); err != nil {
		return Node{}, err
	}
	return s.getNode(cur.ID)
}

// DeleteNode removes a node and its connectors.
func (s *Service) DeleteNode(id int64) error {
	cur, err := s.getNode(id)
	if err != nil {
		return err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM whiteboard_nodes WHERE id = ?`, id); err != nil {
		return err
	}
	if err := s.touchBoardTx(tx, cur.BoardID, now); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteNodes removes several nodes from one board in a single transaction.
func (s *Service) DeleteNodes(boardID int64, ids []int64) error {
	ok, err := s.boardExists(boardID)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("board not found")
	}
	if len(ids) == 0 {
		return nil
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, err := tx.Exec(`DELETE FROM whiteboard_nodes WHERE id = ? AND board_id = ?`, id, boardID); err != nil {
			return err
		}
	}
	if err := s.touchBoardTx(tx, boardID, now); err != nil {
		return err
	}
	return tx.Commit()
}

// MoveNodes moves or resizes several nodes in one transaction. W and H of zero
// keep the current size.
func (s *Service) MoveNodes(boardID int64, moves []NodeMove) error {
	ok, err := s.boardExists(boardID)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("board not found")
	}
	if len(moves) == 0 {
		return nil
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, m := range moves {
		if m.ID <= 0 {
			return errors.New("node id is required")
		}
		var curW, curH float64
		var kind string
		err := tx.QueryRow(`SELECT w, h, kind FROM whiteboard_nodes WHERE id = ? AND board_id = ?`, m.ID, boardID).Scan(&curW, &curH, &kind)
		if err == sql.ErrNoRows {
			return errors.New("node not found on board")
		}
		if err != nil {
			return err
		}
		w := curW
		h := curH
		minW, minH := 80.0, 60.0
		if kind == "frame" {
			minW, minH = 240, 160
		}
		if m.W > 0 && finite(m.W) {
			w = clamp(m.W, minW, maxNodeSize)
		}
		if m.H > 0 && finite(m.H) {
			h = clamp(m.H, minH, maxNodeSize)
		}
		x := clamp(m.X, -maxCoord, maxCoord)
		y := clamp(m.Y, -maxCoord, maxCoord)
		if _, err := tx.Exec(`UPDATE whiteboard_nodes SET x = ?, y = ?, w = ?, h = ?, updated_at = ? WHERE id = ? AND board_id = ?`,
			x, y, w, h, now, m.ID, boardID); err != nil {
			return err
		}
	}
	if err := s.touchBoardTx(tx, boardID, now); err != nil {
		return err
	}
	return tx.Commit()
}

// --- Edges ---

const edgeSelect = `SELECT id, board_id, from_node_id, to_node_id, label, color, style,
	arrow_start, arrow_end, created_at, updated_at FROM whiteboard_edges`

func scanEdge(sc rowScanner) (Edge, error) {
	var e Edge
	var start, end int
	err := sc.Scan(&e.ID, &e.BoardID, &e.FromNodeID, &e.ToNodeID, &e.Label, &e.Color, &e.Style,
		&start, &end, &e.CreatedAt, &e.UpdatedAt)
	e.ArrowStart = start != 0
	e.ArrowEnd = end != 0
	return e, err
}

func (s *Service) listEdges(boardID int64, limit int) ([]Edge, error) {
	q := edgeSelect + ` WHERE board_id = ? ORDER BY id`
	args := []any{boardID}
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.DB().Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Edge{}
	for rows.Next() {
		e, err := scanEdge(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Service) getEdge(id int64) (Edge, error) {
	if id <= 0 {
		return Edge{}, errors.New("connector not found")
	}
	e, err := scanEdge(s.db.DB().QueryRow(edgeSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return Edge{}, errors.New("connector not found")
	}
	return e, err
}

func normalizeEdgeInput(in EdgeInput) (EdgeInput, error) {
	if in.FromNodeID <= 0 || in.ToNodeID <= 0 {
		return in, errors.New("connector needs two nodes")
	}
	if in.FromNodeID == in.ToNodeID {
		return in, errors.New("connector cannot join a node to itself")
	}
	in.Label = cleanLine(in.Label, maxEdgeLabelLen)
	in.Color = strings.TrimSpace(in.Color)
	if in.Color == "" {
		in.Color = defaultEdgeColor
	}
	if !validHexColor(in.Color) {
		return in, errors.New("connector color must be a hex color")
	}
	in.Style = strings.ToLower(strings.TrimSpace(in.Style))
	if in.Style == "" {
		in.Style = "solid"
	}
	if !validEdgeStyles[in.Style] {
		return in, errors.New("connector style must be solid, dashed or dotted")
	}
	return in, nil
}

func (s *Service) insertEdgeTx(tx *sql.Tx, in EdgeInput, at string, withID bool) (int64, error) {
	e, err := normalizeEdgeInput(in)
	if err != nil {
		return 0, err
	}
	if withID {
		if e.ID <= 0 {
			return 0, errors.New("connector id is required")
		}
		_, err = tx.Exec(
			`INSERT INTO whiteboard_edges(id, board_id, from_node_id, to_node_id, label, color, style, arrow_start, arrow_end, created_at, updated_at)
			 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			e.ID, e.BoardID, e.FromNodeID, e.ToNodeID, e.Label, e.Color, e.Style, boolInt(e.ArrowStart), boolInt(e.ArrowEnd), at, at,
		)
		return e.ID, err
	}
	res, err := tx.Exec(
		`INSERT INTO whiteboard_edges(board_id, from_node_id, to_node_id, label, color, style, arrow_start, arrow_end, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.BoardID, e.FromNodeID, e.ToNodeID, e.Label, e.Color, e.Style, boolInt(e.ArrowStart), boolInt(e.ArrowEnd), at, at,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// CreateEdge adds a connector between two nodes on the same board.
func (s *Service) CreateEdge(in EdgeInput) (Edge, error) {
	ok, err := s.boardExists(in.BoardID)
	if err != nil {
		return Edge{}, err
	}
	if !ok {
		return Edge{}, errors.New("board not found")
	}
	e, err := normalizeEdgeInput(in)
	if err != nil {
		return Edge{}, err
	}
	fromOK, err := s.nodeOnBoard(e.FromNodeID, e.BoardID)
	if err != nil {
		return Edge{}, err
	}
	toOK, err := s.nodeOnBoard(e.ToNodeID, e.BoardID)
	if err != nil {
		return Edge{}, err
	}
	if !fromOK || !toOK {
		return Edge{}, errors.New("connector nodes must belong to this board")
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Edge{}, err
	}
	defer func() { _ = tx.Rollback() }()
	id, err := s.insertEdgeTx(tx, e, now, false)
	if err != nil {
		return Edge{}, err
	}
	if err := s.touchBoardTx(tx, e.BoardID, now); err != nil {
		return Edge{}, err
	}
	if err := tx.Commit(); err != nil {
		return Edge{}, err
	}
	return s.getEdge(id)
}

// UpdateEdge updates a connector's style, label and endpoints.
func (s *Service) UpdateEdge(in EdgeInput) (Edge, error) {
	cur, err := s.getEdge(in.ID)
	if err != nil {
		return Edge{}, err
	}
	in.BoardID = cur.BoardID
	if in.FromNodeID <= 0 {
		in.FromNodeID = cur.FromNodeID
	}
	if in.ToNodeID <= 0 {
		in.ToNodeID = cur.ToNodeID
	}
	if strings.TrimSpace(in.Color) == "" {
		in.Color = cur.Color
	}
	if strings.TrimSpace(in.Style) == "" {
		in.Style = cur.Style
	}
	e, err := normalizeEdgeInput(in)
	if err != nil {
		return Edge{}, err
	}
	fromOK, err := s.nodeOnBoard(e.FromNodeID, e.BoardID)
	if err != nil {
		return Edge{}, err
	}
	toOK, err := s.nodeOnBoard(e.ToNodeID, e.BoardID)
	if err != nil {
		return Edge{}, err
	}
	if !fromOK || !toOK {
		return Edge{}, errors.New("connector nodes must belong to this board")
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return Edge{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE whiteboard_edges SET from_node_id = ?, to_node_id = ?, label = ?, color = ?, style = ?,
		 arrow_start = ?, arrow_end = ?, updated_at = ? WHERE id = ? AND board_id = ?`,
		e.FromNodeID, e.ToNodeID, e.Label, e.Color, e.Style, boolInt(e.ArrowStart), boolInt(e.ArrowEnd), now, cur.ID, cur.BoardID,
	); err != nil {
		return Edge{}, err
	}
	if err := s.touchBoardTx(tx, cur.BoardID, now); err != nil {
		return Edge{}, err
	}
	if err := tx.Commit(); err != nil {
		return Edge{}, err
	}
	return s.getEdge(cur.ID)
}

// DeleteEdge removes a connector.
func (s *Service) DeleteEdge(id int64) error {
	cur, err := s.getEdge(id)
	if err != nil {
		return err
	}
	now := nowRFC()
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM whiteboard_edges WHERE id = ?`, id); err != nil {
		return err
	}
	if err := s.touchBoardTx(tx, cur.BoardID, now); err != nil {
		return err
	}
	return tx.Commit()
}

// RestoreWhiteboard replaces a board's content with a snapshot. Existing ids
// are preserved so undo/redo keeps selection and connector references stable.
func (s *Service) RestoreWhiteboard(boardID int64, nodes []Node, edges []Edge) (WhiteboardDetail, error) {
	ok, err := s.boardExists(boardID)
	if err != nil {
		return WhiteboardDetail{}, err
	}
	if !ok {
		return WhiteboardDetail{}, errors.New("board not found")
	}
	now := nowRFC()
	prepared := make([]Node, 0, len(nodes))
	seenNodes := map[int64]bool{}
	for _, n := range nodes {
		if n.ID <= 0 {
			return WhiteboardDetail{}, errors.New("node id is required")
		}
		if seenNodes[n.ID] {
			return WhiteboardDetail{}, fmt.Errorf("duplicate node id %d", n.ID)
		}
		seenNodes[n.ID] = true
		in, err := normalizeNodeInput(NodeInput{
			ID: n.ID, BoardID: boardID, Kind: n.Kind, Shape: n.Shape, X: n.X, Y: n.Y, W: n.W, H: n.H,
			Color: n.Color, Title: n.Title, Body: n.Body, LinkedModule: n.LinkedModule, LinkedID: n.LinkedID,
			LinkedLabel: n.LinkedLabel, LinkedSubtitle: n.LinkedSubtitle, Z: n.Z,
		})
		if err != nil {
			return WhiteboardDetail{}, err
		}
		n = Node{
			ID: n.ID, BoardID: boardID, Kind: in.Kind, Shape: in.Shape, X: in.X, Y: in.Y, W: in.W, H: in.H,
			Color: in.Color, Title: in.Title, Body: in.Body, LinkedModule: in.LinkedModule, LinkedID: in.LinkedID,
			LinkedLabel: in.LinkedLabel, LinkedSubtitle: in.LinkedSubtitle, Z: in.Z,
		}
		prepared = append(prepared, n)
	}
	preparedEdges := make([]Edge, 0, len(edges))
	seenEdges := map[int64]bool{}
	for _, e := range edges {
		if e.ID <= 0 {
			return WhiteboardDetail{}, errors.New("connector id is required")
		}
		if seenEdges[e.ID] {
			return WhiteboardDetail{}, fmt.Errorf("duplicate connector id %d", e.ID)
		}
		seenEdges[e.ID] = true
		if !seenNodes[e.FromNodeID] || !seenNodes[e.ToNodeID] {
			return WhiteboardDetail{}, errors.New("connector references a missing node")
		}
		in, err := normalizeEdgeInput(EdgeInput{
			ID: e.ID, BoardID: boardID, FromNodeID: e.FromNodeID, ToNodeID: e.ToNodeID,
			Label: e.Label, Color: e.Color, Style: e.Style, ArrowStart: e.ArrowStart, ArrowEnd: e.ArrowEnd,
		})
		if err != nil {
			return WhiteboardDetail{}, err
		}
		e = Edge{
			ID: e.ID, BoardID: boardID, FromNodeID: in.FromNodeID, ToNodeID: in.ToNodeID, Label: in.Label,
			Color: in.Color, Style: in.Style, ArrowStart: in.ArrowStart, ArrowEnd: in.ArrowEnd,
		}
		preparedEdges = append(preparedEdges, e)
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return WhiteboardDetail{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM whiteboard_edges WHERE board_id = ?`, boardID); err != nil {
		return WhiteboardDetail{}, err
	}
	if _, err := tx.Exec(`DELETE FROM whiteboard_nodes WHERE board_id = ?`, boardID); err != nil {
		return WhiteboardDetail{}, err
	}
	for _, n := range prepared {
		if _, err := s.insertNodeTx(tx, NodeInput{
			ID: n.ID, BoardID: boardID, Kind: n.Kind, Shape: n.Shape, X: n.X, Y: n.Y, W: n.W, H: n.H,
			Color: n.Color, Title: n.Title, Body: n.Body, LinkedModule: n.LinkedModule, LinkedID: n.LinkedID,
			LinkedLabel: n.LinkedLabel, LinkedSubtitle: n.LinkedSubtitle, Z: n.Z,
		}, now, true); err != nil {
			return WhiteboardDetail{}, err
		}
	}
	for _, e := range preparedEdges {
		if _, err := s.insertEdgeTx(tx, EdgeInput{
			ID: e.ID, BoardID: boardID, FromNodeID: e.FromNodeID, ToNodeID: e.ToNodeID, Label: e.Label,
			Color: e.Color, Style: e.Style, ArrowStart: e.ArrowStart, ArrowEnd: e.ArrowEnd,
		}, now, true); err != nil {
			return WhiteboardDetail{}, err
		}
	}
	if err := s.touchBoardTx(tx, boardID, now); err != nil {
		return WhiteboardDetail{}, err
	}
	if err := tx.Commit(); err != nil {
		return WhiteboardDetail{}, err
	}
	return s.GetWhiteboard(boardID)
}

// --- Template seeding ---

func (s *Service) seedTemplateTx(tx *sql.Tx, boardID int64, def templateDef, ox, oy float64) error {
	now := nowRFC()
	idMap := make(map[int64]int64, len(def.Nodes))
	for _, n := range def.Nodes {
		id, err := s.insertNodeTx(tx, NodeInput{
			BoardID: boardID, Kind: n.Kind, Shape: n.Shape, X: n.X + ox, Y: n.Y + oy, W: n.W, H: n.H,
			Color: n.Color, Title: n.Title, Body: n.Body, Z: n.Z,
		}, now, false)
		if err != nil {
			return err
		}
		idMap[n.TempID] = id
	}
	for _, e := range def.Edges {
		from, okFrom := idMap[e.From]
		to, okTo := idMap[e.To]
		if !okFrom || !okTo || from == to {
			continue
		}
		if _, err := s.insertEdgeTx(tx, EdgeInput{
			BoardID: boardID, FromNodeID: from, ToNodeID: to, Label: e.Label, Color: e.Color,
			Style: e.Style, ArrowStart: e.ArrowStart, ArrowEnd: e.ArrowEnd,
		}, now, false); err != nil {
			return err
		}
	}
	return nil
}
