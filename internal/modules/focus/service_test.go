package focus

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"persona/internal/modules"
	"persona/internal/store"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type fakeTimeLogger struct {
	calls []FocusTimeInput
	id    int64
	err   error
}

func (f *fakeTimeLogger) LogFocusTime(in FocusTimeInput) (int64, error) {
	f.calls = append(f.calls, in)
	if f.err != nil {
		return 0, f.err
	}
	f.id++
	return f.id, nil
}

type habitCall struct {
	habitID int64
	date    string
	minutes int
	label   string
}

type fakeHabitLogger struct {
	calls  []habitCall
	logged bool
	err    error
}

func (f *fakeHabitLogger) LogFocusHabit(habitID int64, date string, minutes int, label string) (bool, error) {
	f.calls = append(f.calls, habitCall{habitID: habitID, date: date, minutes: minutes, label: label})
	if f.err != nil {
		return false, f.err
	}
	return f.logged, nil
}

type fakeTaskDir struct {
	tasks map[int64]TaskBrief
}

func (f *fakeTaskDir) TaskBrief(id int64) (TaskBrief, error) {
	if t, ok := f.tasks[id]; ok {
		return t, nil
	}
	return TaskBrief{}, errors.New("not found")
}

type fakePlannerDir struct {
	blocks    map[int64]BlockBrief
	completed []int64
}

func (f *fakePlannerDir) BlockInfo(id int64) (BlockBrief, error) {
	if b, ok := f.blocks[id]; ok {
		return b, nil
	}
	return BlockBrief{}, errors.New("not found")
}

func (f *fakePlannerDir) CompleteBlock(id int64) error {
	f.completed = append(f.completed, id)
	return nil
}

func newFocus(t *testing.T) (*Service, *store.Store, *fakeClock) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	svc := NewService(st)
	reg := modules.NewRegistry(NewModule(svc))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{t: time.Date(2026, 12, 23, 9, 0, 0, 0, time.Local).UTC()}
	svc.now = clock.Now
	t.Cleanup(svc.StopBackground)
	return svc, st, clock
}

func startReq(t *testing.T, svc *Service, in SessionInput) FocusSession {
	t.Helper()
	s, err := svc.StartSession(in)
	if err != nil {
		t.Fatalf("start session: %v", err)
	}
	return s
}

func TestValidationDefaultsAndSingleActive(t *testing.T) {
	svc, _, _ := newFocus(t)

	if _, err := svc.StartSession(SessionInput{Label: strings.Repeat("x", 201)}); err == nil {
		t.Fatal("expected long label error")
	}
	if _, err := svc.StartSession(SessionInput{PlannedMin: 4}); err == nil {
		t.Fatal("expected planned min error")
	}
	if _, err := svc.StartSession(SessionInput{PlannedMin: 481}); err == nil {
		t.Fatal("expected planned max error")
	}
	if _, err := svc.StartSession(SessionInput{BreakMin: 121}); err == nil {
		t.Fatal("expected break max error")
	}

	first := startReq(t, svc, SessionInput{TaskID: -5, ProjectID: -2, PlannerBlockID: -9, HabitID: -1})
	if first.ID <= 0 || first.State != StateRunning || first.PlannedMin != 25 || first.BreakMin != 5 {
		t.Fatalf("defaults wrong: %+v", first)
	}
	if first.Label != defaultLabel || first.TaskID != 0 || first.ProjectID != 0 || first.PlannerBlockID != 0 || first.HabitID != 0 {
		t.Fatalf("normalization wrong: %+v", first)
	}
	if first.FocusSeconds != 0 || first.StartedAt == "" || first.CreatedAt != first.StartedAt || first.EndedAt != "" {
		t.Fatalf("timestamps wrong: %+v", first)
	}

	if _, err := svc.StartSession(SessionInput{Label: "second"}); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatalf("expected single active error, got %v", err)
	}

	active, err := svc.GetActiveSession()
	if err != nil || active == nil || active.ID != first.ID {
		t.Fatalf("active = %+v err=%v", active, err)
	}
	if _, err := svc.GetSession(0); err == nil {
		t.Fatal("expected not found for id 0")
	}
	if _, err := svc.GetSession(-3); err == nil {
		t.Fatal("expected not found for negative id")
	}
	if _, err := svc.PauseSession(999); err == nil {
		t.Fatal("expected pause missing error")
	}
	if _, err := svc.ResumeSession(999); err == nil {
		t.Fatal("expected resume missing error")
	}
	if _, err := svc.CompleteSession(999); err == nil {
		t.Fatal("expected complete missing error")
	}
	if _, err := svc.CancelSession(999); err == nil {
		t.Fatal("expected cancel missing error")
	}

	if _, err := svc.CancelSession(first.ID); err != nil {
		t.Fatal(err)
	}
	if active, err := svc.GetActiveSession(); err != nil || active != nil {
		t.Fatalf("expected no active after cancel: %+v %v", active, err)
	}

	// Negative break is the explicit "no break" sentinel.
	second := startReq(t, svc, SessionInput{Label: "No break", PlannedMin: 10, BreakMin: -1})
	if second.BreakMin != 0 {
		t.Fatalf("negative break should store 0, got %d", second.BreakMin)
	}
	if _, err := svc.CancelSession(second.ID); err != nil {
		t.Fatal(err)
	}

	// Settings defaults and persistence.
	got, err := svc.GetSettings()
	if err != nil || got.PlannedMin != 25 || got.BreakMin != 5 {
		t.Fatalf("default settings = %+v err=%v", got, err)
	}
	if _, err := svc.SaveSettings(FocusSettings{PlannedMin: 4, BreakMin: 5}); err == nil {
		t.Fatal("expected invalid planned setting")
	}
	if _, err := svc.SaveSettings(FocusSettings{PlannedMin: 30, BreakMin: 121}); err == nil {
		t.Fatal("expected invalid break setting")
	}
	if saved, err := svc.SaveSettings(FocusSettings{PlannedMin: 50, BreakMin: 0}); err != nil || saved.PlannedMin != 50 || saved.BreakMin != 0 {
		t.Fatalf("save settings = %+v err=%v", saved, err)
	}
	got, _ = svc.GetSettings()
	if got.PlannedMin != 50 || got.BreakMin != 0 {
		t.Fatalf("settings not persisted: %+v", got)
	}
	third := startReq(t, svc, SessionInput{Label: "Uses settings"})
	if third.PlannedMin != 50 || third.BreakMin != 0 {
		t.Fatalf("expected saved settings defaults: %+v", third)
	}
	if _, err := svc.CancelSession(third.ID); err != nil {
		t.Fatal(err)
	}
}

