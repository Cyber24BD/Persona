package ai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"persona/internal/secrets"
	"persona/internal/store"
)

// Service owns AI providers, models, chat sessions, the chat engine and the
// audit log.
type Service struct {
	db       *store.Store
	secrets  *secrets.Store
	registry *Registry

	emit    func(name string, payload any)
	changed func(module, action string, id int64)
	notes   NoteSource

	mu      sync.Mutex
	pending map[string]chan bool
	runs    map[int64]context.CancelFunc

	autoRuns  map[int64]activeAutomationRun
	autoBusy  map[int64]bool
	hookMu    sync.RWMutex
	autoHook  func(AutomationResult)
	journalFn func(date, title, body string) error

	autoSchedMu     sync.Mutex
	autoSchedCancel context.CancelFunc
	autoSchedDone   chan struct{}
}

type activeAutomationRun struct {
	automationID int64
	cancel       context.CancelFunc
}

// NewService builds the AI service. Call SetRegistry before starting chats.
func NewService(st *store.Store, sec *secrets.Store) *Service {
	return &Service{
		db:       st,
		secrets:  sec,
		registry: NewRegistry(),
		pending:  map[string]chan bool{},
		runs:     map[int64]context.CancelFunc{},
		autoRuns: map[int64]activeAutomationRun{},
		autoBusy: map[int64]bool{},
	}
}

// SetRegistry attaches the shared tool registry.
func (s *Service) SetRegistry(r *Registry) { s.registry = r }

// Tools returns the tool registry.
func (s *Service) Tools() *Registry { return s.registry }

// SetEmit wires the UI event emitter.
func (s *Service) SetEmit(fn func(name string, payload any)) { s.emit = fn }

// SetChangedHook wires the module data-changed event.
func (s *Service) SetChangedHook(fn func(module, action string, id int64)) { s.changed = fn }

// SetNoteSource wires notes for RAG and keyword fallback.
func (s *Service) SetNoteSource(ns NoteSource) { s.notes = ns }

func (s *Service) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

func (s *Service) notifyChanged(module, action string, id int64) {
	if s.changed != nil {
		s.changed(module, action, id)
	}
}

func nowRFC() string { return time.Now().UTC().Format(time.RFC3339) }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// --- Providers ---

const providerSelect = `SELECT id, name, base_url, key_ref, default_model, enabled, is_keyroute_preset, created_at, updated_at FROM ai_providers`

func (s *Service) scanProvider(sc interface{ Scan(dest ...any) error }) (Provider, error) {
	var p Provider
	var enabled, preset int
	err := sc.Scan(&p.ID, &p.Name, &p.BaseURL, &p.KeyRef, &p.DefaultModel, &enabled, &preset, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return p, err
	}
	p.Enabled = enabled != 0
	p.IsKeyRoutePreset = preset != 0
	if p.KeyRef != "" {
		if key, _ := s.secrets.Get(p.KeyRef); key != "" {
			p.HasKey = true
		}
	}
	return p, nil
}

