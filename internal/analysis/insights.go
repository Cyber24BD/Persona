package analysis

import (
	"database/sql"
	"fmt"
	"math"
	"sort"
	"time"
)

func (s *Service) journalAnalysis(from, to string) (JournalAnalysis, error) {
	out := JournalAnalysis{MoodTrend: []JournalDayPoint{}, MoodForecast: []ForecastPoint{}, EnergyForecast: []ForecastPoint{}}
	rows, err := s.db.DB().Query(
		`SELECT entry_date, mood, energy FROM journal_entries
		 WHERE entry_date BETWEEN ? AND ? ORDER BY entry_date`, from, to,
	)
	if err != nil {
		return out, err
	}
	moodSum, moodCount := 0, 0
	energySum, energyCount := 0, 0
	moodDates, energyDates := []string{}, []string{}
	moodVals, energyVals := []float64{}, []float64{}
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
			moodDates = append(moodDates, d.Date)
			moodVals = append(moodVals, float64(d.Mood))
		}
		if d.Energy > 0 {
			energySum += d.Energy
			energyCount++
			energyDates = append(energyDates, d.Date)
			energyVals = append(energyVals, float64(d.Energy))
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return out, err
	}
	_ = rows.Close()
	out.WrittenDays = len(out.MoodTrend)
	if moodCount > 0 {
		out.AverageMood = round2(float64(moodSum) / float64(moodCount))
	}
	if energyCount > 0 {
		out.AverageEnergy = round2(float64(energySum) / float64(energyCount))
	}
	out.MoodSlope, out.MoodDirection, out.MoodForecast = dailyTrend(moodDates, moodVals, 7, 1, 5, 0.15)
	out.EnergySlope, out.EnergyDirection, out.EnergyForecast = dailyTrend(energyDates, energyVals, 7, 1, 5, 0.15)
	return out, nil
}

