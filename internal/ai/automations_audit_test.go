package ai

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func registerSlowReadTool(reg *Registry, started chan<- struct{}, release chan struct{}) {
	reg.MustRegister(Tool{
		Name: "things_slow_read", Module: "auto_fake", Kind: KindRead, Description: "Block until released.",
		Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
			select {
			case started <- struct{}{}:
			default:
			}
			<-release
			return map[string]any{"ok": true}, nil
		},
	})
}

func TestAutomationStopWaitsAndCancelledRunIsNotDelivered(t *testing.T) {
	e := newAutoEnv(t)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	registerSlowReadTool(e.svc.Tools(), started, release)

	calls := 0
	e.svc.SetAutomationResultHook(func(r AutomationResult) { calls++ })
	journalCalls := 0
	e.svc.SetJournalDraftHook(func(date, title, body string) error { journalCalls++; return nil })

	in := autoBaseInput("Slow automation")
	in.DeliverNotification = true
	in.DeliverToday = true
	in.DeliverJournal = true
	a, err := e.svc.SaveAutomation(in)
	if err != nil {
		t.Fatal(err)
	}
	e.provider.next("", sseToolCall("call_slow", "things_slow_read", `{}`))

	mod := NewModule(e.svc)
	if err := mod.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := e.svc.RunAutomation(context.Background(), a.ID, "manual")
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the slow tool to start")
	}

	stopDone := make(chan struct{})
	go func() {
		_ = mod.Stop(context.Background())
		close(stopDone)
	}()
	select {
	case <-stopDone:
		t.Fatal("module Stop returned while an automation run was still active")
	case <-time.After(150 * time.Millisecond):
	}
	close(release)
	select {
	case <-stopDone:
	case <-time.After(5 * time.Second):
		t.Fatal("module Stop did not return after the run finished")
	}
	select {
	case runErr := <-done:
		if runErr == nil || !strings.Contains(runErr.Error(), "cancelled") {
			t.Fatalf("want cancelled run error, got %v", runErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not finish after Stop")
	}

	if calls != 0 || journalCalls != 0 || len(e.resultEventSnapshot()) != 0 {
		t.Fatalf("cancelled run was delivered: hook=%d journal=%d events=%d", calls, journalCalls, len(e.resultEventSnapshot()))
	}
	runs, err := e.svc.ListAutomationRuns(a.ID, 10)
	if err != nil || len(runs) != 1 || runs[0].Status != "error" || !runs[0].Acknowledged || runs[0].FinishedAt == "" {
		t.Fatalf("cancelled run not finalized cleanly: %+v err=%v", runs, err)
	}
	visible, err := e.svc.ListVisibleAutomationResults(time.Now().Format(automationDateLayout))
	if err != nil || len(visible) != 0 {
		t.Fatalf("cancelled run is visible on Today: %+v err=%v", visible, err)
	}
}

func TestAutomationDeleteCancelsActiveRunWithoutDelivery(t *testing.T) {
	e := newAutoEnv(t)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	registerSlowReadTool(e.svc.Tools(), started, release)

	calls := 0
	e.svc.SetAutomationResultHook(func(r AutomationResult) { calls++ })
	in := autoBaseInput("Delete while running")
	in.DeliverToday = true
	a, err := e.svc.SaveAutomation(in)
	if err != nil {
		t.Fatal(err)
	}
	e.provider.next("", sseToolCall("call_slow", "things_slow_read", `{}`))
	done := make(chan error, 1)
	go func() {
		_, err := e.svc.RunAutomation(context.Background(), a.ID, "manual")
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the slow tool to start")
	}
	if err := e.svc.DeleteAutomation(a.ID); err != nil {
		t.Fatal(err)
	}
	close(release)
	select {
	case runErr := <-done:
		if runErr == nil {
			t.Fatal("deleted automation run should return an error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not finish after delete")
	}
	if calls != 0 || len(e.resultEventSnapshot()) != 0 {
		t.Fatalf("deleted run was delivered: hook=%d events=%d", calls, len(e.resultEventSnapshot()))
	}
	if runs, _ := e.svc.ListAutomationRuns(0, 10); len(runs) != 0 {
		t.Fatalf("deleted run still present: %+v", runs)
	}
}
