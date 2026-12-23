package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	embeddingProviderSetting = "ai_embedding_provider_id"
	embeddingModelSetting    = "ai_embedding_model"
)

// --- Persistent AI memory ---

func (s *Service) ListMemories() ([]Memory, error) {
	rows, err := s.db.DB().Query(`SELECT id, content, pinned, created_at, updated_at FROM ai_memories ORDER BY pinned DESC, updated_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Memory{}
	for rows.Next() {
		var m Memory
		var pinned int
		if err := rows.Scan(&m.ID, &m.Content, &pinned, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		m.Pinned = pinned != 0
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) GetMemory(id int64) (Memory, error) {
	if id <= 0 {
		return Memory{}, errors.New("memory not found")
	}
	var m Memory
	var pinned int
	err := s.db.DB().QueryRow(`SELECT id, content, pinned, created_at, updated_at FROM ai_memories WHERE id = ?`, id).
		Scan(&m.ID, &m.Content, &pinned, &m.CreatedAt, &m.UpdatedAt)
	if err == sql.ErrNoRows {
		return Memory{}, errors.New("memory not found")
	}
	if err != nil {
		return Memory{}, err
	}
	m.Pinned = pinned != 0
	return m, nil
}

// SaveMemory creates or updates one persistent memory.
func (s *Service) SaveMemory(in MemoryInput) (Memory, error) {
	in.Content = strings.TrimSpace(in.Content)
	if in.Content == "" {
		return Memory{}, errors.New("memory content is required")
	}
	if utf8.RuneCountInString(in.Content) > 4000 {
		return Memory{}, errors.New("memory content is too long (maximum 4000 characters)")
	}
	now := nowRFC()
	if in.ID > 0 {
		if _, err := s.GetMemory(in.ID); err != nil {
			return Memory{}, err
		}
		if _, err := s.db.DB().Exec(`UPDATE ai_memories SET content = ?, pinned = ?, updated_at = ? WHERE id = ?`,
			in.Content, boolInt(in.Pinned), now, in.ID); err != nil {
			return Memory{}, err
		}
		return s.GetMemory(in.ID)
	}
	res, err := s.db.DB().Exec(`INSERT INTO ai_memories(content, pinned, created_at, updated_at) VALUES(?, ?, ?, ?)`,
		in.Content, boolInt(in.Pinned), now, now)
	if err != nil {
		return Memory{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Memory{}, err
	}
	return s.GetMemory(id)
}

func (s *Service) DeleteMemory(id int64) error {
	if _, err := s.GetMemory(id); err != nil {
		return err
	}
	_, err := s.db.DB().Exec(`DELETE FROM ai_memories WHERE id = ?`, id)
	return err
}

func (s *Service) memoryPrompt() string {
	list, err := s.ListMemories()
	if err != nil || len(list) == 0 {
		return ""
	}
	if len(list) > 50 {
		list = list[:50]
	}
	var b strings.Builder
	b.WriteString("\nUser memory (persistent facts and preferences the user asked you to remember; use when relevant):\n")
	for _, m := range list {
		fmt.Fprintf(&b, "- %s\n", strings.ReplaceAll(m.Content, "\n", " "))
	}
	return b.String()
}

// --- Notes RAG (embeddings + keyword fallback) ---

// EmbeddingConfig reports whether an embedding provider/model is configured.
func (s *Service) EmbeddingConfig() (EmbeddingConfig, error) {
	cfg := EmbeddingConfig{}
	providerID, _ := strconv.ParseInt(s.setting(embeddingProviderSetting, "0"), 10, 64)
	model := strings.TrimSpace(s.setting(embeddingModelSetting, ""))
	var prov Provider
	var err error
	if providerID > 0 {
		prov, err = s.GetProvider(providerID)
		if err != nil {
			providerID = 0
		}
	}
	if providerID <= 0 {
		if p, errP := s.defaultProvider(); errP == nil {
			prov = p
			providerID = p.ID
		}
	}
	cfg.ProviderID = providerID
	if prov.ID > 0 {
		cfg.ProviderName = prov.Name
	}
	cfg.Model = model
	cfg.Configured = prov.ID > 0 && model != ""
	if cfg.Configured {
		_ = s.db.DB().QueryRow(`SELECT COUNT(*) FROM note_embeddings WHERE model = ?`, model).Scan(&cfg.IndexedCount)
	}
	return cfg, nil
}

func (s *Service) SetEmbeddingConfig(providerID int64, model string) (EmbeddingConfig, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return EmbeddingConfig{}, errors.New("embedding model is required")
	}
	if utf8.RuneCountInString(model) > 120 {
		return EmbeddingConfig{}, errors.New("embedding model name is too long")
	}
	if providerID > 0 {
		if _, err := s.GetProvider(providerID); err != nil {
			return EmbeddingConfig{}, err
		}
	}
	if err := s.db.SetSetting(embeddingProviderSetting, strconv.FormatInt(providerID, 10)); err != nil {
		return EmbeddingConfig{}, err
	}
	if err := s.db.SetSetting(embeddingModelSetting, model); err != nil {
		return EmbeddingConfig{}, err
	}
	return s.EmbeddingConfig()
}

func (s *Service) embedTexts(ctx context.Context, p Provider, model string, inputs []string) ([][]float32, error) {
	if len(inputs) == 0 {
		return [][]float32{}, nil
	}
	body, err := json.Marshal(map[string]any{"model": model, "input": inputs})
	if err != nil {
		return nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, p.BaseURL+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	key := s.providerKey(p)
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach embedding provider: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 32*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("embedding provider returned HTTP %d: %s", resp.StatusCode, shortBody(raw))
	}
	var parsed struct {
		Data []struct {
			Embedding []float64 `json:"embedding"`
			Index     int       `json:"index"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, errors.New("embedding response is not valid JSON")
	}
	if len(parsed.Data) != len(inputs) {
		return nil, fmt.Errorf("embedding response returned %d vectors for %d inputs", len(parsed.Data), len(inputs))
	}
	out := make([][]float32, len(inputs))
	for i, item := range parsed.Data {
		idx := item.Index
		if idx < 0 || idx >= len(inputs) {
			idx = i
		}
		if len(item.Embedding) == 0 {
			return nil, errors.New("embedding response contained an empty vector")
		}
		vec := make([]float32, len(item.Embedding))
		for j, v := range item.Embedding {
			vec[j] = float32(v)
		}
		out[idx] = vec
	}
	for i, vec := range out {
		if len(vec) == 0 {
			return nil, fmt.Errorf("embedding response is missing vector %d", i)
		}
	}
	return out, nil
}

