package analysis

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	kindDaily  = "daily"
	kindWeekly = "weekly"
)

// periodFor returns the date range and title of a report kind that ends at now.
func periodFor(kind string, now time.Time) (from, to, title string, err error) {
	today := now.Format(dateLayout)
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case kindDaily:
		return today, today, "Daily update — " + dayLabel(today), nil
	case kindWeekly:
		ws := weekStart(today)
		we := addDays(ws, 6)
		return ws, we, "Weekly update — " + dayLabel(ws) + " to " + dayLabel(we), nil
	default:
		return "", "", "", errors.New("report kind must be daily or weekly")
	}
}

func dayLabel(date string) string {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return date
	}
	return t.Format("Jan 2, 2006")
}

const reportSelect = `SELECT id, kind, period_start, period_end, title, currency, stats_json, summary_md, ai_summary, created_at FROM reports`

func scanReport(sc interface{ Scan(dest ...any) error }) (Report, error) {
	var r Report
	var statsJSON string
	var ai int
	if err := sc.Scan(&r.ID, &r.Kind, &r.PeriodStart, &r.PeriodEnd, &r.Title, &r.Currency, &statsJSON, &r.SummaryMD, &ai, &r.CreatedAt); err != nil {
		return r, err
	}
	r.AISummary = ai != 0
	_ = json.Unmarshal([]byte(statsJSON), &r.Stats)
	return r, nil
}