func TestPauseResumeElapsedAndCompleteLogs(t *testing.T) {
	svc, _, clock := newFocus(t)
	timeLogger := &fakeTimeLogger{}
	habitLogger := &fakeHabitLogger{logged: true}
	svc.SetTimeLogger(timeLogger)
	svc.SetHabitLogger(habitLogger)
	events := []FocusEvent{}
	svc.SetReminderHook(func(ev FocusEvent) { events = append(events, ev) })

	sess := startReq(t, svc, SessionInput{Label: "Deep work", PlannedMin: 25, BreakMin: 5, TaskID: 12, ProjectID: 4, HabitID: 9})

	clock.Advance(10 * time.Minute)
	paused, err := svc.PauseSession(sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if paused.State != StatePaused || paused.FocusSeconds != 600 || paused.PausedAt == "" {
		t.Fatalf("paused state wrong: %+v", paused)
	}
	if paused.StartedAt != sess.StartedAt {
		t.Fatalf("pause should keep segment start: %q vs %q", paused.StartedAt, sess.StartedAt)
	}
	if _, err := svc.PauseSession(sess.ID); err == nil {
		t.Fatal("expected pause while paused error")
	}

	// Time spent paused does not count.
	clock.Advance(5 * time.Minute)
	if _, err := svc.ResumeSession(sess.ID); err != nil {
		t.Fatal(err)
	}
	active, err := svc.GetActiveSession()
	if err != nil || active == nil || active.State != StateRunning || active.PausedAt != "" {
		t.Fatalf("active after resume = %+v err=%v", active, err)
	}
	if active.StartedAt != clock.Now().UTC().Format(time.RFC3339) {
		t.Fatalf("resume should restart segment at now: %+v", active)
	}
	if _, err := svc.ResumeSession(sess.ID); err == nil {
		t.Fatal("expected resume while running error")
	}

	clock.Advance(7 * time.Minute)
	done, err := svc.CompleteSession(sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if done.State != StateCompleted || done.FocusSeconds != 1020 || done.EndedAt == "" || done.PausedAt != "" {
		t.Fatalf("completed state wrong: %+v", done)
	}
	if done.TimeEntryID != 1 || done.TimeLogError != "" {
		t.Fatalf("time log tracking wrong: %+v", done)
	}
	if len(timeLogger.calls) != 1 {
		t.Fatalf("expected one time log call, got %d", len(timeLogger.calls))
	}
	ti := timeLogger.calls[0]
	if ti.DurationMinutes != 17 || ti.Description != "Deep work" || ti.ProjectID != 4 || ti.TaskID != 12 {
		t.Fatalf("time input wrong: %+v", ti)
	}
	startLocal := clock.Now().Add(-(10*time.Minute + 5*time.Minute + 7*time.Minute)).In(time.Local).Add(5 * time.Minute)
	if ti.Date != startLocal.Format("2006-01-02") || ti.StartTime != startLocal.Format("15:04") {
		// created_at is fixed at the original session start (09:00 local here)
		want := sess.CreatedAt
		parsed, _ := time.Parse(time.RFC3339, want)
		if ti.Date != parsed.In(time.Local).Format("2006-01-02") || ti.StartTime != parsed.In(time.Local).Format("15:04") {
			t.Fatalf("time input date/start wrong: %+v (session created %s)", ti, want)
		}
	}
	if len(habitLogger.calls) != 1 || habitLogger.calls[0].habitID != 9 || habitLogger.calls[0].minutes != 17 {
		t.Fatalf("habit calls wrong: %+v", habitLogger.calls)
	}
	if !done.HabitLogged || done.HabitLogError != "" {
		t.Fatalf("habit tracking wrong: %+v", done)
	}
	due, err := time.Parse(time.RFC3339, done.BreakDueAt)
	if err != nil {
		t.Fatalf("break due invalid: %q", done.BreakDueAt)
	}
	if due.Sub(clock.Now().UTC()) != 5*time.Minute {
		t.Fatalf("break due should be 5m after ended_at, got %v", due.Sub(clock.Now().UTC()))
	}
	if len(events) != 2 || events[0].Type != EventSessionComplete || events[1].Type != EventBreakStart {
		t.Fatalf("events = %+v", events)
	}
	if events[0].Module != ModuleName || events[0].SessionID != sess.ID || events[1].DueDate == "" || events[1].DueTime == "" {
		t.Fatalf("event payload wrong: %+v", events)
	}

	// Repeated completion is rejected and does not log again.
	if _, err := svc.CompleteSession(sess.ID); err == nil {
		t.Fatal("expected already completed error")
	}
	if _, err := svc.CancelSession(sess.ID); err == nil {
		t.Fatal("expected cancel completed error")
	}
	if _, err := svc.PauseSession(sess.ID); err == nil {
		t.Fatal("expected pause completed error")
	}
	if _, err := svc.ResumeSession(sess.ID); err == nil {
		t.Fatal("expected resume completed error")
	}
	if len(timeLogger.calls) != 1 || len(habitLogger.calls) != 1 {
		t.Fatalf("completion side effects repeated: time=%d habit=%d", len(timeLogger.calls), len(habitLogger.calls))
	}
}

func TestCompleteFailurePreservationAndShortSession(t *testing.T) {
	svc, _, clock := newFocus(t)
	timeLogger := &fakeTimeLogger{err: errors.New("business unavailable")}
	habitLogger := &fakeHabitLogger{err: errors.New("habits unavailable")}
	svc.SetTimeLogger(timeLogger)
	svc.SetHabitLogger(habitLogger)
	hookTypes := []string{}
	svc.SetReminderHook(func(ev FocusEvent) { hookTypes = append(hookTypes, ev.Type) })

	sess := startReq(t, svc, SessionInput{Label: "Failed log", PlannedMin: 25, BreakMin: 5, HabitID: 3})
	clock.Advance(5 * time.Minute)
	done, err := svc.CompleteSession(sess.ID)
	if err != nil {
		t.Fatalf("completion should succeed despite logging failures: %v", err)
	}
	if done.State != StateCompleted || done.FocusSeconds != 300 {
		t.Fatalf("state wrong: %+v", done)
	}
	if done.TimeEntryID != 0 || !strings.Contains(done.TimeLogError, "business unavailable") {
		t.Fatalf("time log error not preserved: %+v", done)
	}
	if done.HabitLogged || !strings.Contains(done.HabitLogError, "habits unavailable") {
		t.Fatalf("habit log error not preserved: %+v", done)
	}
	if len(hookTypes) != 2 || hookTypes[0] != EventSessionComplete || hookTypes[1] != EventBreakStart {
		t.Fatalf("completion should still emit events: %+v", hookTypes)
	}
	// Re-read from DB to ensure error fields persisted.
	reloaded, err := svc.GetSession(sess.ID)
	if err != nil || reloaded.TimeEntryID != 0 || reloaded.TimeLogError == "" || reloaded.HabitLogError == "" {
		t.Fatalf("errors not persisted: %+v err=%v", reloaded, err)
	}

	// Short session: time logger is not called.
	timeLogger.err = nil
	timeLogger.calls = nil
	short := startReq(t, svc, SessionInput{Label: "Quick", PlannedMin: 25, BreakMin: -1})
	clock.Advance(30 * time.Second)
	shortDone, err := svc.CompleteSession(short.ID)
	if err != nil {
		t.Fatal(err)
	}
	if shortDone.FocusSeconds != 30 || shortDone.TimeEntryID != 0 || shortDone.TimeLogError != "" {
		t.Fatalf("short session wrong: %+v", shortDone)
	}
	if len(timeLogger.calls) != 0 {
		t.Fatalf("short session should not log time: %+v", timeLogger.calls)
	}
	if shortDone.BreakDueAt != "" {
		t.Fatalf("no break should not set break due: %+v", shortDone)
	}
}

func TestCancelSkipsLogsAndHabit(t *testing.T) {
	svc, _, clock := newFocus(t)
	timeLogger := &fakeTimeLogger{}
	habitLogger := &fakeHabitLogger{logged: true}
	svc.SetTimeLogger(timeLogger)
	svc.SetHabitLogger(habitLogger)
	events := []FocusEvent{}
	svc.SetReminderHook(func(ev FocusEvent) { events = append(events, ev) })

	sess := startReq(t, svc, SessionInput{Label: "Cancelled", PlannedMin: 25, BreakMin: 5, HabitID: 2})
	clock.Advance(5 * time.Minute)
	cancelled, err := svc.CancelSession(sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.State != StateCancelled || cancelled.FocusSeconds != 300 || cancelled.EndedAt == "" || cancelled.PausedAt != "" {
		t.Fatalf("cancel state wrong: %+v", cancelled)
	}
	if cancelled.TimeEntryID != 0 || cancelled.TimeLogError != "" || cancelled.HabitLogged || cancelled.HabitLogError != "" || cancelled.BreakDueAt != "" {
		t.Fatalf("cancel should not log: %+v", cancelled)
	}
	if len(timeLogger.calls) != 0 || len(habitLogger.calls) != 0 || len(events) != 0 {
		t.Fatalf("cancel side effects: time=%d habit=%d events=%d", len(timeLogger.calls), len(habitLogger.calls), len(events))
	}
	if _, err := svc.CancelSession(sess.ID); err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("expected already cancelled error, got %v", err)
	}

	// Cancelling a paused session works too.
	paused := startReq(t, svc, SessionInput{Label: "Paused cancel", BreakMin: -1})
	clock.Advance(2 * time.Minute)
	if _, err := svc.PauseSession(paused.ID); err != nil {
		t.Fatal(err)
	}
	clock.Advance(10 * time.Minute)
	cancelled2, err := svc.CancelSession(paused.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled2.State != StateCancelled || cancelled2.FocusSeconds != 120 {
		t.Fatalf("paused cancel wrong: %+v", cancelled2)
	}
}

func TestCheckSessionsAutoCompleteBreakAndStale(t *testing.T) {
	svc, st, clock := newFocus(t)
	timeLogger := &fakeTimeLogger{}
	svc.SetTimeLogger(timeLogger)
	hookEvents := []FocusEvent{}
	svc.SetReminderHook(func(ev FocusEvent) { hookEvents = append(hookEvents, ev) })

	sess := startReq(t, svc, SessionInput{Label: "Deep work", PlannedMin: 25, BreakMin: 5})

	// One second before due: still active.
	clock.Advance(24*time.Minute + 59*time.Second)
	events, err := svc.CheckSessionsAt(clock.Now())
	if err != nil || len(events) != 0 {
		t.Fatalf("early check = %+v err=%v", events, err)
	}
	if active, _ := svc.GetActiveSession(); active == nil {
		t.Fatal("session auto-completed early")
	}

	// At due: completes, returns session_complete + break_start, no hook call.
	clock.Advance(time.Second)
	dueNow := clock.Now()
	events, err = svc.CheckSessionsAt(dueNow)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Type != EventSessionComplete || events[1].Type != EventBreakStart {
		t.Fatalf("due events = %+v", events)
	}
	if len(hookEvents) != 0 {
		t.Fatalf("CheckSessionsAt should not call hook directly: %+v", hookEvents)
	}
	done, _ := svc.GetSession(sess.ID)
	if done.State != StateCompleted || done.FocusSeconds != 1500 || done.BreakDueAt == "" || done.EndedAt == "" {
		t.Fatalf("auto-completed session wrong: %+v", done)
	}
	if len(timeLogger.calls) != 1 || timeLogger.calls[0].DurationMinutes != 25 {
		t.Fatalf("time log wrong: %+v", timeLogger.calls)
	}

	// Idempotent repeated check: no extra events or logs.
	events, err = svc.CheckSessionsAt(dueNow)
	if err != nil || len(events) != 0 || len(timeLogger.calls) != 1 {
		t.Fatalf("repeat check events=%+v err=%v calls=%d", events, err, len(timeLogger.calls))
	}

	// Break end fires once when the break is due.
	clock.Advance(4 * time.Minute)
	events, err = svc.CheckSessionsAt(clock.Now())
	if err != nil || len(events) != 0 {
		t.Fatalf("break ended early: %+v err=%v", events, err)
	}
	clock.Advance(time.Minute)
	breakNow := clock.Now()
	events, err = svc.CheckSessionsAt(breakNow)
	if err != nil || len(events) != 1 || events[0].Type != EventBreakEnd || events[0].SessionID != sess.ID {
		t.Fatalf("break end events = %+v err=%v", events, err)
	}
	if events[0].DueDate == "" || events[0].DueTime == "" || events[0].Message == "" {
		t.Fatalf("break end payload wrong: %+v", events[0])
	}
	done, _ = svc.GetSession(sess.ID)
	if done.BreakFiredAt == "" {
		t.Fatal("break_fired_at not marked")
	}
	events, err = svc.CheckSessionsAt(breakNow.Add(time.Hour))
	if err != nil || len(events) != 0 {
		t.Fatalf("break end fired twice: %+v err=%v", events, err)
	}

	// Long elapsed is capped to planned duration.
	long := startReq(t, svc, SessionInput{Label: "Left open", PlannedMin: 25, BreakMin: -1})
	clock.Advance(2 * time.Hour)
	events, err = svc.CheckSessionsAt(clock.Now())
	if err != nil || len(events) != 1 || events[0].Type != EventSessionComplete {
		t.Fatalf("long session events = %+v err=%v", events, err)
	}
	reloaded, _ := svc.GetSession(long.ID)
	if reloaded.FocusSeconds != 1500 {
		t.Fatalf("long elapsed should cap at planned 1500s, got %d", reloaded.FocusSeconds)
	}
	if timeLogger.calls[len(timeLogger.calls)-1].DurationMinutes != 25 {
		t.Fatalf("capped time log wrong: %+v", timeLogger.calls)
	}

	// Paused sessions complete once accumulated focus reaches planned.
	paused := startReq(t, svc, SessionInput{Label: "Paused due", PlannedMin: 25, BreakMin: -1})
	clock.Advance(10 * time.Minute)
	if _, err := svc.PauseSession(paused.ID); err != nil {
		t.Fatal(err)
	}
	clock.Advance(30 * time.Minute)
	events, err = svc.CheckSessionsAt(clock.Now())
	if err != nil || len(events) != 0 {
		t.Fatalf("paused under target completed: %+v err=%v", events, err)
	}
	if _, err := svc.ResumeSession(paused.ID); err != nil {
		t.Fatal(err)
	}
	clock.Advance(15 * time.Minute)
	events, err = svc.CheckSessionsAt(clock.Now())
	if err != nil || len(events) != 1 || events[0].SessionID != paused.ID {
		t.Fatalf("paused session not auto-completed: %+v err=%v", events, err)
	}
	reloaded, _ = svc.GetSession(paused.ID)
	if reloaded.FocusSeconds != 1500 {
		t.Fatalf("paused auto-complete focus wrong: %+v", reloaded)
	}

	// Stale breaks are marked fired without a reminder.
	clock.Advance(time.Hour)
	stale := startReq(t, svc, SessionInput{Label: "Stale break", PlannedMin: 25, BreakMin: 5})
	clock.Advance(25 * time.Minute)
	if _, err := svc.CompleteSession(stale.ID); err != nil {
		t.Fatal(err)
	}
	oldDue := clock.Now().UTC().Add(-13 * time.Hour).Format(time.RFC3339)
	if _, err := st.DB().Exec(`UPDATE focus_sessions SET break_due_at = ? WHERE id = ?`, oldDue, stale.ID); err != nil {
		t.Fatal(err)
	}
	events, err = svc.CheckSessionsAt(clock.Now())
	if err != nil || len(events) != 0 {
		t.Fatalf("stale break should not notify: %+v err=%v", events, err)
	}
	reloaded, _ = svc.GetSession(stale.ID)
	if reloaded.BreakFiredAt == "" {
		t.Fatal("stale break should still be marked fired")
	}
}

func TestLinksEnrichmentAndPlannerCompletion(t *testing.T) {
	svc, _, clock := newFocus(t)
	tasks := &fakeTaskDir{tasks: map[int64]TaskBrief{
		5: {ID: 5, Title: "Task five", Status: "open", ProjectID: 3},
	}}
	planner := &fakePlannerDir{blocks: map[int64]BlockBrief{
		9: {ID: 9, Date: "2026-12-23", StartMin: 540, EndMin: 600, Title: "Block title", TaskID: 5},
	}}
	timeLogger := &fakeTimeLogger{}
	svc.SetTaskDirectory(tasks)
	svc.SetPlannerDirectory(planner)
	svc.SetTimeLogger(timeLogger)

	sess := startReq(t, svc, SessionInput{PlannerBlockID: 9, BreakMin: -1})
	if sess.Label != "Block title" || sess.TaskID != 5 || sess.ProjectID != 3 {
		t.Fatalf("enrichment wrong: %+v", sess)
	}
	clock.Advance(10 * time.Minute)
	done, err := svc.CompleteSession(sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(planner.completed) != 1 || planner.completed[0] != 9 {
		t.Fatalf("planner block not completed: %+v", planner.completed)
	}
	if len(timeLogger.calls) != 1 || timeLogger.calls[0].TaskID != 5 || timeLogger.calls[0].ProjectID != 3 || timeLogger.calls[0].Description != "Block title" {
		t.Fatalf("time input enrichment wrong: %+v", timeLogger.calls)
	}
	if done.TimeEntryID != 1 {
		t.Fatalf("time entry id not stored: %+v", done)
	}

	if _, err := svc.StartSession(SessionInput{PlannerBlockID: 404}); err == nil || !strings.Contains(err.Error(), "planner block not found") {
		t.Fatalf("expected planner block error, got %v", err)
	}
	if _, err := svc.StartSession(SessionInput{TaskID: 404}); err == nil || !strings.Contains(err.Error(), "task not found") {
		t.Fatalf("expected task error, got %v", err)
	}
}

func TestListStatsSummaryFilters(t *testing.T) {
	svc, st, clock := newFocus(t)
	timeLogger := &fakeTimeLogger{}
	svc.SetTimeLogger(timeLogger)
	day := clock.Now().In(time.Local).Format("2006-01-02")
	yesterday := addDays(day, -1)

	a := startReq(t, svc, SessionInput{Label: "A", TaskID: 1, ProjectID: 2, PlannedMin: 25, BreakMin: -1})
	clock.Advance(10 * time.Minute)
	if _, err := svc.CompleteSession(a.ID); err != nil {
		t.Fatal(err)
	}

	clock.Advance(5 * time.Minute)
	b := startReq(t, svc, SessionInput{Label: "B", TaskID: 2, ProjectID: 2, PlannedMin: 25, BreakMin: -1})
	clock.Advance(5 * time.Minute)
	if _, err := svc.CancelSession(b.ID); err != nil {
		t.Fatal(err)
	}

	clock.Advance(5 * time.Minute)
	c := startReq(t, svc, SessionInput{Label: "C", TaskID: 1, ProjectID: 3, PlannedMin: 50, BreakMin: -1})
	clock.Advance(20 * time.Minute)
	if _, err := svc.PauseSession(c.ID); err != nil {
		t.Fatal(err)
	}

	all, err := svc.ListSessions(SessionFilter{})
	if err != nil || len(all) != 3 {
		t.Fatalf("list all = %d err=%v", len(all), err)
	}
	if all[0].ID != c.ID || all[1].ID != b.ID || all[2].ID != a.ID {
		t.Fatalf("list order wrong: %+v", all)
	}
	if taskList, err := svc.ListSessions(SessionFilter{TaskID: 1}); err != nil || len(taskList) != 2 {
		t.Fatalf("task filter = %+v err=%v", taskList, err)
	}
	if projList, err := svc.ListSessions(SessionFilter{ProjectID: 2}); err != nil || len(projList) != 2 {
		t.Fatalf("project filter = %+v err=%v", projList, err)
	}
	if doneList, err := svc.ListSessions(SessionFilter{State: StateCompleted}); err != nil || len(doneList) != 1 || doneList[0].ID != a.ID {
		t.Fatalf("state filter = %+v err=%v", doneList, err)
	}
	if cancList, err := svc.ListSessions(SessionFilter{State: StateCancelled}); err != nil || len(cancList) != 1 || cancList[0].ID != b.ID {
		t.Fatalf("cancelled filter = %+v err=%v", cancList, err)
	}
	if limited, err := svc.ListSessions(SessionFilter{Limit: 2}); err != nil || len(limited) != 2 {
		t.Fatalf("limit = %d err=%v", len(limited), err)
	}
	// Limit is capped and invalid values are rejected.
	if capped, err := svc.ListSessions(SessionFilter{Limit: 9999}); err != nil || len(capped) != 3 {
		t.Fatalf("capped list = %d err=%v", len(capped), err)
	}
	if _, err := svc.ListSessions(SessionFilter{State: "bogus"}); err == nil {
		t.Fatal("expected invalid state error")
	}
	if _, err := svc.ListSessions(SessionFilter{From: "23-12-2026"}); err == nil {
		t.Fatal("expected invalid from date error")
	}
	if _, err := svc.ListSessions(SessionFilter{From: day, To: yesterday}); err == nil {
		t.Fatal("expected from after to error")
	}
	if future, err := svc.ListSessions(SessionFilter{From: addDays(day, 1), To: addDays(day, 2)}); err != nil || len(future) != 0 {
		t.Fatalf("future list = %+v err=%v", future, err)
	}
	if todayList, err := svc.ListSessions(SessionFilter{From: day, To: day}); err != nil || len(todayList) != 3 {
		t.Fatalf("today date filter = %d err=%v", len(todayList), err)
	}

	summary, err := svc.TodaySummary(day)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Sessions != 3 || summary.Completed != 1 || summary.Cancelled != 1 || summary.FocusMinutes != 10 || summary.FocusSeconds != 600 {
		t.Fatalf("today summary wrong: %+v", summary)
	}
	if summary.BestSessionMinutes != 10 || summary.CurrentStreakDays != 1 || summary.Active == nil || summary.Active.ID != c.ID {
		t.Fatalf("today summary extras wrong: %+v", summary)
	}
	defaultSummary, err := svc.TodaySummary("")
	if err != nil || defaultSummary.Date != day || defaultSummary.Active == nil {
		t.Fatalf("default summary = %+v err=%v", defaultSummary, err)
	}
	if _, err := svc.TodaySummary("bad-date"); err == nil {
		t.Fatal("expected invalid summary date error")
	}

	stats, err := svc.Stats(day, day)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TotalSessions != 3 || stats.CompletedSessions != 1 || stats.CancelledSessions != 1 || stats.FocusMinutes != 10 || stats.AvgMinutes != 10 || stats.CompletionRate != 50 || stats.CurrentStreakDays != 1 {
		t.Fatalf("stats wrong: %+v", stats)
	}
	// Default Stats range ends today.
	defaultStats, err := svc.Stats("", "")
	if err != nil || defaultStats.To != day || defaultStats.CompletedSessions != 1 {
		t.Fatalf("default stats = %+v err=%v", defaultStats, err)
	}
	if _, err := svc.Stats(day, yesterday); err == nil {
		t.Fatal("expected stats from after to error")
	}

	// Move session A to yesterday: date filtering and streaks follow start date.
	aOld := clock.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)
	if _, err := st.DB().Exec(`UPDATE focus_sessions SET created_at = ? WHERE id = ?`, aOld, a.ID); err != nil {
		t.Fatal(err)
	}
	yList, err := svc.ListSessions(SessionFilter{From: yesterday, To: yesterday})
	if err != nil || len(yList) != 1 || yList[0].ID != a.ID {
		t.Fatalf("yesterday list = %+v err=%v", yList, err)
	}
	rangeStats, err := svc.Stats(yesterday, day)
	if err != nil {
		t.Fatal(err)
	}
	if rangeStats.TotalSessions != 3 || rangeStats.CompletedSessions != 1 || rangeStats.CurrentStreakDays != 1 {
		t.Fatalf("range stats after move = %+v", rangeStats)
	}
	ySummary, err := svc.TodaySummary(yesterday)
	if err != nil || ySummary.Sessions != 1 || ySummary.Completed != 1 || ySummary.FocusMinutes != 10 {
		t.Fatalf("yesterday summary = %+v err=%v", ySummary, err)
	}
}

func TestBackgroundTickerRestartableAndNoLeak(t *testing.T) {
	svc, _, clock := newFocus(t)
	svc.tickerInterval = 5 * time.Millisecond

	// No hook: auto-complete still happens.
	if _, err := svc.StartSession(SessionInput{Label: "No hook", PlannedMin: 5, BreakMin: -1}); err != nil {
		t.Fatal(err)
	}
	baseline := runtime.NumGoroutine()
	svc.StartBackground(nil)
	clock.Advance(6 * time.Minute)
	deadline := time.Now().Add(2 * time.Second)
	for {
		active, err := svc.GetActiveSession()
		if err != nil {
			t.Fatal(err)
		}
		if active == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("ticker did not auto-complete without a hook")
		}
		time.Sleep(5 * time.Millisecond)
	}
	svc.StopBackground()
	svc.StopBackground() // idempotent

	// Hook receives auto-complete + break events from the ticker.
	received := make(chan []FocusEvent, 4)
	svc.SetReminderHook(func(ev FocusEvent) { received <- []FocusEvent{ev} })
	if _, err := svc.StartSession(SessionInput{Label: "Hook", PlannedMin: 5, BreakMin: 5}); err != nil {
		t.Fatal(err)
	}
	svc.StartBackground(nil)
	clock.Advance(5 * time.Minute)
	got := []FocusEvent{}
	timeout := time.After(2 * time.Second)
	for len(got) < 2 {
		select {
		case batch := <-received:
			got = append(got, batch...)
		case <-timeout:
			t.Fatalf("ticker hook events missing: %+v", got)
		}
	}
	if got[0].Type != EventSessionComplete || got[1].Type != EventBreakStart {
		t.Fatalf("ticker events wrong: %+v", got)
	}
	// Restarting cancels the old ticker and starts a new one.
	svc.StartBackground(nil)
	svc.StartBackground(nil)
	svc.StopBackground()

	// Repeated start/stop must not leak goroutines.
	for i := 0; i < 30; i++ {
		svc.StartBackground(nil)
		svc.StopBackground()
	}
	time.Sleep(20 * time.Millisecond)
	after := runtime.NumGoroutine()
	if after > baseline+2 {
		t.Fatalf("goroutine leak: baseline=%d after=%d", baseline, after)
	}
}

func TestFocusIndexesAndLargeHistoryTickerAndStreak(t *testing.T) {
	svc, st, clock := newFocus(t)

	// New indexes from focus v1 migration exist (partial break index included).
	rows, err := st.DB().Query(`PRAGMA index_list(focus_sessions)`)
	if err != nil {
		t.Fatal(err)
	}
	indexes := map[string]bool{}
	for rows.Next() {
		var seq, unique, partial int
		var name, origin string
		if err := rows.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
			_ = rows.Close()
			t.Fatal(err)
		}
		indexes[name] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		t.Fatal(err)
	}
	_ = rows.Close()
	for _, want := range []string{"idx_focus_sessions_state_created", "idx_focus_sessions_project", "idx_focus_sessions_break_due"} {
		if !indexes[want] {
			t.Fatalf("missing focus index %s: %v", want, indexes)
		}
	}
	// The hot ticker/streak queries actually use the new indexes.
	assertPlanUsesIndex := func(want, query string, args ...any) {
		t.Helper()
		planRows, err := st.DB().Query("EXPLAIN QUERY PLAN "+query, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer planRows.Close()
		var plans []string
		for planRows.Next() {
			var id, parent, notUsed int
			var detail string
			if err := planRows.Scan(&id, &parent, &notUsed, &detail); err != nil {
				t.Fatal(err)
			}
			plans = append(plans, detail)
		}
		joined := strings.Join(plans, " | ")
		if !strings.Contains(joined, want) {
			t.Fatalf("plan did not use %s for %q: %s", want, query, joined)
		}
	}
	assertPlanUsesIndex("idx_focus_sessions_state_created",
		`SELECT created_at FROM focus_sessions WHERE state = ? ORDER BY created_at DESC`, StateCompleted)
	assertPlanUsesIndex("idx_focus_sessions_break_due",
		`SELECT id, label, break_due_at FROM focus_sessions INDEXED BY idx_focus_sessions_break_due
		 WHERE state = 'completed' AND break_due_at <> '' AND break_fired_at = ''
		   AND break_due_at >= ? AND break_due_at <= ? ORDER BY id`,
		"2026-12-23T00:00:00Z", "2026-12-23T12:00:00Z",
	)

	today := svc.todayLocal()
	todayStart := time.Date(clock.Now().In(time.Local).Year(), clock.Now().In(time.Local).Month(), clock.Now().In(time.Local).Day(), 9, 0, 0, 0, time.Local)
	oldTS := todayStart.AddDate(0, 0, -120).UTC().Format(time.RFC3339)
	yesterdayTS := todayStart.AddDate(0, 0, -1).UTC().Format(time.RFC3339)
	todayTS := todayStart.UTC().Format(time.RFC3339)
	staleDue := clock.Now().UTC().Add(-13 * time.Hour).Format(time.RFC3339)

	tx, err := st.DB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	stmt, err := tx.Prepare(`INSERT INTO focus_sessions(label, state, started_at, ended_at, focus_seconds, break_due_at, created_at, updated_at)
		VALUES(?, 'completed', ?, ?, 1500, ?, ?, ?)`)
	if err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	// 2500 old sessions (far past the current streak) plus 2500 stale pending
	// breaks that must be cleared without a reminder.
	for i := 0; i < 2500; i++ {
		if _, err := stmt.Exec(fmt.Sprintf("Old %d", i), oldTS, oldTS, staleDue, oldTS, oldTS); err != nil {
			_ = stmt.Close()
			_ = tx.Rollback()
			t.Fatal(err)
		}
	}
	if _, err := stmt.Exec("Yesterday", yesterdayTS, yesterdayTS, "", yesterdayTS, yesterdayTS); err != nil {
		_ = stmt.Close()
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if _, err := stmt.Exec("Today", todayTS, todayTS, "", todayTS, todayTS); err != nil {
		_ = stmt.Close()
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := stmt.Close(); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	events, err := svc.CheckSessionsAt(clock.Now())
	if err != nil || len(events) != 0 {
		t.Fatalf("stale breaks should be marked fired without events: events=%d err=%v", len(events), err)
	}
	var unfired int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM focus_sessions WHERE break_due_at <> '' AND break_fired_at = ''`).Scan(&unfired); err != nil {
		t.Fatal(err)
	}
	if unfired != 0 {
		t.Fatalf("stale breaks still pending: %d", unfired)
	}

	stats, err := svc.Stats(today, today)
	if err != nil {
		t.Fatal(err)
	}
	if stats.CurrentStreakDays != 2 {
		t.Fatalf("streak with large history = %d, want 2", stats.CurrentStreakDays)
	}
	summary, err := svc.TodaySummary(today)
	if err != nil || summary.Completed != 1 || summary.CurrentStreakDays != 2 {
		t.Fatalf("summary with large history = %+v err=%v", summary, err)
	}
}

func TestManyRowsSingleConnectionSafety(t *testing.T) {
	svc, st, clock := newFocus(t)
	nowStr := clock.Now().In(time.Local).Format(time.RFC3339)
	for i := 0; i < 120; i++ {
		if _, err := st.DB().Exec(
			`INSERT INTO focus_sessions(label, state, started_at, ended_at, focus_seconds, created_at, updated_at)
			 VALUES(?, 'completed', ?, ?, 1500, ?, ?)`,
			fmt.Sprintf("Seeded %d", i), nowStr, nowStr, nowStr, nowStr,
		); err != nil {
			t.Fatal(err)
		}
	}
	list, err := svc.ListSessions(SessionFilter{Limit: 500})
	if err != nil || len(list) != 120 {
		t.Fatalf("list = %d err=%v", len(list), err)
	}
	summary, err := svc.TodaySummary("")
	if err != nil || summary.Completed != 120 || summary.FocusMinutes != 3000 {
		t.Fatalf("summary = %+v err=%v", summary, err)
	}
	stats, err := svc.Stats("", "")
	if err != nil || stats.CompletedSessions != 120 {
		t.Fatalf("stats = %+v err=%v", stats, err)
	}
	events, err := svc.CheckSessionsAt(time.Now())
	if err != nil || len(events) != 0 {
		t.Fatalf("check = %+v err=%v", events, err)
	}
}
