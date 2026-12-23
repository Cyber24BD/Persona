package ai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// SendMessage stores the user message and starts one assistant turn.
func (s *Service) SendMessage(sessionID int64, content, screenContext string) (ChatMessage, error) {
	sess, err := s.GetSession(sessionID)
	if err != nil {
		return ChatMessage{}, err
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return ChatMessage{}, errors.New("message is empty")
	}
	prov, err := s.GetProvider(sess.ProviderID)
	if err != nil {
		return ChatMessage{}, errors.New("this chat has no provider. Pick a provider in AI → Providers.")
	}
	if !prov.Enabled {
		return ChatMessage{}, errors.New("the selected provider is disabled")
	}

	s.mu.Lock()
	if _, busy := s.runs[sessionID]; busy {
		s.mu.Unlock()
		return ChatMessage{}, errors.New("this chat is already answering. Stop it first.")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.runs[sessionID] = cancel
	s.mu.Unlock()

	msg := ChatMessage{SessionID: sessionID, Role: "user", Content: content}
	id, err := s.insertMessage(msg)
	if err != nil {
		s.clearRun(sessionID)
		cancel()
		return ChatMessage{}, err
	}
	msg.ID = id
	msg.CreatedAt = nowRFC()

	// Use the first message as the session title when it still has the default.
	if sess.Title == "" || sess.Title == "New chat" {
		title := content
		if utf8.RuneCountInString(title) > 48 {
			title = string([]rune(title)[:48]) + "…"
		}
		_, _ = s.db.DB().Exec(`UPDATE ai_chat_sessions SET title = ?, updated_at = ? WHERE id = ?`, title, nowRFC(), sessionID)
	} else {
		_, _ = s.db.DB().Exec(`UPDATE ai_chat_sessions SET updated_at = ? WHERE id = ?`, nowRFC(), sessionID)
	}

	go s.runTurn(ctx, sess, prov, screenContext)
	return msg, nil
}

// RetryLast removes the last assistant turn and asks the model again.
func (s *Service) RetryLast(sessionID int64) error {
	sess, err := s.GetSession(sessionID)
	if err != nil {
		return err
	}
	prov, err := s.GetProvider(sess.ProviderID)
	if err != nil {
		return errors.New("this chat has no provider. Pick a provider in AI → Providers.")
	}
	var lastUserID int64
	var content string
	err = s.db.DB().QueryRow(
		`SELECT id, content FROM ai_chat_messages WHERE session_id = ? AND role = 'user' ORDER BY id DESC LIMIT 1`, sessionID,
	).Scan(&lastUserID, &content)
	if err == sql.ErrNoRows {
		return errors.New("there is no message to retry")
	}
	if err != nil {
		return err
	}
	s.mu.Lock()
	if _, busy := s.runs[sessionID]; busy {
		s.mu.Unlock()
		return errors.New("this chat is already answering. Stop it first.")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.runs[sessionID] = cancel
	s.mu.Unlock()
	if _, err := s.db.DB().Exec(`DELETE FROM ai_chat_messages WHERE session_id = ? AND id > ?`, sessionID, lastUserID); err != nil {
		s.clearRun(sessionID)
		cancel()
		return err
	}
	_ = content
	go s.runTurn(ctx, sess, prov, "")
	return nil
}

// ApproveToolCall answers a pending approval request.
func (s *Service) ApproveToolCall(callID string, approve bool) error {
	if strings.TrimSpace(callID) == "" {
		return errors.New("call id is required")
	}
	s.mu.Lock()
	ch, ok := s.pending[callID]
	if ok {
		delete(s.pending, callID)
	}
	s.mu.Unlock()
	if !ok {
		return errors.New("this approval request is no longer pending")
	}
	select {
	case ch <- approve:
	default:
	}
	return nil
}

func (s *Service) clearRun(sessionID int64) {
	s.mu.Lock()
	delete(s.runs, sessionID)
	s.mu.Unlock()
}

// StopChat cancels a running turn of one session.
func (s *Service) StopChat(sessionID int64) {
	s.mu.Lock()
	cancel := s.runs[sessionID]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// StopAll cancels every running turn.
func (s *Service) StopAll() {
	s.mu.Lock()
	cancels := make([]context.CancelFunc, 0, len(s.runs))
	for _, c := range s.runs {
		cancels = append(cancels, c)
	}
	s.mu.Unlock()
	for _, c := range cancels {
		c()
	}
}

func (s *Service) setting(key, fallback string) string {
	if v, ok, _ := s.db.GetSetting(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func (s *Service) systemPrompt(screenContext string) string {
	now := time.Now()
	var b strings.Builder
	b.WriteString("You are Persona, the assistant inside a local-first personal management desktop app.\n")
	b.WriteString("You can read and change the user's data only through the provided tools. Use tools for any data question instead of guessing.\n")
	b.WriteString("Rules: read tools run automatically. Write and update tools need the user's approval unless auto-approve is on for this chat. Delete tools ALWAYS need approval, even with auto-approve on.\n")
	b.WriteString("Never invent record ids. If a tool returns an error, explain it briefly and try a valid approach.\n")
	b.WriteString("Keep answers short and useful. Use Markdown when it helps.\n")
	fmt.Fprintf(&b, "Date: %s (%s). Timezone: %s. Week starts on: %s. Currency: %s.\n",
		now.Format("2006-01-02"), now.Weekday().String(), s.setting("timezone", time.Local.String()),
		s.setting("week_start", "monday"), s.setting("currency", "USD"))
	if name := s.setting("profile_name", ""); name != "" {
		fmt.Fprintf(&b, "User name: %s.\n", name)
	}
	b.WriteString(s.memoryPrompt())
	if strings.TrimSpace(screenContext) != "" {
		b.WriteString("\nCurrent screen context:\n")
		b.WriteString(strings.TrimSpace(screenContext))
		b.WriteString("\n")
	}
	return b.String()
}

func (s *Service) buildRequestMessages(sess Session, screenContext string) ([]requestMessage, error) {
	history, err := s.ListMessages(sess.ID)
	if err != nil {
		return nil, err
	}
	// Keep the tail of long chats in context, but never start on a tool result
	// without its assistant tool-call message.
	if len(history) > 80 {
		history = history[len(history)-80:]
	}
	start := 0
	for start < len(history) && history[start].Role == "tool" {
		start++
	}
	history = history[start:]

	out := []requestMessage{{Role: "system", Content: s.systemPrompt(screenContext)}}
	for _, m := range history {
		switch m.Role {
		case "user":
			out = append(out, requestMessage{Role: "user", Content: m.Content})
		case "assistant":
			var calls []toolCall
			if strings.TrimSpace(m.ToolCallsJSON) != "" {
				_ = json.Unmarshal([]byte(m.ToolCallsJSON), &calls)
			}
			if strings.TrimSpace(m.Content) == "" && len(calls) == 0 {
				continue
			}
			out = append(out, requestMessage{Role: "assistant", Content: m.Content, ToolCalls: calls})
		case "tool":
			content := m.ToolResultJSON
			if content == "" {
				content = m.Content
			}
			out = append(out, requestMessage{Role: "tool", ToolCallID: m.ToolCallID, Content: content})
		}
	}
	return out, nil
}

func (s *Service) chatTools() []chatTool {
	tools := s.registry.List()
	out := make([]chatTool, 0, len(tools))
	for _, t := range tools {
		out = append(out, chatTool{
			Type: "function",
			Function: chatToolFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.InputSchema,
			},
		})
	}
	return out
}

func (s *Service) runTurn(ctx context.Context, sess Session, prov Provider, screenContext string) {
	done := DoneEvent{SessionID: sess.ID}
	defer func() {
		s.clearRun(sess.ID)
		s.emitEvent("ai:done", done)
	}()
	key := s.providerKey(prov)
	steps := s.maxSteps()
	model := strings.TrimSpace(sess.Model)
	if model == "" {
		model = prov.DefaultModel
	}
	if model == "" {
		done.Error = "no model is selected for this chat"
		return
	}

	for step := 0; step < steps; step++ {
		if ctx.Err() != nil {
			done.Stopped = true
			return
		}
		messages, err := s.buildRequestMessages(sess, screenContext)
		if err != nil {
			done.Error = err.Error()
			return
		}
		req := chatRequest{Model: model, Messages: messages, Tools: s.chatTools()}
		content, calls, err := streamChat(ctx, prov.BaseURL, key, req, func(kind, text string) {
			s.emitEvent("ai:delta", DeltaEvent{SessionID: sess.ID, Kind: kind, Delta: text})
		})
		if err != nil {
			if ctx.Err() != nil {
				if content != "" {
					_, _ = s.insertMessage(ChatMessage{SessionID: sess.ID, Role: "assistant", Content: content, Status: "stopped"})
				}
				done.Stopped = true
				return
			}
			done.Error = err.Error()
			return
		}

		callsJSON := ""
		if len(calls) > 0 {
			if b, err := json.Marshal(calls); err == nil {
				callsJSON = string(b)
			}
		}
		if content != "" || len(calls) > 0 {
			_, _ = s.insertMessage(ChatMessage{
				SessionID: sess.ID, Role: "assistant", Content: content, ToolCallsJSON: callsJSON,
			})
		}
		if len(calls) == 0 {
			return
		}

		for _, call := range calls {
			s.emitEvent("ai:tool", ToolEvent{SessionID: sess.ID, ToolName: call.Function.Name, Status: "running"})
			resultJSON, approval := s.handleToolCall(ctx, sess, call)
			if ctx.Err() != nil {
				done.Stopped = true
				return
			}
			_, _ = s.insertMessage(ChatMessage{
				SessionID:   sess.ID,
				Role:        "tool",
				Content:     resultJSON,
				ToolCallID:  call.ID,
				ToolName:    call.Function.Name,
				ToolArgsJSON: call.Function.Arguments,
				ToolResultJSON: resultJSON,
				ApprovalStatus: approval,
			})
		}
	}
	_, _ = s.insertMessage(ChatMessage{
		SessionID: sess.ID,
		Role:      "assistant",
		Content:   fmt.Sprintf("I reached the %d-step tool safety limit for one message. Use Continue to let me keep going, or raise the limit in AI → Activity & tools.", steps),
		Status:    "limit",
	})
}

func compactJSON(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if len(s) > 600 {
		s = s[:600] + "…"
	}
	return s
}

func (s *Service) waitApproval(ctx context.Context, req ApprovalRequest) (bool, error) {
	ch := make(chan bool, 1)
	s.mu.Lock()
	s.pending[req.CallID] = ch
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.pending, req.CallID)
		s.mu.Unlock()
	}()
	s.emitEvent("ai:approval", req)
	timer := time.NewTimer(10 * time.Minute)
	defer timer.Stop()
	select {
	case v := <-ch:
		return v, nil
	case <-ctx.Done():
		return false, ctx.Err()
	case <-timer.C:
		return false, errors.New("approval timed out")
	}
}

func resultError(msg string) string {
	b, _ := json.Marshal(map[string]any{"ok": false, "error": msg})
	return string(b)
}

func resultOK(data any) (string, json.RawMessage) {
	b, _ := json.Marshal(data)
	raw := json.RawMessage(b)
	wrapped, _ := json.Marshal(map[string]any{"ok": true, "data": data})
	return string(wrapped), raw
}

func extractEntityID(raw json.RawMessage) int64 {
	var probe struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &probe)
	return probe.ID
}

func (s *Service) handleToolCall(ctx context.Context, sess Session, call toolCall) (string, string) {
	name := call.Function.Name
	args := json.RawMessage(strings.TrimSpace(call.Function.Arguments))
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage(`{}`)
	}
	tool, found := s.registry.Get(name)
	if !found {
		msg := fmt.Sprintf("unknown tool %q", name)
		s.emitEvent("ai:tool", ToolEvent{SessionID: sess.ID, ToolName: name, Status: "error", Message: msg})
		return resultError(msg), "none"
	}

	var before json.RawMessage
	if tool.Kind != KindRead && tool.Snapshot != nil {
		if snap, err := tool.Snapshot(ctx, args); err == nil {
			before = snap
		}
	}

	needApproval := tool.Kind == KindDelete || (tool.Kind == KindWrite && !sess.AutoApprove)
	approval := "none"
	if needApproval {
		req := ApprovalRequest{
			CallID: call.ID, SessionID: sess.ID, ToolName: tool.Name, Module: tool.Module,
			Kind: string(tool.Kind), Summary: tool.Description, Args: args, Before: before,
		}
		approved, err := s.waitApproval(ctx, req)
		if err != nil || !approved {
			reason := "User rejected the action"
			if err != nil && !errors.Is(err, context.Canceled) {
				reason = err.Error()
			}
			_, _ = s.recordAudit(AuditEntry{
				Actor: "ai", SessionID: sess.ID, ToolName: tool.Name, Module: tool.Module, Kind: string(tool.Kind),
				ArgsJSON: string(args), BeforeJSON: string(before), Status: "rejected", Error: reason,
			})
			s.emitEvent("ai:tool", ToolEvent{SessionID: sess.ID, ToolName: tool.Name, Status: "rejected", Message: reason})
			return resultError(reason), "rejected"
		}
		approval = "approved"
	}

	res, err := tool.Handler(ctx, args)
	entityID := int64(0)
	if err != nil {
		_, _ = s.recordAudit(AuditEntry{
			Actor: "ai", SessionID: sess.ID, ToolName: tool.Name, Module: tool.Module, Kind: string(tool.Kind),
			ArgsJSON: string(args), BeforeJSON: string(before), Status: "error", Error: err.Error(),
		})
		s.emitEvent("ai:tool", ToolEvent{SessionID: sess.ID, ToolName: tool.Name, Status: "error", Message: err.Error()})
		return resultError(err.Error()), approval
	}
	resultText, after := resultOK(res)
	entityID = extractEntityID(after)
	if entityID == 0 {
		entityID = extractEntityID(args)
	}
	_, _ = s.recordAudit(AuditEntry{
		Actor: "ai", SessionID: sess.ID, ToolName: tool.Name, Module: tool.Module, Kind: string(tool.Kind),
		EntityID: entityID, ArgsJSON: string(args), BeforeJSON: string(before), AfterJSON: string(after), Status: "ok",
	})
	if tool.Kind == KindWrite || tool.Kind == KindDelete {
		action := "ai_updated"
		if tool.Kind == KindDelete {
			action = "ai_deleted"
		}
		s.notifyChanged(tool.Module, action, entityID)
	}
	s.emitEvent("ai:tool", ToolEvent{
		SessionID: sess.ID, ToolName: tool.Name, Status: "ok",
		Message: tool.Description,
	})
	return resultText, approval
}
