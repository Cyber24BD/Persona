package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"persona/internal/modules"
	"persona/internal/secrets"
	"persona/internal/store"
)

type fakeProvider struct {
	mu    sync.Mutex
	steps []string // scripted responses: either "sse:<json>" or "text:<text>"
	reqs  int
	last  []requestMessage
}

func (f *fakeProvider) next(contentType, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.HasPrefix(body, "sse:") {
		f.steps = append(f.steps, "sse:"+body[4:])
	} else {
		f.steps = append(f.steps, "text:"+contentType+"|"+body)
	}
}

func (f *fakeProvider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var req chatRequest
	_ = json.Unmarshal(raw, &req)
	f.mu.Lock()
	f.reqs++
	f.last = req.Messages
	var step string
	if len(f.steps) > 0 {
		step = f.steps[0]
		f.steps = f.steps[1:]
	}
	f.mu.Unlock()
	switch {
	case strings.HasPrefix(step, "sse:"):
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, step[4:])
	case strings.HasPrefix(step, "text:"):
		rest := step[5:]
		parts := strings.SplitN(rest, "|", 2)
		w.Header().Set("Content-Type", parts[0])
		_, _ = io.WriteString(w, parts[1])
	default:
		http.Error(w, "no scripted response", http.StatusInternalServerError)
	}
}

func sseText(text string) string {
	b, _ := json.Marshal(text)
	return "sse:data: {\"choices\":[{\"delta\":{\"content\":" + string(b) + "}}]}\n\ndata: [DONE]\n\n"
}