// ListProviders returns all configured providers.
func (s *Service) ListProviders() ([]Provider, error) {
	rows, err := s.db.DB().Query(providerSelect + ` ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Provider{}
	for rows.Next() {
		p, err := s.scanProvider(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetProvider returns one provider.
func (s *Service) GetProvider(id int64) (Provider, error) {
	if id <= 0 {
		return Provider{}, errors.New("provider not found")
	}
	p, err := s.scanProvider(s.db.DB().QueryRow(providerSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return Provider{}, errors.New("provider not found")
	}
	return p, err
}

func normalizeProviderInput(in ProviderInput) (ProviderInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		in.Name = "Provider"
	}
	if utf8.RuneCountInString(in.Name) > 120 {
		return in, errors.New("provider name is too long")
	}
	base, err := normalizeBaseURL(in.BaseURL)
	if err != nil {
		return in, err
	}
	in.BaseURL = base
	in.DefaultModel = strings.TrimSpace(in.DefaultModel)
	in.APIKey = strings.TrimSpace(in.APIKey)
	return in, nil
}

// CreateProvider stores a new provider and its API key (in the keychain).
func (s *Service) CreateProvider(in ProviderInput) (Provider, error) {
	in.ID = 0
	in, err := normalizeProviderInput(in)
	if err != nil {
		return Provider{}, err
	}
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO ai_providers(name, base_url, key_ref, default_model, enabled, is_keyroute_preset, created_at, updated_at)
		 VALUES(?, ?, '', ?, ?, ?, ?, ?)`,
		in.Name, in.BaseURL, in.DefaultModel, boolInt(in.Enabled), boolInt(in.IsKeyRoutePreset), now, now,
	)
	if err != nil {
		return Provider{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Provider{}, err
	}
	keyRef := fmt.Sprintf("ai_provider_%d", id)
	if in.APIKey != "" {
		if err := s.secrets.Set(keyRef, in.APIKey); err != nil {
			_ = s.deleteProviderRow(id)
			return Provider{}, fmt.Errorf("could not store API key: %w", err)
		}
	} else {
		keyRef = ""
	}
	if _, err := s.db.DB().Exec(`UPDATE ai_providers SET key_ref = ? WHERE id = ?`, keyRef, id); err != nil {
		return Provider{}, err
	}
	return s.GetProvider(id)
}

// UpdateProvider edits a provider. An empty APIKey keeps the stored key.
func (s *Service) UpdateProvider(in ProviderInput) (Provider, error) {
	if in.ID <= 0 {
		return Provider{}, errors.New("provider is required")
	}
	cur, err := s.GetProvider(in.ID)
	if err != nil {
		return Provider{}, err
	}
	in, err = normalizeProviderInput(in)
	if err != nil {
		return Provider{}, err
	}
	keyRef := cur.KeyRef
	if in.ClearKey {
		if keyRef != "" {
			_ = s.secrets.Delete(keyRef)
		}
		keyRef = ""
	}
	if in.APIKey != "" {
		if keyRef == "" {
			keyRef = fmt.Sprintf("ai_provider_%d", in.ID)
		}
		if err := s.secrets.Set(keyRef, in.APIKey); err != nil {
			return Provider{}, fmt.Errorf("could not store API key: %w", err)
		}
	}
	if _, err := s.db.DB().Exec(
		`UPDATE ai_providers SET name = ?, base_url = ?, key_ref = ?, default_model = ?, enabled = ?, is_keyroute_preset = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.BaseURL, keyRef, in.DefaultModel, boolInt(in.Enabled), boolInt(in.IsKeyRoutePreset), nowRFC(), in.ID,
	); err != nil {
		return Provider{}, err
	}
	return s.GetProvider(in.ID)
}

func (s *Service) deleteProviderRow(id int64) error {
	_, err := s.db.DB().Exec(`DELETE FROM ai_providers WHERE id = ?`, id)
	return err
}

// DeleteProvider removes a provider, its models and its stored key.
func (s *Service) DeleteProvider(id int64) error {
	p, err := s.GetProvider(id)
	if err != nil {
		return err
	}
	if p.KeyRef != "" {
		_ = s.secrets.Delete(p.KeyRef)
	}
	_, err = s.db.DB().Exec(`DELETE FROM ai_providers WHERE id = ?`, id)
	return err
}

func (s *Service) providerKey(p Provider) string {
	if p.KeyRef == "" {
		return ""
	}
	key, _ := s.secrets.Get(p.KeyRef)
	return key
}

// KeyRoutePreset creates (or updates) the one-click KeyRoute provider preset.
func (s *Service) KeyRoutePreset() (Provider, error) {
	const baseURL = "http://127.0.0.1:11435/v1"
	var id int64
	err := s.db.DB().QueryRow(`SELECT id FROM ai_providers WHERE is_keyroute_preset = 1 ORDER BY id LIMIT 1`).Scan(&id)
	if err == sql.ErrNoRows {
		return s.CreateProvider(ProviderInput{
			Name: "KeyRoute", BaseURL: baseURL, DefaultModel: "auto", Enabled: true, IsKeyRoutePreset: true,
		})
	}
	if err != nil {
		return Provider{}, err
	}
	cur, err := s.GetProvider(id)
	if err != nil {
		return Provider{}, err
	}
	model := cur.DefaultModel
	if model == "" {
		model = "auto"
	}
	return s.UpdateProvider(ProviderInput{
		ID: cur.ID, Name: "KeyRoute", BaseURL: baseURL, DefaultModel: model, Enabled: true, IsKeyRoutePreset: true,
	})
}

// FetchModels calls GET {base}/models and caches the result.
func (s *Service) FetchModels(providerID int64) ([]Model, error) {
	p, err := s.GetProvider(providerID)
	if err != nil {
		return nil, err
	}
	infos, err := FetchModelsHTTP(context.Background(), p.BaseURL, s.providerKey(p))
	if err != nil {
		return nil, err
	}
	now := nowRFC()
	keep := map[string]bool{}
	for _, info := range infos {
		keep[info.ID] = true
		display := info.ID
		if _, err := s.db.DB().Exec(
			`INSERT INTO ai_models(provider_id, model_id, display_name, enabled, supports_tools, context_limit, fetched_at)
			 VALUES(?, ?, ?, 1, 1, ?, ?)
			 ON CONFLICT(provider_id, model_id) DO UPDATE SET display_name = excluded.display_name, fetched_at = excluded.fetched_at`,
			providerID, info.ID, display, info.ContextLength, now,
		); err != nil {
			return nil, err
		}
	}
	rows, err := s.db.DB().Query(`SELECT model_id FROM ai_models WHERE provider_id = ?`, providerID)
	if err != nil {
		return nil, err
	}
	stale := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if !keep[id] {
			stale = append(stale, id)
		}
	}
	_ = rows.Close()
	for _, id := range stale {
		_, _ = s.db.DB().Exec(`DELETE FROM ai_models WHERE provider_id = ? AND model_id = ?`, providerID, id)
	}
	if len(infos) > 0 && p.DefaultModel == "" {
		_, _ = s.db.DB().Exec(`UPDATE ai_providers SET default_model = ? WHERE id = ?`, infos[0].ID, p.ID)
	}
	return s.ListModels(providerID)
}

// ListModels returns cached models of one provider.
func (s *Service) ListModels(providerID int64) ([]Model, error) {
	rows, err := s.db.DB().Query(
		`SELECT id, provider_id, model_id, display_name, enabled, supports_tools, context_limit, fetched_at
		 FROM ai_models WHERE provider_id = ? ORDER BY model_id`, providerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Model{}
	for rows.Next() {
		var m Model
		var enabled, tools int
		if err := rows.Scan(&m.ID, &m.ProviderID, &m.ModelID, &m.DisplayName, &enabled, &tools, &m.ContextLimit, &m.FetchedAt); err != nil {
			return nil, err
		}
		m.Enabled = enabled != 0
		m.SupportsTools = tools != 0
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetModelEnabled updates the enabled and supports-tools flags of one model.
func (s *Service) SetModelEnabled(providerID int64, modelID string, enabled, supportsTools bool) error {
	_, err := s.db.DB().Exec(
		`UPDATE ai_models SET enabled = ?, supports_tools = ? WHERE provider_id = ? AND model_id = ?`,
		boolInt(enabled), boolInt(supportsTools), providerID, modelID,
	)
	return err
}

// TestConnection fetches the live model list to verify URL and key.
func (s *Service) TestConnection(providerID int64) (string, error) {
	p, err := s.GetProvider(providerID)
	if err != nil {
		return "", err
	}
	infos, err := FetchModelsHTTP(context.Background(), p.BaseURL, s.providerKey(p))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Connected. %d models available.", len(infos)), nil
}

// --- Settings helpers ---

// DefaultMaxSteps is the safety ceiling for tool steps in one assistant
// message. It only stops runaway loops; real chats rarely come close.
const DefaultMaxSteps = 64

// MaxSteps returns the maximum tool steps per user message.
func (s *Service) maxSteps() int {
	if raw, ok, _ := s.db.GetSetting("ai_max_steps"); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && n >= 1 && n <= 200 {
			return n
		}
	}
	return DefaultMaxSteps
}

// MaxSteps exposes the setting to the UI.
func (s *Service) MaxSteps() int { return s.maxSteps() }

// SetMaxSteps stores the tool-step ceiling for one assistant message.
func (s *Service) SetMaxSteps(steps int) (int, error) {
	if steps < 1 || steps > 200 {
		return 0, errors.New("tool step limit must be between 1 and 200")
	}
	if err := s.db.SetSetting("ai_max_steps", strconv.Itoa(steps)); err != nil {
		return 0, err
	}
	s.emitEvent("ai:settings", map[string]any{"maxSteps": steps})
	return steps, nil
}

// TestModel runs a live text or tool-calling check against one model.
func (s *Service) TestModel(providerID int64, modelID, mode string) (ModelTestResult, error) {
	p, err := s.GetProvider(providerID)
	if err != nil {
		return ModelTestResult{}, err
	}
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		modelID = strings.TrimSpace(p.DefaultModel)
	}
	if modelID == "" {
		return ModelTestResult{}, errors.New("pick a model to test first")
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "tool" {
		mode = "text"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	return TestModelHTTP(ctx, p.BaseURL, s.providerKey(p), modelID, mode), nil
}

// --- Chat sessions ---

const sessionSelect = `SELECT s.id, s.title, s.provider_id, s.model, s.auto_approve, s.created_at, s.updated_at,
	(SELECT COUNT(*) FROM ai_chat_messages m WHERE m.session_id = s.id) FROM ai_chat_sessions s`

func scanSession(sc interface{ Scan(dest ...any) error }) (Session, error) {
	var sess Session
	var auto int
	err := sc.Scan(&sess.ID, &sess.Title, &sess.ProviderID, &sess.Model, &auto, &sess.CreatedAt, &sess.UpdatedAt, &sess.MessageCount)
	sess.AutoApprove = auto != 0
	return sess, err
}

// ListSessions returns chat sessions, newest first.
func (s *Service) ListSessions() ([]Session, error) {
	rows, err := s.db.DB().Query(sessionSelect + ` ORDER BY s.updated_at DESC, s.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}

// GetSession returns one session.
func (s *Service) GetSession(id int64) (Session, error) {
	if id <= 0 {
		return Session{}, errors.New("chat session not found")
	}
	sess, err := scanSession(s.db.DB().QueryRow(sessionSelect+` WHERE s.id = ?`, id))
	if err == sql.ErrNoRows {
		return Session{}, errors.New("chat session not found")
	}
	return sess, err
}

func (s *Service) defaultProvider() (Provider, error) {
	p, err := s.scanProvider(s.db.DB().QueryRow(providerSelect + ` WHERE enabled = 1 ORDER BY id LIMIT 1`))
	if err == sql.ErrNoRows {
		return Provider{}, errors.New("no AI provider is set up yet. Add one in AI → Providers.")
	}
	return p, err
}

// CreateSession starts a new chat session.
func (s *Service) CreateSession(in SessionInput) (Session, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "New chat"
	}
	providerID := in.ProviderID
	model := strings.TrimSpace(in.Model)
	if providerID <= 0 {
		p, err := s.defaultProvider()
		if err != nil {
			return Session{}, err
		}
		providerID = p.ID
		if model == "" {
			model = p.DefaultModel
		}
	} else {
		p, err := s.GetProvider(providerID)
		if err != nil {
			return Session{}, err
		}
		if model == "" {
			model = p.DefaultModel
		}
	}
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO ai_chat_sessions(title, provider_id, model, auto_approve, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`,
		title, providerID, model, boolInt(in.AutoApprove), now, now,
	)
	if err != nil {
		return Session{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Session{}, err
	}
	return s.GetSession(id)
}

// UpdateSession edits a session's title, provider, model or auto-approve.
func (s *Service) UpdateSession(in SessionInput) (Session, error) {
	cur, err := s.GetSession(in.ID)
	if err != nil {
		return Session{}, err
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = cur.Title
	}
	providerID := in.ProviderID
	if providerID <= 0 {
		providerID = cur.ProviderID
	}
	model := strings.TrimSpace(in.Model)
	if model == "" {
		if providerID != cur.ProviderID {
			if p, err := s.GetProvider(providerID); err == nil {
				model = strings.TrimSpace(p.DefaultModel)
			}
		}
		if model == "" {
			model = cur.Model
		}
	}
	if _, err := s.db.DB().Exec(
		`UPDATE ai_chat_sessions SET title = ?, provider_id = ?, model = ?, auto_approve = ?, updated_at = ? WHERE id = ?`,
		title, providerID, model, boolInt(in.AutoApprove), nowRFC(), in.ID,
	); err != nil {
		return Session{}, err
	}
	return s.GetSession(in.ID)
}

// SetSessionAutoApprove switches auto-approve for a chat. Deletes still ask.
func (s *Service) SetSessionAutoApprove(id int64, auto bool) (Session, error) {
	if _, err := s.GetSession(id); err != nil {
		return Session{}, err
	}
	if _, err := s.db.DB().Exec(`UPDATE ai_chat_sessions SET auto_approve = ?, updated_at = ? WHERE id = ?`, boolInt(auto), nowRFC(), id); err != nil {
		return Session{}, err
	}
	return s.GetSession(id)
}

// DeleteSession removes a session, its messages and stops a running turn.
func (s *Service) DeleteSession(id int64) error {
	if _, err := s.GetSession(id); err != nil {
		return err
	}
	s.StopChat(id)
	_, err := s.db.DB().Exec(`DELETE FROM ai_chat_sessions WHERE id = ?`, id)
	return err
}

// ListMessages returns the stored messages of one session.
func (s *Service) ListMessages(sessionID int64) ([]ChatMessage, error) {
	if _, err := s.GetSession(sessionID); err != nil {
		return nil, err
	}
	rows, err := s.db.DB().Query(
		`SELECT id, session_id, role, content, tool_calls_json, tool_call_id, tool_name, tool_args_json,
		 tool_result_json, approval_status, status, created_at
		 FROM ai_chat_messages WHERE session_id = ? ORDER BY id`, sessionID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChatMessage{}
	for rows.Next() {
		var m ChatMessage
		if err := rows.Scan(&m.ID, &m.SessionID, &m.Role, &m.Content, &m.ToolCallsJSON, &m.ToolCallID, &m.ToolName,
			&m.ToolArgsJSON, &m.ToolResultJSON, &m.ApprovalStatus, &m.Status, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) insertMessage(m ChatMessage) (int64, error) {
	if m.CreatedAt == "" {
		m.CreatedAt = nowRFC()
	}
	if m.Status == "" {
		m.Status = "done"
	}
	if m.ApprovalStatus == "" {
		m.ApprovalStatus = "none"
	}
	res, err := s.db.DB().Exec(
		`INSERT INTO ai_chat_messages(session_id, role, content, tool_calls_json, tool_call_id, tool_name, tool_args_json, tool_result_json, approval_status, status, created_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.SessionID, m.Role, m.Content, m.ToolCallsJSON, m.ToolCallID, m.ToolName, m.ToolArgsJSON, m.ToolResultJSON, m.ApprovalStatus, m.Status, m.CreatedAt,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// --- Audit log ---

// ListAudit returns recent audit entries.
func (s *Service) ListAudit(limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.DB().Query(
		`SELECT id, actor, session_id, tool_name, module, kind, entity_id, args_json, before_json, after_json,
		 status, error, created_at, undone_at FROM audit_log ORDER BY id DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var a AuditEntry
		if err := rows.Scan(&a.ID, &a.Actor, &a.SessionID, &a.ToolName, &a.Module, &a.Kind, &a.EntityID,
			&a.ArgsJSON, &a.BeforeJSON, &a.AfterJSON, &a.Status, &a.Error, &a.CreatedAt, &a.UndoneAt); err != nil {
			return nil, err
		}
		if a.Status == "ok" && a.UndoneAt == "" {
			if tool, ok := s.registry.Get(a.ToolName); ok && tool.Undo != nil {
				a.CanUndo = true
			}
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) recordAudit(a AuditEntry) (int64, error) {
	if a.Actor == "" {
		a.Actor = "ai"
	}
	if a.CreatedAt == "" {
		a.CreatedAt = nowRFC()
	}
	res, err := s.db.DB().Exec(
		`INSERT INTO audit_log(actor, session_id, tool_name, module, kind, entity_id, args_json, before_json, after_json, status, error, created_at, undone_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '')`,
		a.Actor, a.SessionID, a.ToolName, a.Module, a.Kind, a.EntityID, a.ArgsJSON, a.BeforeJSON, a.AfterJSON, a.Status, a.Error, a.CreatedAt,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UndoAudit applies the inverse of a recorded AI action.
func (s *Service) UndoAudit(id int64) error {
	var a AuditEntry
	err := s.db.DB().QueryRow(
		`SELECT id, actor, session_id, tool_name, module, kind, entity_id, args_json, before_json, after_json, status, error, created_at, undone_at
		 FROM audit_log WHERE id = ?`, id,
	).Scan(&a.ID, &a.Actor, &a.SessionID, &a.ToolName, &a.Module, &a.Kind, &a.EntityID,
		&a.ArgsJSON, &a.BeforeJSON, &a.AfterJSON, &a.Status, &a.Error, &a.CreatedAt, &a.UndoneAt)
	if err == sql.ErrNoRows {
		return errors.New("audit entry not found")
	}
	if err != nil {
		return err
	}
	if a.UndoneAt != "" {
		return errors.New("this action was already undone")
	}
	if a.Status != "ok" {
		return errors.New("only completed actions can be undone")
	}
	tool, ok := s.registry.Get(a.ToolName)
	if !ok || tool.Undo == nil {
		return errors.New("this action cannot be undone")
	}
	if err := tool.Undo(context.Background(), json.RawMessage(a.BeforeJSON), json.RawMessage(a.AfterJSON)); err != nil {
		return err
	}
	if _, err := s.db.DB().Exec(`UPDATE audit_log SET undone_at = ? WHERE id = ?`, nowRFC(), id); err != nil {
		return err
	}
	s.notifyChanged(a.Module, "ai_undo", a.EntityID)
	s.emitEvent("ai:audit", map[string]any{"id": id})
	return nil
}

// ToolList returns the public tool metadata for the UI.
func (s *Service) ToolList() []ToolMeta { return s.registry.Meta() }

// Invoke runs a registry tool for a non-chat caller (for example the MCP
// server), records it in the audit log and reports data changes.
func (s *Service) Invoke(ctx context.Context, actor, toolName string, args json.RawMessage) (json.RawMessage, error) {
	tool, ok := s.registry.Get(toolName)
	if !ok {
		return nil, errf("unknown tool %q", toolName)
	}
	if len(strings.TrimSpace(string(args))) == 0 || strings.TrimSpace(string(args)) == "null" {
		args = json.RawMessage(`{}`)
	}
	var before json.RawMessage
	if tool.Kind != KindRead && tool.Snapshot != nil {
		if snap, err := tool.Snapshot(ctx, args); err == nil {
			before = snap
		}
	}
	res, err := tool.Handler(ctx, args)
	if err != nil {
		_, _ = s.recordAudit(AuditEntry{
			Actor: actor, ToolName: tool.Name, Module: tool.Module, Kind: string(tool.Kind),
			EntityID: extractEntityID(args), ArgsJSON: string(args), BeforeJSON: string(before), Status: "error", Error: err.Error(),
		})
		return nil, err
	}
	data, err := json.Marshal(res)
	if err != nil {
		return nil, fmt.Errorf("could not encode the result: %w", err)
	}
	entityID := extractEntityID(data)
	if entityID == 0 {
		entityID = extractEntityID(args)
	}
	_, _ = s.recordAudit(AuditEntry{
		Actor: actor, ToolName: tool.Name, Module: tool.Module, Kind: string(tool.Kind),
		EntityID: entityID, ArgsJSON: string(args), BeforeJSON: string(before), AfterJSON: string(data), Status: "ok",
	})
	if tool.Kind == KindWrite || tool.Kind == KindDelete {
		action := "mcp_updated"
		if tool.Kind == KindDelete {
			action = "mcp_deleted"
		}
		s.notifyChanged(tool.Module, action, entityID)
	}
	return data, nil
}