// IndexNotes embeds active notes using the configured embedding provider/model
// and stores vectors in note_embeddings. Unchanged notes are skipped.
func (s *Service) IndexNotes(ctx context.Context) (IndexResult, error) {
	cfg, err := s.EmbeddingConfig()
	if err != nil {
		return IndexResult{}, err
	}
	if !cfg.Configured {
		return IndexResult{}, errors.New("configure an embedding provider and model first")
	}
	if s.notes == nil {
		return IndexResult{}, errors.New("notes are not available")
	}
	prov, err := s.GetProvider(cfg.ProviderID)
	if err != nil {
		return IndexResult{}, err
	}
	docs, err := s.notes.ListActiveNotes()
	if err != nil {
		return IndexResult{}, err
	}
	type existingRow struct{ model, hash string }
	existing := map[int64]existingRow{}
	rows, err := s.db.DB().Query(`SELECT note_id, model, content_hash FROM note_embeddings`)
	if err != nil {
		return IndexResult{}, err
	}
	for rows.Next() {
		var id int64
		var row existingRow
		if err := rows.Scan(&id, &row.model, &row.hash); err != nil {
			_ = rows.Close()
			return IndexResult{}, err
		}
		existing[id] = row
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return IndexResult{}, err
	}
	_ = rows.Close()

	out := IndexResult{Total: len(docs), Model: cfg.Model}
	active := map[int64]bool{}
	type pendingNote struct {
		id   int64
		hash string
		text string
	}
	pending := []pendingNote{}
	for _, d := range docs {
		active[d.ID] = true
		text := strings.TrimSpace(d.Title) + "\n" + strings.TrimSpace(d.BodyMD)
		text = truncateRunes(text, 6000)
		sum := sha256.Sum256([]byte(text))
		hash := hex.EncodeToString(sum[:])
		if ex, ok := existing[d.ID]; ok && ex.model == cfg.Model && ex.hash == hash {
			out.Skipped++
			continue
		}
		pending = append(pending, pendingNote{id: d.ID, hash: hash, text: text})
	}
	for id := range existing {
		if !active[id] {
			if _, err := s.db.DB().Exec(`DELETE FROM note_embeddings WHERE note_id = ?`, id); err != nil {
				return IndexResult{}, err
			}
			out.Removed++
		}
	}
	const batchSize = 8
	now := nowRFC()
	for start := 0; start < len(pending); start += batchSize {
		end := start + batchSize
		if end > len(pending) {
			end = len(pending)
		}
		batch := pending[start:end]
		inputs := make([]string, len(batch))
		for i, item := range batch {
			inputs[i] = item.text
		}
		vecs, err := s.embedTexts(ctx, prov, cfg.Model, inputs)
		if err != nil {
			return out, err
		}
		for i, item := range batch {
			rawVec, err := json.Marshal(vecs[i])
			if err != nil {
				return out, err
			}
			if _, err := s.db.DB().Exec(
				`INSERT INTO note_embeddings(note_id, model, dim, vector_json, content_hash, updated_at) VALUES(?, ?, ?, ?, ?, ?)
				 ON CONFLICT(note_id) DO UPDATE SET model = excluded.model, dim = excluded.dim, vector_json = excluded.vector_json,
				 content_hash = excluded.content_hash, updated_at = excluded.updated_at`,
				item.id, cfg.Model, len(vecs[i]), string(rawVec), item.hash, now,
			); err != nil {
				return out, err
			}
			out.Indexed++
		}
	}
	return out, nil
}

