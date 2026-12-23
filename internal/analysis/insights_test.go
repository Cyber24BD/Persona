package analysis

import (
	"strings"
	"testing"
)

func TestJournalTrendsAndCorrelations(t *testing.T) {
	svc, st, _, today := setup(t)
	now := nowRFC()
	exec := func(q string, args ...any) int64 {
		res, err := st.DB().Exec(q, args...)
		if err != nil {
			t.Fatalf("seed: %v\n%s", err, q)
		}
		id, _ := res.LastInsertId()
		return id
	}
	start := addDays(today, -11)
	habitID := exec(
		`INSERT INTO habits(name, color, kind, target_type, target_value, start_date, created_at, updated_at)
		 VALUES('Mood habit', '#157f52', 'build', 'check', 1, ?, ?, ?)`, start, now, now)
	for i := 0; i < 12; i++ {
		day := addDays(start, i)
		mood := i%5 + 1
		energy := mood
		exec(`INSERT INTO journal_entries(entry_date, title, mood, energy, created_at, updated_at) VALUES(?, '', ?, ?, ?, ?)`,
			day, mood, energy, now, now)
		if mood >= 3 {
			exec(`INSERT INTO habit_logs(habit_id, date, value, created_at, updated_at) VALUES(?, ?, 1, ?, ?)`, habitID, day, now, now)
			exec(`INSERT INTO tasks(title, status, completed_at, created_at, updated_at) VALUES('Corr task', 'done', ?, ?, ?)`, day+"T10:00:00Z", now, now)
		}
	}

	a, err := svc.GetAnalysis("30d", "", "")
	if err != nil {
		t.Fatal(err)
	}
	j := a.Journal
	if j.WrittenDays < 12 || j.MoodSlope <= 0 || j.MoodDirection != "up" {
		t.Fatalf("unexpected journal trend: %+v", j)
	}
	if len(j.MoodForecast) != 7 || len(j.EnergyForecast) != 7 {
		t.Fatalf("want 7-day forecasts, got mood=%d energy=%d", len(j.MoodForecast), len(j.EnergyForecast))
	}
	for _, p := range append(append([]ForecastPoint{}, j.MoodForecast...), j.EnergyForecast...) {
		if p.Value < 1 || p.Value > 5 {
			t.Fatalf("forecast out of bounds: %+v", p)
		}
	}
	if j.AverageMood < 2 || j.AverageMood > 4 {
		t.Fatalf("unexpected average mood: %v", j.AverageMood)
	}

	var found bool
	for _, c := range a.Correlations {
		if c.Key == "mood_habits" {
			found = true
			if c.R <= 0.3 || c.Samples < 5 || c.Strength == "none" || c.Direction != "positive" {
				t.Fatalf("unexpected mood/habit correlation: %+v", c)
			}
			if !strings.Contains(c.Insight, "r =") {
				t.Fatalf("correlation insight missing r: %q", c.Insight)
			}
		}
	}
	if !found {
		t.Fatalf("mood_habits correlation missing from %+v", a.Correlations)
	}
	if len(a.Insights) == 0 {
		t.Fatal("expected data-backed insights")
	}

	// Short/noisy ranges must not invent correlations.
	only, err := svc.GetAnalysis("7d", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if only.Correlations == nil {
		t.Fatal("correlations should be an empty array, not null")
	}
}

func TestGoalPacingAndCompletionTrend(t *testing.T) {
	svc, st, _, today := setup(t)
	now := nowRFC()
	exec := func(q string, args ...any) int64 {
		res, err := st.DB().Exec(q, args...)
		if err != nil {
			t.Fatalf("seed: %v\n%s", err, q)
		}
		id, _ := res.LastInsertId()
		return id
	}
	// On-track: 10 days elapsed of a 30-day span with 50% progress.
	onTrackID := exec(`INSERT INTO goals(title, category, start_date, target_date, status, progress, created_at, updated_at)
		VALUES('On track goal', 'Health', ?, ?, 'active', 0, ?, ?)`, addDays(today, -10), addDays(today, 20), now, now)
	for i := 0; i < 4; i++ {
		done := 0
		if i < 2 {
			done = 1
		}
		exec(`INSERT INTO goal_milestones(goal_id, title, done, position) VALUES(?, ?, ?, ?)`, onTrackID, "M", done, i)
	}
	// Overdue: target passed with 25% progress.
	overdueID := exec(`INSERT INTO goals(title, status, start_date, target_date, progress, created_at, updated_at)
		VALUES('Overdue goal', 'active', ?, ?, 25, ?, ?)`, addDays(today, -20), addDays(today, -5), now, now)
	exec(`INSERT INTO goal_milestones(goal_id, title, done, position) VALUES(?, 'A', 1, 0)`, overdueID)
	exec(`INSERT INTO goal_milestones(goal_id, title, done, position) VALUES(?, 'B', 0, 1)`, overdueID)
	// Behind / at risk: 20 days into a 30-day span with no milestones done.
	atRiskID := exec(`INSERT INTO goals(title, status, start_date, target_date, progress, created_at, updated_at)
		VALUES('At risk goal', 'active', ?, ?, 0, ?, ?)`, addDays(today, -20), addDays(today, 10), now, now)
	exec(`INSERT INTO goal_milestones(goal_id, title, done, position) VALUES(?, 'A', 0, 0)`, atRiskID)
	// Completed goal this month.
	exec(`INSERT INTO goals(title, status, target_date, progress, created_at, updated_at)
		VALUES('Finished goal', 'completed', '', 100, ?, ?)`, now, today+"T12:00:00Z")

	a, err := svc.GetAnalysis("30d", "", "")
	if err != nil {
		t.Fatal(err)
	}
	g := a.Goals
	if g.Active != 3 || g.Completed != 1 || g.Total != 4 {
		t.Fatalf("unexpected goal counts: %+v", g)
	}
	if g.Overdue != 1 || g.AtRisk < 1 {
		t.Fatalf("unexpected overdue/at-risk counts: %+v", g)
	}
	if len(g.CompletedByMonth) == 0 || g.CompletedByMonth[0].Month != today[:7] || g.CompletedByMonth[0].Count != 1 {
		t.Fatalf("unexpected completion trend: %+v", g.CompletedByMonth)
	}
	byTitle := map[string]GoalInsight{}
	for _, gi := range g.TopGoals {
		byTitle[gi.Title] = gi
	}
	onTrack, ok := byTitle["On track goal"]
	if !ok {
		t.Fatalf("missing on-track goal in %+v", g.TopGoals)
	}
	if onTrack.Progress != 50 || onTrack.MilestonesTotal != 4 || onTrack.MilestonesDone != 2 {
		t.Fatalf("unexpected milestone progress: %+v", onTrack)
	}
	if onTrack.Pace != "on_track" || onTrack.DaysLeft != 20 || onTrack.RequiredPerWeek <= 0 {
		t.Fatalf("unexpected pacing: %+v", onTrack)
	}
	if onTrack.ProjectedDate == "" || onTrack.Velocity <= 0 {
		t.Fatalf("expected projected date and velocity: %+v", onTrack)
	}
	if onTrack.ProjectedDate < today {
		t.Fatalf("projected date should be in the future: %+v", onTrack)
	}
	overdue, ok := byTitle["Overdue goal"]
	if !ok || overdue.Pace != "overdue" || overdue.DaysLeft != -5 {
		t.Fatalf("unexpected overdue goal: %+v", overdue)
	}
	atRisk, ok := byTitle["At risk goal"]
	if !ok || atRisk.Pace != "at_risk" || atRisk.DaysLeft != 10 {
		t.Fatalf("unexpected at-risk goal: %+v", atRisk)
	}
}

func TestHabitAvoidWeeklyAndHighVolume(t *testing.T) {
	svc, st, _, today := setup(t)
	now := nowRFC()
	exec := func(q string, args ...any) int64 {
		res, err := st.DB().Exec(q, args...)
		if err != nil {
			t.Fatalf("seed: %v\n%s", err, q)
		}
		id, _ := res.LastInsertId()
		return id
	}
	// Avoid habit with two slip days in the last 11 days.
	avoidID := exec(`INSERT INTO habits(name, color, kind, target_type, start_date, created_at, updated_at)
		VALUES('Quit soda', '#a35f05', 'avoid', 'check', ?, ?, ?)`, addDays(today, -10), now, now)
	exec(`INSERT INTO habit_slips(habit_id, date, created_at, updated_at) VALUES(?, ?, ?, ?)`, avoidID, addDays(today, -2), now, now)
	exec(`INSERT INTO habit_slips(habit_id, date, created_at, updated_at) VALUES(?, ?, ?, ?)`, avoidID, addDays(today, -5), now, now)

	// Weekly habit spanning last week and this week.
	ws := weekStart(today)
	weeklyID := exec(`INSERT INTO habits(name, color, kind, target_type, times_per_week, target_value, start_date, created_at, updated_at)
		VALUES('Gym 3x', '#4f46e5', 'build', 'weekly', 3, 3, ?, ?, ?)`, addDays(ws, -7), now, now)
	for _, off := range []int{0, 2, 4} {
		day := addDays(addDays(ws, -7), off)
		if day <= today {
			exec(`INSERT INTO habit_logs(habit_id, date, value, created_at, updated_at) VALUES(?, ?, 1, ?, ?)`, weeklyID, day, now, now)
		}
	}
	todayOffset := daysBetween(ws, today)
	for _, off := range []int{0, 1, 2} {
		if off <= todayOffset {
			exec(`INSERT INTO habit_logs(habit_id, date, value, created_at, updated_at) VALUES(?, ?, 1, ?, ?)`, weeklyID, addDays(ws, off), now, now)
		}
	}

	// High-volume daily habit: 3 years of logs inserted in one transaction.
	longID := exec(`INSERT INTO habits(name, color, kind, target_type, target_value, start_date, created_at, updated_at)
		VALUES('Long habit', '#157f52', 'build', 'check', 1, ?, ?, ?)`, addDays(today, -1094), now, now)
	tx, err := st.DB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	stmt, err := tx.Prepare(`INSERT INTO habit_logs(habit_id, date, value, created_at, updated_at) VALUES(?, ?, 1, ?, ?)`)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 1000; i++ {
		if _, err := stmt.Exec(longID, addDays(today, -i), now, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := stmt.Close(); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	a, err := svc.GetAnalysis("all", "", "")
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]HabitAnalysis{}
	for _, h := range a.Habits {
		byName[h.Name] = h
	}
	avoid, ok := byName["Quit soda"]
	if !ok {
		t.Fatalf("avoid habit missing from %+v", a.Habits)
	}
	if avoid.Kind != "avoid" || avoid.SlipDays != 2 || avoid.EligibleDays != 11 || avoid.DoneDays != 9 || avoid.CompletionRate != 82 {
		t.Fatalf("unexpected avoid habit analysis: %+v", avoid)
	}
	if avoid.CurrentStreak != 2 || avoid.BestStreak != 5 {
		t.Fatalf("unexpected avoid streaks: current=%d best=%d", avoid.CurrentStreak, avoid.BestStreak)
	}
	if a.Summary.HabitSlipDays != 2 {
		t.Fatalf("expected 2 slip days in summary, got %d", a.Summary.HabitSlipDays)
	}
	weekly, ok := byName["Gym 3x"]
	if !ok {
		t.Fatalf("weekly habit missing from %+v", a.Habits)
	}
	if weekly.EligibleDays < 2 || weekly.DoneDays < 1 || weekly.CompletionRate <= 0 {
		t.Fatalf("unexpected weekly habit analysis: %+v", weekly)
	}
	long, ok := byName["Long habit"]
	if !ok || long.EligibleDays < 1000 || long.CompletionRate <= 0 || long.BestStreak < 500 {
		t.Fatalf("unexpected long-range habit analysis: %+v", long)
	}
	if len(a.HabitTrend) == 0 {
		t.Fatal("expected weekly habit trend points")
	}
	if len(a.HabitTrend) > 52 {
		t.Fatalf("habit trend should be capped near a year, got %d weeks", len(a.HabitTrend))
	}
	if len(a.HabitForecast) != 4 {
		t.Fatalf("expected 4 forecast weeks, got %d", len(a.HabitForecast))
	}
	if a.Habits[0].TrendDirection == "" {
		t.Fatalf("expected trend direction: %+v", a.Habits[0])
	}
}

func TestWeeklyReviewWizard(t *testing.T) {
	svc, st, _, today := setup(t)
	ws := weekStart(today)
	rev, err := svc.GetWeeklyReview("")
	if err != nil {
		t.Fatal(err)
	}
	if rev.WeekStart != ws || rev.WeekEnd != addDays(ws, 6) {
		t.Fatalf("unexpected range: %s..%s", rev.WeekStart, rev.WeekEnd)
	}
	if rev.Saved || len(rev.Prompts) != 7 || len(rev.AutoWins) == 0 {
		t.Fatalf("unexpected initial review: %+v", rev)
	}
	if rev.PreviousStart != addDays(ws, -7) || rev.PreviousEnd != addDays(ws, -1) {
		t.Fatalf("unexpected previous range: %s..%s", rev.PreviousStart, rev.PreviousEnd)
	}

	in := WeeklyReviewInput{
		WeekStart:  today, // normalized to Monday
		Rating:     4,
		Wins:       "Shipped the journal upgrade",
		Challenges: "Too many meetings",
		Lessons:    "Mornings are for deep work",
		NextFocus:  "Finish the analysis batch",
		HabitPlan:  "Walk before breakfast",
		GoalPlan:   "Close two milestones",
		Gratitude:  "Family and health",
	}
	saved, err := svc.SaveWeeklyReview(in)
	if err != nil {
		t.Fatal(err)
	}
	if !saved.Saved || saved.WeekStart != ws || saved.Rating != 4 || saved.Wins != in.Wins || saved.ReportID <= 0 {
		t.Fatalf("unexpected saved review: %+v", saved)
	}
	for _, want := range []string{"# Weekly review", "**Rating:** 4/5", in.Wins, in.Lessons, in.NextFocus, "## Stats snapshot", "Tasks completed"} {
		if !strings.Contains(saved.SummaryMD, want) {
			t.Fatalf("summary missing %q:\n%s", want, saved.SummaryMD)
		}
	}
	var reportCount int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM reports WHERE kind = 'weekly' AND period_start = ?`, ws).Scan(&reportCount); err != nil {
		t.Fatal(err)
	}
	if reportCount != 1 {
		t.Fatalf("want 1 weekly report, got %d", reportCount)
	}
	var reportSummary string
	if err := st.DB().QueryRow(`SELECT summary_md FROM reports WHERE kind = 'weekly' AND period_start = ?`, ws).Scan(&reportSummary); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reportSummary, in.Wins) {
		t.Fatalf("report summary missing wins: %s", reportSummary)
	}

	// Saving again updates the same week instead of duplicating.
	in.Wins = "Shipped even more"
	in.Rating = 5
	saved2, err := svc.SaveWeeklyReview(in)
	if err != nil {
		t.Fatal(err)
	}
	if saved2.Wins != "Shipped even more" || saved2.Rating != 5 {
		t.Fatalf("review not updated: %+v", saved2)
	}
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM weekly_reviews WHERE week_start = ?`, ws).Scan(&reportCount); err != nil {
		t.Fatal(err)
	}
	if reportCount != 1 {
		t.Fatalf("want 1 saved review, got %d", reportCount)
	}
	loaded, err := svc.GetWeeklyReview(addDays(ws, 3))
	if err != nil || !loaded.Saved || loaded.Wins != "Shipped even more" || loaded.Rating != 5 {
		t.Fatalf("reload failed: %+v err=%v", loaded, err)
	}

	// Adjacent week is independent.
	prev, err := svc.GetWeeklyReview(addDays(ws, -7))
	if err != nil || prev.Saved {
		t.Fatalf("previous week should be unsaved: %+v err=%v", prev, err)
	}

	// Validation.
	bad := in
	bad.Rating = 6
	if _, err := svc.SaveWeeklyReview(bad); err == nil {
		t.Fatal("expected rating validation error")
	}
	bad = in
	bad.WeekStart = "not-a-date"
	if _, err := svc.SaveWeeklyReview(bad); err == nil {
		t.Fatal("expected date validation error")
	}
	bad = in
	bad.Wins = strings.Repeat("x", 4001)
	if _, err := svc.SaveWeeklyReview(bad); err == nil {
		t.Fatal("expected field length error")
	}
}

func TestAnalysisCacheInvalidatesOnWrites(t *testing.T) {
	svc, st, _, today := setup(t)
	first, err := svc.GetAnalysis("30d", "", "")
	if err != nil {
		t.Fatal(err)
	}
	cached, err := svc.GetAnalysis("30d", "", "")
	if err != nil || cached.Summary.TasksCompleted != first.Summary.TasksCompleted {
		t.Fatalf("cache read mismatch: %+v err=%v", cached, err)
	}
	now := nowRFC()
	if _, err := st.DB().Exec(
		`INSERT INTO tasks(title, status, completed_at, created_at, updated_at) VALUES('Cache bust', 'done', ?, ?, ?)`,
		today+"T13:00:00Z", now, now,
	); err != nil {
		t.Fatal(err)
	}
	second, err := svc.GetAnalysis("30d", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if second.Summary.TasksCompleted != first.Summary.TasksCompleted+1 {
		t.Fatalf("cache did not invalidate: first=%d second=%d", first.Summary.TasksCompleted, second.Summary.TasksCompleted)
	}
}

func TestAnalyticsIndexesApplied(t *testing.T) {
	_, st, _, _ := setup(t)
	indexes := []string{
		"idx_habit_logs_date_habit_value",
		"idx_habit_slips_date_habit",
		"idx_journal_entries_range",
		"idx_goals_status_target",
		"idx_tasks_completed_range",
		"idx_money_entries_date_kind_amount",
		"idx_skill_logs_date",
	}
	for _, idx := range indexes {
		var n int
		if err := st.DB().QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, idx).Scan(&n); err != nil || n != 1 {
			t.Fatalf("index %s missing (n=%d err=%v)", idx, n, err)
		}
	}
}
