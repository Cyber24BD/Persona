package app

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"persona/internal/modules/habits"
	"persona/internal/modules/todos"
	"persona/internal/secrets"
)

func newWidgetRuntime(t *testing.T) (*Runtime, string, string) {
	t.Helper()
	filesDir := t.TempDir()
	rt, err := Start(Config{DataDirOverride: filepath.Join(filesDir, "Persona")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Close() })
	rt.Secrets = secrets.NewFallback(filepath.Join(rt.Paths.DataDir, "test-secrets.fallback"))
	return rt, filesDir, time.Now().Format(widgetDateLayout)
}

func TestWidgetSnapshotAndActions(t *testing.T) {
	rt, filesDir, today := newWidgetRuntime(t)
	if err := rt.Store.SetSetting("profile_name", "Alex"); err != nil {
		t.Fatal(err)
	}
	yesterday := time.Now().AddDate(0, 0, -1).Format(widgetDateLayout)
	task1, err := rt.Todos.CreateTask(todos.TaskInput{Title: "Pay rent", DueDate: today, DueTime: "09:00", Priority: 3})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Todos.CreateTask(todos.TaskInput{Title: "Overdue report", DueDate: yesterday, Priority: 4}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Todos.CreateTask(todos.TaskInput{Title: "Third focus task", DueDate: today}); err != nil {
		t.Fatal(err)
	}
	habit, err := rt.Habits.CreateHabit(habits.HabitInput{Name: "Walk", Kind: "build", TargetType: "check"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Habits.CreateHabit(habits.HabitInput{Name: "Read", Kind: "build", TargetType: "count", TargetValue: 20, Unit: "pages"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Habits.CreateHabit(habits.HabitInput{Name: "Extra habit", Kind: "build", TargetType: "check"}); err != nil {
		t.Fatal(err)
	}

	snap, err := BuildWidgetSnapshot(rt.Store, today)
	if err != nil {
		t.Fatal(err)
	}
	if !snap.Ready || snap.Today != today || snap.ProfileName != "Alex" || snap.Weekday == "" || snap.DateLabel == "" {
		t.Fatalf("unexpected snapshot header: %+v", snap)
	}
	if snap.DueToday != 2 || snap.Overdue != 1 || snap.HabitsTotal != 3 || snap.HabitsDone != 0 {
		t.Fatalf("unexpected counts: %+v", snap)
	}
	if len(snap.Tasks) != 3 || snap.FocusTotal != 3 || len(snap.Habits) != 3 {
		t.Fatalf("expected full capped widget rows: tasks=%d focus=%d habits=%d", len(snap.Tasks), snap.FocusTotal, len(snap.Habits))
	}
	if snap.Tasks[0].Meta == "" || snap.Habits[0].Meta == "" || snap.Habits[0].State != "todo" {
		t.Fatalf("expected row metadata: %+v / %+v", snap.Tasks[0], snap.Habits[0])
	}

	// JSON snapshot bridge (and no-database not-ready fallback).
	raw := WidgetSnapshotJSON(filesDir, today)
	var parsed WidgetSnapshot
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil || !parsed.Ready || parsed.Tasks[0].ID == 0 {
		t.Fatalf("snapshot JSON failed: %v %s", err, raw)
	}
	missing := WidgetSnapshotJSON(t.TempDir(), today)
	var notReady WidgetSnapshot
	if err := json.Unmarshal([]byte(missing), &notReady); err != nil || notReady.Ready {
		t.Fatalf("expected not-ready snapshot for missing db: %v %s", err, missing)
	}

	// Complete task through headless widget action JSON.
	actionRaw := WidgetActionJSON(filesDir, `{"action":"complete_task","id":`+itoa64(task1.ID)+`,"today":"`+today+`"}`)
	var actionRes WidgetActionResult
	if err := json.Unmarshal([]byte(actionRaw), &actionRes); err != nil || !actionRes.OK {
		t.Fatalf("complete_task action failed: %v %s", err, actionRaw)
	}
	if actionRes.Snapshot.CompletedToday != 1 || actionRes.Snapshot.DueToday != 1 {
		t.Fatalf("unexpected snapshot after task completion: %+v", actionRes.Snapshot)
	}

	// Toggle a habit on and off via widget actions.
	toggleRaw := WidgetActionJSON(filesDir, `{"action":"toggle_habit","id":`+itoa64(habit.ID)+`,"today":"`+today+`"}`)
	var toggleRes WidgetActionResult
	if err := json.Unmarshal([]byte(toggleRaw), &toggleRes); err != nil || !toggleRes.OK {
		t.Fatalf("toggle_habit action failed: %v %s", err, toggleRaw)
	}
	if toggleRes.Snapshot.HabitsDone != 1 || toggleRes.Snapshot.Habits[0].State != "done" {
		t.Fatalf("unexpected snapshot after habit toggle: %+v", toggleRes.Snapshot)
	}
	toggleRaw = WidgetActionJSON(filesDir, `{"action":"toggle_habit","id":`+itoa64(habit.ID)+`,"today":"`+today+`"}`)
	if err := json.Unmarshal([]byte(toggleRaw), &toggleRes); err != nil || !toggleRes.OK || toggleRes.Snapshot.HabitsDone != 0 {
		t.Fatalf("second toggle failed: %v %s", err, toggleRaw)
	}

	// Count habit check sets the full daily target (not 1) so it completes.
	var readID int64
	board, _ := rt.Habits.TodayBoard(today)
	for _, entry := range board.Entries {
		if entry.Habit.Name == "Read" {
			readID = entry.Habit.ID
		}
	}
	if readID == 0 {
		t.Fatal("Read habit missing")
	}
	readRaw := WidgetActionJSON(filesDir, `{"action":"toggle_habit","id":`+itoa64(readID)+`,"today":"`+today+`"}`)
	if err := json.Unmarshal([]byte(readRaw), &toggleRes); err != nil || !toggleRes.OK || toggleRes.Snapshot.HabitsDone != 1 {
		t.Fatalf("count habit toggle failed: %v %s", err, readRaw)
	}

	// Invalid action returns a clear error envelope and still returns a snapshot.
	badRaw := WidgetActionJSON(filesDir, `{"action":"bogus","id":1}`)
	if err := json.Unmarshal([]byte(badRaw), &actionRes); err != nil || actionRes.OK || !strings.Contains(actionRes.Error, "unsupported") {
		t.Fatalf("expected unsupported action error: %v %s", err, badRaw)
	}
	badRaw = WidgetActionJSON(filesDir, `{"action":"complete_task","id":999999,"today":"`+today+`"}`)
	if err := json.Unmarshal([]byte(badRaw), &actionRes); err != nil || actionRes.OK || actionRes.Error == "" {
		t.Fatalf("expected missing task error: %v %s", err, badRaw)
	}
}

func itoa64(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
