package whiteboards_test

import (
	"path/filepath"
	"testing"

	"persona/internal/modules"
	"persona/internal/modules/whiteboards"
	"persona/internal/store"
)

type fakeDirectory struct{}

func (fakeDirectory) DescribeLink(module string, id int64) (string, string, bool) {
	if module == "skills" && id == 7 {
		return "Go Engineering", "Skill · Programming", true
	}
	if module == "business_client" && id == 3 {
		return "Acme Studio", "Client · Design", true
	}
	return "", "", false
}

type env struct {
	svc *whiteboards.Service
	st  *store.Store
}

func newEnv(t *testing.T) env {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	svc := whiteboards.NewService(st)
	svc.SetLinkDirectory(fakeDirectory{})
	reg := modules.NewRegistry(whiteboards.NewModule(svc))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	return env{svc: svc, st: st}
}

type queryingDirectory struct {
	st *store.Store
}

func (d queryingDirectory) DescribeLink(module string, id int64) (string, string, bool) {
	// Touch the store like the real app directory does; the single SQLite
	// connection must already be released when this runs.
	var one int
	_ = d.st.DB().QueryRow(`SELECT 1`).Scan(&one)
	if module == "skills" && id == 7 {
		return "Go Engineering", "Skill", true
	}
	return "", "", false
}

