package main

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"persona/internal/ai"
	"persona/internal/modules"
	"persona/internal/modules/journal"
	"persona/internal/store"
)

func newJournalTestService(t *testing.T) (*journal.Service, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "journal-hook.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	svc := journal.NewService(st)
	reg := modules.NewRegistry(journal.NewModule(svc))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	return svc, st
}

func TestAutomationJournalDraftPreservesExistingFieldsAndTags(t *testing.T) {
	svc, _ := newJournalTestService(t)
	existing, err := svc.SaveEntry(journal.EntryInput{
		Date: "2026-12-23", Title: "User title", Mood: 4, Energy: 3,
		Gratitude: "Walk", Highlights: "Shipped", Challenges: "Late start",
		ReflectionMD: "My own reflection.", Tags: []string{"calm", "work"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := saveAutomationJournalDraft(svc, "2026-12-23", "Morning brief", "Automation output."); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetEntryByDate("2026-12-23")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != existing.ID || got.Title != "User title" || got.Mood != 4 || got.Energy != 3 ||
		got.Gratitude != "Walk" || got.Highlights != "Shipped" || got.Challenges != "Late start" {
		t.Fatalf("existing fields were overwritten: %+v", got)
	}
	if len(got.Tags) != 2 {
		t.Fatalf("tags were not preserved: %+v", got.Tags)
	}
	tagSet := map[string]bool{}
	for _, tag := range got.Tags {
		tagSet[strings.ToLower(tag)] = true
	}
	if !tagSet["calm"] || !tagSet["work"] {
		t.Fatalf("tags were not preserved: %+v", got.Tags)
	}
	if !strings.HasPrefix(got.ReflectionMD, "My own reflection.") ||
		!strings.Contains(got.ReflectionMD, "## Morning brief") ||
		!strings.Contains(got.ReflectionMD, "Automation output.") {
		t.Fatalf("reflection merge wrong: %q", got.ReflectionMD)
	}
}

func TestAutomationJournalDraftLongReflectionIsNeverTruncated(t *testing.T) {
	svc, _ := newJournalTestService(t)
	prior := strings.Repeat("u", 99750)
	if _, err := svc.SaveEntry(journal.EntryInput{
		Date: "2026-12-24", Title: "Long day", Mood: 3, ReflectionMD: prior, Tags: []string{"long"},
	}); err != nil {
		t.Fatal(err)
	}
	output := strings.Repeat("automation ", 200) // much larger than remaining space
	if err := saveAutomationJournalDraft(svc, "2026-12-24", "Evening summary", output); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetEntryByDate("2026-12-24")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got.ReflectionMD, prior) {
		t.Fatalf("user reflection was truncated or altered: len=%d want prefix len=%d",
			utf8.RuneCountInString(got.ReflectionMD), utf8.RuneCountInString(prior))
	}
	if n := utf8.RuneCountInString(got.ReflectionMD); n > journalBodyLimit {
		t.Fatalf("merged reflection exceeds journal limit: %d > %d", n, journalBodyLimit)
	}
	if !strings.Contains(got.ReflectionMD, "## Evening summary") || !strings.Contains(got.ReflectionMD, "_(truncated)_") {
		t.Fatalf("appended section was not marked truncated: %q", got.ReflectionMD[len(got.ReflectionMD)-120:])
	}
	if got.Mood != 3 || len(got.Tags) != 1 || got.Tags[0] != "long" {
		t.Fatalf("fields/tags lost: %+v", got)
	}
}

func TestAutomationJournalDraftRefusesToDropFullReflection(t *testing.T) {
	svc, st := newJournalTestService(t)
	prior := strings.Repeat("r", journalBodyLimit)
	if _, err := svc.SaveEntry(journal.EntryInput{
		Date: "2026-12-25", Title: "Full", Mood: 5, ReflectionMD: prior, Tags: []string{"keep"},
	}); err != nil {
		t.Fatal(err)
	}
	err := saveAutomationJournalDraft(svc, "2026-12-25", "Draft", "New automation text.")
	if err == nil || !strings.Contains(err.Error(), "full") {
		t.Fatalf("expected full-reflection error, got %v", err)
	}
	var count int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM journal_entries WHERE entry_date = '2026-12-25'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("journal row count = %d err=%v", count, err)
	}
	got, err := svc.GetEntryByDate("2026-12-25")
	if err != nil {
		t.Fatal(err)
	}
	if got.ReflectionMD != prior {
		t.Fatalf("full reflection was modified: len=%d want=%d", utf8.RuneCountInString(got.ReflectionMD), utf8.RuneCountInString(prior))
	}
	if got.Title != "Full" || got.Mood != 5 || len(got.Tags) != 1 || got.Tags[0] != "keep" {
		t.Fatalf("fields/tags changed on refusal: %+v", got)
	}
}

func TestAutomationNotificationTextSanitizesAndBounds(t *testing.T) {
	long := strings.Repeat("word ", 100)
	got := automationNotificationText(ai.AutomationResult{
		Run: ai.AutomationRun{Status: "ok", OutputMD: "## Heading\x00\x07\n> - " + long},
	})
	if strings.ContainsAny(got, "\x00\x07\r\n") {
		t.Fatalf("notification contains control characters: %q", got)
	}
	if !strings.HasPrefix(got, "Heading word") {
		t.Fatalf("unexpected notification prefix: %q", got)
	}
	if n := utf8.RuneCountInString(got); n > automationNotifyRunes+1 {
		t.Fatalf("notification body too long: %d", n)
	}
}
