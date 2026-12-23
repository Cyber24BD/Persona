package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"persona/internal/secrets"
	"persona/internal/store"
)

func newMemoryService(t *testing.T) *Service {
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
	if err := st.ApplyModuleMigrations("ai", migrations); err != nil {
		t.Fatal(err)
	}
	return NewService(st, secrets.NewFallback(filepath.Join(dir, "secrets.fallback")))
}

func TestMemoryCRUDAndPrompt(t *testing.T) {
	svc := newMemoryService(t)
	if _, err := svc.SaveMemory(MemoryInput{Content: "  "}); err == nil {
		t.Fatal("expected empty memory error")
	}
	m1, err := svc.SaveMemory(MemoryInput{Content: "Prefers concise answers", Pinned: false})
	if err != nil {
		t.Fatal(err)
	}
	m2, err := svc.SaveMemory(MemoryInput{Content: "Works in Berlin timezone", Pinned: true})
	if err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListMemories()
	if err != nil || len(list) != 2 || !list[0].Pinned {
		t.Fatalf("memories = %+v, err=%v", list, err)
	}
	updated, err := svc.SaveMemory(MemoryInput{ID: m1.ID, Content: "Prefers short answers", Pinned: true})
	if err != nil || updated.Content != "Prefers short answers" || !updated.Pinned {
		t.Fatalf("updated = %+v, err=%v", updated, err)
	}
	if _, err := svc.SaveMemory(MemoryInput{ID: 99999, Content: "x"}); err == nil {
		t.Fatal("expected missing memory error")
	}
	prompt := svc.memoryPrompt()
	if !strings.Contains(prompt, "Prefers short answers") || !strings.Contains(prompt, "Berlin") {
		t.Fatalf("prompt missing memories:\n%s", prompt)
	}
	if err := svc.DeleteMemory(m2.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetMemory(m2.ID); err == nil {
		t.Fatal("memory should be deleted")
	}
}

type stubNoteSource struct {
	docs []NoteDoc
}

func (s *stubNoteSource) ListActiveNotes() ([]NoteDoc, error) { return s.docs, nil }
func (s *stubNoteSource) GetNoteBrief(id int64) (NoteDoc, bool) {
	for _, d := range s.docs {
		if d.ID == id {
			return d, true
		}
	}
	return NoteDoc{}, false
}
func (s *stubNoteSource) SearchNotes(query string, limit int) ([]NoteDoc, error) {
	out := []NoteDoc{}
	q := strings.ToLower(query)
	for _, d := range s.docs {
		if strings.Contains(strings.ToLower(d.Title+" "+d.BodyMD), q) {
			out = append(out, d)
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func TestNotesRAGKeywordFallbackAndSemanticIndex(t *testing.T) {
	svc := newMemoryService(t)
	src := &stubNoteSource{docs: []NoteDoc{
		{ID: 1, Title: "Alpha project", BodyMD: "Launch plan for the alpha project", UpdatedAt: "2026-12-23T10:00:00Z"},
		{ID: 2, Title: "Beta notes", BodyMD: "Garden and recipes", UpdatedAt: "2026-12-23T11:00:00Z"},
	}}
	svc.SetNoteSource(src)

	// No embedding config: keyword fallback with warning.
	res, err := svc.SearchNotesRAG(context.Background(), "alpha", 5)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != "keyword" || res.Warning == "" || len(res.Hits) != 1 || res.Hits[0].NoteID != 1 {
		t.Fatalf("keyword result = %+v", res)
	}
	if _, err := svc.SetEmbeddingConfig(0, " "); err == nil {
		t.Fatal("expected model required error")
	}
	if _, err := svc.IndexNotes(context.Background()); err == nil {
		t.Fatal("expected unconfigured indexing error")
	}

	// Mock OpenAI-compatible embeddings endpoint.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			http.NotFound(w, r)
			return
		}
		var req struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		type item struct {
			Index     int       `json:"index"`
			Embedding []float64 `json:"embedding"`
		}
		data := []item{}
		for i, in := range req.Input {
			low := strings.ToLower(in)
			if strings.Contains(low, "alpha") || strings.Contains(low, "launch") {
				data = append(data, item{Index: i, Embedding: []float64{1, 0}})
			} else {
				data = append(data, item{Index: i, Embedding: []float64{0, 1}})
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer server.Close()
	prov, err := svc.CreateProvider(ProviderInput{Name: "Mock", BaseURL: server.URL + "/v1", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := svc.SetEmbeddingConfig(prov.ID, "embed-small")
	if err != nil || !cfg.Configured || cfg.Model != "embed-small" {
		t.Fatalf("config = %+v, err=%v", cfg, err)
	}
	idx, err := svc.IndexNotes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if idx.Indexed != 2 || idx.Skipped != 0 || idx.Total != 2 || idx.Model != "embed-small" {
		t.Fatalf("index = %+v", idx)
	}
	again, err := svc.IndexNotes(context.Background())
	if err != nil || again.Indexed != 0 || again.Skipped != 2 {
		t.Fatalf("second index = %+v, err=%v", again, err)
	}
	rag, err := svc.SearchNotesRAG(context.Background(), "alpha", 5)
	if err != nil {
		t.Fatal(err)
	}
	if rag.Mode != "semantic" || len(rag.Hits) == 0 || rag.Hits[0].NoteID != 1 || rag.Hits[0].Score <= 0 {
		t.Fatalf("semantic result = %+v", rag)
	}
	// Removing a document removes its stale embedding on next index.
	src.docs = src.docs[:1]
	idx, err = svc.IndexNotes(context.Background())
	if err != nil || idx.Removed != 1 {
		t.Fatalf("cleanup index = %+v, err=%v", idx, err)
	}
}
