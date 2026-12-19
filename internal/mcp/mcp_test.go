package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"persona/internal/ai"
	"persona/internal/modules"
	"persona/internal/secrets"
	"persona/internal/store"
)

type fakeState struct {
	mu    sync.Mutex
	items map[int64]string
	next  int64
}

func registerFakeTools(reg *ai.Registry, st *fakeState) {
	st.items = map[int64]string{}
	reg.MustRegister(ai.Tool{
		Name: "fake_list", Module: "fake", Kind: ai.KindRead, Description: "List items.",
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			st.mu.Lock()
			defer st.mu.Unlock()
			out := []string{}
			for _, v := range st.items {
				out = append(out, v)
			}
			return out, nil
		},
	})
	reg.MustRegister(ai.Tool{
		Name: "fake_create", Module: "fake", Kind: ai.KindWrite, Description: "Create an item.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"name":{"type":"string"}}}`),
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			var in struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(args, &in)
			st.mu.Lock()
			defer st.mu.Unlock()
			st.next++
			st.items[st.next] = in.Name
			return map[string]any{"id": st.next, "name": in.Name}, nil
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var out struct {
				ID int64 `json:"id"`
			}
			_ = json.Unmarshal(after, &out)
			st.mu.Lock()
			defer st.mu.Unlock()
			delete(st.items, out.ID)
			return nil
		},
	})
	reg.MustRegister(ai.Tool{
		Name: "fake_delete", Module: "fake", Kind: ai.KindDelete, Description: "Delete an item.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"id":{"type":"integer"}}}`),
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			var in struct {
				ID int64 `json:"id"`
			}
			_ = json.Unmarshal(args, &in)
			st.mu.Lock()
			defer st.mu.Unlock()
			delete(st.items, in.ID)
			return map[string]any{"deleted": true, "id": in.ID}, nil
		},
	})
}

func newTestService(t *testing.T) (*Service, *ai.Service, *fakeState) {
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
	sec := secrets.New(filepath.Join(dir, "secrets.fallback"))
	aiSvc := ai.NewService(st, sec)
	state := &fakeState{}
	reg := ai.NewRegistry()
	registerFakeTools(reg, state)
	aiSvc.SetRegistry(reg)
	mcpSvc := NewService(st, sec, aiSvc, "test")
	modReg := modules.NewRegistry(ai.NewModule(aiSvc), NewModule(mcpSvc))
	if err := modReg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	if err := modReg.StartAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	return mcpSvc, aiSvc, state
}

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

func postMCP(t *testing.T, h http.Handler, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func rpc(t *testing.T, h http.Handler, token, method string, params any) rpcEnvelope {
	t.Helper()
	payload := map[string]any{"jsonrpc": "2.0", "id": 1, "method": method}
	if params != nil {
		payload["params"] = params
	}
	raw, _ := json.Marshal(payload)
	rec := postMCP(t, h, token, string(raw))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: want status 200, got %d: %s", method, rec.Code, rec.Body.String())
	}
	var env rpcEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("%s: bad response JSON: %v", method, err)
	}
	return env
}

func callTool(t *testing.T, h http.Handler, token, name string, args map[string]any) (string, bool) {
	t.Helper()
	env := rpc(t, h, token, "tools/call", map[string]any{"name": name, "arguments": args})
	if env.Error != nil {
		t.Fatalf("tools/call %s: RPC error %+v", name, env.Error)
	}
	var res struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(env.Result, &res); err != nil {
		t.Fatalf("tools/call %s: bad result: %v", name, err)
	}
	text := ""
	for _, c := range res.Content {
		text += c.Text
	}
	return text, res.IsError
}

