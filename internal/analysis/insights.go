package analysis

import (
	"math"
	"sort"
	"time"
)

func (s *Service) journalAnalysis(from, to string) (JournalAnalysis, error) {
	out := JournalAnalysis{MoodTrend: []JournalDayPoint{}}
	rows, err := s.db.DB().Query(
		`SELECT entry_date, mood, energy FROM journal_entries
		 WHERE entry_date BETWEEN ? AND ? ORDER BY entry_date`, from, to,
	)
	if err != nil {
		return out, err
	}
	moodSum, moodCount := 0, 0
	energySum, energyCount := 0, 0
	for rows.Next() {
		var d JournalDayPoint
		if err := rows.Scan(&d.Date, &d.Mood, &d.Energy); err != nil {
			_ = rows.Close()
			return out, err
		}
		out.Total++
		out.MoodTrend = append(out.MoodTrend, d)
		if d.Mood > 0 {
			moodSum += d.Mood
			moodCount++
		}
		if d.Energy > 0 {
			energySum += d.Energy
			energyCount++
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return out, err
	}
	_ = rows.Close()
	out.WrittenDays = len(out.MoodTrend)
	if moodCount > 0 {
		out.AverageMood = round1(float64(moodSum) / float64(moodCount))
	}
	if energyCount > 0 {
		out.AverageEnergy = round1(float64(energySum) / float64(energyCount))
	}
	return out, nil
}

func (s *Service) goalsAnalysis(today string) (GoalsAnalysis, error) {
	out := GoalsAnalysis{TopGoals: []GoalInsight{}}
	base, err := time.ParseInLocation(dateLayout, today, time.Local)
	if err != nil {
		return out, err
	}
	soon := base.AddDate(0, 0, 30).Format(dateLayout)
	rows, err := s.db.DB().Query(
		`SELECT g.id, g.title, g.status, g.category, g.progress, g.target_date,
			(SELECT COUNT(*) FROM goal_milestones gm WHERE gm.goal_id = g.id),
			(SELECT COUNT(*) FROM goal_milestones gm WHERE gm.goal_id = g.id AND gm.done = 1)
		 FROM goals g ORDER BY CASE g.status WHEN 'active' THEN 0 WHEN 'paused' THEN 1 WHEN 'completed' THEN 2 ELSE 3 END,
			CASE WHEN g.target_date = '' THEN 1 ELSE 0 END, g.target_date, g.id DESC`,
	)
	if err != nil {
		return out, err
	}
	items := []GoalInsight{}
	totalProgress := 0
	for rows.Next() {
		var g GoalInsight
		var total, done int
		if err := rows.Scan(&g.ID, &g.Title, &g.Status, &g.Category, &g.Progress, &g.TargetDate, &total, &done); err != nil {
			_ = rows.Close()
			return out, err
		}
		if total > 0 {
			g.Progress = int(math.Round(float64(done) * 100 / float64(total)))
		}
		out.Total++
		switch g.Status {
		case "active":
			out.Active++
			totalProgress += g.Progress
			if g.TargetDate != "" {
				if g.TargetDate < today {
					out.Overdue++
				} else if g.TargetDate <= soon {
					out.DueSoon++
				}
			}
		case "completed":
			out.Completed++
		case "paused":
			out.Paused++
		}
		items = append(items, g)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return out, err
	}
	_ = rows.Close()
	if out.Active > 0 {
		out.AverageProgress = int(math.Round(float64(totalProgress) / float64(out.Active)))
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Status != items[j].Status {
			return items[i].Status == "active"
		}
		return items[i].Progress > items[j].Progress
	})
	if len(items) > 6 {
		items = items[:6]
	}
	out.TopGoals = items
	return out, nil
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
