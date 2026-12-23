package analysis

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const maxReviewFieldLen = 4000

func normalizeWeek(raw string) (string, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = todayLocal()
	}
	if _, err := time.Parse(dateLayout, raw); err != nil {
		return "", "", errors.New("week start must use YYYY-MM-DD")
	}
	ws := weekStart(raw)
	return ws, addDays(ws, 6), nil
}

func weeklyReviewPrompts() []ReviewPrompt {
	return []ReviewPrompt{
		{Key: "wins", Question: "What went well this week?", Hint: "Wins, progress and moments worth remembering."},
		{Key: "challenges", Question: "What was hard or got in the way?", Hint: "Blockers, drains and unfinished things."},
		{Key: "lessons", Question: "What did you learn?", Hint: "A lesson, insight or pattern you noticed."},
		{Key: "nextFocus", Question: "What is the one focus for next week?", Hint: "Pick the single most important outcome."},
		{Key: "habitPlan", Question: "How will you support your habits next week?", Hint: "A small, specific change to a routine or environment."},
		{Key: "goalPlan", Question: "What is the next step for your goals?", Hint: "The next milestone or action to move a goal forward."},
		{Key: "gratitude", Question: "What are you grateful for this week?", Hint: "People, health, opportunities or small comforts."},
	}
}

// GetWeeklyReview returns the data and saved answers for the week containing
// date. An empty date means the current week.
func (s *Service) GetWeeklyReview(date string) (WeeklyReview, error) {
	ws, we, err := normalizeWeek(date)
	if err != nil {
		return WeeklyReview{}, err
	}
	out := WeeklyReview{
		WeekStart:     ws,
		WeekEnd:       we,
		PreviousStart: addDays(ws, -7),
		PreviousEnd:   addDays(ws, -1),
		Habits:        []HabitAnalysis{},
		Journal:       JournalAnalysis{MoodTrend: []JournalDayPoint{}},
		Goals:         GoalsAnalysis{TopGoals: []GoalInsight{}},
		Correlations:  []Correlation{},
		AutoWins:      []string{},
		Prompts:       weeklyReviewPrompts(),
	}
	a, err := s.GetAnalysis("custom", ws, we)
	if err != nil {
		return WeeklyReview{}, err
	}
	out.Stats = a.Summary
	out.Habits = a.Habits
	out.Journal = a.Journal
	out.Goals = a.Goals
	out.Correlations = a.Correlations
	out.AutoWins = reviewAutoWins(a)
	prev, err := s.buildStats(out.PreviousStart, out.PreviousEnd, todayLocal(), nil)
	if err != nil {
		return WeeklyReview{}, err
	}
	out.PreviousStats = prev

	var (
		rating                                          int
		wins, challenges, lessons, nextFocus, habitPlan string
		goalPlan, gratitude, summaryMD, updatedAt       string
		reportID                                        int64
	)
	err = s.db.DB().QueryRow(
		`SELECT rating, wins, challenges, lessons, next_focus, habit_plan, goal_plan, gratitude, summary_md, report_id, updated_at
		 FROM weekly_reviews WHERE week_start = ?`, ws,
	).Scan(&rating, &wins, &challenges, &lessons, &nextFocus, &habitPlan, &goalPlan, &gratitude, &summaryMD, &reportID, &updatedAt)
	if err == nil {
		out.Saved = true
		out.Rating = rating
		out.Wins = wins
		out.Challenges = challenges
		out.Lessons = lessons
		out.NextFocus = nextFocus
		out.HabitPlan = habitPlan
		out.GoalPlan = goalPlan
		out.Gratitude = gratitude
		out.SummaryMD = summaryMD
		out.ReportID = reportID
		out.UpdatedAt = updatedAt
	} else if err != sql.ErrNoRows {
		return WeeklyReview{}, err
	}
	return out, nil
}

