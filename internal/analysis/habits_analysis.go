package analysis

import (
	"math"
	"sort"
	"time"
)

type habitRow struct {
	id            int64
	name          string
	color         string
	kind          string
	targetType    string
	targetValue   float64
	timesPerWeek  int
	startDate     string
	createdAt     string
	effectiveFrom string
}

type habitResult struct {
	habits         []HabitAnalysis
	heat           []HeatCell
	weekly         []WeeklyRatePoint
	weeklyForecast []ForecastPoint
	daily          map[string]habitDay
	done           int
	eligible       int
	bestStreak     int
	slipDays       int
}

type habitDay struct {
	Done  int
	Total int
}

type habitData struct {
	h            habitRow
	target       float64
	successDates []string
	slipDates    []string
	successSet   map[string]bool
	slipSet      map[string]bool
	allDates     []string
}

func habitDayTarget(h habitRow) float64 {
	if (h.targetType == "count" || h.targetType == "duration") && h.targetValue > 0 {
		return h.targetValue
	}
	return 1
}

func maxDate(a, b string) string {
	if a >= b {
		return a
	}
	return b
}

func minDate(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	if a <= b {
		return a
	}
	return b
}

func countDatesInRange(sorted []string, lo, hi string) int {
	if len(sorted) == 0 || lo > hi {
		return 0
	}
	i := sort.SearchStrings(sorted, lo)
	j := sort.SearchStrings(sorted, hi+"\x7f")
	if j > i {
		return j - i
	}
	return 0
}

