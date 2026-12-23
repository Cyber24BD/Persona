package analysis

import (
	"fmt"
	"math"
	"sort"
)

type corrDay struct {
	date     string
	mood     float64
	energy   float64
	habit    float64
	tasks    float64
	time     float64
	skill    float64
	hasMood  bool
	hasEnerg bool
	hasHabit bool
}

// correlations computes pairwise relationships between daily mood, energy,
// habit completion, tasks completed, tracked time and skill practice over a
// bounded window (up to the last 180 days of the selected range).
func (s *Service) correlations(from, to, today string, hr *habitResult, j JournalAnalysis) ([]Correlation, error) {
	out := []Correlation{}
	effectiveTo := to
	if effectiveTo > today {
		effectiveTo = today
	}
	windowFrom := maxDate(from, addDays(effectiveTo, -179))
	if windowFrom > effectiveTo {
		return out, nil
	}
	windowDays := daysBetween(windowFrom, effectiveTo) + 1

	journalByDate := map[string]JournalDayPoint{}
	for _, p := range j.MoodTrend {
		journalByDate[p.Date] = p
	}
	sumByDay := func(query string) (map[string]float64, error) {
		rows, err := s.db.DB().Query(query, windowFrom, effectiveTo)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		m := map[string]float64{}
		for rows.Next() {
			var d string
			var v float64
			if err := rows.Scan(&d, &v); err != nil {
				return nil, err
			}
			m[d] = v
		}
		return m, rows.Err()
	}
	tasksByDay, err := sumByDay(
		`SELECT substr(completed_at, 1, 10) AS d, COUNT(*) FROM tasks
		 WHERE status = 'done' AND archived_at = '' AND completed_at <> ''
		 AND substr(completed_at, 1, 10) BETWEEN ? AND ? GROUP BY d`)
	if err != nil {
		return nil, err
	}
	timeByDay, err := sumByDay(
		`SELECT substr(start_at, 1, 10) AS d, COALESCE(SUM(duration_minutes), 0) FROM time_entries
		 WHERE end_at <> '' AND substr(start_at, 1, 10) BETWEEN ? AND ? GROUP BY d`)
	if err != nil {
		return nil, err
	}
	skillByDay, err := sumByDay(
		`SELECT date, COALESCE(SUM(minutes), 0) FROM skill_logs
		 WHERE date BETWEEN ? AND ? GROUP BY date`)
	if err != nil {
		return nil, err
	}

	days := make([]corrDay, 0, windowDays)
	for d := windowFrom; d <= effectiveTo; d = addDays(d, 1) {
		c := corrDay{date: d, tasks: tasksByDay[d], time: timeByDay[d], skill: skillByDay[d]}
		if jp, ok := journalByDate[d]; ok && jp.Mood > 0 {
			c.mood = float64(jp.Mood)
			c.hasMood = true
		}
		if jp, ok := journalByDate[d]; ok && jp.Energy > 0 {
			c.energy = float64(jp.Energy)
			c.hasEnerg = true
		}
		if hd, ok := hr.daily[d]; ok && hd.Total > 0 {
			c.habit = float64(hd.Done) * 100 / float64(hd.Total)
			c.hasHabit = true
		}
		days = append(days, c)
	}

	type pairSpec struct {
		key        string
		leftLabel  string
		rightLabel string
		left       func(corrDay) (float64, bool)
		right      func(corrDay) (float64, bool)
	}
	specs := []pairSpec{
		{"mood_energy", "Mood", "Energy",
			func(c corrDay) (float64, bool) { return c.mood, c.hasMood },
			func(c corrDay) (float64, bool) { return c.energy, c.hasEnerg }},
		{"mood_habits", "Mood", "Habit completion",
			func(c corrDay) (float64, bool) { return c.mood, c.hasMood },
			func(c corrDay) (float64, bool) { return c.habit, c.hasHabit }},
		{"mood_tasks", "Mood", "Tasks completed",
			func(c corrDay) (float64, bool) { return c.mood, c.hasMood },
			func(c corrDay) (float64, bool) { return c.tasks, true }},
		{"mood_time", "Mood", "Time tracked",
			func(c corrDay) (float64, bool) { return c.mood, c.hasMood },
			func(c corrDay) (float64, bool) { return c.time, true }},
		{"mood_skills", "Mood", "Skill practice",
			func(c corrDay) (float64, bool) { return c.mood, c.hasMood },
			func(c corrDay) (float64, bool) { return c.skill, true }},
		{"energy_habits", "Energy", "Habit completion",
			func(c corrDay) (float64, bool) { return c.energy, c.hasEnerg },
			func(c corrDay) (float64, bool) { return c.habit, c.hasHabit }},
		{"energy_time", "Energy", "Time tracked",
			func(c corrDay) (float64, bool) { return c.energy, c.hasEnerg },
			func(c corrDay) (float64, bool) { return c.time, true }},
		{"habits_tasks", "Habit completion", "Tasks completed",
			func(c corrDay) (float64, bool) { return c.habit, c.hasHabit },
			func(c corrDay) (float64, bool) { return c.tasks, true }},
		{"habits_time", "Habit completion", "Time tracked",
			func(c corrDay) (float64, bool) { return c.habit, c.hasHabit },
			func(c corrDay) (float64, bool) { return c.time, true }},
		{"tasks_time", "Tasks completed", "Time tracked",
			func(c corrDay) (float64, bool) { return c.tasks, true },
			func(c corrDay) (float64, bool) { return c.time, true }},
		{"habits_energy", "Habit completion", "Energy",
			func(c corrDay) (float64, bool) { return c.habit, c.hasHabit },
			func(c corrDay) (float64, bool) { return c.energy, c.hasEnerg }},
		{"tasks_energy", "Tasks completed", "Energy",
			func(c corrDay) (float64, bool) { return c.tasks, true },
			func(c corrDay) (float64, bool) { return c.energy, c.hasEnerg }},
		{"time_energy", "Time tracked", "Energy",
			func(c corrDay) (float64, bool) { return c.time, true },
			func(c corrDay) (float64, bool) { return c.energy, c.hasEnerg }},
		{"skills_time", "Skill practice", "Time tracked",
			func(c corrDay) (float64, bool) { return c.skill, true },
			func(c corrDay) (float64, bool) { return c.time, true }},
		{"tasks_skills", "Tasks completed", "Skill practice",
			func(c corrDay) (float64, bool) { return c.tasks, true },
			func(c corrDay) (float64, bool) { return c.skill, true }},
	}
	for _, spec := range specs {
		xs, ys := []float64{}, []float64{}
		for _, d := range days {
			lv, lok := spec.left(d)
			rv, rok := spec.right(d)
			if !lok || !rok {
				continue
			}
			xs = append(xs, lv)
			ys = append(ys, rv)
		}
		if len(xs) < 5 {
			continue
		}
		r, ok := pearson(xs, ys)
		if !ok {
			continue
		}
		abs := math.Abs(r)
		if abs < 0.15 {
			continue
		}
		strength := correlationStrength(r)
		direction := "none"
		phrase := ""
		if r > 0 {
			direction = "positive"
			phrase = fmt.Sprintf("%s and %s tend to rise together", spec.leftLabel, spec.rightLabel)
		} else {
			direction = "negative"
			phrase = fmt.Sprintf("When %s is higher, %s tends to be lower", spec.leftLabel, spec.rightLabel)
		}
		out = append(out, Correlation{
			Key:        spec.key,
			LeftLabel:  spec.leftLabel,
			RightLabel: spec.rightLabel,
			R:          round2(r),
			Strength:   strength,
			Direction:  direction,
			Samples:    len(xs),
			WindowDays: windowDays,
			Insight:    fmt.Sprintf("%s (r = %.2f across %d overlapping days).", phrase, r, len(xs)),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return math.Abs(out[i].R) > math.Abs(out[j].R)
	})
	if len(out) > 6 {
		out = out[:6]
	}
	return out, nil
}
