package journal_test

import (
	"path/filepath"
	"strings"
	"testing"

	"persona/internal/modules"
	"persona/internal/modules/journal"
	"persona/internal/store"
)

func newEnv(t *testing.T) *journal.Service {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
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
	return svc
}

func TestSaveUpsertAndTags(t *testing.T) {
	svc := newEnv(t)
	e, err := svc.SaveEntry(journal.EntryInput{
		Date:         "2026-12-20",
		Title:        "Calm Sunday",
		Mood:         4,
		Energy:       3,
		Gratitude:    "Walked by the river",
		Highlights:   "Finished the book",
		ReflectionMD: "Slow day, good reset.",
		Tags:         []string{"#calm", "rest", "REST"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if e.ID <= 0 || e.Date != "2026-12-20" || e.Title != "Calm Sunday" {
		t.Fatalf("entry = %+v", e)
	}
	if len(e.Tags) != 2 || e.WordCount == 0 || e.Excerpt == "" {
		t.Fatalf("tags=%v words=%d excerpt=%q", e.Tags, e.WordCount, e.Excerpt)
	}
	// Saving again by date updates the same row instead of duplicating it.
	updated, err := svc.SaveEntry(journal.EntryInput{
		Date: "2026-12-20", Title: "Calm Sunday v2", Mood: 5, Energy: 4, ReflectionMD: "Even better.",
		Tags: []string{"rest"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != e.ID || updated.Title != "Calm Sunday v2" || updated.Mood != 5 {
		t.Fatalf("updated = %+v", updated)
	}
	byDate, err := svc.GetEntryByDate("2026-12-20")
	if err != nil || byDate.ID != e.ID {
		t.Fatalf("byDate = %+v, err = %v", byDate, err)
	}
	list, err := svc.ListEntries(journal.EntryFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("list length = %d, want 1", len(list))
	}
	if _, err := svc.SaveEntry(journal.EntryInput{Date: "2026-12-20"}); err == nil {
		t.Fatal("expected validation error for an empty entry")
	}
	if _, err := svc.SaveEntry(journal.EntryInput{Date: "20-12-2026", Mood: 3}); err == nil {
		t.Fatal("expected validation error for a bad date")
	}
	if _, err := svc.SaveEntry(journal.EntryInput{Date: "2026-12-20", Mood: 9}); err == nil {
		t.Fatal("expected validation error for mood > 5")
	}
}

func TestListFiltersAndSearch(t *testing.T) {
	svc := newEnv(t)
	entries := []journal.EntryInput{
		{Date: "2026-12-18", Title: "Deep work", Mood: 5, Energy: 4, Highlights: "Shipped the release", Tags: []string{"work"}},
		{Date: "2026-12-19", Title: "Rest day", Mood: 3, Energy: 2, Gratitude: "Tea and rain", Tags: []string{"rest"}},
		{Date: "2026-12-20", Title: "Family dinner", Mood: 4, Energy: 3, Challenges: "Too much sugar", Tags: []string{"family", "food"}},
	}
	for _, in := range entries {
		if _, err := svc.SaveEntry(in); err != nil {
			t.Fatal(err)
		}
	}
	all, err := svc.ListEntries(journal.EntryFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || all[0].Date != "2026-12-20" || all[2].Date != "2026-12-18" {
		t.Fatalf("order = %v", []string{all[0].Date, all[1].Date, all[2].Date})
	}
	searched, err := svc.ListEntries(journal.EntryFilter{Search: "release"})
	if err != nil || len(searched) != 1 || searched[0].Title != "Deep work" {
		t.Fatalf("search = %+v, err = %v", searched, err)
	}
	byTag, err := svc.ListEntries(journal.EntryFilter{Tag: "FAMILY"})
	if err != nil || len(byTag) != 1 || byTag[0].Title != "Family dinner" {
		t.Fatalf("tag = %+v, err = %v", byTag, err)
	}
	byMood, err := svc.ListEntries(journal.EntryFilter{Mood: 5})
	if err != nil || len(byMood) != 1 || byMood[0].Title != "Deep work" {
		t.Fatalf("mood = %+v, err = %v", byMood, err)
	}
	ranged, err := svc.ListEntries(journal.EntryFilter{From: "2026-12-19", To: "2026-12-19"})
	if err != nil || len(ranged) != 1 || ranged[0].Title != "Rest day" {
		t.Fatalf("range = %+v, err = %v", ranged, err)
	}
}

func TestSummaryAndDelete(t *testing.T) {
	svc := newEnv(t)
	for i, date := range []string{"2026-12-20", "2026-12-21", "2026-12-22"} {
		if _, err := svc.SaveEntry(journal.EntryInput{
			Date: date, Title: "Day", Mood: 3 + i%2, Energy: 3, Tags: []string{"daily"},
		}); err != nil {
			t.Fatal(err)
		}
	}
	sum, err := svc.Summary("2026-12-23")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Total != 3 || sum.CurrentStreak != 3 || sum.BestStreak != 3 || sum.TodayWritten {
		t.Fatalf("summary = %+v", sum)
	}
	if sum.AverageMood < 3 || sum.AverageEnergy != 3 || len(sum.MoodCounts) == 0 {
		t.Fatalf("summary stats = %+v", sum)
	}
	// Deleting the middle day splits the streak.
	mid, err := svc.GetEntryByDate("2026-12-21")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteEntry(mid.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetEntry(mid.ID); err == nil {
		t.Fatal("entry should be gone after delete")
	}
	sum, err = svc.Summary("2026-12-23")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Total != 2 || sum.CurrentStreak != 1 || sum.BestStreak != 1 {
		t.Fatalf("summary after delete = %+v", sum)
	}
}

func TestJournalSettings(t *testing.T) {
	svc := newEnv(t)
	def, err := svc.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if def.MoodLabels[0] != "Rough" || def.AutosaveSeconds != 3 || len(def.ReflectionPrompts) == 0 {
		t.Fatalf("defaults = %+v", def)
	}
	in := def
	in.MoodLabels = [5]string{"Awful", "Meh", "Fine", "Happy", "Amazing"}
	in.EnergyLabels = [5]string{"Empty", "Low", "OK", "High", "Peak"}
	in.GratitudeLabel = "Thanks"
	in.ReflectionPrompts = []string{"What mattered?", "Next step?"}
	in.ShowEnergy = false
	in.ShowChallenges = false
	in.Autosave = false
	in.AutosaveSeconds = 7
	saved, err := svc.SaveSettings(in)
	if err != nil {
		t.Fatal(err)
	}
	if saved.MoodLabels[4] != "Amazing" || saved.AutosaveSeconds != 7 || saved.ShowEnergy || saved.Autosave {
		t.Fatalf("saved = %+v", saved)
	}
	loaded, err := svc.GetSettings()
	if err != nil || loaded.AutosaveSeconds != 7 || len(loaded.ReflectionPrompts) != 2 || loaded.GratitudeLabel != "Thanks" {
		t.Fatalf("loaded = %+v, err=%v", loaded, err)
	}
	bad := in
	bad.AutosaveSeconds = 31
	if _, err := svc.SaveSettings(bad); err == nil {
		t.Fatal("expected invalid autosave delay error")
	}
	// Empty labels are normalized back to defaults instead of failing.
	norm := in
	norm.MoodLabels[0] = ""
	stored, err := svc.SaveSettings(norm)
	if err != nil || stored.MoodLabels[0] != "Rough" {
		t.Fatalf("normalized = %+v, err=%v", stored, err)
	}
}

func TestExportMarkdown(t *testing.T) {
	svc := newEnv(t)
	if _, err := svc.SaveEntry(journal.EntryInput{
		Date: "2026-12-23", Title: "Launch day", Mood: 5, Energy: 4,
		Gratitude: "Great team", Highlights: "Shipped", Challenges: "Late start",
		ReflectionMD: "**Remember** this calm feeling.", Tags: []string{"work"},
	}); err != nil {
		t.Fatal(err)
	}
	md, count, err := svc.ExportMarkdown()
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("count = %d", count)
	}
	for _, want := range []string{
		"# Persona Journal", "## 2026-12-23 — Launch day", "Mood: 5/5", "Energy: 4/5",
		"#work", "### Gratitude", "Great team", "### Highlights", "Shipped",
		"### Challenges", "Late start", "### Reflection", "**Remember** this calm feeling.",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown export missing %q\n%s", want, md)
		}
	}
}