func TestLinkedNodeListDoesNotDeadlock(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	svc.SetLinkDirectory(queryingDirectory{st: e.st})
	board, err := svc.CreateWhiteboard(whiteboards.WhiteboardInput{Title: "Linked"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateNode(whiteboards.NodeInput{
		BoardID: board.ID, Kind: "card", LinkedModule: "skills", LinkedID: 7, LinkedLabel: "Old",
	}); err != nil {
		t.Fatal(err)
	}
	detail, err := svc.GetWhiteboard(board.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Nodes) != 1 || detail.Nodes[0].LinkedLabel != "Go Engineering" {
		t.Fatalf("linked node not decorated: %+v", detail.Nodes)
	}
}

func TestBoardCRUDAndTemplates(t *testing.T) {
	e := newEnv(t)
	svc := e.svc

	if _, err := svc.CreateWhiteboard(whiteboards.WhiteboardInput{Title: "  ", Background: "weird"}); err == nil {
		t.Fatal("expected invalid background to fail")
	}
	if _, err := svc.CreateWhiteboard(whiteboards.WhiteboardInput{Title: "Bad", Template: "nope"}); err == nil {
		t.Fatal("expected unknown template to fail")
	}
	blank, err := svc.CreateWhiteboard(whiteboards.WhiteboardInput{Title: "  Launch plan  ", Background: "grid", Accent: "#157f52"})
	if err != nil {
		t.Fatal(err)
	}
	if blank.Title != "Launch plan" || blank.Background != "grid" || blank.NodeCount != 0 {
		t.Fatalf("unexpected board: %+v", blank.Whiteboard)
	}

	withTpl, err := svc.CreateWhiteboard(whiteboards.WhiteboardInput{Title: "Roadmap", Template: "project-roadmap"})
	if err != nil {
		t.Fatal(err)
	}
	if withTpl.NodeCount < 5 || withTpl.EdgeCount == 0 {
		t.Fatalf("template was not seeded: nodes=%d edges=%d", withTpl.NodeCount, withTpl.EdgeCount)
	}

	templates := svc.ListWhiteboardTemplates()
	if len(templates) < 8 {
		t.Fatalf("want at least 8 templates, got %d", len(templates))
	}
	foundRoadmap := false
	for _, tpl := range templates {
		if tpl.ID == "project-roadmap" && tpl.NodeCount > 0 && tpl.EdgeCount > 0 {
			foundRoadmap = true
		}
	}
	if !foundRoadmap {
		t.Fatal("project-roadmap template info missing counts")
	}

	if _, err := svc.SetWhiteboardPinned(blank.ID, true); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListWhiteboards(whiteboards.WhiteboardFilter{PinnedOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != blank.ID {
		t.Fatalf("pinned filter failed: %+v", list)
	}
	if len(list[0].PreviewNodes) != 0 || len(list[0].PreviewEdges) != 0 {
		t.Fatal("blank board preview should be empty")
	}

	search, err := svc.ListWhiteboards(whiteboards.WhiteboardFilter{Search: "road"})
	if err != nil {
		t.Fatal(err)
	}
	if len(search) != 1 || search[0].ID != withTpl.ID || len(search[0].PreviewNodes) == 0 {
		t.Fatalf("search/preview failed: %+v", search)
	}

	dup, err := svc.DuplicateWhiteboard(withTpl.ID)
	if err != nil {
		t.Fatal(err)
	}
	if dup.ID == withTpl.ID || dup.Title != "Roadmap copy" || dup.NodeCount != withTpl.NodeCount || dup.EdgeCount != withTpl.EdgeCount {
		t.Fatalf("duplicate failed: %+v", dup.Whiteboard)
	}
	for _, edge := range dup.Edges {
		if edge.FromNodeID == edge.ToNodeID {
			t.Fatal("duplicate copied a self edge")
		}
	}

	updated, err := svc.UpdateWhiteboard(whiteboards.WhiteboardInput{
		ID: blank.ID, Title: "Launch v2", Description: "Q1", Background: "plain", Accent: "#4f46e5", Pinned: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "Launch v2" || !updated.Pinned || updated.Background != "plain" {
		t.Fatalf("update failed: %+v", updated)
	}

	if err := svc.UpdateWhiteboardView(blank.ID, -120.5, 44, 1.4); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetWhiteboard(blank.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ViewX != -120.5 || got.ViewY != 44 || got.ViewZoom != 1.4 {
		t.Fatalf("viewport not saved: %+v", got.Whiteboard)
	}

	if err := svc.DeleteWhiteboard(dup.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetWhiteboard(dup.ID); err == nil {
		t.Fatal("expected deleted board to be gone")
	}
}

func TestNodesEdgesLinksAndRestore(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	board, err := svc.CreateWhiteboard(whiteboards.WhiteboardInput{Title: "Plan"})
	if err != nil {
		t.Fatal(err)
	}

	a, err := svc.CreateNode(whiteboards.NodeInput{
		BoardID: board.ID, Kind: "sticky", X: 10, Y: 20, Title: "Idea", Body: "Ship it", Color: "#fff3bf",
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.W != 220 || a.H != 180 || a.Z != 0 {
		t.Fatalf("defaults not applied: %+v", a)
	}

	b, err := svc.CreateNode(whiteboards.NodeInput{
		BoardID: board.ID, Kind: "card", X: 360, Y: 20, W: 280, H: 130,
		LinkedModule: "skills", LinkedID: 7, LinkedLabel: "Old", LinkedSubtitle: "Old",
	})
	if err != nil {
		t.Fatal(err)
	}
	if b.LinkedLabel != "Go Engineering" || b.LinkedSubtitle != "Skill · Programming" || b.LinkedMissing {
		t.Fatalf("link directory was not applied: %+v", b)
	}

	missing, err := svc.CreateNode(whiteboards.NodeInput{
		BoardID: board.ID, Kind: "card", X: 700, Y: 20, LinkedModule: "business_client", LinkedID: 999, LinkedLabel: "Gone",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !missing.LinkedMissing || missing.LinkedLabel != "Gone" {
		t.Fatalf("missing link should be flagged: %+v", missing)
	}

	if _, err := svc.CreateNode(whiteboards.NodeInput{BoardID: board.ID, Kind: "shape", Shape: "star", Title: "Bad"}); err == nil {
		t.Fatal("expected invalid shape to fail")
	}
	if _, err := svc.CreateNode(whiteboards.NodeInput{BoardID: board.ID, Kind: "nope"}); err == nil {
		t.Fatal("expected invalid kind to fail")
	}
	if _, err := svc.CreateNode(whiteboards.NodeInput{BoardID: 99999, Kind: "sticky"}); err == nil {
		t.Fatal("expected missing board to fail")
	}

	edge, err := svc.CreateEdge(whiteboards.EdgeInput{
		BoardID: board.ID, FromNodeID: a.ID, ToNodeID: b.ID, Label: "next", Style: "dashed", ArrowEnd: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if edge.ArrowStart || !edge.ArrowEnd || edge.Color != "#64748b" {
		t.Fatalf("unexpected edge defaults: %+v", edge)
	}
	if _, err := svc.CreateEdge(whiteboards.EdgeInput{BoardID: board.ID, FromNodeID: a.ID, ToNodeID: a.ID}); err == nil {
		t.Fatal("expected self connector to fail")
	}
	if _, err := svc.CreateEdge(whiteboards.EdgeInput{BoardID: board.ID, FromNodeID: a.ID, ToNodeID: 99999}); err == nil {
		t.Fatal("expected missing target connector to fail")
	}

	edge, err = svc.UpdateEdge(whiteboards.EdgeInput{
		ID: edge.ID, Label: "then", Color: "#2563eb", Style: "dotted", ArrowStart: true, ArrowEnd: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if edge.Label != "then" || edge.Style != "dotted" || !edge.ArrowStart || edge.Color != "#2563eb" {
		t.Fatalf("edge update failed: %+v", edge)
	}

	if err := svc.MoveNodes(board.ID, []whiteboards.NodeMove{
		{ID: a.ID, X: 140, Y: 160, W: 260, H: 200},
		{ID: b.ID, X: 520, Y: 160},
	}); err != nil {
		t.Fatal(err)
	}
	detail, err := svc.GetWhiteboard(board.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Nodes) != 3 || detail.Nodes[0].X != 140 || detail.Nodes[0].W != 260 || detail.Nodes[1].X != 520 || detail.Nodes[1].W != 280 {
		t.Fatalf("move batch failed: %+v", detail.Nodes)
	}

	snapshotNodes := append([]whiteboards.Node(nil), detail.Nodes...)
	snapshotEdges := append([]whiteboards.Edge(nil), detail.Edges...)

	// Re-color node A then delete node B; deleting B must cascade its edge.
	if _, err := svc.UpdateNode(whiteboards.NodeInput{ID: a.ID, Kind: "sticky", X: 140, Y: 160, W: 260, H: 200, Color: "#ffd6e7", Title: "Updated", Body: "Body"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteNode(b.ID); err != nil {
		t.Fatal(err)
	}
	afterDelete, err := svc.GetWhiteboard(board.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterDelete.Nodes) != 2 || len(afterDelete.Edges) != 0 {
		t.Fatalf("cascade delete failed: nodes=%d edges=%d", len(afterDelete.Nodes), len(afterDelete.Edges))
	}

	restored, err := svc.RestoreWhiteboard(board.ID, snapshotNodes, snapshotEdges)
	if err != nil {
		t.Fatal(err)
	}
	if len(restored.Nodes) != 3 || len(restored.Edges) != 1 || restored.Edges[0].FromNodeID != a.ID || restored.Edges[0].ToNodeID != b.ID {
		t.Fatalf("restore failed: %+v", restored)
	}
	if restored.Nodes[0].ID != a.ID || restored.Nodes[0].Color != "#fff3bf" {
		t.Fatalf("restore did not preserve snapshot content: %+v", restored.Nodes[0])
	}

	if err := svc.DeleteNodes(board.ID, []int64{a.ID, b.ID}); err != nil {
		t.Fatal(err)
	}
	final, err := svc.GetWhiteboard(board.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(final.Nodes) != 1 || len(final.Edges) != 0 {
		t.Fatalf("batch delete failed: nodes=%d edges=%d", len(final.Nodes), len(final.Edges))
	}

	if _, err := svc.CreateNode(whiteboards.NodeInput{BoardID: board.ID, Kind: "shape", Title: "Fresh"}); err != nil {
		t.Fatal(err)
	}
	inserted, err := svc.CreateNode(whiteboards.NodeInput{BoardID: board.ID, Kind: "text", Title: "High id"})
	if err != nil {
		t.Fatal(err)
	}
	if inserted.ID <= a.ID {
		t.Fatalf("auto increment should continue after restore, got id %d", inserted.ID)
	}
}

func TestApplyTemplateAndValidation(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	board, err := svc.CreateWhiteboard(whiteboards.WhiteboardInput{Title: "Strategy"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyTemplate(board.ID, "blank", 0, 0); err == nil {
		t.Fatal("blank template should not be inserted")
	}
	if _, err := svc.ApplyTemplate(board.ID, "missing", 0, 0); err == nil {
		t.Fatal("unknown template should fail")
	}
	detail, err := svc.ApplyTemplate(board.ID, "swot", 1000, 500)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Nodes) == 0 {
		t.Fatal("template should add nodes")
	}
	minX, minY := detail.Nodes[0].X, detail.Nodes[0].Y
	for _, n := range detail.Nodes {
		if n.X < minX {
			minX = n.X
		}
		if n.Y < minY {
			minY = n.Y
		}
	}
	if minX < 1000 || minY < 500 {
		t.Fatalf("template origin not applied: min=(%v,%v)", minX, minY)
	}

	if _, err := svc.CreateEdge(whiteboards.EdgeInput{BoardID: board.ID, FromNodeID: detail.Nodes[0].ID, ToNodeID: detail.Nodes[0].ID}); err == nil {
		t.Fatal("self edge expected to fail")
	}
	if err := svc.UpdateWhiteboardView(board.ID, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetWhiteboard(board.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ViewZoom != 1 {
		t.Fatalf("zero zoom should reset to 1, got %v", got.ViewZoom)
	}
	if _, err := svc.RestoreWhiteboard(board.ID, []whiteboards.Node{{ID: 1, BoardID: board.ID, Kind: "sticky"}}, []whiteboards.Edge{{ID: 1, BoardID: board.ID, FromNodeID: 1, ToNodeID: 2}}); err == nil {
		t.Fatal("restore with dangling edge expected to fail")
	}
}

func TestRichShapesChartsAndEmbeds(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	board, err := svc.CreateWhiteboard(whiteboards.WhiteboardInput{Title: "Power board", Template: "kpi-dashboard"})
	if err != nil {
		t.Fatal(err)
	}
	if board.NodeCount == 0 {
		t.Fatal("kpi-dashboard template should seed nodes")
	}
	flow, err := svc.CreateWhiteboard(whiteboards.WhiteboardInput{Title: "Flow", Template: "flowchart"})
	if err != nil {
		t.Fatal(err)
	}
	if flow.NodeCount == 0 || flow.EdgeCount == 0 {
		t.Fatalf("flowchart template should seed nodes and edges: nodes=%d edges=%d", flow.NodeCount, flow.EdgeCount)
	}
	flowDetail, err := svc.GetWhiteboard(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	branchColors := map[string]string{}
	for _, edge := range flowDetail.Edges {
		if edge.Label == "YES" || edge.Label == "NO" {
			branchColors[edge.Label] = edge.Color
		}
	}
	if branchColors["YES"] != "#157f52" || branchColors["NO"] != "#b83a6b" {
		t.Fatalf("flowchart branches should be color-coded: %+v", branchColors)
	}
	tree, err := svc.CreateWhiteboard(whiteboards.WhiteboardInput{Title: "Project tree", Template: "project-tree"})
	if err != nil {
		t.Fatal(err)
	}
	treeDetail, err := svc.GetWhiteboard(tree.ID)
	if err != nil {
		t.Fatal(err)
	}
	if treeDetail.NodeCount < 12 || treeDetail.EdgeCount < 10 {
		t.Fatalf("project-tree template should seed nested branches: nodes=%d edges=%d", treeDetail.NodeCount, treeDetail.EdgeCount)
	}
	foundTemplates := map[string]bool{}
	for _, tpl := range svc.ListWhiteboardTemplates() {
		foundTemplates[tpl.ID] = true
	}
	if !foundTemplates["project-tree"] || !foundTemplates["flowchart"] || !foundTemplates["kpi-dashboard"] {
		t.Fatalf("flow templates missing: %+v", foundTemplates)
	}

	arrow, err := svc.CreateNode(whiteboards.NodeInput{
		BoardID: board.ID, Kind: "shape", Shape: "arrow_right", X: 10, Y: 10, Title: "Next",
	})
	if err != nil {
		t.Fatal(err)
	}
	if arrow.Shape != "arrow_right" {
		t.Fatalf("arrow shape not preserved: %+v", arrow)
	}
	cyl, err := svc.CreateNode(whiteboards.NodeInput{
		BoardID: board.ID, Kind: "shape", Shape: "cylinder", X: 40, Y: 40, Color: "#d1fae5",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cyl.Shape != "cylinder" {
		t.Fatalf("cylinder shape not preserved: %+v", cyl)
	}

	chart, err := svc.CreateNode(whiteboards.NodeInput{
		BoardID: board.ID, Kind: "chart", Shape: "pie", X: 100, Y: 100,
		Title: "Mix", Body: "Core | 45\nGrowth | 30\nOther | 25",
	})
	if err != nil {
		t.Fatal(err)
	}
	if chart.Shape != "pie" || chart.Color != "#4f46e5" || chart.W != 380 || chart.H != 264 {
		t.Fatalf("chart defaults not applied: %+v", chart)
	}
	if _, err := svc.CreateNode(whiteboards.NodeInput{BoardID: board.ID, Kind: "chart", Shape: "radar"}); err == nil {
		t.Fatal("expected unsupported chart type to fail")
	}
	if _, err := svc.UpdateNode(whiteboards.NodeInput{
		ID: chart.ID, Kind: "chart", Shape: "donut", Body: "A | 70\nB | 30", Color: "#0f7a7a",
	}); err != nil {
		t.Fatal(err)
	}
	updatedChart, err := svc.GetWhiteboard(board.ID)
	if err != nil {
		t.Fatal(err)
	}
	foundChart := false
	for _, n := range updatedChart.Nodes {
		if n.ID == chart.ID && n.Shape == "donut" && n.Color == "#0f7a7a" {
			foundChart = true
		}
	}
	if !foundChart {
		t.Fatal("chart update was not persisted")
	}

	img, err := svc.CreateNode(whiteboards.NodeInput{
		BoardID: board.ID, Kind: "embed", Shape: "image", Body: "https://example.com/photo.png", Title: "Photo",
	})
	if err != nil {
		t.Fatal(err)
	}
	if img.Shape != "image" || img.Body != "https://example.com/photo.png" {
		t.Fatalf("image embed not persisted: %+v", img)
	}
	iframe, err := svc.CreateNode(whiteboards.NodeInput{
		BoardID: board.ID, Kind: "embed", Shape: "iframe", Body: "https://example.com/", Title: "Site",
	})
	if err != nil {
		t.Fatal(err)
	}
	if iframe.Shape != "iframe" {
		t.Fatalf("iframe embed not persisted: %+v", iframe)
	}
	if _, err := svc.CreateNode(whiteboards.NodeInput{BoardID: board.ID, Kind: "embed", Shape: "iframe", Body: "javascript:alert(1)"}); err == nil {
		t.Fatal("expected unsafe embed URL to fail")
	}
	if _, err := svc.UpdateNode(whiteboards.NodeInput{ID: img.ID, Kind: "embed", Shape: "image", Body: "data:text/html,bad", Title: "Photo"}); err == nil {
		t.Fatal("expected unsafe embed update to fail")
	}
	if _, err := svc.CreateNode(whiteboards.NodeInput{BoardID: board.ID, Kind: "embed", Shape: "video", Body: "https://example.com/"}); err == nil {
		t.Fatal("expected unsupported embed type to fail")
	}

	snapshot, err := svc.GetWhiteboard(board.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateNode(whiteboards.NodeInput{ID: arrow.ID, Kind: "shape", Shape: "rect", Title: "Changed"}); err != nil {
		t.Fatal(err)
	}
	restored, err := svc.RestoreWhiteboard(board.ID, snapshot.Nodes, snapshot.Edges)
	if err != nil {
		t.Fatal(err)
	}
	restoredArrow, found := whiteboards.Node{}, false
	for _, n := range restored.Nodes {
		if n.ID == arrow.ID {
			restoredArrow = n
			found = true
		}
	}
	if !found || restoredArrow.Shape != "arrow_right" || restoredArrow.Title != "Next" {
		t.Fatalf("restore did not preserve rich shape: %+v", restoredArrow)
	}
}
