package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"persona/internal/ai"
)

const mcpProtocolVersion = "2025-03-26"

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpToolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// Handler returns the Streamable HTTP MCP endpoint at /mcp.
func (s *Service) Handler() http.Handler {
	return http.HandlerFunc(s.serveMCP)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func rawID(id json.RawMessage) json.RawMessage {
	if len(bytes.TrimSpace(id)) == 0 {
		return json.RawMessage("null")
	}
	return id
}

func writeRPCResult(w http.ResponseWriter, id json.RawMessage, result any) {
	writeJSON(w, http.StatusOK, map[string]any{
		"jsonrpc": "2.0",
		"id":      rawID(id),
		"result":  result,
	})
}

func writeRPCError(w http.ResponseWriter, id json.RawMessage, code int, msg string) {
	writeJSON(w, http.StatusOK, map[string]any{
		"jsonrpc": "2.0",
		"id":      rawID(id),
		"error":   rpcError{Code: code, Message: msg},
	})
}

func (s *Service) serveMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "use POST for MCP requests"})
		return
	}
	if !s.enabled() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "the MCP server is disabled"})
		return
	}
	tok, err := s.ensureToken()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not read the MCP token"})
		return
	}
	if !tokenEqual(bearerFrom(r.Header.Get("Authorization")), tok) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="persona"`)
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "missing or invalid bearer token"})
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 16*1024*1024))
	if err != nil {
		writeRPCError(w, nil, -32700, "could not read the request body")
		return
	}
	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeRPCError(w, nil, -32700, "parse error")
		return
	}
	isNotification := len(bytes.TrimSpace(req.ID)) == 0 || string(bytes.TrimSpace(req.ID)) == "null"

	switch req.Method {
	case "initialize":
		if isNotification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		pv := strings.TrimSpace(p.ProtocolVersion)
		if pv == "" {
			pv = mcpProtocolVersion
		}
		writeRPCResult(w, req.ID, map[string]any{
			"protocolVersion": pv,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "persona", "version": s.version},
		})
	case "notifications/initialized", "notifications/cancelled", "notifications/roots/list_changed":
		w.WriteHeader(http.StatusAccepted)
	case "ping":
		if isNotification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeRPCResult(w, req.ID, map[string]any{})
	case "tools/list":
		if isNotification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeRPCResult(w, req.ID, map[string]any{"tools": s.mcpTools()})
	case "tools/call":
		if isNotification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeRPCResult(w, req.ID, s.callMCPTool(r.Context(), req.Params))
	default:
		if isNotification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeRPCError(w, req.ID, -32601, "method not found: "+req.Method)
	}
}

// mcpTools maps the shared registry to MCP tool definitions, filtered by
// read-only mode.
func (s *Service) mcpTools() []mcpToolDef {
	tools := s.ai.Tools().List()
	readOnly := s.readonly()
	out := make([]mcpToolDef, 0, len(tools))
	for _, t := range tools {
		if readOnly && t.Kind != ai.KindRead {
			continue
		}
		schema := t.InputSchema
		if len(schema) == 0 || !json.Valid(schema) {
			schema = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		out = append(out, mcpToolDef{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: schema,
		})
	}
	return out
}

func toolErrorResult(msg string) map[string]any {
	return map[string]any{
		"content": []map[string]string{{"type": "text", "text": msg}},
		"isError": true,
	}
}

func (s *Service) callMCPTool(ctx context.Context, params json.RawMessage) map[string]any {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil || strings.TrimSpace(p.Name) == "" {
		return toolErrorResult("invalid tool call parameters")
	}
	name := strings.TrimSpace(p.Name)
	tool, ok := s.ai.Tools().Get(name)
	if !ok {
		s.logCall("server", name, "", "error", 0, "unknown tool")
		return toolErrorResult("unknown tool " + name)
	}
	if s.readonly() && tool.Kind != ai.KindRead {
		s.logCall("server", name, "", "blocked", 0, "read-only mode")
		return toolErrorResult("The MCP server is in read-only mode. Write and delete tools are blocked.")
	}
	args := bytes.TrimSpace(p.Arguments)
	if len(args) == 0 || string(args) == "null" {
		args = []byte("{}")
	}
	if !json.Valid(args) {
		return toolErrorResult("arguments must be valid JSON")
	}
	start := time.Now()
	data, err := s.ai.Invoke(ctx, "mcp", name, json.RawMessage(args))
	dur := time.Since(start)
	if err != nil {
		s.logCall("server", name, "", "error", dur, err.Error())
		return toolErrorResult(err.Error())
	}
	s.logCall("server", name, "", "ok", dur, "")
	return map[string]any{
		"content": []map[string]string{{"type": "text", "text": string(data)}},
	}
}
