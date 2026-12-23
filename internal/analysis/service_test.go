package analysis

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"persona/internal/ai"
	"persona/internal/modules"
	"persona/internal/modules/business"
	"persona/internal/modules/focus"
	"persona/internal/modules/goals"
	"persona/internal/modules/habits"
	"persona/internal/modules/journal"
	"persona/internal/modules/projects"
	"persona/internal/modules/skills"
	"persona/internal/modules/todos"
	"persona/internal/secrets"
	"persona/internal/store"
)

func setup(t *testing.T) (*Service, *store.Store, string, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	aiSvc := ai.NewService(st, secrets.New(filepath.Join(dir, "secrets.fallback")))
	exports := filepath.Join(dir, "exports")
	svc := NewService(st, aiSvc, exports)

	projectsSvc := projects.NewService(st)
	todosSvc := todos.NewService(st)
	habitsSvc := habits.NewService(st)
	focusSvc := focus.NewService(st)
	skillsSvc := skills.NewService(st, dir)
	businessSvc := business.NewService(st, dir)
	journalSvc := journal.NewService(st)
	goalsSvc := goals.NewService(st)
	projectsSvc.SetCardStore(todosSvc)
	todosSvc.SetProjectDirectory(projectsSvc)

	reg := modules.NewRegistry(
		projects.NewModule(projectsSvc),
		todos.NewModule(todosSvc),
		habits.NewModule(habitsSvc),
		focus.NewModule(focusSvc),
		skills.NewModule(skillsSvc),
		business.NewModule(businessSvc),
		journal.NewModule(journalSvc),
		goals.NewModule(goalsSvc),
		NewModule(svc),
	)
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}

	today := time.Now().Format(dateLayout)
	yesterday := addDays(today, -1)
	now := nowRFC()
	exec := func(q string, args ...any) int64 {
		res, err := st.DB().Exec(q, args...)
		if err != nil {
			t.Fatalf("seed: %v\n%s", err, q)
		}
		id, _ := res.LastInsertId()
		return id
	}

	projID := exec(`INSERT INTO projects(name, color, status, created_at, updated_at) VALUES('Alpha', '#4f46e5', 'active', ?, ?)`, now, now)
	// Three completed tasks (two today, one yesterday) and one overdue open task.
	exec(`INSERT INTO tasks(project_id, title, status, completed_at, due_date, created_at, updated_at) VALUES(?, 'Done today', 'done', ?, '', ?, ?)`, projID, today+"T10:00:00Z", now, now)
	exec(`INSERT INTO tasks(project_id, title, status, completed_at, due_date, created_at, updated_at) VALUES(?, 'Done today 2', 'done', ?, '', ?, ?)`, projID, today+"T11:00:00Z", now, now)
	exec(`INSERT INTO tasks(project_id, title, status, completed_at, due_date, created_at, updated_at) VALUES(?, 'Done yesterday', 'done', ?, '', ?, ?)`, projID, yesterday+"T09:00:00Z", now, now)
	exec(`INSERT INTO tasks(project_id, title, status, completed_at, due_date, created_at, updated_at) VALUES(?, 'Overdue', 'open', '', ?, ?, ?)`, projID, addDays(today, -3), now, now)
	exec(`INSERT INTO tasks(title, status, completed_at, due_date, created_at, updated_at) VALUES('Later', 'open', '', ?, ?, ?)`, addDays(today, 3), now, now)

	habitID := exec(`INSERT INTO habits(name, color, kind, target_type, target_value, start_date, created_at, updated_at) VALUES('Walk', '#157f52', 'build', 'check', 1, ?, ?, ?)`, yesterday, now, now)
	exec(`INSERT INTO habit_logs(habit_id, date, value, created_at, updated_at) VALUES(?, ?, 1, ?, ?)`, habitID, yesterday, now, now)
	exec(`INSERT INTO habit_logs(habit_id, date, value, created_at, updated_at) VALUES(?, ?, 1, ?, ?)`, habitID, today, now, now)

	skillID := exec(`INSERT INTO skills(name, color, category, status, progress, created_at, updated_at) VALUES('Go', '#6d3fc0', 'Tech', 'learning', 20, ?, ?)`, now, now)
	exec(`INSERT INTO skill_logs(skill_id, date, minutes, progress_delta, created_at) VALUES(?, ?, 45, 5, ?)`, skillID, today, now)

	clientID := exec(`INSERT INTO clients(name, created_at, updated_at) VALUES('Client A', ?, ?)`, now, now)
	exec(`INSERT INTO money_entries(date, kind, amount, client_id, created_at, updated_at) VALUES(?, 'income', 1000, ?, ?, ?)`, today, clientID, now, now)
	exec(`INSERT INTO money_entries(date, kind, amount, created_at, updated_at) VALUES(?, 'expense', 300, ?, ?)`, today, now, now)

	invID := exec(`INSERT INTO invoices(number, client_id, issue_date, due_date, status, tax_pct, discount, created_at, updated_at) VALUES('INV-2026-0001', ?, ?, ?, 'sent', 10, 0, ?, ?)`, clientID, today, today, now, now)
	exec(`INSERT INTO invoice_items(invoice_id, description, quantity, unit_price, position) VALUES(?, 'Work', 2, 500, 0)`, invID)
	exec(`INSERT INTO payments(invoice_id, date, amount, created_at) VALUES(?, ?, 400, ?)`, invID, today, now)

	var leadStage int64
	if err := st.DB().QueryRow(`SELECT id FROM deal_stages WHERE name = 'Lead'`).Scan(&leadStage); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO deals(title, client_id, stage_id, value, probability, created_at, updated_at) VALUES('Big deal', ?, ?, 1000, 50, ?, ?)`, clientID, leadStage, now, now)

	exec(`INSERT INTO time_entries(project_id, description, start_at, end_at, duration_minutes, billable, hourly_rate, created_at, updated_at) VALUES(?, 'Build', ?, ?, 60, 1, 100, ?, ?)`, projID, today+"T09:00:00Z", today+"T10:00:00Z", now, now)

	return svc, st, exports, today
}

func TestAnalysisNumbers(t *testing.T) {
	svc, _, _, today := setup(t)
	a, err := svc.GetAnalysis("30d", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if a.From != addDays(today, -29) || a.To != today {
		t.Fatalf("unexpected range: %s..%s", a.From, a.To)
	}
	s := a.Summary
	if s.TasksCompleted != 3 || s.TasksOverdue != 1 || s.ActiveProjects != 1 {
		t.Fatalf("unexpected task stats: %+v", s)
	}
	if s.HabitChecksDone != 2 || s.HabitChecksTotal != 2 || s.HabitRate != 100 || s.BestHabitStreak != 2 {
		t.Fatalf("unexpected habit stats: %+v", s)
	}
	if s.Income != 1000 || s.Expenses != 300 || s.Profit != 700 {
		t.Fatalf("unexpected money stats: %+v", s)
	}
	if s.SkillMinutes != 45 || s.SkillProgress != 5 {
		t.Fatalf("unexpected skill stats: %+v", s)
	}
	if s.TimeMinutes != 60 || s.BillableMinutes != 60 {
		t.Fatalf("unexpected time stats: %+v", s)
	}
	if len(a.TaskFlow) == 0 || a.TaskFlow[len(a.TaskFlow)-1].Count != 3 {
		t.Fatalf("unexpected task flow: %+v", a.TaskFlow)
	}
	if len(a.Projects) != 1 || a.Projects[0].Total != 4 || a.Projects[0].Done != 3 || a.Projects[0].Progress != 75 {
		t.Fatalf("unexpected projects: %+v", a.Projects)
	}
	if len(a.Habits) != 1 || a.Habits[0].CompletionRate != 100 || a.Habits[0].CurrentStreak != 2 || a.Habits[0].BestStreak != 2 {
		t.Fatalf("unexpected habits: %+v", a.Habits)
	}
	if len(a.HabitHeatmap) == 0 || a.HabitHeatmap[len(a.HabitHeatmap)-1].Date != today || a.HabitHeatmap[len(a.HabitHeatmap)-1].Done != 1 {
		t.Fatalf("unexpected heatmap: %+v", a.HabitHeatmap)
	}
	foundMonth := false
	for _, m := range a.Monthly {
		if m.Month == today[:7] {
			foundMonth = true
			if m.Income != 1000 || m.Expense != 300 {
				t.Fatalf("unexpected month totals: %+v", m)
			}
		}
	}
	if !foundMonth {
		t.Fatalf("current month missing from monthly series: %+v", a.Monthly)
	}
	if len(a.TopClients) != 1 || a.TopClients[0].Name != "Client A" || a.TopClients[0].Income != 1000 {
		t.Fatalf("unexpected top clients: %+v", a.TopClients)
	}
	if a.OutstandingTotal != 700 || a.OutstandingCount != 1 {
		t.Fatalf("unexpected outstanding: total=%v count=%d", a.OutstandingTotal, a.OutstandingCount)
	}
	if a.PipelineValue != 500 {
		t.Fatalf("unexpected pipeline value: %v", a.PipelineValue)
	}
	if len(a.Skills) != 1 || a.Skills[0].Minutes != 45 || a.Skills[0].ProgressDelta != 5 {
		t.Fatalf("unexpected skills: %+v", a.Skills)
	}
	if len(a.TimeByProject) != 1 || a.TimeByProject[0].Minutes != 60 || a.TimeByProject[0].Amount != 100 {
		t.Fatalf("unexpected time breakdown: %+v", a.TimeByProject)
	}

	all, err := svc.GetAnalysis("all", "", "")
	if err != nil || all.From == "" || all.From > today {
		t.Fatalf("all range: %v %+v", err, all)
	}
	if _, err := svc.GetAnalysis("custom", today, addDays(today, -1)); err == nil {
		t.Fatal("expected custom range error for reversed dates")
	}
	if _, err := svc.GetAnalysis("bogus", "", ""); err == nil {
		t.Fatal("expected unknown preset error")
	}
	if got, err := svc.GetAnalysis("custom", today, today); err != nil || got.From != today {
		t.Fatalf("custom range: %v %+v", err, got)
	}
}

func TestReportsGenerateExportAndSchedule(t *testing.T) {
	svc, st, exports, today := setup(t)

	daily, err := svc.GenerateReport("daily", false)
	if err != nil {
		t.Fatal(err)
	}
	if daily.Kind != kindDaily || daily.PeriodStart != today || daily.PeriodEnd != today {
		t.Fatalf("unexpected daily report: %+v", daily)
	}
	if !strings.Contains(daily.Title, "Daily update") {
		t.Fatalf("unexpected title: %q", daily.Title)
	}
	if daily.Stats.TasksCompleted != 2 || daily.Stats.Profit != 700 || daily.Stats.HabitRate != 100 || daily.Stats.HabitChecksDone != 1 {
		t.Fatalf("unexpected report stats: %+v", daily.Stats)
	}

	// Regenerating updates the same row instead of adding a new one.
	if _, err := svc.GenerateReport("daily", false); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListReports(10)
	if err != nil || len(list) != 1 {
		t.Fatalf("want 1 report after regenerate, got %d (%v)", len(list), err)
	}

	// AI summary without a provider keeps the report and reports the error.
	aiReport, err := svc.GenerateReport("daily", true)
	if err != nil {
		t.Fatal(err)
	}
	if aiReport.SummaryError == "" || aiReport.AISummary {
		t.Fatalf("expected AI summary error, got %+v", aiReport)
	}

	weekly, err := svc.GenerateReport("weekly", false)
	if err != nil {
		t.Fatal(err)
	}
	ws := weekStart(today)
	if weekly.PeriodStart != ws || weekly.PeriodEnd != addDays(ws, 6) || !strings.Contains(weekly.Title, "Weekly update") {
		t.Fatalf("unexpected weekly report: %+v", weekly)
	}

	path, err := svc.ExportReport(daily.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(path, exports) || !strings.HasSuffix(path, "update-daily-"+today+".md") {
		t.Fatalf("unexpected export path: %s", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{"# Daily update", "Tasks completed: 2", "700.00", "No AI summary"} {
		if !strings.Contains(text, want) {
			t.Fatalf("export missing %q:\n%s", want, text)
		}
	}

	// Schedule validation.
	if err := svc.SetSchedule(ReportSettings{DailyEnabled: true, DailyTime: "25:00", WeeklyEnabled: true, WeeklyTime: "18:00", WeeklyDay: "sunday"}); err == nil {
		t.Fatal("expected invalid daily time error")
	}
	if err := svc.SetSchedule(ReportSettings{DailyEnabled: true, DailyTime: "21:00", WeeklyEnabled: true, WeeklyTime: "18:00", WeeklyDay: "funday"}); err == nil {
		t.Fatal("expected invalid weekday error")
	}
	if err := svc.SetSchedule(ReportSettings{DailyEnabled: false, DailyTime: "21:00", WeeklyEnabled: true, WeeklyTime: "18:00", WeeklyDay: "sunday", AutoAI: false}); err != nil {
		t.Fatal(err)
	}
	sch, err := svc.GetSchedule()
	if err != nil || sch.DailyEnabled || !sch.WeeklyEnabled || sch.WeeklyDay != "sunday" || sch.DailyTime != "21:00" {
		t.Fatalf("unexpected schedule: %+v %v", sch, err)
	}

	// Scheduler creates a due daily report once, and does not duplicate it.
	if _, err := st.DB().Exec(`DELETE FROM reports WHERE kind = 'daily'`); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSchedule(ReportSettings{DailyEnabled: true, DailyTime: "21:00", WeeklyEnabled: false, WeeklyTime: "18:00", WeeklyDay: "sunday"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	before := now.Format(dateLayout) + " 21:30"
	at, _ := time.Parse("2006-01-02 15:04", before)
	svc.runScheduled(at.Add(-75 * time.Minute)) // 20:15: not due
	if svc.reportExists(kindDaily, today) {
		t.Fatal("scheduler created a daily report before the scheduled time")
	}
	svc.runScheduled(at)
	if !svc.reportExists(kindDaily, today) {
		t.Fatal("scheduler did not create the due daily report")
	}
	countRows := func() int {
		var n int
		_ = st.DB().QueryRow(`SELECT COUNT(*) FROM reports WHERE kind = 'daily'`).Scan(&n)
		return n
	}
	if countRows() != 1 {
		t.Fatalf("want 1 daily report, got %d", countRows())
	}
	svc.runScheduled(at)
	if countRows() != 1 {
		t.Fatalf("scheduler duplicated the daily report: %d", countRows())
	}

	// Weekly scheduler fires only on the set weekday and time.
	if _, err := st.DB().Exec(`DELETE FROM reports WHERE kind = 'weekly'`); err != nil {
		t.Fatal(err)
	}
	dayName := weekdays[int(now.Weekday())]
	if err := svc.SetSchedule(ReportSettings{DailyEnabled: false, DailyTime: "21:00", WeeklyEnabled: true, WeeklyTime: "18:00", WeeklyDay: dayName}); err != nil {
		t.Fatal(err)
	}
	weekAt, _ := time.Parse("2006-01-02 15:04", now.Format(dateLayout)+" 18:30")
	svc.runScheduled(weekAt)
	if !svc.reportExists(kindWeekly, weekStart(today)) {
		t.Fatal("scheduler did not create the due weekly report")
	}
}
