package business

import (
	"strings"
	"testing"
	"time"
)

func TestBackgroundTickRemindsDueTodayBeforeAutoPosting(t *testing.T) {
	svc, _ := newTestService(t)
	now := time.Now()
	today := now.Format(dateLayout)
	rule, err := svc.CreateRule(RecurringRuleInput{
		Name: "Due today bill", Kind: "expense", Amount: 25, Frequency: "monthly",
		NextDate: today, AutoPost: true, ReminderDays: 0, Active: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	fired := []BillReminder{}
	svc.SetBillReminderHook(func(r BillReminder) { fired = append(fired, r) })
	svc.backgroundTick(now)
	if len(fired) != 1 || fired[0].RuleID != rule.ID || fired[0].DaysUntil != 0 {
		t.Fatalf("due-today reminder was skipped or duplicated: %+v", fired)
	}
	after, err := svc.GetRule(rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.NextDate == today || after.LastPostedDate != today {
		t.Fatalf("bill was not auto-posted after reminding: %+v", after)
	}
	entries, err := svc.ListMoneyEntries(MoneyFilter{})
	if err != nil || len(entries) != 1 || entries[0].RecurringRuleID != rule.ID || entries[0].Date != today {
		t.Fatalf("posted entry mismatch: %+v err=%v", entries, err)
	}
	// Second tick must not repeat the reminder for the next occurrence (a month away)
	// or post a duplicate entry.
	svc.backgroundTick(now)
	if len(fired) != 1 {
		t.Fatalf("reminder fired twice in the same tick day: %+v", fired)
	}
	entries, _ = svc.ListMoneyEntries(MoneyFilter{})
	if len(entries) != 1 {
		t.Fatalf("auto-post duplicated an entry: %+v", entries)
	}
}

func TestBillReminderClaimDoesNotTouchSyncedUpdatedAt(t *testing.T) {
	svc, _ := newTestService(t)
	now := time.Now()
	nextDate := now.AddDate(0, 0, 1).Format(dateLayout)
	rule, err := svc.CreateRule(RecurringRuleInput{
		Name: "Manual bill", Kind: "expense", Amount: 15, Frequency: "monthly",
		NextDate: nextDate, AutoPost: false, ReminderDays: 2, Active: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Make updated_at observably old so any write to it would be detected.
	if _, err := svc.db.DB().Exec(`UPDATE recurring_money_rules SET updated_at = '2026-01-01T00:00:00Z' WHERE id = ?`, rule.ID); err != nil {
		t.Fatal(err)
	}
	rems, err := svc.CheckBillRemindersAt(now)
	if err != nil || len(rems) != 1 {
		t.Fatalf("reminder = %+v err=%v", rems, err)
	}
	after, err := svc.GetRule(rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.ReminderFiredFor != nextDate {
		t.Fatalf("reminder marker = %q, want %q", after.ReminderFiredFor, nextDate)
	}
	if after.UpdatedAt != "2026-01-01T00:00:00Z" {
		t.Fatalf("local reminder claim changed synced updated_at: %q", after.UpdatedAt)
	}
}

func TestRuleSearchEscapesLikeWildcards(t *testing.T) {
	svc, _ := newTestService(t)
	now := time.Now().Format(dateLayout)
	if _, err := svc.CreateRule(RecurringRuleInput{
		Name: "100% rent", Kind: "expense", Amount: 100, Frequency: "monthly",
		NextDate: now, Active: true, ReminderDays: 0,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateRule(RecurringRuleInput{
		Name: "1000 rent", Kind: "expense", Amount: 100, Frequency: "monthly",
		NextDate: now, Active: true, ReminderDays: 0,
	}); err != nil {
		t.Fatal(err)
	}
	got, err := svc.ListRules(RecurringRuleFilter{Search: "100%"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !strings.Contains(got[0].Name, "100%") {
		t.Fatalf("LIKE wildcard was not escaped: %+v", got)
	}
	got, err = svc.ListRules(RecurringRuleFilter{Search: "_"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("underscore wildcard matched rows: %+v", got)
	}
}
