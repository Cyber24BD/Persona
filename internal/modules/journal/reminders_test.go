package journal_test

import (
	"testing"
	"time"

	"persona/internal/modules/journal"
)

func TestJournalSettingsReminderValidation(t *testing.T) {
	svc := newEnv(t)
	s, err := svc.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if s.ReminderEnabled || s.ReminderTime != "20:00" {
		t.Fatalf("reminder defaults = %+v", s)
	}
	s.ReminderEnabled = true
	s.ReminderTime = "9:00"
	if _, err := svc.SaveSettings(s); err == nil {
		t.Fatal("expected reminder time validation error")
	}
	s.ReminderTime = "09:05"
	saved, err := svc.SaveSettings(s)
	if err != nil || !saved.ReminderEnabled || saved.ReminderTime != "09:05" {
		t.Fatalf("save reminder = %+v err=%v", saved, err)
	}
	loaded, err := svc.GetSettings()
	if err != nil || !loaded.ReminderEnabled || loaded.ReminderTime != "09:05" {
		t.Fatalf("load reminder = %+v err=%v", loaded, err)
	}
}

func TestJournalReminderFiresOnceDaily(t *testing.T) {
	svc := newEnv(t)
	s, _ := svc.GetSettings()
	s.ReminderEnabled = true
	s.ReminderTime = "09:00"
	if _, err := svc.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.Local)
	if _, ok := svc.CheckReminderAt(day.Add(8*time.Hour + 59*time.Minute)); ok {
		t.Fatal("reminder fired before its time")
	}
	rem, ok := svc.CheckReminderAt(day.Add(9 * time.Hour))
	if !ok || rem.Date != "2026-12-23" || rem.Time != "09:00" || rem.Prompt == "" {
		t.Fatalf("reminder = %+v ok=%v", rem, ok)
	}
	if _, ok := svc.CheckReminderAt(day.Add(12 * time.Hour)); ok {
		t.Fatal("reminder fired twice on the same day")
	}
	// Next day fires again when no entry exists.
	next := day.AddDate(0, 0, 1).Add(9 * time.Hour)
	rem, ok = svc.CheckReminderAt(next)
	if !ok || rem.Date != "2026-12-24" {
		t.Fatalf("next day reminder = %+v ok=%v", rem, ok)
	}

	// Saving today's entry suppresses a reminder even after changing the time
	// (which resets the fired marker).
	if _, err := svc.SaveEntry(journal.EntryInput{Date: "2026-12-24", Title: "Already wrote", Mood: 4}); err != nil {
		t.Fatal(err)
	}
	s.ReminderTime = "10:00"
	if _, err := svc.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, ok := svc.CheckReminderAt(day.AddDate(0, 0, 1).Add(10 * time.Hour)); ok {
		t.Fatal("reminder fired despite an existing entry")
	}

	// Disabled reminders never fire.
	s.ReminderEnabled = false
	if _, err := svc.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, ok := svc.CheckReminderAt(day.AddDate(0, 0, 2).Add(11 * time.Hour)); ok {
		t.Fatal("disabled reminder fired")
	}

	// Hook setter is wired safely even without a running loop.
	svc.SetReminderHook(func(journal.Reminder) {})
}
