package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
)

// ToolKind tells the approval layer what a tool does.
type ToolKind string

const (
	KindRead   ToolKind = "read"
	KindWrite  ToolKind = "write"
	KindDelete ToolKind = "delete"
)

// Tool is one operation exposed to AI chat (and to MCP in M9).
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Module      string          `json:"module"`
	Kind        ToolKind        `json:"kind"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Handler     func(ctx context.Context, args json.RawMessage) (any, error) `json:"-"`
	// Snapshot returns the record state before a write or delete, for audit and undo.
	Snapshot func(ctx context.Context, args json.RawMessage) (json.RawMessage, error) `json:"-"`
	// Undo applies the inverse of a completed action.
	Undo func(ctx context.Context, before, after json.RawMessage) error `json:"-"`
}

// ToolMeta is the public description of a tool (no handlers).
type ToolMeta struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Module      string          `json:"module"`
	Kind        ToolKind        `json:"kind"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

var toolNameRE = regexp.MustCompile(`^[a-z][a-z0-9_]{2,60}$`)

// Registry holds all tools in registration order.
type Registry struct {
	mu    sync.RWMutex
	order []string
	tools map[string]Tool
}

// NewRegistry creates an empty tool registry.
func NewRegistry() *Registry {
	return &Registry{tools: map[string]Tool{}}
}

// Register adds one tool. Names must be unique snake_case.
func (r *Registry) Register(t Tool) error {
	name := strings.TrimSpace(t.Name)
	if !toolNameRE.MatchString(name) {
		return errf("invalid tool name %q", t.Name)
	}
	if t.Handler == nil {
		return errf("tool %s has no handler", name)
	}
	t.Name = name
	if len(t.InputSchema) == 0 {
		t.InputSchema = json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.tools[name]; exists {
		return errf("duplicate tool %s", name)
	}
	r.tools[name] = t
	r.order = append(r.order, name)
	return nil
}

// MustRegister panics when registration fails (used during wiring).
func (r *Registry) MustRegister(t Tool) {
	if err := r.Register(t); err != nil {
		panic(err)
	}
}

// ReplaceModule removes every tool of a module and registers the given tools
// in their place. Used for dynamic MCP client tools.
func (r *Registry) ReplaceModule(module string, tools []Tool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	order := make([]string, 0, len(r.order)+len(tools))
	for _, name := range r.order {
		if r.tools[name].Module == module {
			delete(r.tools, name)
			continue
		}
		order = append(order, name)
	}
	for _, t := range tools {
		name := strings.TrimSpace(t.Name)
		if !toolNameRE.MatchString(name) || t.Handler == nil {
			continue
		}
		if _, exists := r.tools[name]; exists {
			continue
		}
		t.Name = name
		if len(t.InputSchema) == 0 {
			t.InputSchema = json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)
		}
		r.tools[name] = t
		order = append(order, name)
	}
	r.order = order
}

// Get returns one tool by name.
func (r *Registry) Get(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	return t, ok
}

// List returns all tools in registration order.
func (r *Registry) List() []Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Tool, 0, len(r.order))
	for _, name := range r.order {
		out = append(out, r.tools[name])
	}
	return out
}

// Meta returns the public tool list for the UI.
func (r *Registry) Meta() []ToolMeta {
	tools := r.List()
	out := make([]ToolMeta, 0, len(tools))
	for _, t := range tools {
		out = append(out, ToolMeta{
			Name: t.Name, Description: t.Description, Module: t.Module, Kind: t.Kind, InputSchema: t.InputSchema,
		})
	}
	return out
}

// --- Provider and chat models ---

// Provider is one OpenAI-compatible AI provider.
type Provider struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	BaseURL         string `json:"baseUrl"`
	KeyRef          string `json:"keyRef"`
	DefaultModel    string `json:"defaultModel"`
	Enabled         bool   `json:"enabled"`
	IsKeyRoutePreset bool  `json:"isKeyRoutePreset"`
	HasKey          bool   `json:"hasKey"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt"`
}

// ProviderInput is the editable payload for a provider. An empty APIKey on
// update keeps the stored key.
type ProviderInput struct {
	ID               int64  `json:"id"`
	Name             string `json:"name"`
	BaseURL          string `json:"baseUrl"`
	APIKey           string `json:"apiKey"`
	DefaultModel     string `json:"defaultModel"`
	Enabled          bool   `json:"enabled"`
	IsKeyRoutePreset bool   `json:"isKeyRoutePreset"`
	ClearKey         bool   `json:"clearKey"`
}

// Model is one cached model of a provider.
type Model struct {
	ID            int64  `json:"id"`
	ProviderID    int64  `json:"providerId"`
	ModelID       string `json:"modelId"`
	DisplayName   string `json:"displayName"`
	Enabled       bool   `json:"enabled"`
	SupportsTools bool   `json:"supportsTools"`
	ContextLimit  int    `json:"contextLimit"`
	FetchedAt     string `json:"fetchedAt"`
}

// ModelTestResult reports the outcome of a live text or tool-calling check.
type ModelTestResult struct {
	OK        bool   `json:"ok"`
	Mode      string `json:"mode"` // text | tool
	Model     string `json:"model"`
	LatencyMs int64  `json:"latencyMs"`
	Reply     string `json:"reply"`
	ToolName  string `json:"toolName"`
	ToolArgs  string `json:"toolArgs"`
	Detail    string `json:"detail"`
}