// ListReports returns stored reports, newest first.
func (s *Service) ListReports(limit int) ([]Report, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.DB().Query(reportSelect+` ORDER BY period_start DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Report{}
	for rows.Next() {
		r, err := scanReport(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetReport returns one report by id.
func (s *Service) GetReport(id int64) (Report, error) {
	if id <= 0 {
		return Report{}, errors.New("report not found")
	}
	r, err := scanReport(s.db.DB().QueryRow(reportSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return Report{}, errors.New("report not found")
	}
	return r, err
}

// GenerateReport creates or updates the daily or weekly report for now. When
// useAI is true it also asks the default AI provider for a short summary. A
// summary error does not discard the report.
func (s *Service) GenerateReport(kind string, useAI bool) (Report, error) {
	return s.generateFor(kind, time.Now(), useAI)
}

func (s *Service) generateFor(kind string, now time.Time, useAI bool) (Report, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	from, to, title, err := periodFor(kind, now)
	if err != nil {
		return Report{}, err
	}
	today := now.Format(dateLayout)
	stats, err := s.buildStats(from, to, today, nil)
	if err != nil {
		return Report{}, err
	}
	statsJSON, err := json.Marshal(stats)
	if err != nil {
		return Report{}, err
	}
	_, err = s.db.DB().Exec(
		`INSERT INTO reports(kind, period_start, period_end, title, currency, stats_json, summary_md, ai_summary, created_at)
		 VALUES(?, ?, ?, ?, ?, ?, '', 0, ?)
		 ON CONFLICT(kind, period_start) DO UPDATE SET
		   period_end = excluded.period_end,
		   title = excluded.title,
		   currency = excluded.currency,
		   stats_json = excluded.stats_json,
		   created_at = excluded.created_at`,
		kind, from, to, title, s.currency(), string(statsJSON), nowRFC(),
	)
	if err != nil {
		return Report{}, err
	}
	r, err := scanReport(s.db.DB().QueryRow(reportSelect+` WHERE kind = ? AND period_start = ?`, kind, from))
	if err != nil {
		return Report{}, err
	}

	if useAI {
		summary, aiErr := s.writeSummary(kind, from, to, stats)
		if aiErr != nil {
			r.SummaryError = "AI summary failed: " + aiErr.Error()
		} else if summary != "" {
			if _, err := s.db.DB().Exec(`UPDATE reports SET summary_md = ?, ai_summary = 1 WHERE id = ?`, summary, r.ID); err == nil {
				r.SummaryMD = summary
				r.AISummary = true
			}
		}
	}
	s.emitEvent("analysis:reports", map[string]any{"action": "generated", "kind": r.Kind, "id": r.ID})
	return r, nil
}

func (s *Service) writeSummary(kind, from, to string, stats ReportStats) (string, error) {
	if s.ai == nil {
		return "", errors.New("AI is not available")
	}
	statsJSON, _ := json.MarshalIndent(stats, "", "  ")
	label := "daily"
	if kind == kindWeekly {
		label = "weekly"
	}
	system := "You are Persona, a concise personal assistant. Write in simple, direct Markdown. Do not invent numbers."
	prompt := fmt.Sprintf(
		"Write a short %s personal update for %s to %s based on these stats.\n"+
			"Use 3 to 5 short bullet points about what got done and what stands out, then one short sentence of advice.\n"+
			"Use only these numbers:\n%s\n",
		label, from, to, string(statsJSON),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	text, err := s.ai.Complete(ctx, system, prompt)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(text), nil
}

// ReportMarkdown renders one report as Markdown.
func (s *Service) ReportMarkdown(id int64) (string, error) {
	r, err := s.GetReport(id)
	if err != nil {
		return "", err
	}
	return reportToMarkdown(r), nil
}

func reportToMarkdown(r Report) string {
	st := r.Stats
	currency := r.Currency
	if currency == "" {
		currency = "USD"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", r.Title)
	fmt.Fprintf(&b, "**Period:** %s to %s  \n", r.PeriodStart, r.PeriodEnd)
	fmt.Fprintf(&b, "**Generated:** %s\n\n", r.CreatedAt)
	b.WriteString("## Stats\n\n")
	fmt.Fprintf(&b, "- Tasks completed: %d (created: %d, overdue open: %d)\n", st.TasksCompleted, st.TasksCreated, st.TasksOverdue)
	fmt.Fprintf(&b, "- Active projects: %d\n", st.ActiveProjects)
	fmt.Fprintf(&b, "- Habits: %d of %d checks done (%d%%)\n", st.HabitChecksDone, st.HabitChecksTotal, st.HabitRate)
	fmt.Fprintf(&b, "- Best habit streak: %d days\n", st.BestHabitStreak)
	fmt.Fprintf(&b, "- Income: %s %.2f\n", currency, st.Income)
	fmt.Fprintf(&b, "- Expenses: %s %.2f\n", currency, st.Expenses)
	fmt.Fprintf(&b, "- Profit: %s %.2f\n", currency, st.Profit)
	fmt.Fprintf(&b, "- Skill practice: %s (progress change: %+d)\n", FormatMinutes(st.SkillMinutes), st.SkillProgress)
	fmt.Fprintf(&b, "- Time tracked: %s (billable: %s)\n", FormatMinutes(st.TimeMinutes), FormatMinutes(st.BillableMinutes))
	if st.JournalEntries > 0 || st.AverageMood > 0 {
		fmt.Fprintf(&b, "- Journal: %d entries (avg mood %.1f/5, avg energy %.1f/5)\n", st.JournalEntries, st.AverageMood, st.AverageEnergy)
	}
	if st.GoalsActive > 0 || st.GoalsCompleted > 0 {
		fmt.Fprintf(&b, "- Goals: %d active, %d completed in range\n", st.GoalsActive, st.GoalsCompleted)
	}
	b.WriteString("\n")
	b.WriteString("## Summary\n\n")
	if strings.TrimSpace(r.SummaryMD) != "" {
		b.WriteString(strings.TrimSpace(r.SummaryMD))
		b.WriteString("\n")
	} else {
		b.WriteString("_No AI summary was written for this report._\n")
	}
	return b.String()
}

// ExportReport writes a report as a Markdown file in the exports folder and
// returns the file path.
func (s *Service) ExportReport(id int64) (string, error) {
	r, err := s.GetReport(id)
	if err != nil {
		return "", err
	}
	content := reportToMarkdown(r)
	dir := s.exportsDir
	if strings.TrimSpace(dir) == "" {
		return "", errors.New("the exports folder is not configured")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := fmt.Sprintf("update-%s-%s.md", r.Kind, r.PeriodStart)
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// --- Schedule settings ---

var weekdays = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

func isValidClock(raw string) bool {
	_, err := time.Parse("15:04", raw)
	return err == nil && len(raw) == 5
}

// GetSchedule returns the report schedule settings.
func (s *Service) GetSchedule() (ReportSettings, error) {
	out := ReportSettings{
		DailyEnabled:       s.settingBool("report_daily_enabled", true),
		DailyTime:          "21:00",
		WeeklyEnabled:      s.settingBool("report_weekly_enabled", true),
		WeeklyTime:         "18:00",
		WeeklyDay:          "sunday",
		AutoAI:             s.settingBool("report_auto_ai", false),
		WeeklyNudgeEnabled: s.settingBool("report_weekly_nudge_enabled", false),
		WeeklyNudgeTime:    "17:00",
		WeeklyNudgeDay:     "saturday",
	}
	if v, ok, _ := s.db.GetSetting("report_weekly_nudge_time"); ok && isValidClock(strings.TrimSpace(v)) {
		out.WeeklyNudgeTime = strings.TrimSpace(v)
	}
	if v, ok, _ := s.db.GetSetting("report_weekly_nudge_day"); ok {
		day := strings.ToLower(strings.TrimSpace(v))
		for _, w := range weekdays {
			if day == w {
				out.WeeklyNudgeDay = w
				break
			}
		}
	}
	if v, ok, _ := s.db.GetSetting("report_daily_time"); ok && isValidClock(strings.TrimSpace(v)) {
		out.DailyTime = strings.TrimSpace(v)
	}
	if v, ok, _ := s.db.GetSetting("report_weekly_time"); ok && isValidClock(strings.TrimSpace(v)) {
		out.WeeklyTime = strings.TrimSpace(v)
	}
	if v, ok, _ := s.db.GetSetting("report_weekly_day"); ok {
		day := strings.ToLower(strings.TrimSpace(v))
		for _, w := range weekdays {
			if day == w {
				out.WeeklyDay = w
				break
			}
		}
	}
	return out, nil
}

// SetSchedule validates and stores the report schedule.
func (s *Service) SetSchedule(in ReportSettings) error {
	in.DailyTime = strings.TrimSpace(in.DailyTime)
	in.WeeklyTime = strings.TrimSpace(in.WeeklyTime)
	in.WeeklyDay = strings.ToLower(strings.TrimSpace(in.WeeklyDay))
	in.WeeklyNudgeDay = strings.ToLower(strings.TrimSpace(in.WeeklyNudgeDay))
	in.WeeklyNudgeTime = strings.TrimSpace(in.WeeklyNudgeTime)
	if in.WeeklyNudgeDay == "" {
		in.WeeklyNudgeDay = "saturday"
	}
	if in.WeeklyNudgeTime == "" {
		in.WeeklyNudgeTime = "17:00"
	}
	if !isValidClock(in.DailyTime) {
		return errors.New("daily time must use HH:MM")
	}
	if !isValidClock(in.WeeklyTime) {
		return errors.New("weekly time must use HH:MM")
	}
	if !isValidClock(in.WeeklyNudgeTime) {
		return errors.New("weekly review reminder time must use HH:MM")
	}
	validDay := false
	for _, w := range weekdays {
		if in.WeeklyDay == w {
			validDay = true
			break
		}
	}
	if !validDay {
		return errors.New("weekly day must be a weekday name")
	}
	validNudgeDay := false
	for _, w := range weekdays {
		if in.WeeklyNudgeDay == w {
			validNudgeDay = true
			break
		}
	}
	if !validNudgeDay {
		return errors.New("weekly review reminder day must be a weekday name")
	}
	pairs := [][2]string{
		{"report_daily_enabled", boolValue(in.DailyEnabled)},
		{"report_daily_time", in.DailyTime},
		{"report_weekly_enabled", boolValue(in.WeeklyEnabled)},
		{"report_weekly_time", in.WeeklyTime},
		{"report_weekly_day", in.WeeklyDay},
		{"report_auto_ai", boolValue(in.AutoAI)},
		{"report_weekly_nudge_enabled", boolValue(in.WeeklyNudgeEnabled)},
		{"report_weekly_nudge_day", in.WeeklyNudgeDay},
		{"report_weekly_nudge_time", in.WeeklyNudgeTime},
	}
	for _, p := range pairs {
		if err := s.db.SetSetting(p[0], p[1]); err != nil {
			return err
		}
	}
	s.emitEvent("analysis:reports", map[string]any{"action": "schedule"})
	return nil
}

func boolValue(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