// SearchNotesRAG searches notes semantically when embeddings are indexed,
// falling back to the notes module keyword search otherwise.
func (s *Service) SearchNotesRAG(ctx context.Context, query string, limit int) (RAGResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return RAGResult{}, errors.New("query is required")
	}
	if limit <= 0 {
		limit = 5
	}
	if limit > 20 {
		limit = 20
	}
	if s.notes == nil {
		return RAGResult{}, errors.New("notes are not available")
	}
	cfg, err := s.EmbeddingConfig()
	if err != nil {
		return RAGResult{}, err
	}
	if cfg.Configured && cfg.IndexedCount > 0 {
		prov, errP := s.GetProvider(cfg.ProviderID)
		if errP == nil {
			vecs, errE := s.embedTexts(ctx, prov, cfg.Model, []string{truncateRunes(query, 4000)})
			if errE == nil && len(vecs) > 0 {
				hits, errS := s.semanticNoteHits(cfg.Model, vecs[0], limit)
				if errS == nil && len(hits) > 0 {
					return RAGResult{Mode: "semantic", Hits: hits}, nil
				}
				if errS != nil {
					return s.keywordNoteHits(query, limit, "semantic search failed: "+errS.Error())
				}
				return s.keywordNoteHits(query, limit, "no indexed note matched; keyword search used")
			}
			if errE != nil {
				return s.keywordNoteHits(query, limit, "embedding request failed: "+errE.Error())
			}
		}
	}
	if cfg.Configured {
		return s.keywordNoteHits(query, limit, "notes are not indexed yet; keyword search used")
	}
	return s.keywordNoteHits(query, limit, "embedding provider/model is not configured; keyword search used")
}

func (s *Service) semanticNoteHits(model string, query []float32, limit int) ([]RAGHit, error) {
	rows, err := s.db.DB().Query(`SELECT note_id, vector_json FROM note_embeddings WHERE model = ?`, model)
	if err != nil {
		return nil, err
	}
	type scored struct {
		id    int64
		score float64
	}
	candidates := []scored{}
	qnorm := vectorNorm(query)
	if qnorm == 0 {
		_ = rows.Close()
		return nil, errors.New("query embedding is empty")
	}
	for rows.Next() {
		var id int64
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			_ = rows.Close()
			return nil, err
		}
		var vec []float32
		if err := json.Unmarshal([]byte(raw), &vec); err != nil || len(vec) != len(query) {
			continue
		}
		score := cosineSimilarity(query, vec, qnorm)
		candidates = append(candidates, scored{id: id, score: score})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })
	if len(candidates) > limit*2 {
		candidates = candidates[:limit*2]
	}
	hits := []RAGHit{}
	for _, c := range candidates {
		doc, ok := s.notes.GetNoteBrief(c.id)
		if !ok {
			continue
		}
		hits = append(hits, RAGHit{
			NoteID: doc.ID, Title: doc.Title, Excerpt: excerptNote(doc.BodyMD, 180),
			UpdatedAt: doc.UpdatedAt, Score: math.Round(c.score*1000) / 1000,
		})
		if len(hits) >= limit {
			break
		}
	}
	return hits, nil
}

func (s *Service) keywordNoteHits(query string, limit int, warning string) (RAGResult, error) {
	docs, err := s.notes.SearchNotes(query, limit)
	if err != nil {
		return RAGResult{}, err
	}
	hits := make([]RAGHit, 0, len(docs))
	for _, d := range docs {
		hits = append(hits, RAGHit{
			NoteID: d.ID, Title: d.Title, Excerpt: excerptNote(d.BodyMD, 180), UpdatedAt: d.UpdatedAt, Score: 0,
		})
	}
	return RAGResult{Mode: "keyword", Warning: warning, Hits: hits}, nil
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

func excerptNote(md string, max int) string {
	line := strings.Join(strings.Fields(strings.NewReplacer("#", " ", "*", " ", "_", " ", "`", " ").Replace(md)), " ")
	if utf8.RuneCountInString(line) <= max {
		return line
	}
	return string([]rune(line)[:max]) + "…"
}

func vectorNorm(v []float32) float64 {
	sum := 0.0
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	return math.Sqrt(sum)
}

func cosineSimilarity(a, b []float32, anorm float64) float64 {
	bnorm := vectorNorm(b)
	if anorm == 0 || bnorm == 0 {
		return 0
	}
	dot := 0.0
	for i := range a {
		if i >= len(b) {
			break
		}
		dot += float64(a[i]) * float64(b[i])
	}
	return dot / (anorm * bnorm)
}