// Session is one AI chat session.
type Session struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	ProviderID   int64  `json:"providerId"`
	Model        string `json:"model"`
	AutoApprove  bool   `json:"autoApprove"`
	MessageCount int    `json:"messageCount"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

// SessionInput creates or edits a chat session.
type SessionInput struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	ProviderID  int64  `json:"providerId"`
	Model       string `json:"model"`
	AutoApprove bool   `json:"autoApprove"`
}

// ChatMessage is one stored chat message.
type ChatMessage struct {
	ID             int64  `json:"id"`
	SessionID      int64  `json:"sessionId"`
	Role           string `json:"role"` // user | assistant | tool
	Content        string `json:"content"`
	ToolCallsJSON  string `json:"toolCallsJson"`
	ToolCallID     string `json:"toolCallId"`
	ToolName       string `json:"toolName"`
	ToolArgsJSON   string `json:"toolArgsJson"`
	ToolResultJSON string `json:"toolResultJson"`
	ApprovalStatus string `json:"approvalStatus"`
	Status         string `json:"status"`
	CreatedAt      string `json:"createdAt"`
}

// AuditEntry is one row of the audit log.
type AuditEntry struct {
	ID         int64  `json:"id"`
	Actor      string `json:"actor"`
	SessionID  int64  `json:"sessionId"`
	ToolName   string `json:"toolName"`
	Module     string `json:"module"`
	Kind       string `json:"kind"`
	EntityID   int64  `json:"entityId"`
	ArgsJSON   string `json:"argsJson"`
	BeforeJSON string `json:"beforeJson"`
	AfterJSON  string `json:"afterJson"`
	Status     string `json:"status"`
	Error      string `json:"error"`
	CreatedAt  string `json:"createdAt"`
	UndoneAt   string `json:"undoneAt"`
	CanUndo    bool   `json:"canUndo"`
}

// --- Events to the UI ---

// DeltaEvent is a streamed piece of an assistant answer.
type DeltaEvent struct {
	SessionID int64  `json:"sessionId"`
	Delta     string `json:"delta"`
	Kind      string `json:"kind"` // text | reasoning
}

// DoneEvent ends one assistant turn.
type DoneEvent struct {
	SessionID int64  `json:"sessionId"`
	Stopped   bool   `json:"stopped"`
	Error     string `json:"error"`
}

// ToolEvent reports a tool call result.
type ToolEvent struct {
	SessionID int64  `json:"sessionId"`
	ToolName  string `json:"toolName"`
	Status    string `json:"status"`
	Message   string `json:"message"`
}

// ApprovalRequest asks the user to approve or reject a tool call.
type ApprovalRequest struct {
	CallID    string          `json:"callId"`
	SessionID int64           `json:"sessionId"`
	ToolName  string          `json:"toolName"`
	Module    string          `json:"module"`
	Kind      string          `json:"kind"`
	Summary   string          `json:"summary"`
	Args      json.RawMessage `json:"args"`
	Before    json.RawMessage `json:"before"`
}

type toolError struct{ msg string }

func (e toolError) Error() string { return e.msg }

func errf(format string, args ...any) error {
	if len(args) == 0 {
		return toolError{msg: format}
	}
	return toolError{msg: fmt.Sprintf(format, args...)}
}

// Memory is one persistent fact or preference the user wants the AI to keep.
type Memory struct {
	ID        int64  `json:"id"`
	Content   string `json:"content"`
	Pinned    bool   `json:"pinned"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// MemoryInput is the editable payload for saving a memory.
type MemoryInput struct {
	ID      int64  `json:"id"`
	Content string `json:"content"`
	Pinned  bool   `json:"pinned"`
}

// EmbeddingConfig reports the notes RAG embedding provider/model state.
type EmbeddingConfig struct {
	ProviderID   int64  `json:"providerId"`
	ProviderName string `json:"providerName"`
	Model        string `json:"model"`
	Configured   bool   `json:"configured"`
	IndexedCount int    `json:"indexedCount"`
}

// RAGHit is one notes semantic/keyword search result.
type RAGHit struct {
	NoteID    int64   `json:"noteId"`
	Title     string  `json:"title"`
	Excerpt   string  `json:"excerpt"`
	UpdatedAt string  `json:"updatedAt"`
	Score     float64 `json:"score"`
}

// RAGResult reports search mode, warning and note hits.
type RAGResult struct {
	Mode    string   `json:"mode"`
	Warning string   `json:"warning"`
	Hits    []RAGHit `json:"hits"`
}

// IndexResult reports a note embedding indexing run.
type IndexResult struct {
	Indexed int    `json:"indexed"`
	Skipped int    `json:"skipped"`
	Removed int    `json:"removed"`
	Total   int    `json:"total"`
	Model   string `json:"model"`
}

// NoteDoc is the minimal note shape needed for embeddings and fallback search.
type NoteDoc struct {
	ID        int64
	Title     string
	BodyMD    string
	UpdatedAt string
}

// NoteSource is the notes module surface used by AI memory/RAG.
type NoteSource interface {
	ListActiveNotes() ([]NoteDoc, error)
	SearchNotes(query string, limit int) ([]NoteDoc, error)
	GetNoteBrief(id int64) (NoteDoc, bool)
}
