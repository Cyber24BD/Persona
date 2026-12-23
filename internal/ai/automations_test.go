package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"persona/internal/modules"
	"persona/internal/secrets"
	"persona/internal/store"
)

// --- Scripted OpenAI-compatible provider that records requests ---

type autoProviderRequest struct {
	Model    string
	Tools    []chatTool
	Messages []requestMessage
}

type autoScriptedProvider struct {
	mu       sync.Mutex
	steps    []string
	requests []autoProviderRequest
}

func (p *autoScriptedProvider) next(contentType, body string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if strings.HasPrefix(body, "sse:") {
		p.steps = append(p.steps, "sse:"+body[4:])
	} else {
		p.steps = append(p.steps, "text:"+contentType+"|"+body)
	}
}

func (p *autoScriptedProvider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var req chatRequest
	_ = json.Unmarshal(raw, &req)
	p.mu.Lock()
	p.requests = append(p.requests, autoProviderRequest{Model: req.Model, Tools: req.Tools, Messages: req.Messages})
	var step string
	if len(p.steps) > 0 {
		step = p.steps[0]
		p.steps = p.steps[1:]
	}
	p.mu.Unlock()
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

func (p *autoScriptedProvider) snapshot() []autoProviderRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]autoProviderRequest, len(p.requests))
	copy(out, p.requests)
	return out
}

func (p *autoScriptedProvider) requestCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.requests)
}

// --- Test environment ---

type autoChange struct {
	module string
	action string
	id     int64
}

type autoEnv struct {
	svc      *Service
	store    *store.Store
	provider *autoScriptedProvider
	server   *httptest.Server
	prov     Provider

	emitMu       sync.Mutex
	eventNames   []string
	resultEvents []AutomationResult
	changeMu     sync.Mutex
	changes      []autoChange
}

