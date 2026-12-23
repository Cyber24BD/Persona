package analysis

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// localDayBoundsUTC turns a local date into its UTC [start, end) bounds.
func localDayBoundsUTC(date string) (time.Time, time.Time, error) {
	t, err := time.ParseInLocation(dateLayout, date, time.Local)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	return t.UTC(), t.AddDate(0, 0, 1).UTC(), nil
}

func ceilMinutes(seconds int) int {
	if seconds <= 0 {
		return 0
	}
	m := (seconds + 59) / 60
	if m < 1 {
		m = 1
	}
	return m
}

func focusStreakDays(dates map[string]bool, today string) int {
	day := today
	if !dates[day] {
		day = addDays(day, -1)
	}
	streak := 0
	for dates[day] {
		streak++
		day = addDays(day, -1)
	}
	return streak
}

type focusSessionRow struct {
	date      string
	state     string
	seconds   int
	taskID    int64
	projectID int64
	label     string
}

type focusAgg struct {
	sessions int
	seconds  int
	label    string
}

func sortedTop[T any](m map[int64]*focusAgg, limit int, build func(id int64, a *focusAgg) T) []T {
	if len(m) == 0 {
		return []T{}
	}
	type pair struct {
		id int64
		a  *focusAgg
	}
	items := make([]pair, 0, len(m))
	for id, a := range m {
		items = append(items, pair{id: id, a: a})
	}
	sort.SliceStable(items, func(i, j int) bool {
		mi, mj := ceilMinutes(items[i].a.seconds), ceilMinutes(items[j].a.seconds)
		if mi != mj {
			return mi > mj
		}
		if items[i].a.sessions != items[j].a.sessions {
			return items[i].a.sessions > items[j].a.sessions
		}
		return items[i].id < items[j].id
	})
	if len(items) > limit {
		items = items[:limit]
	}
	out := make([]T, 0, len(items))
	for _, it := range items {
		out = append(out, build(it.id, it.a))
	}
	return out
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// focusAnalysis aggregates focus_sessions read-only for the selected range.
func (s *Service) focusAnalysis(from, to, today string) (FocusAnalysis, error) {
	out := FocusAnalysis{
		Daily:       []FocusDayPoint{},
		TopTasks:    []FocusTaskInsight{},
		TopProjects: []FocusProjectInsight{},
	}
	start, _, err := localDayBoundsUTC(from)
	if err != nil {
		return out, err
	}
	_, end, err := localDayBoundsUTC(to)
	if err != nil {
		return out, err
	}

	// Daily bars span the range, capped to the last year for very long ranges.
	windowStart := from
	if daysBetween(from, to) > 366 {
		windowStart = addDays(to, -365)
	}
	dayIndex := map[string]int{}
	for d := windowStart; d <= to; d = addDays(d, 1) {
		dayIndex[d] = len(out.Daily)
		out.Daily = append(out.Daily, FocusDayPoint{Date: d})
	}

	rows, err := s.db.DB().Query(
		`SELECT created_at, state, focus_seconds, task_id, project_id, label FROM focus_sessions
		 WHERE created_at >= ? AND created_at < ?`,
		nowRFCFormattedUTC(start), nowRFCFormattedUTC(end),
	)
	if err != nil {
		return out, err
	}
	sessions := []focusSessionRow{}
	for rows.Next() {
		var created, state, label string
		var seconds int
		var taskID, projectID int64
		if err := rows.Scan(&created, &state, &seconds, &taskID, &projectID, &label); err != nil {
			_ = rows.Close()
			return out, err
		}
		t, parseErr := time.Parse(time.RFC3339, created)
		if parseErr != nil {
			continue
		}
		sessions = append(sessions, focusSessionRow{
			date:      t.In(time.Local).Format(dateLayout),
			state:     state,
			seconds:   seconds,
			taskID:    taskID,
			projectID: projectID,
			label:     strings.TrimSpace(label),
		})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return out, err
	}
	_ = rows.Close()

	daySeconds := map[string]int{}
	taskAgg := map[int64]*focusAgg{}
	projectAgg := map[int64]*focusAgg{}

	for _, r := range sessions {
		out.TotalSessions++
		if idx, ok := dayIndex[r.date]; ok {
			out.Daily[idx].Sessions++
		}
		switch r.state {
		case "completed":
			out.CompletedSessions++
			sec := r.seconds
			if sec < 0 {
				sec = 0
			}
			out.FocusSeconds += sec
			if idx, ok := dayIndex[r.date]; ok {
				out.Daily[idx].Completed++
				daySeconds[r.date] += sec
			}
			if r.taskID > 0 {
				a := taskAgg[r.taskID]
				if a == nil {
					a = &focusAgg{label: r.label}
					taskAgg[r.taskID] = a
				}
				a.sessions++
				a.seconds += sec
			}
			if r.projectID > 0 {
				a := projectAgg[r.projectID]
				if a == nil {
					a = &focusAgg{label: r.label}
					projectAgg[r.projectID] = a
				}
				a.sessions++
				a.seconds += sec
			}
		case "cancelled":
			out.CancelledSessions++
		}
	}

	out.FocusMinutes = ceilMinutes(out.FocusSeconds)
	if out.CompletedSessions > 0 {
		out.AvgMinutes = round1(float64(out.FocusMinutes) / float64(out.CompletedSessions))
	}
	if finished := out.CompletedSessions + out.CancelledSessions; finished > 0 {
		out.CompletionRate = int(math.Round(float64(out.CompletedSessions) * 100 / float64(finished)))
	}

	for i := range out.Daily {
		p := &out.Daily[i]
		p.Minutes = ceilMinutes(daySeconds[p.Date])
		if p.Minutes > out.BestDayMinutes || (p.Minutes == out.BestDayMinutes && p.Minutes > 0 && out.BestDay == "") {
			out.BestDayMinutes = p.Minutes
			out.BestDay = p.Date
		}
	}
	if out.BestDay == "" {
		for i := range out.Daily {
			if out.Daily[i].Minutes > 0 {
				out.BestDay = out.Daily[i].Date
				out.BestDayMinutes = out.Daily[i].Minutes
				break
			}
		}
	}
	// The current streak looks at every completed focus day, not just the
	// selected range.
	if streakDates, serr := s.focusCompletedDates(today); serr == nil {
		out.CurrentStreakDays = focusStreakDays(streakDates, today)
	}

	// Today's focus minutes across all sessions, even when the range is historical.
	todayStart, todayEnd, err := localDayBoundsUTC(today)
	if err == nil {
		var todaySeconds int
		if qerr := s.db.DB().QueryRow(
			`SELECT COALESCE(SUM(focus_seconds), 0) FROM focus_sessions
			 WHERE state = 'completed' AND created_at >= ? AND created_at < ?`,
			nowRFCFormattedUTC(todayStart), nowRFCFormattedUTC(todayEnd),
		).Scan(&todaySeconds); qerr == nil {
			out.TodayMinutes = ceilMinutes(todaySeconds)
		}
	}

	// Resolve task titles (read-only lookup in todos' table).
	taskTitles := map[int64]string{}
	if len(taskAgg) > 0 {
		ids := make([]any, 0, len(taskAgg))
		for id := range taskAgg {
			ids = append(ids, id)
		}
		qrows, qerr := s.db.DB().Query(
			`SELECT id, title FROM tasks WHERE id IN (`+placeholders(len(ids))+`)`, ids...,
		)
		if qerr == nil {
			for qrows.Next() {
				var id int64
				var title string
				if qrows.Scan(&id, &title) == nil {
					taskTitles[id] = title
				}
			}
			_ = qrows.Close()
		}
	}
	out.TopTasks = sortedTop(taskAgg, 5, func(id int64, a *focusAgg) FocusTaskInsight {
		title := strings.TrimSpace(taskTitles[id])
		if title == "" {
			title = a.label
		}
		if title == "" {
			title = fmt.Sprintf("Task #%d", id)
		}
		return FocusTaskInsight{TaskID: id, Title: title, Sessions: a.sessions, Minutes: ceilMinutes(a.seconds)}
	})

	// Resolve project names (read-only lookup in projects' table).
	type projectMeta struct{ name, color string }
	projects := map[int64]projectMeta{}
	if len(projectAgg) > 0 {
		ids := make([]any, 0, len(projectAgg))
		for id := range projectAgg {
			ids = append(ids, id)
		}
		qrows, qerr := s.db.DB().Query(
			`SELECT id, name, color FROM projects WHERE id IN (`+placeholders(len(ids))+`)`, ids...,
		)
		if qerr == nil {
			for qrows.Next() {
				var id int64
				var meta projectMeta
				if qrows.Scan(&id, &meta.name, &meta.color) == nil {
					projects[id] = meta
				}
			}
			_ = qrows.Close()
		}
	}
	out.TopProjects = sortedTop(projectAgg, 5, func(id int64, a *focusAgg) FocusProjectInsight {
		meta := projects[id]
		name := strings.TrimSpace(meta.name)
		if name == "" {
			name = fmt.Sprintf("Project #%d", id)
		}
		color := meta.color
		if color == "" {
			color = "#4f46e5"
		}
		return FocusProjectInsight{ProjectID: id, Name: name, Color: color, Sessions: a.sessions, Minutes: ceilMinutes(a.seconds)}
	})

	return out, nil
}

func nowRFCFormattedUTC(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// focusCompletedDates returns the local dates that belong to the current
// completed-focus streak. It scans the (state, created_at) index newest-first
// and stops at the first gap so multi-year histories stay cheap.
func (s *Service) focusCompletedDates(today string) (map[string]bool, error) {
	rows, err := s.db.DB().Query(
		`SELECT created_at FROM focus_sessions WHERE state = 'completed' ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	yesterday := addDays(today, -1)
	dates := map[string]bool{}
	seen := map[string]bool{}
	expected := ""
	started := false
	for rows.Next() {
		var created string
		if err := rows.Scan(&created); err != nil {
			_ = rows.Close()
			return nil, err
		}
		t, parseErr := time.Parse(time.RFC3339, created)
		if parseErr != nil {
			continue
		}
		day := t.In(time.Local).Format(dateLayout)
		if day > today || seen[day] {
			continue
		}
		seen[day] = true
		if !started {
			if day != today && day != yesterday {
				break
			}
			started = true
			dates[day] = true
			expected = addDays(day, -1)
			continue
		}
		if day != expected {
			break
		}
		dates[day] = true
		expected = addDays(day, -1)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return dates, nil
}