func reviewAutoWins(a Analysis) []string {
	out := []string{}
	s := a.Summary
	if s.TasksCompleted > 0 {
		out = append(out, fmt.Sprintf("Completed %d task(s).", s.TasksCompleted))
	}
	if s.HabitChecksTotal > 0 {
		out = append(out, fmt.Sprintf("Habits %d%% (%d/%d checks, best streak %d days).", s.HabitRate, s.HabitChecksDone, s.HabitChecksTotal, s.BestHabitStreak))
	}
	if s.JournalEntries > 0 {
		out = append(out, fmt.Sprintf("Journaled %d day(s) — average mood %.1f/5, energy %.1f/5.", s.JournalEntries, s.AverageMood, s.AverageEnergy))
	}
	if s.GoalsCompleted > 0 {
		out = append(out, fmt.Sprintf("Completed %d goal(s).", s.GoalsCompleted))
	}
	if s.Profit > 0 {
		out = append(out, fmt.Sprintf("Positive profit: %s %.2f.", a.Currency, s.Profit))
	}
	if s.TimeMinutes > 0 {
		out = append(out, fmt.Sprintf("Tracked %s of focused time.", FormatMinutes(s.TimeMinutes)))
	}
	return out
}

func normalizeReviewText(raw string) (string, error) {
	t := strings.TrimSpace(raw)
	if utf8.RuneCountInString(t) > maxReviewFieldLen {
		return "", fmt.Errorf("review fields cannot exceed %d characters", maxReviewFieldLen)
	}
	return t, nil
}

// SaveWeeklyReview stores the wizard answers, creates or updates the weekly
// report and returns the refreshed review payload.
func (s *Service) SaveWeeklyReview(in WeeklyReviewInput) (WeeklyReview, error) {
	ws, we, err := normalizeWeek(in.WeekStart)
	if err != nil {
		return WeeklyReview{}, err
	}
	if in.Rating < 0 || in.Rating > 5 {
		return WeeklyReview{}, errors.New("rating must be between 0 and 5")
	}
	fields := []*string{&in.Wins, &in.Challenges, &in.Lessons, &in.NextFocus, &in.HabitPlan, &in.GoalPlan, &in.Gratitude}
	for _, f := range fields {
		v, err := normalizeReviewText(*f)
		if err != nil {
			return WeeklyReview{}, err
		}
		*f = v
	}
	today := todayLocal()
	stats, err := s.buildStats(ws, we, today, nil)
	if err != nil {
		return WeeklyReview{}, err
	}
	statsJSON, err := json.Marshal(stats)
	if err != nil {
		return WeeklyReview{}, err
	}
	review := WeeklyReview{
		WeekStart:  ws,
		WeekEnd:    we,
		Rating:     in.Rating,
		Wins:       in.Wins,
		Challenges: in.Challenges,
		Lessons:    in.Lessons,
		NextFocus:  in.NextFocus,
		HabitPlan:  in.HabitPlan,
		GoalPlan:   in.GoalPlan,
		Gratitude:  in.Gratitude,
		Stats:      stats,
	}
	summary := reviewToMarkdown(review, s.currency())
	title := "Weekly review — " + dayLabel(ws) + " to " + dayLabel(we)
	now := nowRFC()
	_, err = s.db.DB().Exec(
		`INSERT INTO reports(kind, period_start, period_end, title, currency, stats_json, summary_md, ai_summary, created_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, 0, ?)
		 ON CONFLICT(kind, period_start) DO UPDATE SET
		   period_end = excluded.period_end,
		   title = excluded.title,
		   currency = excluded.currency,
		   stats_json = excluded.stats_json,
		   summary_md = excluded.summary_md,
		   ai_summary = 0,
		   created_at = excluded.created_at`,
		kindWeekly, ws, we, title, s.currency(), string(statsJSON), summary, now,
	)
	if err != nil {
		return WeeklyReview{}, err
	}
	var reportID int64
	if err := s.db.DB().QueryRow(
		`SELECT id FROM reports WHERE kind = ? AND period_start = ?`, kindWeekly, ws,
	).Scan(&reportID); err != nil {
		return WeeklyReview{}, err
	}
	_, err = s.db.DB().Exec(
		`INSERT INTO weekly_reviews(week_start, week_end, rating, wins, challenges, lessons, next_focus,
		   habit_plan, goal_plan, gratitude, stats_json, summary_md, report_id, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(week_start) DO UPDATE SET
		   week_end = excluded.week_end, rating = excluded.rating, wins = excluded.wins,
		   challenges = excluded.challenges, lessons = excluded.lessons, next_focus = excluded.next_focus,
		   habit_plan = excluded.habit_plan, goal_plan = excluded.goal_plan, gratitude = excluded.gratitude,
		   stats_json = excluded.stats_json, summary_md = excluded.summary_md, report_id = excluded.report_id,
		   updated_at = excluded.updated_at`,
		ws, we, in.Rating, in.Wins, in.Challenges, in.Lessons, in.NextFocus,
		in.HabitPlan, in.GoalPlan, in.Gratitude, string(statsJSON), summary, reportID, now, now,
	)
	if err != nil {
		return WeeklyReview{}, err
	}
	s.emitEvent("analysis:reports", map[string]any{"action": "weekly-review", "weekStart": ws, "id": reportID})
	return s.GetWeeklyReview(ws)
}