func newAutoEnv(t *testing.T) *autoEnv {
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
	svc := NewService(st, secrets.NewFallback(filepath.Join(dir, "secrets.fallback")))
	if err := modules.NewRegistry(NewModule(svc)).ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	fake := &autoScriptedProvider{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"data":[{"id":"auto"},{"id":"gpt-x","context_length":128000}]}`)
			return
		}
		fake.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	e := &autoEnv{svc: svc, store: st, provider: fake, server: srv}
	svc.SetEmit(func(name string, payload any) {
		e.emitMu.Lock()
		e.eventNames = append(e.eventNames, name)
		if name == "automation:result" {
			if res, ok := payload.(AutomationResult); ok {
				e.resultEvents = append(e.resultEvents, res)
			}
		}
		e.emitMu.Unlock()
	})
	svc.SetChangedHook(func(module, action string, id int64) {
		e.changeMu.Lock()
		e.changes = append(e.changes, autoChange{module: module, action: action, id: id})
		e.changeMu.Unlock()
	})
	prov, err := svc.CreateProvider(ProviderInput{Name: "Fake", BaseURL: srv.URL + "/v1", DefaultModel: "auto", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	e.prov = prov
	return e
}

func (e *autoEnv) resultEventSnapshot() []AutomationResult {
	e.emitMu.Lock()
	defer e.emitMu.Unlock()
	out := make([]AutomationResult, len(e.resultEvents))
	copy(out, e.resultEvents)
	return out
}

func (e *autoEnv) changesSnapshot() []autoChange {
	e.changeMu.Lock()
	defer e.changeMu.Unlock()
	out := make([]autoChange, len(e.changes))
	copy(out, e.changes)
	return out
}

func (e *autoEnv) clearChanges() {
	e.changeMu.Lock()
	e.changes = nil
	e.changeMu.Unlock()
}

func autoBaseInput(name string) AutomationInput {
	return AutomationInput{
		Name:                name,
		Prompt:              "Summarize today.",
		ScheduleKind:        "daily",
		TimeOfDay:           "08:00",
		Weekday:             0,
		DayOfMonth:          1,
		ApprovalPolicy:      "read_only",
		DeliverNotification: true,
		DeliverToday:        true,
		DeliverJournal:      false,
		Enabled:             true,
	}
}

func autoAt(y int, m time.Month, d, hour, minute int) time.Time {
	return time.Date(y, m, d, hour, minute, 0, 0, time.Local)
}

// --- Fake tools with snapshots and undo ---

type autoFakeRecords struct {
	mu    sync.Mutex
	items map[int64]string
	next  int64
}

func autoFakeToolError(format string, args ...any) error {
	return fmt.Errorf(format, args...)
}

func registerAutoFakeTools(reg *Registry, rec *autoFakeRecords) {
	reg.MustRegister(Tool{
		Name: "things_list", Module: "auto_fake", Kind: KindRead, Description: "List things.",
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			rec.mu.Lock()
			defer rec.mu.Unlock()
			out := make([]map[string]any, 0, len(rec.items))
			for id, name := range rec.items {
				out = append(out, map[string]any{"id": id, "name": name})
			}
			return out, nil
		},
	})
	reg.MustRegister(Tool{
		Name: "things_create", Module: "auto_fake", Kind: KindWrite, Description: "Create a thing.",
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
		Name: "things_update", Module: "auto_fake", Kind: KindWrite, Description: "Update a thing.",
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			var in struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			}
			_ = json.Unmarshal(args, &in)
			rec.mu.Lock()
			defer rec.mu.Unlock()
			if _, ok := rec.items[in.ID]; !ok {
				return nil, autoFakeToolError("thing %d not found", in.ID)
			}
			rec.items[in.ID] = in.Name
			return map[string]any{"id": in.ID, "name": in.Name}, nil
		},
		Snapshot: func(ctx context.Context, args json.RawMessage) (json.RawMessage, error) {
			var in struct {
				ID int64 `json:"id"`
			}
			_ = json.Unmarshal(args, &in)
			rec.mu.Lock()
			defer rec.mu.Unlock()
			name, ok := rec.items[in.ID]
			if !ok {
				return nil, autoFakeToolError("thing %d not found", in.ID)
			}
			return json.Marshal(map[string]any{"id": in.ID, "name": name})
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var prev struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			}
			if err := json.Unmarshal(before, &prev); err != nil {
				return err
			}
			rec.mu.Lock()
			defer rec.mu.Unlock()
			if _, ok := rec.items[prev.ID]; !ok {
				return autoFakeToolError("thing %d not found", prev.ID)
			}
			rec.items[prev.ID] = prev.Name
			return nil
		},
	})
	reg.MustRegister(Tool{
		Name: "things_delete", Module: "auto_fake", Kind: KindDelete, Description: "Delete a thing.",
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			var in struct {
				ID int64 `json:"id"`
			}
			_ = json.Unmarshal(args, &in)
			rec.mu.Lock()
			defer rec.mu.Unlock()
			if _, ok := rec.items[in.ID]; !ok {
				return nil, autoFakeToolError("thing %d not found", in.ID)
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
			name, ok := rec.items[in.ID]
			if !ok {
				return nil, autoFakeToolError("thing %d not found", in.ID)
			}
			return json.Marshal(map[string]any{"id": in.ID, "name": name})
		},
		Undo: func(ctx context.Context, before, after json.RawMessage) error {
			var prev struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			}
			if err := json.Unmarshal(before, &prev); err != nil {
				return err
			}
			rec.mu.Lock()
			defer rec.mu.Unlock()
			rec.items[prev.ID] = prev.Name
			return nil
		},
	})
}

func toolNames(tools []chatTool) map[string]bool {
	out := map[string]bool{}
	for _, t := range tools {
		out[t.Function.Name] = true
	}
	return out
}

// --- Tests ---

func TestAutomationCRUDAndValidation(t *testing.T) {
	e := newAutoEnv(t)
	ski := func(in AutomationInput) AutomationInput {
		in.ProviderID = e.prov.ID
		return in
	}

	invalid := []struct {
		name string
		in   AutomationInput
	}{
		{"empty-name", ski(AutomationInput{Name: "  ", Prompt: "x", DeliverToday: true, Enabled: true})},
		{"long-name", ski(AutomationInput{Name: strings.Repeat("a", 121), Prompt: "x", DeliverToday: true, Enabled: true})},
		{"empty-prompt", ski(AutomationInput{Name: "x", Prompt: "  ", DeliverToday: true, Enabled: true})},
		{"long-prompt", ski(AutomationInput{Name: "x", Prompt: strings.Repeat("p", 40001), DeliverToday: true, Enabled: true})},
		{"bad-schedule", ski(AutomationInput{Name: "x", Prompt: "x", ScheduleKind: "hourly", DeliverToday: true, Enabled: true})},
		{"bad-time-25", ski(AutomationInput{Name: "x", Prompt: "x", TimeOfDay: "25:00", DeliverToday: true, Enabled: true})},
		{"bad-time-60", ski(AutomationInput{Name: "x", Prompt: "x", TimeOfDay: "08:60", DeliverToday: true, Enabled: true})},
		{"bad-time-short", ski(AutomationInput{Name: "x", Prompt: "x", TimeOfDay: "8:5", DeliverToday: true, Enabled: true})},
		{"bad-time-alpha", ski(AutomationInput{Name: "x", Prompt: "x", TimeOfDay: "ab:cd", DeliverToday: true, Enabled: true})},
		{"weekday-negative", ski(AutomationInput{Name: "x", Prompt: "x", Weekday: -1, DeliverToday: true, Enabled: true})},
		{"weekday-seven", ski(AutomationInput{Name: "x", Prompt: "x", Weekday: 7, DeliverToday: true, Enabled: true})},
		{"day-32", ski(AutomationInput{Name: "x", Prompt: "x", DayOfMonth: 32, DeliverToday: true, Enabled: true})},
		{"day-negative", ski(AutomationInput{Name: "x", Prompt: "x", DayOfMonth: -1, DeliverToday: true, Enabled: true})},
		{"provider-negative", AutomationInput{Name: "x", Prompt: "x", ProviderID: -1, DeliverToday: true, Enabled: true}},
		{"provider-missing", AutomationInput{Name: "x", Prompt: "x", ProviderID: 99999, DeliverToday: true, Enabled: true}},
		{"long-model", ski(AutomationInput{Name: "x", Prompt: "x", Model: strings.Repeat("m", 201), DeliverToday: true, Enabled: true})},
		{"bad-policy", ski(AutomationInput{Name: "x", Prompt: "x", ApprovalPolicy: "allow_all", DeliverToday: true, Enabled: true})},
		{"no-delivery", ski(AutomationInput{Name: "x", Prompt: "x", Enabled: true})},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := e.svc.SaveAutomation(tc.in); err == nil {
				t.Fatalf("expected validation error for %+v", tc.in)
			}
		})
	}
	if list, _ := e.svc.ListAutomations(); len(list) != 0 {
		t.Fatalf("invalid saves must not create rows, got %d", len(list))
	}
	if _, err := e.svc.SaveAutomation(AutomationInput{ID: 999, Name: "x", Prompt: "x", DeliverToday: true, Enabled: true}); err == nil {
		t.Fatal("updating a missing automation must fail")
	}

	// Sensible defaults are applied on create.
	def, err := e.svc.SaveAutomation(AutomationInput{Name: "Defaults", Prompt: "Do it.", DeliverToday: true, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if def.ScheduleKind != "daily" || def.TimeOfDay != "08:00" || def.DayOfMonth != 1 ||
		def.ApprovalPolicy != "read_only" || def.Weekday != 0 || def.ProviderID != 0 || def.Model != "" {
		t.Fatalf("unexpected defaults: %+v", def)
	}
	if def.ID <= 0 || def.CreatedAt == "" || def.UpdatedAt == "" || def.NextRunAt == "" {
		t.Fatalf("unexpected created automation: %+v", def)
	}

	// Full create with all schedule fields.
	in := AutomationInput{
		Name: "Weekly review prep", Prompt: "Prepare my weekly review.", ScheduleKind: "weekly",
		TimeOfDay: "09:30", Weekday: 3, DayOfMonth: 15, ProviderID: e.prov.ID, Model: " gpt-x ",
		ApprovalPolicy: "auto_approve", DeliverNotification: true, DeliverToday: false,
		DeliverJournal: true, Enabled: true,
	}
	a, err := e.svc.SaveAutomation(in)
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "Weekly review prep" || a.ScheduleKind != "weekly" || a.TimeOfDay != "09:30" ||
		a.Weekday != 3 || a.DayOfMonth != 15 || a.ProviderID != e.prov.ID || a.Model != "gpt-x" ||
		a.ApprovalPolicy != "auto_approve" || !a.DeliverNotification || a.DeliverToday || !a.DeliverJournal || !a.Enabled {
		t.Fatalf("unexpected created automation: %+v", a)
	}
	if _, err := time.ParseInLocation(automationNextRunLayout, a.NextRunAt, time.Local); err != nil {
		t.Fatalf("nextRunAt %q is not parseable: %v", a.NextRunAt, err)
	}
	got, err := e.svc.GetAutomation(a.ID)
	if err != nil || got.Name != a.Name || got.NextRunAt != a.NextRunAt {
		t.Fatalf("GetAutomation mismatch: %+v, %v", got, err)
	}
	list, err := e.svc.ListAutomations()
	if err != nil || len(list) != 2 {
		t.Fatalf("ListAutomations: %d, %v", len(list), err)
	}

	// Update all editable fields; created_at is preserved and last_slot untouched.
	upd := AutomationInput{
		ID: a.ID, Name: "Monthly review prep", Prompt: "Prepare the month.", ScheduleKind: "monthly",
		TimeOfDay: "23:15", Weekday: 1, DayOfMonth: 31, ProviderID: 0, Model: "",
		ApprovalPolicy: "read_only", DeliverNotification: true, DeliverToday: true,
		DeliverJournal: true, Enabled: false,
	}
	updated, err := e.svc.SaveAutomation(upd)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Monthly review prep" || updated.ScheduleKind != "monthly" || updated.TimeOfDay != "23:15" ||
		updated.Weekday != 1 || updated.DayOfMonth != 31 || updated.ProviderID != 0 || updated.Model != "" ||
		updated.ApprovalPolicy != "read_only" || !updated.DeliverToday || !updated.DeliverJournal || updated.Enabled {
		t.Fatalf("unexpected updated automation: %+v", updated)
	}
	if updated.CreatedAt != a.CreatedAt {
		t.Fatalf("created_at changed: %q -> %q", a.CreatedAt, updated.CreatedAt)
	}
	if updated.NextRunAt != "" {
		t.Fatalf("disabled automation should have empty nextRunAt, got %q", updated.NextRunAt)
	}
	upd.Enabled = true
	updated, err = e.svc.SaveAutomation(upd)
	if err != nil || updated.NextRunAt == "" {
		t.Fatalf("re-enabled automation missing nextRunAt: %+v, %v", updated, err)
	}

	// Single-digit hour is normalized to HH:MM.
	tod, err := e.svc.SaveAutomation(AutomationInput{Name: "Morning", Prompt: "x", TimeOfDay: "7:05", DeliverToday: true, Enabled: true})
	if err != nil || tod.TimeOfDay != "07:05" {
		t.Fatalf("expected normalized time 07:05, got %+v, %v", tod, err)
	}

	if err := e.svc.DeleteAutomation(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.GetAutomation(a.ID); err == nil {
		t.Fatal("deleted automation should not be readable")
	}
	if err := e.svc.DeleteAutomation(a.ID); err == nil {
		t.Fatal("deleting a missing automation must fail")
	}
}

func TestAutomationScheduleLogic(t *testing.T) {
	base := Automation{Enabled: true, ScheduleKind: "daily", TimeOfDay: "08:00"}
	with := func(kind string, weekday, day int, slot string) Automation {
		a := base
		a.ScheduleKind = kind
		a.Weekday = weekday
		a.DayOfMonth = day
		a.LastSlot = slot
		return a
	}

	// Daily
	daily := base
	if !AutomationIsDue(daily, autoAt(2026, 12, 23, 8, 0)) {
		t.Fatal("daily should be due at 08:00")
	}
	if !AutomationIsDue(daily, autoAt(2026, 12, 23, 23, 59)) {
		t.Fatal("daily should stay due late in the day")
	}
	if AutomationIsDue(daily, autoAt(2026, 12, 23, 7, 59)) {
		t.Fatal("daily must not be due before its time")
	}
	claimed := with("daily", 0, 1, "2026-12-23")
	if AutomationIsDue(claimed, autoAt(2026, 12, 23, 9, 0)) {
		t.Fatal("daily must not fire twice in the same slot")
	}
	if AutomationSlot(claimed, autoAt(2026, 12, 23, 9, 0)) != "2026-12-23" {
		t.Fatalf("unexpected daily slot %q", AutomationSlot(claimed, autoAt(2026, 12, 23, 9, 0)))
	}
	disabled := with("daily", 0, 1, "")
	disabled.Enabled = false
	if AutomationIsDue(disabled, autoAt(2026, 12, 23, 12, 0)) {
		t.Fatal("disabled automation must never be due")
	}

	// Weekdays (Mon-Fri)
	weekdays := with("weekdays", 0, 1, "")
	if !AutomationIsDue(weekdays, autoAt(2026, 12, 23, 9, 0)) { // Wednesday
		t.Fatal("weekdays should fire on Wednesday")
	}
	if !AutomationIsDue(weekdays, autoAt(2026, 12, 28, 9, 0)) { // Monday
		t.Fatal("weekdays should fire on Monday")
	}
	if AutomationIsDue(weekdays, autoAt(2026, 12, 26, 9, 0)) { // Saturday
		t.Fatal("weekdays must not fire on Saturday")
	}
	if AutomationIsDue(weekdays, autoAt(2026, 12, 27, 9, 0)) { // Sunday
		t.Fatal("weekdays must not fire on Sunday")
	}

	// Weekly on Wednesday (3). A missed Wednesday is not caught up on Thursday.
	weekly := with("weekly", 3, 1, "")
	if !AutomationIsDue(weekly, autoAt(2026, 12, 23, 8, 0)) {
		t.Fatal("weekly Wednesday should be due on Wednesday")
	}
	if AutomationIsDue(weekly, autoAt(2026, 12, 24, 10, 0)) {
		t.Fatal("weekly must not catch up on Thursday")
	}
	weeklyClaimed := with("weekly", 3, 1, "2026-12-23")
	if AutomationIsDue(weeklyClaimed, autoAt(2026, 12, 23, 10, 0)) {
		t.Fatal("weekly must not fire twice on the same day")
	}
	if !AutomationIsDue(weeklyClaimed, autoAt(2026, 12, 30, 8, 0)) {
		t.Fatal("weekly should fire again the next Wednesday")
	}

	// Monthly with clamping: day 31 -> Feb 28 (2026), Feb 29 (2028 leap), Apr 30.
	monthly := with("monthly", 0, 31, "")
	if !AutomationIsDue(monthly, autoAt(2026, 1, 31, 8, 0)) {
		t.Fatal("monthly 31 should fire on Jan 31")
	}
	if AutomationIsDue(monthly, autoAt(2026, 1, 30, 8, 0)) {
		t.Fatal("monthly 31 must not fire on Jan 30")
	}
	if !AutomationIsDue(monthly, autoAt(2026, 2, 28, 8, 0)) {
		t.Fatal("monthly 31 should clamp to Feb 28 in 2026")
	}
	if AutomationIsDue(monthly, autoAt(2026, 2, 27, 8, 0)) {
		t.Fatal("monthly 31 must not fire on Feb 27")
	}
	if !AutomationIsDue(monthly, autoAt(2028, 2, 29, 8, 0)) {
		t.Fatal("monthly 31 should clamp to Feb 29 in a leap year")
	}
	if AutomationIsDue(monthly, autoAt(2028, 2, 28, 8, 0)) {
		t.Fatal("monthly 31 must not fire on Feb 28 in a leap year")
	}
	if !AutomationIsDue(monthly, autoAt(2026, 4, 30, 8, 0)) {
		t.Fatal("monthly 31 should clamp to Apr 30")
	}
	if AutomationIsDue(monthly, autoAt(2026, 5, 1, 8, 0)) {
		t.Fatal("monthly must not catch up on the next day after a missed slot")
	}
	if AutomationSlot(monthly, autoAt(2026, 2, 28, 8, 0)) != "2026-02" {
		t.Fatalf("unexpected monthly slot %q", AutomationSlot(monthly, autoAt(2026, 2, 28, 8, 0)))
	}
	monthlyClaimed := with("monthly", 0, 31, "2026-02")
	if AutomationIsDue(monthlyClaimed, autoAt(2026, 2, 28, 9, 0)) {
		t.Fatal("monthly must fire only once per month slot")
	}
	if !AutomationIsDue(monthlyClaimed, autoAt(2026, 3, 31, 8, 0)) {
		t.Fatal("monthly should fire again next month")
	}
	monthly15 := with("monthly", 0, 15, "")
	if !AutomationIsDue(monthly15, autoAt(2026, 2, 15, 8, 0)) {
		t.Fatal("monthly 15 should fire on Feb 15")
	}
	if AutomationIsDue(monthly15, autoAt(2026, 2, 28, 8, 0)) {
		t.Fatal("monthly 15 must not fire on Feb 28")
	}

	// NextRunAt calculations.
	at := func(y int, m time.Month, d, h, min int) time.Time { return autoAt(y, m, d, h, min) }
	cases := []struct {
		name string
		a    Automation
		now  time.Time
		want time.Time
	}{
		{"daily-before", daily, at(2026, 12, 23, 7, 0), at(2026, 12, 23, 8, 0)},
		{"daily-after", daily, at(2026, 12, 23, 8, 1), at(2026, 12, 24, 8, 0)},
		{"weekly-after", with("weekly", 3, 1, ""), at(2026, 12, 23, 10, 0), at(2026, 12, 30, 8, 0)},
		{"weekdays-weekend", with("weekdays", 0, 1, ""), at(2026, 12, 26, 10, 0), at(2026, 12, 28, 8, 0)},
		{"monthly-clamp", monthly, at(2026, 2, 10, 9, 0), at(2026, 2, 28, 8, 0)},
		{"monthly-next", monthly, at(2026, 2, 28, 9, 0), at(2026, 3, 31, 8, 0)},
		{"monthly-claimed", with("monthly", 0, 31, "2026-12"), at(2026, 12, 31, 9, 0), at(2027, 1, 31, 8, 0)},
		{"disabled", disabled, at(2026, 12, 23, 7, 0), time.Time{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := AutomationNextRunAt(tc.a, tc.now)
			if tc.want.IsZero() {
				if !got.IsZero() {
					t.Fatalf("want zero time, got %v", got)
				}
				return
			}
			if !got.Equal(tc.want) {
				t.Fatalf("next run = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAutomationSchedulerClaimsOnceAndSkipsDisabledAndMissedDays(t *testing.T) {
	e := newAutoEnv(t)
	weekly := autoBaseInput("Weekly brief")
	weekly.ProviderID = e.prov.ID
	weekly.ScheduleKind = "weekly"
	weekly.Weekday = 3 // Wednesday
	weekly.TimeOfDay = "09:00"
	wk, err := e.svc.SaveAutomation(weekly)
	if err != nil {
		t.Fatal(err)
	}
	disabled := autoBaseInput("Disabled brief")
	disabled.ProviderID = e.prov.ID
	disabled.Enabled = false
	dis, err := e.svc.SaveAutomation(disabled)
	if err != nil {
		t.Fatal(err)
	}

	// Thursday: weekly Wednesday automation must not catch up.
	res, err := e.svc.CheckAutomationSchedulesAt(context.Background(), autoAt(2026, 12, 24, 10, 0))
	if err != nil || len(res) != 0 {
		t.Fatalf("missed weekly day must not run: %+v, %v", res, err)
	}
	if got, _ := e.svc.GetAutomation(wk.ID); got.LastSlot != "" {
		t.Fatalf("missed weekly day claimed slot %q", got.LastSlot)
	}
	if got, _ := e.svc.GetAutomation(dis.ID); got.LastSlot != "" {
		t.Fatalf("disabled automation was claimed: %q", got.LastSlot)
	}

	auto := autoBaseInput("Scheduled brief")
	auto.ProviderID = e.prov.ID
	auto.TimeOfDay = "08:00"
	created, err := e.svc.SaveAutomation(auto)
	if err != nil {
		t.Fatal(err)
	}

	// Before time: nothing claimed.
	res, err = e.svc.CheckAutomationSchedulesAt(context.Background(), autoAt(2026, 12, 23, 7, 59))
	if err != nil || len(res) != 0 {
		t.Fatalf("before time: %v, %v", res, err)
	}
	if got, _ := e.svc.GetAutomation(created.ID); got.LastSlot != "" {
		t.Fatalf("before time must not claim last_slot, got %q", got.LastSlot)
	}

	// Wednesday after 08:00: the daily automation fires once; disabled never.
	e.provider.next("", sseText("Scheduled output."))
	now := autoAt(2026, 12, 23, 8, 30)
	res, err = e.svc.CheckAutomationSchedulesAt(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].Run.AutomationID != created.ID || res[0].Run.Status != "ok" || res[0].Run.OutputMD != "Scheduled output." {
		t.Fatalf("unexpected scheduled results: %+v", res)
	}
	if res[0].Run.Trigger != "schedule" {
		t.Fatalf("unexpected trigger %q", res[0].Run.Trigger)
	}
	if got, _ := e.svc.GetAutomation(created.ID); got.LastSlot != "2026-12-23" {
		t.Fatalf("last_slot = %q, want 2026-12-23", got.LastSlot)
	}
	if got, _ := e.svc.GetAutomation(dis.ID); got.LastSlot != "" {
		t.Fatalf("disabled automation was claimed: %q", got.LastSlot)
	}
	runs, err := e.svc.ListAutomationRuns(0, 100)
	if err != nil || len(runs) != 1 {
		t.Fatalf("want 1 scheduled run, got %d, %v", len(runs), err)
	}

	// Same slot later must not run again (no second scripted response exists).
	res, err = e.svc.CheckAutomationSchedulesAt(context.Background(), autoAt(2026, 12, 23, 8, 45))
	if err != nil || len(res) != 0 {
		t.Fatalf("second scan in same slot: %+v, %v", res, err)
	}
	runs, _ = e.svc.ListAutomationRuns(0, 100)
	if len(runs) != 1 {
		t.Fatalf("duplicate scheduled run created: %d", len(runs))
	}

	// Wednesday 09:15: the weekly automation fires (daily already claimed).
	e.provider.next("", sseText("Weekly output."))
	res, err = e.svc.CheckAutomationSchedulesAt(context.Background(), autoAt(2026, 12, 23, 9, 15))
	if err != nil || len(res) != 1 || res[0].Run.AutomationID != wk.ID || res[0].Run.OutputMD != "Weekly output." {
		t.Fatalf("weekly scheduled result: %+v, %v", res, err)
	}
	if got, _ := e.svc.GetAutomation(wk.ID); got.LastSlot != "2026-12-23" {
		t.Fatalf("weekly last_slot = %q", got.LastSlot)
	}

	// Next Wednesday the daily fires again at 08:10 and the weekly at 09:15.
	e.provider.next("", sseText("Daily next week."))
	res, err = e.svc.CheckAutomationSchedulesAt(context.Background(), autoAt(2026, 12, 30, 8, 10))
	if err != nil || len(res) != 1 || res[0].Run.AutomationID != created.ID {
		t.Fatalf("daily next week: %+v, %v", res, err)
	}
	e.provider.next("", sseText("Weekly next week."))
	res, err = e.svc.CheckAutomationSchedulesAt(context.Background(), autoAt(2026, 12, 30, 9, 15))
	if err != nil || len(res) != 1 || res[0].Run.AutomationID != wk.ID {
		t.Fatalf("weekly next week: %+v, %v", res, err)
	}
	if got, _ := e.svc.GetAutomation(wk.ID); got.LastSlot != "2026-12-30" {
		t.Fatalf("weekly next last_slot = %q", got.LastSlot)
	}
}

func TestAutomationSchedulerConcurrentClaimNoDuplicates(t *testing.T) {
	e := newAutoEnv(t)
	auto := autoBaseInput("Concurrent brief")
	auto.ProviderID = e.prov.ID
	created, err := e.svc.SaveAutomation(auto)
	if err != nil {
		t.Fatal(err)
	}
	e.provider.next("", sseText("Only once."))
	now := autoAt(2026, 12, 23, 12, 0)

	var wg sync.WaitGroup
	counts := make(chan int, 8)
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := e.svc.CheckAutomationSchedulesAt(context.Background(), now)
			if err != nil {
				errs <- err
				return
			}
			counts <- len(res)
		}()
	}
	wg.Wait()
	close(counts)
	close(errs)
	for err := range errs {
		t.Fatalf("scan error: %v", err)
	}
	total := 0
	for n := range counts {
		total += n
	}
	if total != 1 {
		t.Fatalf("want exactly 1 claimed result across scans, got %d", total)
	}
	runs, err := e.svc.ListAutomationRuns(created.ID, 100)
	if err != nil || len(runs) != 1 {
		t.Fatalf("want 1 run row, got %d, %v", len(runs), err)
	}
	if got := e.provider.requestCount(); got != 1 {
		t.Fatalf("want 1 provider request, got %d", got)
	}
	if got, _ := e.svc.GetAutomation(created.ID); got.LastSlot != "2026-12-23" {
		t.Fatalf("last_slot = %q", got.LastSlot)
	}
}

func TestRunAutomationManualOKAndEvents(t *testing.T) {
	e := newAutoEnv(t)
	auto := autoBaseInput("Morning brief")
	auto.Prompt = "Summarize today's priorities."
	e.provider.next("", sseText("## Summary\n\nAll good."))
	created, err := e.svc.SaveAutomation(auto)
	if err != nil {
		t.Fatal(err)
	}
	var hookResults []AutomationResult
	e.svc.SetAutomationResultHook(func(r AutomationResult) { hookResults = append(hookResults, r) })

	res, err := e.svc.RunAutomation(context.Background(), created.ID, "manual")
	if err != nil {
		t.Fatalf("unexpected run error: %v", err)
	}
	run := res.Run
	if run.ID <= 0 || run.AutomationID != created.ID || run.AutomationName != "Morning brief" {
		t.Fatalf("unexpected run identity: %+v", run)
	}
	if run.Trigger != "manual" || run.Status != "ok" || run.OutputMD != "## Summary\n\nAll good." || run.Error != "" {
		t.Fatalf("unexpected run result: %+v", run)
	}
	if run.ToolCalls != 0 || run.Acknowledged {
		t.Fatalf("unexpected counters: %+v", run)
	}
	today := time.Now().Format("2006-01-02")
	if run.RunDate != today {
		t.Fatalf("run_date = %q, want %q", run.RunDate, today)
	}
	started, err1 := time.Parse(time.RFC3339, run.StartedAt)
	finished, err2 := time.Parse(time.RFC3339, run.FinishedAt)
	if err1 != nil || err2 != nil || finished.Before(started) {
		t.Fatalf("invalid started/finished timestamps: %q / %q (%v/%v)", run.StartedAt, run.FinishedAt, err1, err2)
	}
	if !res.DeliverNotification || !res.DeliverToday || res.DeliverJournal || res.AutomationID != created.ID || res.AutomationName != "Morning brief" {
		t.Fatalf("unexpected result metadata: %+v", res)
	}
	if len(hookResults) != 1 || hookResults[0].Run.ID != run.ID || hookResults[0].Run.Status != "ok" || !hookResults[0].DeliverNotification {
		t.Fatalf("result hook not called correctly: %+v", hookResults)
	}
	events := e.resultEventSnapshot()
	if len(events) != 1 || events[0].Run.ID != run.ID || events[0].Run.OutputMD != run.OutputMD {
		t.Fatalf("automation:result event mismatch: %+v", events)
	}
	stored, err := e.svc.ListAutomationRuns(created.ID, 0)
	if err != nil || len(stored) != 1 || stored[0].ID != run.ID || stored[0].Status != "ok" || stored[0].OutputMD != run.OutputMD {
		t.Fatalf("stored run mismatch: %+v, %v", stored, err)
	}
	if got, _ := e.svc.GetAutomation(created.ID); got.LastSlot != "" {
		t.Fatalf("manual run must not claim last_slot, got %q", got.LastSlot)
	}

	reqs := e.provider.snapshot()
	if len(reqs) != 1 {
		t.Fatalf("want 1 provider request, got %d", len(reqs))
	}
	if reqs[0].Model != "auto" {
		t.Fatalf("default model fallback failed, got %q", reqs[0].Model)
	}
	if len(reqs[0].Messages) != 2 || reqs[0].Messages[0].Role != "system" || reqs[0].Messages[1].Content != auto.Prompt {
		t.Fatalf("unexpected request messages: %+v", reqs[0].Messages)
	}
	sys := reqs[0].Messages[0].Content
	for _, want := range []string{"Morning brief", "read_only", "Markdown", today} {
		if !strings.Contains(sys, want) {
			t.Fatalf("system prompt missing %q:\n%s", want, sys)
		}
	}
}

func TestRunAutomationProviderAndModelResolution(t *testing.T) {
	e := newAutoEnv(t)
	// A second enabled provider with a different default model must not win
	// over the first enabled provider when ProviderID is 0.
	second, err := e.svc.CreateProvider(ProviderInput{Name: "Second", BaseURL: e.server.URL + "/v1", DefaultModel: "other-model", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	e.provider.next("", sseText("Default provider output."))
	e.provider.next("", sseText("Explicit model output."))
	e.provider.next("", sseText("Second provider output."))

	a0 := autoBaseInput("Default provider")
	a0.ProviderID = 0
	a0.Model = ""
	created0, err := e.svc.SaveAutomation(a0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.RunAutomation(context.Background(), created0.ID, "manual"); err != nil {
		t.Fatal(err)
	}
	reqs := e.provider.snapshot()
	if len(reqs) != 1 || reqs[0].Model != "auto" {
		t.Fatalf("want first enabled provider default model auto, got %+v", reqs)
	}

	a1 := autoBaseInput("Explicit model")
	a1.ProviderID = e.prov.ID
	a1.Model = "gpt-x"
	created1, err := e.svc.SaveAutomation(a1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.RunAutomation(context.Background(), created1.ID, "manual"); err != nil {
		t.Fatal(err)
	}
	reqs = e.provider.snapshot()
	if len(reqs) != 2 || reqs[1].Model != "gpt-x" {
		t.Fatalf("want explicit model gpt-x, got %+v", reqs)
	}

	a2 := autoBaseInput("Second provider")
	a2.ProviderID = second.ID
	a2.Model = ""
	created2, err := e.svc.SaveAutomation(a2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.RunAutomation(context.Background(), created2.ID, "manual"); err != nil {
		t.Fatal(err)
	}
	reqs = e.provider.snapshot()
	if len(reqs) != 3 || reqs[2].Model != "other-model" {
		t.Fatalf("want second provider default model other-model, got %+v", reqs)
	}
}

func TestRunAutomationErrorsRecorded(t *testing.T) {
	t.Run("disabled-provider", func(t *testing.T) {
		e := newAutoEnv(t)
		disabled, err := e.svc.CreateProvider(ProviderInput{Name: "Off", BaseURL: e.server.URL + "/v1", DefaultModel: "auto", Enabled: false})
		if err != nil {
			t.Fatal(err)
		}
		in := autoBaseInput("Disabled provider")
		in.ProviderID = disabled.ID
		a, err := e.svc.SaveAutomation(in)
		if err != nil {
			t.Fatal(err)
		}
		res, err := e.svc.RunAutomation(context.Background(), a.ID, "manual")
		if err == nil || !strings.Contains(err.Error(), "disabled") {
			t.Fatalf("want disabled provider error, got %v", err)
		}
		if res.Run.ID <= 0 || res.Run.Status != "error" || !strings.Contains(res.Run.Error, "disabled") || res.Run.FinishedAt == "" {
			t.Fatalf("error run not recorded: %+v", res.Run)
		}
		stored, _ := e.svc.ListAutomationRuns(a.ID, 0)
		if len(stored) != 1 || stored[0].Status != "error" || stored[0].FinishedAt == "" {
			t.Fatalf("stored error run mismatch: %+v", stored)
		}
		if e.provider.requestCount() != 0 {
			t.Fatal("disabled provider must not be called")
		}
	})

	t.Run("deleted-provider", func(t *testing.T) {
		e := newAutoEnv(t)
		temp, err := e.svc.CreateProvider(ProviderInput{Name: "Temp", BaseURL: e.server.URL + "/v1", DefaultModel: "auto", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		in := autoBaseInput("Deleted provider")
		in.ProviderID = temp.ID
		a, err := e.svc.SaveAutomation(in)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.svc.DeleteProvider(temp.ID); err != nil {
			t.Fatal(err)
		}
		res, err := e.svc.RunAutomation(context.Background(), a.ID, "manual")
		if err == nil || !strings.Contains(err.Error(), "not found") {
			t.Fatalf("want provider not found error, got %v", err)
		}
		if res.Run.Status != "error" || !strings.Contains(res.Run.Error, "not found") {
			t.Fatalf("unexpected error run: %+v", res.Run)
		}
	})

	t.Run("no-enabled-provider", func(t *testing.T) {
		e := newAutoEnv(t)
		a, err := e.svc.SaveAutomation(autoBaseInput("No provider"))
		if err != nil {
			t.Fatal(err)
		}
		if err := e.svc.DeleteProvider(e.prov.ID); err != nil {
			t.Fatal(err)
		}
		res, err := e.svc.RunAutomation(context.Background(), a.ID, "manual")
		if err == nil || !strings.Contains(err.Error(), "no AI provider") {
			t.Fatalf("want no provider error, got %v", err)
		}
		if res.Run.Status != "error" || res.Run.Error == "" {
			t.Fatalf("unexpected error run: %+v", res.Run)
		}
	})

	t.Run("no-model", func(t *testing.T) {
		e := newAutoEnv(t)
		noModel, err := e.svc.CreateProvider(ProviderInput{Name: "NoModel", BaseURL: e.server.URL + "/v1", DefaultModel: "", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		in := autoBaseInput("No model")
		in.ProviderID = noModel.ID
		in.Model = ""
		a, err := e.svc.SaveAutomation(in)
		if err != nil {
			t.Fatal(err)
		}
		res, err := e.svc.RunAutomation(context.Background(), a.ID, "manual")
		if err == nil || !strings.Contains(err.Error(), "no model") {
			t.Fatalf("want no model error, got %v", err)
		}
		if res.Run.Status != "error" || !strings.Contains(res.Run.Error, "no model") {
			t.Fatalf("unexpected error run: %+v", res.Run)
		}
	})

	t.Run("provider-http-error", func(t *testing.T) {
		e := newAutoEnv(t)
		a, err := e.svc.SaveAutomation(autoBaseInput("Server error"))
		if err != nil {
			t.Fatal(err)
		}
		var hookResults []AutomationResult
		e.svc.SetAutomationResultHook(func(r AutomationResult) { hookResults = append(hookResults, r) })
		// No scripted response: the mock provider answers HTTP 500.
		res, err := e.svc.RunAutomation(context.Background(), a.ID, "manual")
		if err == nil || !strings.Contains(err.Error(), "HTTP 500") {
			t.Fatalf("want HTTP 500 error, got %v", err)
		}
		if res.Run.Status != "error" || !strings.Contains(res.Run.Error, "HTTP 500") || res.Run.FinishedAt == "" {
			t.Fatalf("unexpected error run: %+v", res.Run)
		}
		if len(hookResults) != 1 || hookResults[0].Run.Status != "error" {
			t.Fatalf("result hook must run on errors: %+v", hookResults)
		}
		stored, _ := e.svc.ListAutomationRuns(a.ID, 0)
		if len(stored) != 1 || stored[0].Status != "error" || stored[0].OutputMD != "" {
			t.Fatalf("stored error run mismatch: %+v", stored)
		}
	})

	t.Run("panicking-tool", func(t *testing.T) {
		e := newAutoEnv(t)
		e.svc.Tools().MustRegister(Tool{
			Name: "things_panic", Module: "auto_fake", Kind: KindRead, Description: "Panics.",
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				panic("boom")
			},
		})
		a, err := e.svc.SaveAutomation(autoBaseInput("Panic"))
		if err != nil {
			t.Fatal(err)
		}
		e.provider.next("", sseToolCall("call_panic", "things_panic", `{}`))
		res, err := e.svc.RunAutomation(context.Background(), a.ID, "manual")
		if err == nil || !strings.Contains(err.Error(), "failed unexpectedly") {
			t.Fatalf("want panic error, got %v", err)
		}
		if res.Run.Status != "error" || res.Run.ToolCalls != 1 || res.Run.FinishedAt == "" {
			t.Fatalf("unexpected panic run: %+v", res.Run)
		}
		stored, _ := e.svc.ListAutomationRuns(a.ID, 0)
		if len(stored) != 1 || stored[0].Status != "error" {
			t.Fatalf("stored panic run left as running: %+v", stored)
		}
	})

	t.Run("cancelled-context", func(t *testing.T) {
		e := newAutoEnv(t)
		a, err := e.svc.SaveAutomation(autoBaseInput("Cancelled"))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		res, err := e.svc.RunAutomation(ctx, a.ID, "manual")
		if err == nil || !strings.Contains(err.Error(), "cancelled") {
			t.Fatalf("want cancelled error, got %v", err)
		}
		if res.Run.Status != "error" || !strings.Contains(res.Run.Error, "cancelled") || res.Run.FinishedAt == "" {
			t.Fatalf("unexpected cancelled run: %+v", res.Run)
		}
		if e.provider.requestCount() != 0 {
			t.Fatal("cancelled run must not call the provider")
		}
		stored, _ := e.svc.ListAutomationRuns(a.ID, 0)
		if len(stored) != 1 || stored[0].Status != "error" {
			t.Fatalf("stored cancelled run mismatch: %+v", stored)
		}
	})
}

func TestAutomationReadOnlyHidesAndBlocksWriteTools(t *testing.T) {
	e := newAutoEnv(t)
	rec := &autoFakeRecords{items: map[int64]string{}}
	registerAutoFakeTools(e.svc.Tools(), rec)

	in := autoBaseInput("Read only brief")
	in.ApprovalPolicy = "read_only"
	a, err := e.svc.SaveAutomation(in)
	if err != nil {
		t.Fatal(err)
	}
	// The model asks for a write and a delete even though they are not exposed.
	e.provider.next("", sseToolCall("call_w", "things_create", `{"name":"nope"}`))
	e.provider.next("", sseToolCall("call_d", "things_delete", `{"id":1}`))
	e.provider.next("", sseText("I cannot change data in read-only mode."))
	e.clearChanges()

	res, err := e.svc.RunAutomation(context.Background(), a.ID, "manual")
	if err != nil {
		t.Fatalf("read-only run should still succeed: %v", err)
	}
	if res.Run.Status != "ok" || res.Run.ToolCalls != 2 || res.Run.OutputMD != "I cannot change data in read-only mode." {
		t.Fatalf("unexpected run: %+v", res.Run)
	}
	if len(rec.items) != 0 {
		t.Fatalf("write/delete executed in read-only mode: %+v", rec.items)
	}
	if len(e.changesSnapshot()) != 0 {
		t.Fatalf("read-only mode notified changes: %+v", e.changesSnapshot())
	}

	reqs := e.provider.snapshot()
	if len(reqs) != 3 {
		t.Fatalf("want 3 model requests, got %d", len(reqs))
	}
	exposed := toolNames(reqs[0].Tools)
	if !exposed["things_list"] {
		t.Fatalf("read tools must be exposed: %+v", exposed)
	}
	for _, hidden := range []string{"things_create", "things_update", "things_delete"} {
		if exposed[hidden] {
			t.Fatalf("%s must not be exposed in read_only mode", hidden)
		}
	}
	// Tool results sent back to the model must be clear error JSON.
	var seenCreate, seenDelete bool
	for _, m := range reqs[2].Messages {
		if m.Role == "tool" && m.ToolCallID == "call_w" {
			seenCreate = true
			if !strings.Contains(m.Content, `"ok":false`) || !strings.Contains(m.Content, "read-only") {
				t.Fatalf("write denial tool result: %s", m.Content)
			}
		}
		if m.Role == "tool" && m.ToolCallID == "call_d" {
			seenDelete = true
			if !strings.Contains(m.Content, `"ok":false`) || !strings.Contains(m.Content, "delete tools are not allowed in automations") {
				t.Fatalf("delete denial tool result: %s", m.Content)
			}
		}
	}
	if !seenCreate || !seenDelete {
		t.Fatalf("tool results missing from follow-up request: %+v", reqs[2].Messages)
	}

	audit, err := e.svc.ListAudit(10)
	if err != nil || len(audit) != 2 {
		t.Fatalf("want 2 rejected audit rows, got %d, %v", len(audit), err)
	}
	if audit[0].ToolName != "things_delete" || audit[0].Status != "rejected" || audit[0].Actor != "automation" ||
		audit[0].SessionID != 0 || audit[0].Error != "delete tools are not allowed in automations" || audit[0].CanUndo {
		t.Fatalf("unexpected delete audit: %+v", audit[0])
	}
	if audit[1].ToolName != "things_create" || audit[1].Status != "rejected" || audit[1].Actor != "automation" ||
		audit[1].Kind != "write" || !strings.Contains(audit[1].Error, "read-only") || !strings.Contains(audit[1].ArgsJSON, "nope") {
		t.Fatalf("unexpected write audit: %+v", audit[1])
	}
}

func TestAutomationAutoApproveWritesAuditChangedAndUndo(t *testing.T) {
	e := newAutoEnv(t)
	rec := &autoFakeRecords{items: map[int64]string{}}
	registerAutoFakeTools(e.svc.Tools(), rec)

	in := autoBaseInput("Auto write brief")
	in.ApprovalPolicy = "auto_approve"
	a, err := e.svc.SaveAutomation(in)
	if err != nil {
		t.Fatal(err)
	}
	e.provider.next("", sseToolCall("call_c", "things_create", `{"name":"alpha"}`))
	e.provider.next("", sseToolCall("call_u", "things_update", `{"id":1,"name":"beta"}`))
	e.provider.next("", sseText("Created alpha, then renamed it to beta."))
	e.clearChanges()

	res, err := e.svc.RunAutomation(context.Background(), a.ID, "manual")
	if err != nil {
		t.Fatalf("auto_approve run failed: %v", err)
	}
	if res.Run.Status != "ok" || res.Run.ToolCalls != 2 {
		t.Fatalf("unexpected run: %+v", res.Run)
	}
	rec.mu.Lock()
	name := rec.items[1]
	rec.mu.Unlock()
	if name != "beta" {
		t.Fatalf("write tools did not execute: %+v", rec.items)
	}

	changes := e.changesSnapshot()
	if len(changes) != 2 {
		t.Fatalf("want 2 changed notifications, got %+v", changes)
	}
	for _, ch := range changes {
		if ch.module != "auto_fake" || ch.action != "automation_updated" || ch.id != 1 {
			t.Fatalf("unexpected changed hook call: %+v", ch)
		}
	}
	reqs := e.provider.snapshot()
	exposed := toolNames(reqs[0].Tools)
	for _, want := range []string{"things_list", "things_create", "things_update", "things_delete"} {
		if !exposed[want] {
			t.Fatalf("auto_approve should expose %s, got %+v", want, exposed)
		}
	}

	audit, err := e.svc.ListAudit(10)
	if err != nil || len(audit) != 2 {
		t.Fatalf("want 2 audit rows, got %d, %v", len(audit), err)
	}
	upd := audit[0]
	if upd.ToolName != "things_update" || upd.Status != "ok" || upd.Actor != "automation" || upd.SessionID != 0 ||
		upd.EntityID != 1 || !upd.CanUndo || !strings.Contains(upd.BeforeJSON, "alpha") || !strings.Contains(upd.AfterJSON, "beta") {
		t.Fatalf("unexpected update audit: %+v", upd)
	}
	cre := audit[1]
	if cre.ToolName != "things_create" || cre.Status != "ok" || cre.Actor != "automation" || cre.SessionID != 0 ||
		cre.Kind != "write" || cre.EntityID != 1 || cre.BeforeJSON != "" || !strings.Contains(cre.AfterJSON, "alpha") {
		t.Fatalf("unexpected create audit: %+v", cre)
	}
	if err := e.svc.UndoAudit(upd.ID); err != nil {
		t.Fatalf("undo update audit: %v", err)
	}
	rec.mu.Lock()
	restored := rec.items[1]
	rec.mu.Unlock()
	if restored != "alpha" {
		t.Fatalf("undo did not restore previous value, got %q", restored)
	}
	audit, _ = e.svc.ListAudit(10)
	if audit[0].UndoneAt == "" || audit[0].CanUndo {
		t.Fatalf("audit entry not marked undone: %+v", audit[0])
	}
}

func TestAutomationDeleteToolAlwaysDenied(t *testing.T) {
	e := newAutoEnv(t)
	rec := &autoFakeRecords{items: map[int64]string{7: "keep me"}}
	registerAutoFakeTools(e.svc.Tools(), rec)

	in := autoBaseInput("Auto delete brief")
	in.ApprovalPolicy = "auto_approve"
	a, err := e.svc.SaveAutomation(in)
	if err != nil {
		t.Fatal(err)
	}
	e.provider.next("", sseToolCall("call_del", "things_delete", `{"id":7}`))
	e.provider.next("", sseText("Delete is not allowed in automations."))
	e.clearChanges()

	res, err := e.svc.RunAutomation(context.Background(), a.ID, "manual")
	if err != nil {
		t.Fatalf("run should succeed after denied delete: %v", err)
	}
	if res.Run.Status != "ok" || res.Run.ToolCalls != 1 || res.Run.OutputMD != "Delete is not allowed in automations." {
		t.Fatalf("unexpected run: %+v", res.Run)
	}
	rec.mu.Lock()
	_, stillThere := rec.items[7]
	rec.mu.Unlock()
	if !stillThere {
		t.Fatal("delete tool executed inside an automation")
	}
	if len(e.changesSnapshot()) != 0 {
		t.Fatalf("denied delete notified changes: %+v", e.changesSnapshot())
	}
	reqs := e.provider.snapshot()
	if len(reqs) != 2 {
		t.Fatalf("want 2 requests, got %d", len(reqs))
	}
	if !toolNames(reqs[0].Tools)["things_delete"] {
		t.Fatal("auto_approve exposes all tools, including delete (which is then denied)")
	}
	last := reqs[1].Messages[len(reqs[1].Messages)-1]
	if last.Role != "tool" || !strings.Contains(last.Content, `"ok":false`) || !strings.Contains(last.Content, "delete tools are not allowed in automations") {
		t.Fatalf("unexpected denial tool result: %+v", last)
	}
	audit, err := e.svc.ListAudit(10)
	if err != nil || len(audit) != 1 {
		t.Fatalf("want 1 audit row, got %d, %v", len(audit), err)
	}
	entry := audit[0]
	if entry.ToolName != "things_delete" || entry.Kind != "delete" || entry.Status != "rejected" ||
		entry.Actor != "automation" || entry.SessionID != 0 || entry.Error != "delete tools are not allowed in automations" ||
		!strings.Contains(entry.BeforeJSON, "keep me") || entry.CanUndo {
		t.Fatalf("unexpected delete audit: %+v", entry)
	}
}

func TestAutomationStepCapsAndOutputTruncation(t *testing.T) {
	e := newAutoEnv(t)
	rec := &autoFakeRecords{items: map[int64]string{}}
	registerAutoFakeTools(e.svc.Tools(), rec)
	a, err := e.svc.SaveAutomation(autoBaseInput("Loops"))
	if err != nil {
		t.Fatal(err)
	}

	// Default step cap is min(maxSteps, 12).
	for i := 0; i < automationMaxSteps; i++ {
		e.provider.next("", sseToolCall(fmt.Sprintf("call_%d", i+1), "things_list", `{}`))
	}
	res, err := e.svc.RunAutomation(context.Background(), a.ID, "manual")
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%d-step", automationMaxSteps)) {
		t.Fatalf("want 12-step cap error, got %v", err)
	}
	if res.Run.Status != "error" || res.Run.ToolCalls != automationMaxSteps || res.Run.FinishedAt == "" {
		t.Fatalf("unexpected capped run: %+v", res.Run)
	}
	if got := e.provider.requestCount(); got != automationMaxSteps {
		t.Fatalf("want %d requests, got %d", automationMaxSteps, got)
	}

	// A lower configured max steps limits the loop further.
	if _, err := e.svc.SetMaxSteps(2); err != nil {
		t.Fatal(err)
	}
	before := e.provider.requestCount()
	b, err := e.svc.SaveAutomation(autoBaseInput("Loops low"))
	if err != nil {
		t.Fatal(err)
	}
	e.provider.next("", sseToolCall("call_a", "things_list", `{}`))
	e.provider.next("", sseToolCall("call_b", "things_list", `{}`))
	res, err = e.svc.RunAutomation(context.Background(), b.ID, "manual")
	if err == nil || !strings.Contains(err.Error(), "2-step") {
		t.Fatalf("want 2-step cap error, got %v", err)
	}
	if res.Run.Status != "error" || res.Run.ToolCalls != 2 {
		t.Fatalf("unexpected low-cap run: %+v", res.Run)
	}
	if got := e.provider.requestCount() - before; got != 2 {
		t.Fatalf("want 2 requests with lowered cap, got %d", got)
	}

	// Oversized output is truncated to 100k runes.
	long := strings.Repeat("x", 100500)
	e.provider.next("", sseText(long))
	c, err := e.svc.SaveAutomation(autoBaseInput("Long output"))
	if err != nil {
		t.Fatal(err)
	}
	res, err = e.svc.RunAutomation(context.Background(), c.ID, "manual")
	if err != nil {
		t.Fatalf("long output run failed: %v", err)
	}
	if res.Run.Status != "ok" || utf8.RuneCountInString(res.Run.OutputMD) != maxAutomationOutputRunes {
		t.Fatalf("output not truncated: status=%s runes=%d", res.Run.Status, utf8.RuneCountInString(res.Run.OutputMD))
	}
	stored, _ := e.svc.ListAutomationRuns(c.ID, 1)
	if len(stored) != 1 || utf8.RuneCountInString(stored[0].OutputMD) != maxAutomationOutputRunes {
		t.Fatalf("stored output not truncated: %d", len(stored))
	}
}

func TestAutomationDeliveryHooksVisibleResultsAck(t *testing.T) {
	e := newAutoEnv(t)
	var hookResults []AutomationResult
	e.svc.SetAutomationResultHook(func(r AutomationResult) { hookResults = append(hookResults, r) })
	type journalCall struct{ date, title, body string }
	var journalCalls []journalCall
	var journalErr error
	e.svc.SetJournalDraftHook(func(date, title, body string) error {
		journalCalls = append(journalCalls, journalCall{date, title, body})
		return journalErr
	})

	// Delivers to all three channels.
	inA := autoBaseInput("Daily brief")
	inA.DeliverNotification = true
	inA.DeliverToday = true
	inA.DeliverJournal = true
	a, err := e.svc.SaveAutomation(inA)
	if err != nil {
		t.Fatal(err)
	}
	e.provider.next("", sseText("Today's brief."))
	resA, err := e.svc.RunAutomation(context.Background(), a.ID, "manual")
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	if len(hookResults) != 1 || hookResults[0].Run.ID != resA.Run.ID ||
		!hookResults[0].DeliverNotification || !hookResults[0].DeliverToday || !hookResults[0].DeliverJournal {
		t.Fatalf("unexpected result hook calls: %+v", hookResults)
	}
	if len(journalCalls) != 1 || journalCalls[0].date != resA.Run.RunDate ||
		journalCalls[0].title != "Daily brief" || journalCalls[0].body != "Today's brief." {
		t.Fatalf("unexpected journal hook calls: %+v", journalCalls)
	}
	if resA.Run.Error != "" {
		t.Fatalf("successful run has error/warning: %q", resA.Run.Error)
	}

	// Notification only (no Today, no journal): not visible, no journal call.
	inB := autoBaseInput("Notify only")
	inB.DeliverNotification = true
	inB.DeliverToday = false
	inB.DeliverJournal = false
	b, err := e.svc.SaveAutomation(inB)
	if err != nil {
		t.Fatal(err)
	}
	e.provider.next("", sseText("Hidden from Today."))
	if _, err := e.svc.RunAutomation(context.Background(), b.ID, "manual"); err != nil {
		t.Fatal(err)
	}
	if len(journalCalls) != 1 {
		t.Fatalf("journal hook called for automation without journal delivery: %+v", journalCalls)
	}
	if len(hookResults) != 2 || hookResults[1].DeliverToday || hookResults[1].DeliverJournal {
		t.Fatalf("unexpected result flags for B: %+v", hookResults)
	}

	visible, err := e.svc.ListVisibleAutomationResults("")
	if err != nil {
		t.Fatal(err)
	}
	if len(visible) != 1 || visible[0].Run.ID != resA.Run.ID || visible[0].AutomationName != "Daily brief" ||
		!visible[0].DeliverToday || visible[0].Acknowledged || visible[0].Run.OutputMD != "Today's brief." {
		t.Fatalf("unexpected visible results: %+v", visible)
	}
	if visible, _ := e.svc.ListVisibleAutomationResults("2000-01-01"); len(visible) != 0 {
		t.Fatalf("wrong date returned results: %+v", visible)
	}
	if _, err := e.svc.ListVisibleAutomationResults("2026/01/01"); err == nil {
		t.Fatal("invalid date must return an error")
	}
	if err := e.svc.AcknowledgeAutomationRun(resA.Run.ID); err != nil {
		t.Fatal(err)
	}
	if visible, _ := e.svc.ListVisibleAutomationResults(""); len(visible) != 0 {
		t.Fatalf("acknowledged run still visible: %+v", visible)
	}
	if err := e.svc.AcknowledgeAutomationRun(99999); err == nil {
		t.Fatal("acknowledging a missing run must fail")
	}
	if err := e.svc.AcknowledgeAutomationRun(0); err == nil {
		t.Fatal("acknowledging run 0 must fail")
	}

	// Journal delivery failure becomes a warning while the run stays ok.
	inD := autoBaseInput("Journal draft")
	inD.DeliverNotification = false
	inD.DeliverToday = true
	inD.DeliverJournal = true
	d, err := e.svc.SaveAutomation(inD)
	if err != nil {
		t.Fatal(err)
	}
	journalErr = errors.New("journal storage locked")
	e.provider.next("", sseText("Draft body."))
	resD, err := e.svc.RunAutomation(context.Background(), d.ID, "manual")
	if err != nil {
		t.Fatalf("journal warning must not fail the run: %v", err)
	}
	if resD.Run.Status != "ok" || !strings.Contains(resD.Run.Error, "journal draft was not saved") ||
		!strings.Contains(resD.Run.Error, "journal storage locked") {
		t.Fatalf("expected journal warning on ok run: %+v", resD.Run)
	}
	if len(journalCalls) != 2 || journalCalls[1].title != "Journal draft" || journalCalls[1].body != "Draft body." {
		t.Fatalf("unexpected journal calls after error: %+v", journalCalls)
	}
	stored, _ := e.svc.ListAutomationRuns(d.ID, 0)
	if len(stored) != 1 || stored[0].Status != "ok" || !strings.Contains(stored[0].Error, "journal") {
		t.Fatalf("stored journal warning mismatch: %+v", stored)
	}
	journalErr = nil

	// Visible results are newest first and bounded to 20.
	inBulks := autoBaseInput("Bulk brief")
	inBulks.DeliverToday = true
	inBulks.DeliverNotification = false
	bulk, err := e.svc.SaveAutomation(inBulks)
	if err != nil {
		t.Fatal(err)
	}
	today := time.Now().Format("2006-01-02")
	for i := 1; i <= 22; i++ {
		if _, err := e.store.DB().Exec(
			`INSERT INTO ai_automation_runs(automation_id, automation_name, trigger, status, output_md, error,
			   tool_calls, run_date, started_at, finished_at, acknowledged)
			 VALUES(?, ?, 'schedule', 'ok', ?, '', 0, ?, ?, ?, 0)`,
			bulk.ID, bulk.Name, fmt.Sprintf("bulk %d", i), today, nowRFC(), nowRFC(),
		); err != nil {
			t.Fatal(err)
		}
	}
	visible, err = e.svc.ListVisibleAutomationResults(today)
	if err != nil {
		t.Fatal(err)
	}
	if len(visible) != 20 {
		t.Fatalf("visible results should be capped at 20, got %d", len(visible))
	}
	if visible[0].Run.OutputMD != "bulk 22" || visible[19].Run.OutputMD != "bulk 3" {
		t.Fatalf("visible results not ordered newest first: first=%q last=%q", visible[0].Run.OutputMD, visible[19].Run.OutputMD)
	}
}

func TestAutomationRunsCascadeDeleteAndListLimits(t *testing.T) {
	e := newAutoEnv(t)
	a, err := e.svc.SaveAutomation(autoBaseInput("History"))
	if err != nil {
		t.Fatal(err)
	}
	e.provider.next("", sseText("one"))
	e.provider.next("", sseText("two"))
	if _, err := e.svc.RunAutomation(context.Background(), a.ID, "manual"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.RunAutomation(context.Background(), a.ID, "manual"); err != nil {
		t.Fatal(err)
	}
	runs, err := e.svc.ListAutomationRuns(a.ID, 0)
	if err != nil || len(runs) != 2 || runs[0].OutputMD != "two" || runs[1].OutputMD != "one" {
		t.Fatalf("unexpected runs: %+v, %v", runs, err)
	}
	if all, _ := e.svc.ListAutomationRuns(0, 100); len(all) != 2 {
		t.Fatalf("all runs = %d", len(all))
	}
	if one, _ := e.svc.ListAutomationRuns(a.ID, 1); len(one) != 1 || one[0].OutputMD != "two" {
		t.Fatalf("limit 1 mismatch: %+v", one)
	}
	if none, err := e.svc.ListAutomationRuns(9999, 10); err != nil || len(none) != 0 {
		t.Fatalf("missing automation filter: %+v, %v", none, err)
	}

	if err := e.svc.DeleteAutomation(a.ID); err != nil {
		t.Fatal(err)
	}
	if all, _ := e.svc.ListAutomationRuns(0, 100); len(all) != 0 {
		t.Fatalf("runs were not cascade-deleted: %+v", all)
	}
	var count int
	if err := e.store.DB().QueryRow(`SELECT COUNT(*) FROM ai_automation_runs WHERE automation_id = ?`, a.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("cascade count = %d, %v", count, err)
	}

	// list limits: default 20, max 100.
	b, err := e.svc.SaveAutomation(autoBaseInput("Many runs"))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := e.store.DB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 105; i++ {
		if _, err := tx.Exec(
			`INSERT INTO ai_automation_runs(automation_id, automation_name, trigger, status, output_md, error,
			   tool_calls, run_date, started_at, finished_at, acknowledged)
			 VALUES(?, ?, 'schedule', 'ok', ?, '', 0, ?, ?, ?, 0)`,
			b.ID, b.Name, fmt.Sprintf("bulk %d", i), time.Now().Format("2006-01-02"), nowRFC(), nowRFC(),
		); err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if list, _ := e.svc.ListAutomationRuns(b.ID, 0); len(list) != 20 || list[0].OutputMD != "bulk 105" {
		t.Fatalf("default limit should be 20 newest first, got %d first=%q", len(list), list[0].OutputMD)
	}
	if list, _ := e.svc.ListAutomationRuns(0, 999); len(list) != 100 {
		t.Fatalf("max limit should be 100, got %d", len(list))
	}
}

func TestAutomationModuleStartStopCancelsActiveRun(t *testing.T) {
	e := newAutoEnv(t)
	started := make(chan struct{}, 1)
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	}))
	defer slow.Close()
	if _, err := e.svc.UpdateProvider(ProviderInput{
		ID: e.prov.ID, Name: "Fake", BaseURL: slow.URL + "/v1", DefaultModel: "auto", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	a, err := e.svc.SaveAutomation(autoBaseInput("Slow brief"))
	if err != nil {
		t.Fatal(err)
	}

	mod := NewModule(e.svc)
	if err := mod.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		res AutomationResult
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := e.svc.RunAutomation(context.Background(), a.ID, "manual")
		done <- outcome{res: res, err: err}
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the automation request to start")
	}
	stopDone := make(chan error, 1)
	go func() { stopDone <- mod.Stop(context.Background()) }()
	select {
	case err := <-stopDone:
		if err != nil {
			t.Fatalf("module stop: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("module stop hung")
	}
	select {
	case out := <-done:
		if out.err == nil || !strings.Contains(out.err.Error(), "cancelled") {
			t.Fatalf("want cancelled error, got %v", out.err)
		}
		if out.res.Run.Status != "error" || !strings.Contains(out.res.Run.Error, "cancelled") || out.res.Run.FinishedAt == "" {
			t.Fatalf("unexpected stopped run: %+v", out.res.Run)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("active automation run was not cancelled by module stop")
	}
	stored, _ := e.svc.ListAutomationRuns(a.ID, 0)
	if len(stored) != 1 || stored[0].Status != "error" {
		t.Fatalf("cancelled run not stored as error: %+v", stored)
	}
	if err := mod.Stop(context.Background()); err != nil {
		t.Fatalf("second stop: %v", err)
	}
}
