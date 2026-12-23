package analysis

import (
	"strings"
	"testing"
	"time"
)

func localTS(date string, hour, minute int) string {
	t, err := time.ParseInLocation(dateLayout, date, time.Local)
	if err != nil {
		panic(err)
	}
	t = time.Date(t.Year(), t.Month(), t.Day(), hour, minute, 0, 0, time.Local)
	return t.UTC().Format(time.RFC3339)
}

func TestFocusAnalysisStatsInsightsAndCache(t *testing.T) {
	svc, st, _, today := setup(t)
	yesterday := addDays(today, -1)
	fortyDaysAgo := addDays(today, -40)

	projectID := int64(0)
	if err := st.DB().QueryRow(`SELECT id FROM projects WHERE name = 'Alpha'`).Scan(&projectID); err != nil {
		t.Fatal(err)
	}
	res, err := st.DB().Exec(`INSERT INTO tasks(project_id, title, status, created_at, updated_at) VALUES(?, 'Focus task A', 'open', ?, ?)`, projectID, nowRFC(), nowRFC())
	if err != nil {
		t.Fatal(err)
	}
	taskA, _ := res.LastInsertId()
	res, err = st.DB().Exec(`INSERT INTO tasks(project_id, title, status, created_at, updated_at) VALUES(?, 'Focus task B', 'open', ?, ?)`, projectID, nowRFC(), nowRFC())
	if err != nil {
		t.Fatal(err)
	}
	taskB, _ := res.LastInsertId()

	insert := func(label, state string, taskID, projectID int64, seconds int, created string) {
		t.Helper()
		if _, err := st.DB().Exec(
			`INSERT INTO focus_sessions(label, task_id, project_id, planned_min, break_min, focus_seconds, state, started_at, ended_at, created_at, updated_at)
			 VALUES(?, ?, ?, 25, 5, ?, ?, ?, ?, ?, ?)`,
			label, taskID, projectID, seconds, state, created, created, created, created,
		); err != nil {
			t.Fatalf("seed focus: %v", err)
		}
	}

	// Today: 25m + 15m completed, one cancelled, one running.
	insert("Deep work", "completed", taskA, projectID, 1500, localTS(today, 9, 0))
	insert("Deep work", "completed", taskA, projectID, 900, localTS(today, 14, 0))
	insert("Interrupted", "cancelled", taskB, projectID, 120, localTS(today, 16, 0))
	insert("In progress", "running", 0, 0, 0, localTS(today, 17, 0))
	// Yesterday: one 50m completed session for task B.
	insert("Other work", "completed", taskB, projectID, 3000, localTS(yesterday, 10, 0))
	// Outside the 30-day range.
	insert("Old work", "completed", 0, 0, 600, localTS(fortyDaysAgo, 10, 0))

	a, err := svc.GetAnalysis("30d", "", "")
	if err != nil {
		t.Fatal(err)
	}
	f := a.Focus
	if f.TotalSessions != 5 || f.CompletedSessions != 3 || f.CancelledSessions != 1 {
		t.Fatalf("focus totals wrong: %+v", f)
	}
	if f.FocusSeconds != 5400 || f.FocusMinutes != 90 || f.AvgMinutes != 30 || f.CompletionRate != 75 {
		t.Fatalf("focus minutes/rate wrong: %+v", f)
	}
	if f.CurrentStreakDays != 2 || f.BestDay != yesterday || f.BestDayMinutes != 50 || f.TodayMinutes != 40 {
		t.Fatalf("focus day stats wrong: %+v", f)
	}
	if len(f.Daily) != 30 {
		t.Fatalf("daily points = %d want 30", len(f.Daily))
	}
	if f.Daily[len(f.Daily)-1].Date != today || f.Daily[len(f.Daily)-1].Minutes != 40 || f.Daily[len(f.Daily)-1].Sessions != 4 || f.Daily[len(f.Daily)-1].Completed != 2 {
		t.Fatalf("today daily point wrong: %+v", f.Daily[len(f.Daily)-1])
	}
	if f.Daily[len(f.Daily)-2].Date != yesterday || f.Daily[len(f.Daily)-2].Minutes != 50 || f.Daily[len(f.Daily)-2].Completed != 1 {
		t.Fatalf("yesterday daily point wrong: %+v", f.Daily[len(f.Daily)-2])
	}
	if len(f.TopTasks) != 2 {
		t.Fatalf("top tasks = %+v", f.TopTasks)
	}
	if f.TopTasks[0].TaskID != taskB || f.TopTasks[0].Title != "Focus task B" || f.TopTasks[0].Minutes != 50 || f.TopTasks[0].Sessions != 1 {
		t.Fatalf("top task 0 wrong: %+v", f.TopTasks[0])
	}
	if f.TopTasks[1].TaskID != taskA || f.TopTasks[1].Title != "Focus task A" || f.TopTasks[1].Minutes != 40 || f.TopTasks[1].Sessions != 2 {
		t.Fatalf("top task 1 wrong: %+v", f.TopTasks[1])
	}
	if len(f.TopProjects) != 1 || f.TopProjects[0].ProjectID != projectID || f.TopProjects[0].Name != "Alpha" || f.TopProjects[0].Minutes != 90 || f.TopProjects[0].Sessions != 3 {
		t.Fatalf("top projects wrong: %+v", f.TopProjects)
	}

	joined := strings.Join(a.Insights, "\n")
	if !strings.Contains(joined, "3 focus session(s) completed") || !strings.Contains(joined, "Best focus day") {
		t.Fatalf("focus insights missing: %v", a.Insights)
	}

	// Cache is invalidated when focus_sessions changes.
	insert("Extra", "completed", 0, 0, 600, localTS(today, 18, 0))
	a2, err := svc.GetAnalysis("30d", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if a2.Focus.TotalSessions != 6 || a2.Focus.CompletedSessions != 4 || a2.Focus.FocusMinutes != 100 || a2.Focus.TodayMinutes != 50 {
		t.Fatalf("focus stats after insert wrong: %+v", a2.Focus)
	}
	if a2.Focus.AvgMinutes != 25 || a2.Focus.CompletionRate != 80 {
		t.Fatalf("avg/rate after insert wrong: %+v", a2.Focus)
	}
	if a2.Focus.TopTasks[0].TaskID != taskB || a2.Focus.TopTasks[0].Minutes != 50 {
		t.Fatalf("top tasks after insert wrong: %+v", a2.Focus.TopTasks)
	}

	// Historical range uses that range's sessions but still reports today's focus.
	hist, err := svc.GetAnalysis("custom", yesterday, yesterday)
	if err != nil {
		t.Fatal(err)
	}
	if hist.Focus.TotalSessions != 1 || hist.Focus.FocusMinutes != 50 || hist.Focus.TodayMinutes != 50 {
		t.Fatalf("historical range focus wrong: %+v", hist.Focus)
	}
	if hist.Focus.CurrentStreakDays != 2 {
		t.Fatalf("historical range streak should still see all completed days: %+v", hist.Focus)
	}
}