func reviewSection(b *strings.Builder, title, body string) {
	body = strings.TrimSpace(body)
	if body == "" {
		return
	}
	fmt.Fprintf(b, "## %s\n\n%s\n\n", title, body)
}

func reviewToMarkdown(r WeeklyReview, currency string) string {
	if currency == "" {
		currency = "USD"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Weekly review — %s to %s\n\n", dayLabel(r.WeekStart), dayLabel(r.WeekEnd))
	fmt.Fprintf(&b, "**Period:** %s to %s  \n", r.WeekStart, r.WeekEnd)
	if r.Rating > 0 {
		fmt.Fprintf(&b, "**Rating:** %d/5\n\n", r.Rating)
	} else {
		b.WriteString("\n")
	}
	wroteAny := false
	for _, s := range []struct{ title, body string }{
		{"Wins", r.Wins},
		{"Challenges", r.Challenges},
		{"Lessons", r.Lessons},
		{"Next week focus", r.NextFocus},
		{"Habit plan", r.HabitPlan},
		{"Goal plan", r.GoalPlan},
		{"Gratitude", r.Gratitude},
	} {
		if strings.TrimSpace(s.body) != "" {
			wroteAny = true
		}
		reviewSection(&b, s.title, s.body)
	}
	if !wroteAny {
		b.WriteString("_No reflection fields were filled in._\n\n")
	}
	st := r.Stats
	b.WriteString("## Stats snapshot\n\n")
	fmt.Fprintf(&b, "- Tasks completed: %d (created: %d)\n", st.TasksCompleted, st.TasksCreated)
	if st.HabitChecksTotal > 0 {
		fmt.Fprintf(&b, "- Habits: %d/%d checks (%d%%), best streak %d days\n", st.HabitChecksDone, st.HabitChecksTotal, st.HabitRate, st.BestHabitStreak)
	}
	if st.HabitSlipDays > 0 {
		fmt.Fprintf(&b, "- Avoid-habit slip days: %d\n", st.HabitSlipDays)
	}
	if st.JournalEntries > 0 {
		fmt.Fprintf(&b, "- Journal: %d entries, avg mood %.1f/5, avg energy %.1f/5\n", st.JournalEntries, st.AverageMood, st.AverageEnergy)
	}
	if st.GoalsActive > 0 || st.GoalsCompleted > 0 {
		fmt.Fprintf(&b, "- Goals: %d active, %d completed in range\n", st.GoalsActive, st.GoalsCompleted)
	}
	if st.Income != 0 || st.Expenses != 0 {
		fmt.Fprintf(&b, "- Money: income %s %.2f, expenses %s %.2f, profit %s %.2f\n", currency, st.Income, currency, st.Expenses, currency, st.Profit)
	}
	if st.TimeMinutes > 0 || st.SkillMinutes > 0 {
		fmt.Fprintf(&b, "- Time tracked: %s (billable: %s), skill practice: %s\n", FormatMinutes(st.TimeMinutes), FormatMinutes(st.BillableMinutes), FormatMinutes(st.SkillMinutes))
	}
	return b.String()
}

// DraftWeeklyReview asks the default AI provider for a short suggestion for
// each wizard field. The user can edit everything before saving.
func (s *Service) DraftWeeklyReview(date string) (WeeklyReviewDraft, error) {
	if s.ai == nil {
		return WeeklyReviewDraft{}, errors.New("AI is not available")
	}
	review, err := s.GetWeeklyReview(date)
	if err != nil {
		return WeeklyReviewDraft{}, err
	}
	type habitBrief struct {
		Name       string `json:"name"`
		Kind       string `json:"kind"`
		Rate       int    `json:"rate"`
		BestStreak int    `json:"bestStreak"`
	}
	type goalBrief struct {
		Title    string `json:"title"`
		Progress int    `json:"progress"`
		Pace     string `json:"pace"`
		Category string `json:"category"`
		Target   string `json:"target"`
	}
	hb := make([]habitBrief, 0, len(review.Habits))
	for _, h := range review.Habits {
		hb = append(hb, habitBrief{h.Name, h.Kind, h.CompletionRate, h.BestStreak})
	}
	gb := make([]goalBrief, 0, len(review.Goals.TopGoals))
	for _, g := range review.Goals.TopGoals {
		gb = append(gb, goalBrief{g.Title, g.Progress, g.Pace, g.Category, g.TargetDate})
	}
	contextJSON, _ := json.MarshalIndent(map[string]any{
		"week":         review.WeekStart + " to " + review.WeekEnd,
		"stats":        review.Stats,
		"previousWeek": review.PreviousStats,
		"habits":       hb,
		"goals":        gb,
		"journal":      map[string]any{"entries": review.Journal.WrittenDays, "avgMood": review.Journal.AverageMood, "avgEnergy": review.Journal.AverageEnergy, "moodSlope": review.Journal.MoodSlope},
		"correlations": review.Correlations,
		"highlights":   review.AutoWins,
	}, "", "  ")
	system := "You are Persona, a calm, practical weekly review coach. Reply with ONLY a valid JSON object and no markdown fences. " +
		"Use keys wins, challenges, lessons, nextFocus, habitPlan, goalPlan, gratitude. Each value is a short plain-text or Markdown string (1-3 sentences). " +
		"Do not invent numbers that are not in the data."
	prompt := fmt.Sprintf("Write a concise weekly review draft for the week below. Be supportive and specific.\n\nData:\n%s\n", string(contextJSON))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	raw, err := s.ai.Complete(ctx, system, prompt)
	if err != nil {
		return WeeklyReviewDraft{}, err
	}
	text := strings.TrimSpace(raw)
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return WeeklyReviewDraft{}, errors.New("AI returned an unreadable review draft")
	}
	var draft WeeklyReviewDraft
	if err := json.Unmarshal([]byte(text[start:end+1]), &draft); err != nil {
		return WeeklyReviewDraft{}, errors.New("AI returned an unreadable review draft")
	}
	trunc := func(v string) string {
		v = strings.TrimSpace(v)
		if utf8.RuneCountInString(v) > maxReviewFieldLen {
			v = string([]rune(v)[:maxReviewFieldLen])
		}
		return v
	}
	draft.Wins = trunc(draft.Wins)
	draft.Challenges = trunc(draft.Challenges)
	draft.Lessons = trunc(draft.Lessons)
	draft.NextFocus = trunc(draft.NextFocus)
	draft.HabitPlan = trunc(draft.HabitPlan)
	draft.GoalPlan = trunc(draft.GoalPlan)
	draft.Gratitude = trunc(draft.Gratitude)
	draft.UsedAI = true
	return draft, nil
}