func (s *Service) goalsAnalysis(from, to, today string) (GoalsAnalysis, error) {
	out := GoalsAnalysis{TopGoals: []GoalInsight{}, CompletedByMonth: []MonthlyCount{}}
	todayT, err := time.ParseInLocation(dateLayout, today, time.Local)
	if err != nil {
		return out, err
	}
	soon := todayT.AddDate(0, 0, 30).Format(dateLayout)
	rows, err := s.db.DB().Query(
		`SELECT g.id, g.title, g.status, g.category, g.progress, g.target_date, g.start_date, g.created_at,
		        COALESCE(m.total, 0), COALESCE(m.done, 0)
		 FROM goals g
		 LEFT JOIN (
		   SELECT goal_id, COUNT(*) AS total, COALESCE(SUM(CASE WHEN done = 1 THEN 1 ELSE 0 END), 0) AS done
		   FROM goal_milestones GROUP BY goal_id
		 ) m ON m.goal_id = g.id
		 ORDER BY CASE g.status WHEN 'active' THEN 0 WHEN 'paused' THEN 1 WHEN 'completed' THEN 2 ELSE 3 END,
			CASE WHEN g.target_date = '' THEN 1 ELSE 0 END, g.target_date, g.id DESC`,
	)
	if err != nil {
		return out, err
	}
	items := []GoalInsight{}
	totalProgress := 0
	for rows.Next() {
		var g GoalInsight
		var startDate, createdAt string
		if err := rows.Scan(&g.ID, &g.Title, &g.Status, &g.Category, &g.Progress, &g.TargetDate, &startDate, &createdAt, &g.MilestonesTotal, &g.MilestonesDone); err != nil {
			_ = rows.Close()
			return out, err
		}
		if g.MilestonesTotal > 0 {
			g.Progress = int(math.Round(float64(g.MilestonesDone) * 100 / float64(g.MilestonesTotal)))
		}
		createdDate := ""
		if len(createdAt) >= 10 {
			createdDate = createdAt[:10]
		}
		g.DaysLeft, g.Velocity, g.RequiredPerWeek, g.ProjectedDate, g.Pace = goalPacing(g.Status, g.Progress, startDate, createdDate, g.TargetDate, today)
		out.Total++
		switch g.Status {
		case "active":
			out.Active++
			totalProgress += g.Progress
			if g.Pace == "at_risk" || g.Pace == "behind" {
				out.AtRisk++
			}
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

	monthRows, err := s.db.DB().Query(
		`SELECT substr(updated_at, 1, 7) AS m, COUNT(*) FROM goals
		 WHERE status = 'completed' AND substr(updated_at, 1, 10) BETWEEN ? AND ?
		 GROUP BY m ORDER BY m`, from, to,
	)
	if err != nil && err != sql.ErrNoRows {
		return out, err
	}
	if monthRows != nil {
		defer monthRows.Close()
		for monthRows.Next() {
			var mc MonthlyCount
			if err := monthRows.Scan(&mc.Month, &mc.Count); err != nil {
				return out, err
			}
			out.CompletedByMonth = append(out.CompletedByMonth, mc)
		}
		if err := monthRows.Err(); err != nil {
			return out, err
		}
	}
	return out, nil
}

// goalPacing projects goal completion from elapsed time, current progress and
// the target date.
func goalPacing(status string, progress int, startDate, createdDate, targetDate, today string) (daysLeft int, velocity, required float64, projected, pace string) {
	validDate := func(raw string) bool {
		_, err := time.Parse(dateLayout, raw)
		return err == nil
	}
	pace = "no_deadline"
	if validDate(targetDate) {
		daysLeft = daysBetween(today, targetDate)
	}
	start := startDate
	if !validDate(start) || start > today {
		start = createdDate
	}
	if !validDate(start) || start > today {
		start = today
	}
	if status == "completed" {
		return 0, 0, 0, today, "done"
	}
	elapsed := daysBetween(start, today)
	weeksElapsed := float64(elapsed+1) / 7.0
	if progress > 0 && weeksElapsed > 0 {
		velocity = round1(float64(progress) / weeksElapsed)
	}
	project := func() string {
		if velocity <= 0 || progress >= 100 {
			return ""
		}
		weeksNeeded := (100 - float64(progress)) / velocity
		days := int(math.Ceil(weeksNeeded * 7))
		if days <= 0 {
			return today
		}
		if days > 3650 {
			return ""
		}
		return addDays(today, days)
	}
	if status == "paused" {
		return daysLeft, velocity, 0, project(), "paused"
	}
	if !validDate(targetDate) {
		return 0, velocity, 0, project(), "no_deadline"
	}
	if progress >= 100 {
		return daysLeft, velocity, 0, today, "on_track"
	}
	if targetDate <= today {
		return daysLeft, velocity, round1(float64(100 - progress)), project(), "overdue"
	}
	remaining := 100 - progress
	weeksLeft := float64(daysLeft) / 7.0
	if weeksLeft < 1 {
		weeksLeft = 1
	}
	required = round1(float64(remaining) / weeksLeft)
	span := daysBetween(start, targetDate)
	if span < 1 {
		span = 1
	}
	elapsedClamped := clampInt(daysBetween(start, today), 0, span)
	expected := float64(elapsedClamped) * 100 / float64(span)
	gap := expected - float64(progress)
	switch {
	case gap <= 10:
		pace = "on_track"
	case gap <= 25:
		pace = "behind"
	default:
		pace = "at_risk"
	}
	return daysLeft, velocity, required, project(), pace
}

// buildInsights derives short, data-backed observations for the Analysis
// screen and weekly review.
func buildInsights(a Analysis) []string {
	out := []string{}
	j := a.Journal
	if j.WrittenDays >= 3 && j.MoodSlope != 0 {
		word := "flat"
		if j.MoodDirection == "up" {
			word = "rising"
		} else if j.MoodDirection == "down" {
			word = "dipping"
		}
		if word != "flat" {
			out = append(out, fmt.Sprintf("Mood is %s (%+.2f per week across %d journal days).", word, j.MoodSlope, j.WrittenDays))
		}
	} else if j.WrittenDays > 0 {
		out = append(out, fmt.Sprintf("Journal: %d days written with average mood %.1f/5.", j.WrittenDays, j.AverageMood))
	}
	if len(a.Habits) > 0 {
		best := a.Habits[0]
		worst := a.Habits[0]
		for _, h := range a.Habits[1:] {
			if h.CompletionRate > best.CompletionRate {
				best = h
			}
			if h.EligibleDays > 0 && h.CompletionRate < worst.CompletionRate {
				worst = h
			}
		}
		if a.Summary.HabitChecksTotal > 0 {
			out = append(out, fmt.Sprintf("Habit completion averaged %d%%; strongest is %s (%d%%).", a.Summary.HabitRate, best.Name, best.CompletionRate))
		}
		if worst.ID != best.ID && worst.EligibleDays > 0 && worst.CompletionRate < best.CompletionRate {
			out = append(out, fmt.Sprintf("%s has the most room to grow (%d%%, %d-day best streak).", worst.Name, worst.CompletionRate, worst.BestStreak))
		}
		if a.Summary.HabitSlipDays > 0 {
			out = append(out, fmt.Sprintf("%d slip day(s) logged for avoid habits in this range.", a.Summary.HabitSlipDays))
		}
	}
	if a.Goals.Active > 0 {
		msg := fmt.Sprintf("%d active goals average %d%% progress.", a.Goals.Active, a.Goals.AverageProgress)
		if a.Goals.AtRisk > 0 {
			msg += fmt.Sprintf(" %d need attention.", a.Goals.AtRisk)
		}
		if a.Goals.Overdue > 0 {
			msg += fmt.Sprintf(" %d are overdue.", a.Goals.Overdue)
		}
		out = append(out, msg)
	} else if a.Goals.Completed > 0 {
		out = append(out, fmt.Sprintf("%d goal(s) completed in this range.", a.Goals.Completed))
	}
	if len(a.Correlations) > 0 && math.Abs(a.Correlations[0].R) >= 0.4 {
		out = append(out, a.Correlations[0].Insight)
	}
	f := a.SpendForecast
	budgetInsights := []string{}
	if f.TotalBudgeted > 0 {
		over, warning := 0, 0
		for _, b := range f.Budgets {
			if b.Status == "over" {
				over++
			} else if b.Status == "warning" {
				warning++
			}
		}
		cur := a.Currency
		if cur == "" {
			cur = "USD"
		}
		switch {
		case over > 0:
			budgetInsights = append(budgetInsights, fmt.Sprintf("%d of %d budgets are over their limit (%s %.2f of %s %.2f budgeted this month).", over, len(f.Budgets), cur, f.TotalSpent, cur, f.TotalBudgeted))
		case warning > 0:
			budgetInsights = append(budgetInsights, fmt.Sprintf("%d budget(s) are at their warning threshold or more; %.1f%% of the monthly budget is used.", warning, f.OverallPercent))
		case f.MonthToDateExpense > 0:
			budgetInsights = append(budgetInsights, fmt.Sprintf("%.1f%% of the monthly budget is used so far (%s %.2f of %s %.2f).", f.OverallPercent, cur, f.TotalSpent, cur, f.TotalBudgeted))
		}
		if f.ProjectedMonthEnd > f.TotalBudgeted && f.MonthToDateExpense > 0 {
			budgetInsights = append(budgetInsights, fmt.Sprintf("At the current pace month-end spending is projected at %s %.2f, above the %s %.2f budgeted.", cur, f.ProjectedMonthEnd, cur, f.TotalBudgeted))
		}
	}
	if f.SubscriptionCount > 0 && len(budgetInsights) < 3 {
		cur := a.Currency
		if cur == "" {
			cur = "USD"
		}
		subscriptionLine := fmt.Sprintf("%d active subscription(s) cost %s %.2f per month (%s %.2f per year).", f.SubscriptionCount, cur, f.SubscriptionMonthly, cur, f.SubscriptionYearly)
		if f.SubscriptionPriceChangeCount > 0 {
			sign := "+"
			if f.SubscriptionPriceMonthlyDelta < 0 {
				sign = ""
			}
			subscriptionLine = fmt.Sprintf("%d active subscription(s) cost %s %.2f per month (%s %.2f per year); %d price change(s) in this range net %s%s %.2f/mo.",
				f.SubscriptionCount, cur, f.SubscriptionMonthly, cur, f.SubscriptionYearly,
				f.SubscriptionPriceChangeCount, sign, cur, f.SubscriptionPriceMonthlyDelta)
		}
		budgetInsights = append(budgetInsights, subscriptionLine)
	} else if f.SubscriptionPriceChangeCount > 0 {
		cur := a.Currency
		if cur == "" {
			cur = "USD"
		}
		sign := "+"
		if f.SubscriptionPriceMonthlyDelta < 0 {
			sign = ""
		}
		budgetInsights = append(budgetInsights, fmt.Sprintf("%d subscription price change(s) in this range net %s%s %.2f per month.", f.SubscriptionPriceChangeCount, sign, cur, f.SubscriptionPriceMonthlyDelta))
	}
	if f.UpcomingBillsTotal > 0 && len(budgetInsights) < 3 {
		cur := a.Currency
		if cur == "" {
			cur = "USD"
		}
		budgetInsights = append(budgetInsights, fmt.Sprintf("Upcoming bills in the next 30 days total %s %.2f.", cur, f.UpcomingBillsTotal))
	}
	if len(budgetInsights) > 3 {
		budgetInsights = budgetInsights[:3]
	}
	out = append(out, budgetInsights...)

	focus := a.Focus
	focusInsights := []string{}
	if focus.CompletedSessions > 0 {
		msg := fmt.Sprintf("%d focus session(s) completed in this range (%s focused", focus.CompletedSessions, FormatMinutes(focus.FocusMinutes))
		if focus.CompletionRate > 0 {
			msg += fmt.Sprintf(", %d%% completion", focus.CompletionRate)
		}
		msg += ")."
		focusInsights = append(focusInsights, msg)
		if focus.BestDay != "" && focus.BestDayMinutes > 0 {
			focusInsights = append(focusInsights, fmt.Sprintf("Best focus day was %s with %s of focused work.", shortLabel(focus.BestDay), FormatMinutes(focus.BestDayMinutes)))
		}
		if len(focus.TopTasks) > 0 && focus.TopTasks[0].Minutes > 0 {
			focusInsights = append(focusInsights, fmt.Sprintf("Most focus went to %s (%s across %d session(s)).", focus.TopTasks[0].Title, FormatMinutes(focus.TopTasks[0].Minutes), focus.TopTasks[0].Sessions))
		}
	}
	if focus.CurrentStreakDays >= 2 && len(focusInsights) < 3 {
		focusInsights = append(focusInsights, fmt.Sprintf("Current focus streak is %d days.", focus.CurrentStreakDays))
	}
	if len(focusInsights) > 3 {
		focusInsights = focusInsights[:3]
	}
	out = append(out, focusInsights...)
	return out
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