// loadHabitsData loads only active habits and the date/value columns needed for
// analytics. Logs for archived habits are excluded by the join so huge old
// histories do not slow down analysis.
func (s *Service) loadHabitsData(today string) ([]habitRow, map[int64]*habitData, error) {
	rows, err := s.db.DB().Query(
		`SELECT id, name, color, kind, target_type, target_value, times_per_week, start_date, created_at
		 FROM habits WHERE archived_at = '' ORDER BY id`,
	)
	if err != nil {
		return nil, nil, err
	}
	habits := []habitRow{}
	byID := map[int64]*habitData{}
	for rows.Next() {
		var h habitRow
		if err := rows.Scan(&h.id, &h.name, &h.color, &h.kind, &h.targetType, &h.targetValue, &h.timesPerWeek, &h.startDate, &h.createdAt); err != nil {
			_ = rows.Close()
			return nil, nil, err
		}
		habits = append(habits, h)
		byID[h.id] = &habitData{
			h:          h,
			target:     habitDayTarget(h),
			successSet: map[string]bool{},
			slipSet:    map[string]bool{},
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, nil, err
	}
	_ = rows.Close()

	logRows, err := s.db.DB().Query(
		`SELECT l.habit_id, l.date, l.value
		 FROM habit_logs l JOIN habits h ON h.id = l.habit_id
		 WHERE h.archived_at = '' AND l.date <= ?
		 ORDER BY l.habit_id, l.date`, today,
	)
	if err != nil {
		return nil, nil, err
	}
	for logRows.Next() {
		var hid int64
		var date string
		var value float64
		if err := logRows.Scan(&hid, &date, &value); err != nil {
			_ = logRows.Close()
			return nil, nil, err
		}
		d := byID[hid]
		if d == nil {
			continue
		}
		d.allDates = append(d.allDates, date)
		if d.h.kind == "avoid" {
			if value < 1 && !d.slipSet[date] {
				d.slipSet[date] = true
				d.slipDates = append(d.slipDates, date)
			}
			continue
		}
		if value >= d.target && !d.successSet[date] {
			d.successSet[date] = true
			d.successDates = append(d.successDates, date)
		}
	}
	if err := logRows.Err(); err != nil {
		_ = logRows.Close()
		return nil, nil, err
	}
	_ = logRows.Close()

	slipRows, err := s.db.DB().Query(
		`SELECT s.habit_id, s.date
		 FROM habit_slips s JOIN habits h ON h.id = s.habit_id
		 WHERE h.archived_at = '' AND h.kind = 'avoid' AND s.date <= ?
		 ORDER BY s.habit_id, s.date`, today,
	)
	if err != nil {
		return nil, nil, err
	}
	for slipRows.Next() {
		var hid int64
		var date string
		if err := slipRows.Scan(&hid, &date); err != nil {
			_ = slipRows.Close()
			return nil, nil, err
		}
		d := byID[hid]
		if d == nil {
			continue
		}
		if !d.slipSet[date] {
			d.slipSet[date] = true
			d.slipDates = append(d.slipDates, date)
		}
	}
	if err := slipRows.Err(); err != nil {
		_ = slipRows.Close()
		return nil, nil, err
	}
	_ = slipRows.Close()

	for i := range habits {
		h := &habits[i]
		d := byID[h.id]
		sort.Strings(d.successDates)
		sort.Strings(d.slipDates)
		start := h.startDate
		if len(d.allDates) > 0 && (start == "" || d.allDates[0] < start) {
			start = d.allDates[0]
		}
		if len(d.slipDates) > 0 && (start == "" || d.slipDates[0] < start) {
			start = d.slipDates[0]
		}
		if start == "" {
			if t, err := time.Parse(time.RFC3339, h.createdAt); err == nil {
				start = t.In(time.Local).Format(dateLayout)
			} else if len(h.createdAt) >= 10 {
				start = h.createdAt[:10]
			} else {
				start = today
			}
		}
		h.effectiveFrom = start
		d.h.effectiveFrom = start
	}
	return habits, byID, nil
}

// weeklyTarget resolves the weekly target count for a habit.
func weeklyTarget(h habitRow) int {
	target := h.timesPerWeek
	if target <= 0 {
		target = int(h.targetValue)
	}
	if target <= 0 {
		target = 1
	}
	return target
}

// habitStreaks computes current and best streaks from sorted success/slip
// date lists, walking only logged dates instead of every calendar day.
func habitStreaks(h habitRow, d *habitData, today string) (int, int) {
	start := h.effectiveFrom
	if start == "" || start > today {
		return 0, 0
	}
	switch {
	case h.kind == "avoid":
		cur, best := 0, 0
		prev := start
		for _, s := range d.slipDates {
			if s < start || s > today {
				continue
			}
			run := daysBetween(prev, s)
			if run > best {
				best = run
			}
			prev = addDays(s, 1)
		}
		if prev <= today {
			cur = daysBetween(prev, today) + 1
			if cur > best {
				best = cur
			}
		}
		return cur, best
	case h.targetType == "weekly":
		target := weeklyTarget(h)
		curWeek := weekStart(today)
		cur, best := 0, 0
		for w := weekStart(start); w <= curWeek; w = addDays(w, 7) {
			lo := maxDate(w, start)
			hi := minDate(addDays(w, 6), today)
			cnt := countDatesInRange(d.successDates, lo, hi)
			if cnt >= target {
				cur++
				if cur > best {
					best = cur
				}
			} else if w != curWeek {
				cur = 0
			}
		}
		return cur, best
	default:
		best, run, prev := 0, 0, ""
		for _, date := range d.successDates {
			if date < start || date > today {
				continue
			}
			if prev != "" && daysBetween(prev, date) == 1 {
				run++
			} else {
				run = 1
			}
			if run > best {
				best = run
			}
			prev = date
		}
		if prev == today || prev == addDays(today, -1) {
			return run, best
		}
		return 0, best
	}
}

// habitAnalysis computes per-habit numbers, bounded heatmap, weekly overall
// trend/forecast and a bounded daily map for correlations in one pass per
// habit instead of iterating every calendar day across all history.
func (s *Service) habitAnalysis(from, to, today string) (habitResult, error) {
	res := habitResult{habits: []HabitAnalysis{}, heat: []HeatCell{}, weekly: []WeeklyRatePoint{}, weeklyForecast: []ForecastPoint{}, daily: map[string]habitDay{}}
	habits, byID, err := s.loadHabitsData(today)
	if err != nil {
		return res, err
	}
	effectiveTo := to
	if effectiveTo > today {
		effectiveTo = today
	}
	heatFrom := maxDate(from, addDays(effectiveTo, -120))
	corrFrom := maxDate(from, addDays(effectiveTo, -179))
	weeklyEnd := weekStart(effectiveTo)
	weeklyStart := maxDate(weekStart(from), addDays(weeklyEnd, -7*51))
	if from > effectiveTo {
		weeklyStart = weeklyEnd
	}
	buildWindow := from <= effectiveTo

	heatDone := map[string]int{}
	heatTotal := map[string]int{}
	weeklyDone := map[string]int{}
	weeklyTotal := map[string]int{}
	weekStarts := []string{}
	for w := weeklyStart; w <= weeklyEnd; w = addDays(w, 7) {
		if !buildWindow {
			break
		}
		weekStarts = append(weekStarts, w)
	}

	for _, h := range habits {
		d := byID[h.id]
		a := HabitAnalysis{ID: h.id, Name: h.name, Color: h.color, Kind: h.kind, TargetType: h.targetType}
		base := h.effectiveFrom
		if base == "" {
			base = today
		}

		if buildWindow && base <= effectiveTo {
			eligibleFrom := maxDate(base, from)
			switch {
			case h.kind == "avoid":
				a.EligibleDays = daysBetween(eligibleFrom, effectiveTo) + 1
				a.SlipDays = countDatesInRange(d.slipDates, eligibleFrom, effectiveTo)
				a.DoneDays = a.EligibleDays - a.SlipDays
				if a.DoneDays < 0 {
					a.DoneDays = 0
				}
				res.slipDays += a.SlipDays
			case h.targetType == "weekly":
				target := weeklyTarget(h)
				for w := weekStart(eligibleFrom); w <= weekStart(effectiveTo); w = addDays(w, 7) {
					a.EligibleDays++
					lo := maxDate(w, eligibleFrom)
					hi := minDate(addDays(w, 6), effectiveTo)
					if lo <= hi && countDatesInRange(d.successDates, lo, hi) >= target {
						a.DoneDays++
					}
				}
			default:
				a.EligibleDays = daysBetween(eligibleFrom, effectiveTo) + 1
				a.DoneDays = countDatesInRange(d.successDates, eligibleFrom, effectiveTo)
			}
			if a.EligibleDays > 0 {
				a.CompletionRate = int(math.Round(float64(a.DoneDays) * 100 / float64(a.EligibleDays)))
			}
		}
		a.CurrentStreak, a.BestStreak = habitStreaks(h, d, today)
		if a.BestStreak > res.bestStreak {
			res.bestStreak = a.BestStreak
		}

		// Per-habit weekly rate series for its own trend/forecast.
		if buildWindow {
			habitWeeks := make([]string, 0, len(weekStarts))
			habitRates := make([]float64, 0, len(weekStarts))
			for _, w := range weekStarts {
				lo := maxDate(maxDate(w, base), from)
				hi := minDate(addDays(w, 6), effectiveTo)
				if lo > hi {
					continue
				}
				done, total := 0, 0
				if h.targetType == "weekly" && h.kind != "avoid" {
					total = 1
					if countDatesInRange(d.successDates, lo, hi) >= weeklyTarget(h) {
						done = 1
					}
				} else {
					total = daysBetween(lo, hi) + 1
					if h.kind == "avoid" {
						done = total - countDatesInRange(d.slipDates, lo, hi)
						if done < 0 {
							done = 0
						}
					} else {
						done = countDatesInRange(d.successDates, lo, hi)
					}
				}
				if total > 0 {
					habitWeeks = append(habitWeeks, w)
					habitRates = append(habitRates, float64(done)*100/float64(total))
				}
				// Overall weekly totals.
				if total > 0 {
					weeklyDone[w] += done
					weeklyTotal[w] += total
				}
			}
			slope, fc := weeklyTrend(habitWeeks, habitRates, 1)
			a.TrendSlope = slope
			a.TrendDirection = trendDirection(slope, 0.5)
			a.ForecastRate = a.CompletionRate
			if len(fc) > 0 {
				a.ForecastRate = clampInt(int(math.Round(fc[0].Value)), 0, 100)
			}
		}

		res.done += a.DoneDays
		res.eligible += a.EligibleDays
		res.habits = append(res.habits, a)

		// Daily map for the bounded correlation window.
		if buildWindow && corrFrom <= effectiveTo {
			for day := corrFrom; day <= effectiveTo; day = addDays(day, 1) {
				if day < base {
					continue
				}
				done := false
				if h.kind == "avoid" {
					done = !d.slipSet[day]
				} else {
					done = d.successSet[day]
				}
				hd := res.daily[day]
				hd.Total++
				if done {
					hd.Done++
				}
				res.daily[day] = hd
			}
		}

		// Heatmap contribution for the visible window (bounded to 121 days).
		if base != "" && heatFrom <= effectiveTo {
			for day := heatFrom; day <= effectiveTo; day = addDays(day, 1) {
				if day < base {
					continue
				}
				heatTotal[day]++
				done := false
				if h.kind == "avoid" {
					done = !d.slipSet[day]
				} else {
					done = d.successSet[day]
				}
				if done {
					heatDone[day]++
				}
			}
		}
	}

	if heatFrom <= effectiveTo {
		for day := heatFrom; day <= effectiveTo; day = addDays(day, 1) {
			res.heat = append(res.heat, HeatCell{Date: day, Done: heatDone[day], Total: heatTotal[day]})
		}
	}
	if buildWindow {
		rates := make([]float64, 0, len(weekStarts))
		for _, w := range weekStarts {
			done, total := weeklyDone[w], weeklyTotal[w]
			rate := 0
			if total > 0 {
				rate = int(math.Round(float64(done) * 100 / float64(total)))
			}
			rates = append(rates, float64(rate))
			res.weekly = append(res.weekly, WeeklyRatePoint{WeekStart: w, Label: shortLabel(w), Done: done, Total: total, Rate: rate})
		}
		_, res.weeklyForecast = weeklyTrend(weekStarts, rates, 4)
	}
	return res, nil
}