func sseToolCall(id, name, args string) string {
	fn, _ := json.Marshal(map[string]any{"name": name, "arguments": args})
	chunk := fmt.Sprintf(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":%q,"type":"function","function":%s}]}}]}`, id, fn)
	return "sse:data: " + chunk + "\n\ndata: [DONE]\n\n"
}

type harness struct {
	svc      *Service
	store    *store.Store
	fake     *fakeProvider
	server   *httptest.Server
	provider Provider

	approvals chan ApprovalRequest
	deltas    chan string
	done      chan DoneEvent
}

func newHarness(t *testing.T) *harness {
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
	svc := NewService(st, secrets.New(filepath.Join(dir, "secrets.fallback")))
	if err := modules.NewRegistry(NewModule(svc)).ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	fake := &fakeProvider{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"data":[{"id":"auto"},{"id":"gpt-x","context_length":128000}]}`)
			return
		}
		fake.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)

	prov, err := svc.CreateProvider(ProviderInput{Name: "Fake", BaseURL: srv.URL + "/v1", DefaultModel: "auto", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{
		svc: svc, store: st, fake: fake, server: srv, provider: prov,
		approvals: make(chan ApprovalRequest, 8),
		deltas:    make(chan string, 64),
		done:      make(chan DoneEvent, 8),
	}
	svc.SetEmit(func(name string, payload any) {
		switch name {
		case "ai:approval":
			h.approvals <- payload.(ApprovalRequest)
		case "ai:delta":
			h.deltas <- payload.(DeltaEvent).Delta
		case "ai:done":
			h.done <- payload.(DoneEvent)
		}
	})
	return h
}

func (h *harness) waitDone(t *testing.T) DoneEvent {
	t.Helper()
	select {
	case d := <-h.done:
		return d
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for ai:done")
		return DoneEvent{}
	}
}

func (h *harness) waitApproval(t *testing.T) ApprovalRequest {
	t.Helper()
	select {
	case a := <-h.approvals:
		return a
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for approval request")
		return ApprovalRequest{}
	}
}

func TestProviderFetchAndKeyRoutePreset(t *testing.T) {
	h := newHarness(t)
	models, err := h.svc.FetchModels(h.provider.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 2 {
		t.Fatalf("want 2 models, got %d", len(models))
	}
	msg, err := h.svc.TestConnection(h.provider.ID)
	if err != nil || !strings.Contains(msg, "2 models") {
		t.Fatalf("test connection: %q %v", msg, err)
	}
	kr, err := h.svc.KeyRoutePreset()
	if err != nil {
		t.Fatal(err)
	}
	if kr.BaseURL != "http://127.0.0.1:11435/v1" || kr.DefaultModel != "auto" || !kr.IsKeyRoutePreset {
		t.Fatalf("unexpected preset: %+v", kr)
	}
	provs, _ := h.svc.ListProviders()
	if len(provs) != 2 {
		t.Fatalf("want 2 providers, got %d", len(provs))
	}
}

type fakeRecords struct {
	mu    sync.Mutex
	items map[int64]string
	next  int64
}

func registerFakeTools(reg *Registry, rec *fakeRecords) {
	rec.items = map[int64]string{}
	reg.MustRegister(Tool{
		Name: "things_list", Module: "fake", Kind: KindRead, Description: "List things.",
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			rec.mu.Lock()
			defer rec.mu.Unlock()
			out := []string{}
			for _, v := range rec.items {
				out = append(out, v)
			}
			return out, nil
		},
	})
	reg.MustRegister(Tool{
		Name: "things_create", Module: "fake", Kind: KindWrite, Description: "Create a thing.",
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			var in struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(args, &in)
			rec.mu.Lock()
			defer rec.mu.Unlock()
			rec.next++
			rec.items[rec.next] = in.Name
			return map[string]any{"id": rec.next, "name": in.Name}, nil
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var out struct {
				ID int64 `json:"id"`
			}
			_ = json.Unmarshal(after, &out)
			rec.mu.Lock()
			defer rec.mu.Unlock()
			delete(rec.items, out.ID)
			return nil
		},
	})
	reg.MustRegister(Tool{
		Name: "things_delete", Module: "fake", Kind: KindDelete, Description: "Delete a thing.",
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			var in struct {
				ID int64 `json:"id"`
			}
			_ = json.Unmarshal(args, &in)
			rec.mu.Lock()
			defer rec.mu.Unlock()
			if _, ok := rec.items[in.ID]; !ok {
				return nil, fmt.Errorf("thing %d not found", in.ID)
			}
			delete(rec.items, in.ID)
			return map[string]any{"deleted": true, "id": in.ID}, nil
		},
		Snapshot: func(ctx context.Context, args json.RawMessage) (json.RawMessage, error) {
			var in struct {
				ID int64 `json:"id"`
			}
			_ = json.Unmarshal(args, &in)
			rec.mu.Lock()
			defer rec.mu.Unlock()
			v, ok := rec.items[in.ID]
			if !ok {
				return nil, fmt.Errorf("thing %d not found", in.ID)
			}
			return json.Marshal(map[string]any{"id": in.ID, "name": v})
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var in struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			}
			if err := json.Unmarshal(before, &in); err != nil {
				return err
			}
			rec.mu.Lock()
			defer rec.mu.Unlock()
			rec.items[in.ID] = in.Name
			if in.ID > rec.next {
				rec.next = in.ID
			}
			return nil
		},
	})
}

func TestWriteApprovalAuditAndUndo(t *testing.T) {
	h := newHarness(t)
	rec := &fakeRecords{}
	registerFakeTools(h.svc.Tools(), rec)

	h.fake.next("", sseToolCall("call_1", "things_create", `{"name":"alpha"}`))
	h.fake.next("", sseText("Created alpha."))

	sess, err := h.svc.CreateSession(SessionInput{ProviderID: h.provider.ID, Model: "auto"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.SendMessage(sess.ID, "make a thing", ""); err != nil {
		t.Fatal(err)
	}
	req := h.waitApproval(t)
	if req.ToolName != "things_create" || req.Kind != "write" {
		t.Fatalf("unexpected approval: %+v", req)
	}
	rec.mu.Lock()
	if len(rec.items) != 0 {
		t.Fatal("write ran before approval")
	}
	rec.mu.Unlock()
	if err := h.svc.ApproveToolCall(req.CallID, true); err != nil {
		t.Fatal(err)
	}
	d := h.waitDone(t)
	if d.Error != "" || d.Stopped {
		t.Fatalf("unexpected done: %+v", d)
	}
	rec.mu.Lock()
	if rec.items[1] != "alpha" {
		t.Fatalf("thing not created: %+v", rec.items)
	}
	rec.mu.Unlock()

	// Second model request must include the tool call and its result.
	h.fake.mu.Lock()
	last := h.fake.last
	h.fake.mu.Unlock()
	foundAssistant, foundTool := false, false
	for _, m := range last {
		if m.Role == "assistant" && len(m.ToolCalls) == 1 && m.ToolCalls[0].Function.Name == "things_create" {
			foundAssistant = true
		}
		if m.Role == "tool" && m.ToolCallID == "call_1" && strings.Contains(m.Content, `"ok":true`) {
			foundTool = true
		}
	}
	if !foundAssistant || !foundTool {
		t.Fatalf("tool replay missing: assistant=%v tool=%v", foundAssistant, foundTool)
	}

	msgs, _ := h.svc.ListMessages(sess.ID)
	if len(msgs) < 4 {
		t.Fatalf("want at least 4 messages, got %d", len(msgs))
	}

	audit, err := h.svc.ListAudit(10)
	if err != nil || len(audit) != 1 {
		t.Fatalf("audit: %v %+v", err, audit)
	}
	a := audit[0]
	if a.ToolName != "things_create" || a.Status != "ok" || !a.CanUndo || a.EntityID != 1 {
		t.Fatalf("unexpected audit entry: %+v", a)
	}
	if err := h.svc.UndoAudit(a.ID); err != nil {
		t.Fatal(err)
	}
	rec.mu.Lock()
	if len(rec.items) != 0 {
		t.Fatal("undo did not remove the created thing")
	}
	rec.mu.Unlock()
	if err := h.svc.UndoAudit(a.ID); err == nil {
		t.Fatal("second undo must fail")
	}
	audit, _ = h.svc.ListAudit(10)
	if audit[0].UndoneAt == "" || audit[0].CanUndo {
		t.Fatalf("audit not marked undone: %+v", audit[0])
	}
}

func TestRejectedWriteDoesNotRun(t *testing.T) {
	h := newHarness(t)
	rec := &fakeRecords{}
	registerFakeTools(h.svc.Tools(), rec)
	h.fake.next("", sseToolCall("call_r", "things_create", `{"name":"beta"}`))
	h.fake.next("", sseText("Okay, I will not create it."))

	sess, _ := h.svc.CreateSession(SessionInput{ProviderID: h.provider.ID, Model: "auto"})
	if _, err := h.svc.SendMessage(sess.ID, "make beta", ""); err != nil {
		t.Fatal(err)
	}
	req := h.waitApproval(t)
	if err := h.svc.ApproveToolCall(req.CallID, false); err != nil {
		t.Fatal(err)
	}
	if d := h.waitDone(t); d.Error != "" {
		t.Fatalf("done error: %+v", d)
	}
	if len(rec.items) != 0 {
		t.Fatal("rejected write must not run")
	}
	audit, _ := h.svc.ListAudit(10)
	if len(audit) != 1 || audit[0].Status != "rejected" || audit[0].CanUndo {
		t.Fatalf("unexpected audit: %+v", audit)
	}
}

func TestDeleteAlwaysAsksEvenWithAutoApprove(t *testing.T) {
	h := newHarness(t)
	rec := &fakeRecords{}
	registerFakeTools(h.svc.Tools(), rec)
	rec.items[7] = "keep me"

	sess, _ := h.svc.CreateSession(SessionInput{ProviderID: h.provider.ID, Model: "auto", AutoApprove: true})
	h.fake.next("", sseToolCall("call_d1", "things_create", `{"name":"auto"}`))
	h.fake.next("", sseToolCall("call_d2", "things_delete", `{"id":7}`))
	h.fake.next("", sseText("Stopped the delete."))

	if _, err := h.svc.SendMessage(sess.ID, "auto create then delete 7", ""); err != nil {
		t.Fatal(err)
	}
	// The write must run without approval because auto-approve is on.
	req := h.waitApproval(t)
	if req.ToolName != "things_delete" || req.Kind != "delete" {
		t.Fatalf("expected delete approval, got %+v", req)
	}
	rec.mu.Lock()
	if _, ok := rec.items[1]; !ok {
		t.Fatal("auto-approved write did not run")
	}
	if _, ok := rec.items[7]; !ok {
		t.Fatal("delete ran before approval")
	}
	rec.mu.Unlock()
	if err := h.svc.ApproveToolCall(req.CallID, false); err != nil {
		t.Fatal(err)
	}
	if d := h.waitDone(t); d.Error != "" || d.Stopped {
		t.Fatalf("unexpected done: %+v", d)
	}
	rec.mu.Lock()
	if _, ok := rec.items[7]; !ok {
		t.Fatal("rejected delete must keep the thing")
	}
	rec.mu.Unlock()
	audit, _ := h.svc.ListAudit(10)
	if len(audit) != 2 {
		t.Fatalf("want 2 audit rows, got %d", len(audit))
	}
	if audit[0].ToolName != "things_delete" || audit[0].Status != "rejected" {
		t.Fatalf("unexpected newest audit: %+v", audit[0])
	}
	if audit[1].ToolName != "things_create" || audit[1].Status != "ok" {
		t.Fatalf("unexpected older audit: %+v", audit[1])
	}
}

func TestDeleteUndoRestoresRecord(t *testing.T) {
	h := newHarness(t)
	rec := &fakeRecords{}
	registerFakeTools(h.svc.Tools(), rec)
	rec.items[3] = "precious"

	sess, _ := h.svc.CreateSession(SessionInput{ProviderID: h.provider.ID, Model: "auto"})
	h.fake.next("", sseToolCall("call_del", "things_delete", `{"id":3}`))
	h.fake.next("", sseText("Deleted."))

	if _, err := h.svc.SendMessage(sess.ID, "delete 3", ""); err != nil {
		t.Fatal(err)
	}
	req := h.waitApproval(t)
	if err := h.svc.ApproveToolCall(req.CallID, true); err != nil {
		t.Fatal(err)
	}
	if d := h.waitDone(t); d.Error != "" {
		t.Fatalf("done error: %+v", d)
	}
	rec.mu.Lock()
	if _, ok := rec.items[3]; ok {
		t.Fatal("thing was not deleted")
	}
	rec.mu.Unlock()
	audit, _ := h.svc.ListAudit(10)
	if len(audit) != 1 || audit[0].Kind != "delete" || !audit[0].CanUndo {
		t.Fatalf("unexpected audit: %+v", audit)
	}
	if err := h.svc.UndoAudit(audit[0].ID); err != nil {
		t.Fatal(err)
	}
	rec.mu.Lock()
	if rec.items[3] != "precious" {
		t.Fatalf("delete undo did not restore the record: %+v", rec.items)
	}
	rec.mu.Unlock()
}

func TestStreamingDeltasAndStop(t *testing.T) {
	h := newHarness(t)
	sess, _ := h.svc.CreateSession(SessionInput{ProviderID: h.provider.ID, Model: "auto"})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		for i := 0; i < 50; i++ {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(30 * time.Millisecond):
				_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"x\"}}]}\n\n")
				w.(http.Flusher).Flush()
			}
		}
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer slow.Close()
	if err := h.svc.SetModelEnabled(h.provider.ID, "auto", true, true); err != nil {
		t.Fatal(err)
	}
	// Point the provider at the slow server.
	if _, err := h.svc.UpdateProvider(ProviderInput{ID: h.provider.ID, Name: "Fake", BaseURL: slow.URL + "/v1", DefaultModel: "auto", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.SendMessage(sess.ID, "stream please", ""); err != nil {
		t.Fatal(err)
	}
	select {
	case d := <-h.deltas:
		if d != "x" {
			t.Fatalf("unexpected delta %q", d)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no streamed delta")
	}
	h.svc.StopChat(sess.ID)
	d := h.waitDone(t)
	if !d.Stopped {
		t.Fatalf("expected stopped done, got %+v", d)
	}
}

func TestModelLiveChecksAndStepLimit(t *testing.T) {
	h := newHarness(t)
	if got := h.svc.MaxSteps(); got != DefaultMaxSteps {
		t.Fatalf("default max steps = %d, want %d", got, DefaultMaxSteps)
	}
	if _, err := h.svc.SetMaxSteps(0); err == nil {
		t.Fatal("expected an error for 0 steps")
	}
	if _, err := h.svc.SetMaxSteps(250); err == nil {
		t.Fatal("expected an error above 200 steps")
	}
	if n, err := h.svc.SetMaxSteps(120); err != nil || n != 120 || h.svc.MaxSteps() != 120 {
		t.Fatalf("SetMaxSteps(120) = %d, %v; max = %d", n, err, h.svc.MaxSteps())
	}

	h.fake.next("application/json", `{"choices":[{"message":{"content":"Persona connection OK"}}]}`)
	res, err := h.svc.TestModel(h.provider.ID, "gpt-x", "text")
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || !strings.Contains(res.Reply, "connection OK") {
		t.Fatalf("text test failed: %+v", res)
	}

	h.fake.next("application/json", `{"choices":[{"message":{"content":"","tool_calls":[{"id":"c1","type":"function","function":{"name":"persona_probe","arguments":"{\"ping\":\"pong\"}"}}]}}]}`)
	res, err = h.svc.TestModel(h.provider.ID, "gpt-x", "tool")
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.ToolName != probeToolName || !strings.Contains(res.ToolArgs, "pong") {
		t.Fatalf("tool test failed: %+v", res)
	}

	// A model that answers with plain text fails the tool check even after the forced retry.
	h.fake.next("application/json", `{"choices":[{"message":{"content":"hello"}}]}`)
	h.fake.next("application/json", `{"choices":[{"message":{"content":"hello again"}}]}`)
	res, err = h.svc.TestModel(h.provider.ID, "gpt-x", "tool")
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Fatalf("expected tool test failure: %+v", res)
	}
	h.fake.next("application/json", `{"choices":[{"message":{"content":"Persona connection OK"}}]}`)
	res, err = h.svc.TestModel(h.provider.ID, "", "text")
	if err != nil || !res.OK || res.Model != "auto" {
		t.Fatalf("empty model should fall back to the provider default: %+v, %v", res, err)
	}
}
