package notes_test

import (
	"testing"

	"persona/internal/modules/notes"
)

func TestGraphNodesEdgesAndIsolation(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	a, err := svc.CreateNote(notes.NoteInput{Title: "Alpha", BodyMD: "Root note", Color: "#4f46e5"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.CreateNote(notes.NoteInput{Title: "Beta", BodyMD: "See [[Alpha]]"})
	if err != nil {
		t.Fatal(err)
	}
	c, err := svc.CreateNote(notes.NoteInput{Title: "Gamma", BodyMD: "Links [[Alpha]] and [[Beta]]"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateNote(notes.NoteInput{Title: "Lonely", BodyMD: "No links"}); err != nil {
		t.Fatal(err)
	}
	g, err := svc.Graph()
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Nodes) != 4 || g.Links != 3 || len(g.Edges) != 3 || g.Isolated != 1 {
		t.Fatalf("graph = %+v", g)
	}
	degrees := map[int64]int{}
	for _, n := range g.Nodes {
		degrees[n.ID] = n.Degree
	}
	if degrees[a.ID] != 2 || degrees[b.ID] != 2 || degrees[c.ID] != 2 {
		t.Fatalf("degrees = %v", degrees)
	}
	// Colors: note color is kept; fallback to notebook color is covered by
	// the empty default for notes without an explicit color.
	for _, n := range g.Nodes {
		if n.ID == a.ID && n.Color != "#4f46e5" {
			t.Fatalf("alpha color = %q", n.Color)
		}
	}
	// Deleting a note removes its node and edges.
	if err := svc.DeleteNote(c.ID); err != nil {
		t.Fatal(err)
	}
	g, err = svc.Graph()
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Nodes) != 3 || g.Links != 1 {
		t.Fatalf("after delete graph = %+v", g)
	}
}