func TestServerAuthReadOnlyAndAudit(t *testing.T) {
	svc, aiSvc, state := newTestService(t)
	status, err := svc.Status()
	if err != nil {
		t.Fatal(err)
	}
	if len(status.Token) != 64 {
		t.Fatalf("want 64-char token, got %d chars", len(status.Token))
	}
	if !strings.HasSuffix(status.URL, "/mcp") {
		t.Fatalf("unexpected URL %q", status.URL)
	}
	if !status.Enabled || status.ReadOnly {
		t.Fatalf("unexpected defaults: %+v", status)
	}
	h := svc.Handler()

	if rec := postMCP(t, h, "", `{"jsonrpc":"2.0","id":1,"method":"ping"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token: want 401, got %d", rec.Code)
	}
	if rec := postMCP(t, h, "wrong", `{"jsonrpc":"2.0","id":1,"method":"ping"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token: want 401, got %d", rec.Code)
	}

	init := rpc(t, h, status.Token, "initialize", map[string]any{"protocolVersion": "2025-03-26"})
	if init.Error != nil {
		t.Fatalf("initialize error: %+v", init.Error)
	}
	var initRes map[string]any
	_ = json.Unmarshal(init.Result, &initRes)
	if initRes["protocolVersion"] != "2025-03-26" {
		t.Fatalf("unexpected protocol version: %v", initRes["protocolVersion"])
	}
	if rec := postMCP(t, h, status.Token, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); rec.Code != http.StatusAccepted {
		t.Fatalf("notification: want 202, got %d", rec.Code)
	}

	list := rpc(t, h, status.Token, "tools/list", nil)
	var listRes struct {
		Tools []mcpToolDef `json:"tools"`
	}
	_ = json.Unmarshal(list.Result, &listRes)
	names := map[string]bool{}
	for _, tool := range listRes.Tools {
		names[tool.Name] = true
	}
	for _, want := range []string{"fake_list", "fake_create", "fake_delete"} {
		if !names[want] {
			t.Fatalf("tools/list missing %s: %v", want, names)
		}
	}

	text, isErr := callTool(t, h, status.Token, "fake_list", map[string]any{})
	if isErr || !strings.Contains(text, "[]") {
		t.Fatalf("fake_list: text=%q isErr=%v", text, isErr)
	}
	audit, _ := aiSvc.ListAudit(20)
	if len(audit) != 1 || audit[0].Actor != "mcp" || audit[0].ToolName != "fake_list" || audit[0].Status != "ok" {
		t.Fatalf("unexpected audit after read: %+v", audit)
	}

	// Read-only mode hides and blocks write and delete tools.
	if err := svc.SetReadOnly(true); err != nil {
		t.Fatal(err)
	}
	list = rpc(t, h, status.Token, "tools/list", nil)
	listRes.Tools = nil
	_ = json.Unmarshal(list.Result, &listRes)
	for _, tool := range listRes.Tools {
		if tool.Name != "fake_list" {
			t.Fatalf("read-only tools/list leaked %s", tool.Name)
		}
	}
	text, isErr = callTool(t, h, status.Token, "fake_create", map[string]any{"name": "nope"})
	if !isErr || !strings.Contains(text, "read-only") {
		t.Fatalf("read-only create: text=%q isErr=%v", text, isErr)
	}
	state.mu.Lock()
	if len(state.items) != 0 {
		t.Fatal("read-only mode allowed a write")
	}
	state.mu.Unlock()

	// Turn read-only off: write runs, is audited and can be undone.
	if err := svc.SetReadOnly(false); err != nil {
		t.Fatal(err)
	}
	text, isErr = callTool(t, h, status.Token, "fake_create", map[string]any{"name": "alpha"})
	if isErr || !strings.Contains(text, `"alpha"`) {
		t.Fatalf("create: text=%q isErr=%v", text, isErr)
	}
	state.mu.Lock()
	if state.items[1] != "alpha" {
		t.Fatalf("item not created: %+v", state.items)
	}
	state.mu.Unlock()
	audit, _ = aiSvc.ListAudit(20)
	if len(audit) != 2 {
		t.Fatalf("want 2 audit rows (blocked calls are call-log only), got %d", len(audit))
	}
	if audit[0].ToolName != "fake_create" || audit[0].Actor != "mcp" || !audit[0].CanUndo {
		t.Fatalf("unexpected create audit: %+v", audit[0])
	}
	if audit[1].ToolName != "fake_list" {
		t.Fatalf("unexpected read audit: %+v", audit[1])
	}
	if err := aiSvc.UndoAudit(audit[0].ID); err != nil {
		t.Fatal(err)
	}
	state.mu.Lock()
	if len(state.items) != 0 {
		t.Fatal("undo did not remove the item")
	}
	state.mu.Unlock()

	logs, err := svc.ListCallLog(20)
	if err != nil || len(logs) == 0 {
		t.Fatalf("call log: %v %+v", err, logs)
	}
	if logs[0].Source != "server" || logs[0].ToolName != "fake_create" || logs[0].Status != "ok" {
		t.Fatalf("unexpected newest call log: %+v", logs[0])
	}

	// Rotation invalidates the old token.
	newTok, err := svc.RotateToken()
	if err != nil || newTok == status.Token || len(newTok) != 64 {
		t.Fatalf("rotate token: %q %v", newTok, err)
	}
	if rec := postMCP(t, h, status.Token, `{"jsonrpc":"2.0","id":1,"method":"ping"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old token must fail after rotation, got %d", rec.Code)
	}
	if env := rpc(t, h, newTok, "ping", nil); env.Error != nil {
		t.Fatalf("new token ping failed: %+v", env.Error)
	}

	// Disabling the server blocks requests.
	if err := svc.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	if rec := postMCP(t, h, newTok, `{"jsonrpc":"2.0","id":1,"method":"ping"}`); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("disabled server: want 503, got %d", rec.Code)
	}
}

func TestClientHTTPServerDiscoveryAndTools(t *testing.T) {
	svc, aiSvc, _ := newTestService(t)
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.Unmarshal(body, &req)
		if len(bytes.TrimSpace(req.ID)) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "remote", "version": "1.0"},
			}
		case "tools/list":
			result = map[string]any{"tools": []any{
				map[string]any{
					"name": "echo", "description": "Echo text.",
					"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}},
					"annotations": map[string]any{"readOnlyHint": true},
				},
				map[string]any{
					"name": "save", "description": "Save text.",
					"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}},
				},
			}}
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &p)
			payload, _ := json.Marshal(map[string]any{"tool": p.Name, "args": p.Arguments})
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": string(payload)}}}
		default:
			http.Error(w, "unknown method", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
	defer remote.Close()

	created, err := svc.CreateServer(ServerInput{
		Name: "Remote Tools", Transport: "http", URL: remote.URL, Headers: map[string]string{"X-Test": "1"}, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := svc.TestServer(created.ID)
	if err != nil || !strings.Contains(msg, "2 tools") {
		t.Fatalf("test server: %q %v", msg, err)
	}
	tools, err := svc.DiscoverTools(created.ID)
	if err != nil || len(tools) != 2 {
		t.Fatalf("discover tools: %v %+v", err, tools)
	}

	readName := "mcp_remote_tools_echo"
	writeName := "mcp_remote_tools_save"
	readTool, ok := aiSvc.Tools().Get(readName)
	if !ok || readTool.Kind != ai.KindRead || readTool.Module != "mcp" {
		t.Fatalf("read tool not registered as expected: %+v %v", readTool, ok)
	}
	writeTool, ok := aiSvc.Tools().Get(writeName)
	if !ok || writeTool.Kind != ai.KindWrite {
		t.Fatalf("write tool not registered as expected: %+v %v", writeTool, ok)
	}
	out, err := readTool.Handler(context.Background(), json.RawMessage(`{"text":"hi"}`))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(out)
	if !strings.Contains(string(b), `"tool":"echo"`) || !strings.Contains(string(b), `"text":"hi"`) {
		t.Fatalf("unexpected remote tool result: %s", b)
	}
	logs, _ := svc.ListCallLog(10)
	if len(logs) == 0 || logs[0].Source != "client" || logs[0].ToolName != readName || logs[0].Status != "ok" {
		t.Fatalf("unexpected client call log: %+v", logs)
	}

	// Disabling one tool removes only that tool from the registry.
	if err := svc.SetToolEnabled(created.ID, "save", false); err != nil {
		t.Fatal(err)
	}
	if _, ok := aiSvc.Tools().Get(writeName); ok {
		t.Fatal("disabled tool is still registered")
	}
	if _, ok := aiSvc.Tools().Get(readName); !ok {
		t.Fatal("enabled tool missing after disabling another")
	}
	// Disabling the server removes all of its tools.
	if err := svc.SetServerEnabled(created.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, ok := aiSvc.Tools().Get(readName); ok {
		t.Fatal("disabled server tool is still registered")
	}
	if err := svc.SetToolEnabled(created.ID, "save", true); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetServerEnabled(created.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, ok := aiSvc.Tools().Get(writeName); !ok {
		t.Fatal("re-enabled server tool is missing")
	}
	if err := svc.DeleteServer(created.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := aiSvc.Tools().Get(writeName); ok {
		t.Fatal("deleted server tool is still registered")
	}
}

func TestHelperProcess(t *testing.T) {
	if os.Getenv("PERSONA_MCP_HELPER") != "1" {
		return
	}
	reader := bufio.NewReader(os.Stdin)
	for {
		line, err := reader.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) == 0 && err != nil {
			return
		}
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.Unmarshal(bytes.TrimSpace(line), &req)
		if len(bytes.TrimSpace(req.ID)) == 0 {
			continue
		}
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "helper", "version": "1.0"},
			}
		case "tools/list":
			result = map[string]any{"tools": []any{
				map[string]any{
					"name": "ping", "description": "Return pong.",
					"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
					"annotations": map[string]any{"readOnlyHint": true},
				},
			}}
		case "tools/call":
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "pong"}}}
		}
		resp, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
		_, _ = os.Stdout.Write(append(resp, '\n'))
	}
}

func TestClientStdioServer(t *testing.T) {
	svc, aiSvc, _ := newTestService(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateServer(ServerInput{
		Name: "Helper", Transport: "stdio", Command: exe,
		Args: []string{"-test.run=TestHelperProcess", "--"}, Env: map[string]string{"PERSONA_MCP_HELPER": "1"}, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := svc.TestServer(created.ID)
	if err != nil || !strings.Contains(msg, "1 tools") {
		t.Fatalf("stdio test server: %q %v", msg, err)
	}
	tools, err := svc.DiscoverTools(created.ID)
	if err != nil || len(tools) != 1 || tools[0].ToolName != "ping" {
		t.Fatalf("stdio discover: %v %+v", err, tools)
	}
	tool, ok := aiSvc.Tools().Get("mcp_helper_ping")
	if !ok || tool.Kind != ai.KindRead {
		t.Fatalf("stdio tool not registered: %+v %v", tool, ok)
	}
	out, err := tool.Handler(context.Background(), json.RawMessage(`{}`))
	if err != nil || out != "pong" {
		t.Fatalf("stdio call: %v %v", out, err)
	}
}

func TestLocalServerUnavailableHidesEndpointAndToken(t *testing.T) {
	svc, _, _ := newTestService(t)
	status, err := svc.Status()
	if err != nil {
		t.Fatal(err)
	}
	if !status.Available {
		t.Fatal("desktop/default MCP status should be available")
	}
	svc.SetLocalServerAvailable(false)
	status, err = svc.Status()
	if err != nil {
		t.Fatal(err)
	}
	if status.Available || status.Enabled || status.URL != "" || status.Token != "" {
		t.Fatalf("unavailable status leaked endpoint/token: %+v", status)
	}
	svc.SetLocalServerAvailable(true)
	status, err = svc.Status()
	if err != nil {
		t.Fatal(err)
	}
	if !status.Available || status.URL == "" || len(status.Token) != 64 {
		t.Fatalf("re-enabled status should be available: %+v", status)
	}
}
