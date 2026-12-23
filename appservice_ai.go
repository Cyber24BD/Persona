package main

import (
	"context"

	"persona/internal/ai"
	"persona/internal/app"
)

// AIService exposes providers, chat, approvals, and the audit log to the UI.
type AIService struct {
	rt *app.Runtime
}

func NewAIService(rt *app.Runtime) *AIService {
	return &AIService{rt: rt}
}

// --- Providers ---

func (s *AIService) ListProviders() ([]ai.Provider, error) {
	return s.rt.AI.ListProviders()
}

func (s *AIService) CreateProvider(in ai.ProviderInput) (ai.Provider, error) {
	p, err := s.rt.AI.CreateProvider(in)
	if err != nil {
		return ai.Provider{}, err
	}
	emit("ai:providers", map[string]any{"action": "created", "id": p.ID})
	return p, nil
}

func (s *AIService) UpdateProvider(in ai.ProviderInput) (ai.Provider, error) {
	p, err := s.rt.AI.UpdateProvider(in)
	if err != nil {
		return ai.Provider{}, err
	}
	emit("ai:providers", map[string]any{"action": "updated", "id": p.ID})
	return p, nil
}

func (s *AIService) DeleteProvider(id int64) error {
	if err := s.rt.AI.DeleteProvider(id); err != nil {
		return err
	}
	emit("ai:providers", map[string]any{"action": "deleted", "id": id})
	return nil
}

func (s *AIService) KeyRoutePreset() (ai.Provider, error) {
	p, err := s.rt.AI.KeyRoutePreset()
	if err != nil {
		return ai.Provider{}, err
	}
	emit("ai:providers", map[string]any{"action": "preset", "id": p.ID})
	return p, nil
}

func (s *AIService) FetchModels(providerID int64) ([]ai.Model, error) {
	models, err := s.rt.AI.FetchModels(providerID)
	if err != nil {
		return []ai.Model{}, err
	}
	emit("ai:providers", map[string]any{"action": "models", "id": providerID})
	return models, nil
}

func (s *AIService) ListModels(providerID int64) ([]ai.Model, error) {
	return s.rt.AI.ListModels(providerID)
}

func (s *AIService) SetModelEnabled(providerID int64, modelID string, enabled, supportsTools bool) error {
	if err := s.rt.AI.SetModelEnabled(providerID, modelID, enabled, supportsTools); err != nil {
		return err
	}
	emit("ai:providers", map[string]any{"action": "model", "id": providerID})
	return nil
}

func (s *AIService) TestConnection(providerID int64) (string, error) {
	return s.rt.AI.TestConnection(providerID)
}

// --- Sessions and chat ---

func (s *AIService) ListSessions() ([]ai.Session, error) {
	return s.rt.AI.ListSessions()
}

func (s *AIService) CreateSession(in ai.SessionInput) (ai.Session, error) {
	sess, err := s.rt.AI.CreateSession(in)
	if err != nil {
		return ai.Session{}, err
	}
	emit("ai:sessions", map[string]any{"action": "created", "id": sess.ID})
	return sess, nil
}

func (s *AIService) UpdateSession(in ai.SessionInput) (ai.Session, error) {
	sess, err := s.rt.AI.UpdateSession(in)
	if err != nil {
		return ai.Session{}, err
	}
	emit("ai:sessions", map[string]any{"action": "updated", "id": sess.ID})
	return sess, nil
}

func (s *AIService) DeleteSession(id int64) error {
	if err := s.rt.AI.DeleteSession(id); err != nil {
		return err
	}
	emit("ai:sessions", map[string]any{"action": "deleted", "id": id})
	return nil
}

func (s *AIService) SetSessionAutoApprove(id int64, auto bool) (ai.Session, error) {
	sess, err := s.rt.AI.SetSessionAutoApprove(id, auto)
	if err != nil {
		return ai.Session{}, err
	}
	emit("ai:sessions", map[string]any{"action": "updated", "id": sess.ID})
	return sess, nil
}

func (s *AIService) ListMessages(sessionID int64) ([]ai.ChatMessage, error) {
	return s.rt.AI.ListMessages(sessionID)
}

func (s *AIService) SendMessage(sessionID int64, content, screenContext string) (ai.ChatMessage, error) {
	msg, err := s.rt.AI.SendMessage(sessionID, content, screenContext)
	if err != nil {
		return ai.ChatMessage{}, err
	}
	emit("ai:sessions", map[string]any{"action": "messages", "id": sessionID})
	return msg, nil
}

func (s *AIService) RetryLast(sessionID int64) error {
	return s.rt.AI.RetryLast(sessionID)
}

func (s *AIService) ApproveToolCall(callID string, approve bool) error {
	return s.rt.AI.ApproveToolCall(callID, approve)
}

func (s *AIService) StopChat(sessionID int64) {
	s.rt.AI.StopChat(sessionID)
}

// --- Audit ---

func (s *AIService) ListAudit(limit int) ([]ai.AuditEntry, error) {
	return s.rt.AI.ListAudit(limit)
}

func (s *AIService) UndoAudit(id int64) error {
	return s.rt.AI.UndoAudit(id)
}

func (s *AIService) ListTools() []ai.ToolMeta {
	return s.rt.AI.ToolList()
}

func (s *AIService) MaxSteps() int {
	return s.rt.AI.MaxSteps()
}

func (s *AIService) SetMaxSteps(steps int) (int, error) {
	return s.rt.AI.SetMaxSteps(steps)
}

// TestModel checks one model live with a text prompt or a tool-calling probe.
func (s *AIService) TestModel(providerID int64, modelID string, mode string) (ai.ModelTestResult, error) {
	return s.rt.AI.TestModel(providerID, modelID, mode)
}

// --- Memory & notes RAG ---

func (s *AIService) ListMemories() ([]ai.Memory, error) {
	return s.rt.AI.ListMemories()
}

func (s *AIService) SaveMemory(in ai.MemoryInput) (ai.Memory, error) {
	m, err := s.rt.AI.SaveMemory(in)
	if err != nil {
		return ai.Memory{}, err
	}
	emit("ai:providers", map[string]any{"action": "memory", "id": m.ID})
	return m, nil
}

func (s *AIService) DeleteMemory(id int64) error {
	if err := s.rt.AI.DeleteMemory(id); err != nil {
		return err
	}
	emit("ai:providers", map[string]any{"action": "memory_deleted", "id": id})
	return nil
}

func (s *AIService) EmbeddingConfig() (ai.EmbeddingConfig, error) {
	return s.rt.AI.EmbeddingConfig()
}

func (s *AIService) SetEmbeddingConfig(providerID int64, model string) (ai.EmbeddingConfig, error) {
	cfg, err := s.rt.AI.SetEmbeddingConfig(providerID, model)
	if err != nil {
		return ai.EmbeddingConfig{}, err
	}
	emit("ai:providers", map[string]any{"action": "embedding_config"})
	return cfg, nil
}

func (s *AIService) IndexNotes() (ai.IndexResult, error) {
	res, err := s.rt.AI.IndexNotes(context.Background())
	if err != nil {
		return ai.IndexResult{}, err
	}
	emit("ai:providers", map[string]any{"action": "embeddings_indexed"})
	return res, nil
}

func (s *AIService) SearchNotesRAG(query string, limit int) (ai.RAGResult, error) {
	return s.rt.AI.SearchNotesRAG(context.Background(), query, limit)
}
