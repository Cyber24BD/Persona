package analysis

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"persona/internal/ai"
	"persona/internal/store"
)

// Service computes cross-module analysis and owns progress reports.
type Service struct {
	db         *store.Store
	ai         *ai.Service
	exportsDir string
	emit       func(name string, payload any)

	schedStartOnce sync.Once
	schedStopOnce  sync.Once
	schedStop      chan struct{}
	schedMu        sync.Mutex
}

// NewService builds the analysis service. exportsDir is where Markdown reports
// are written.
func NewService(st *store.Store, aiSvc *ai.Service, exportsDir string) *Service {
	return &Service{
		db:         st,
		ai:         aiSvc,
		exportsDir: exportsDir,
		schedStop:  make(chan struct{}),
	}
}

// SetEmit wires the UI event emitter.
func (s *Service) SetEmit(fn func(name string, payload any)) { s.emit = fn }

func (s *Service) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// --- Date helpers ---

const dateLayout = "2006-01-02"

func todayLocal() string { return time.Now().Format(dateLayout) }

func nowRFC() string { return time.Now().UTC().Format(time.RFC3339) }

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func addDays(date string, n int) string {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, n).Format(dateLayout)
}

// weekStart returns the Monday of the week that holds date.
func weekStart(date string) string {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return date
	}
	offset := (int(t.Weekday()) + 6) % 7
	return t.AddDate(0, 0, -offset).Format(dateLayout)
}

func parseDate(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	t, err := time.Parse(dateLayout, raw)
	if err != nil {
		return "", errors.New("dates must use YYYY-MM-DD")
	}
	return t.Format(dateLayout), nil
}

func shortLabel(date string) string {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return date
	}
	return t.Format("Jan 2")
}

func monthAdd(ym string, delta int) string {
	t, err := time.Parse("2006-01", ym)
	if err != nil {
		return ym
	}
	return t.AddDate(0, delta, 0).Format("2006-01")
}

// --- Analysis ---

// resolveRange turns a preset name and optional custom dates into a from/to
// date pair.
func (s *Service) resolveRange(preset, from, to, today string) (string, string, string, error) {
	preset = strings.ToLower(strings.TrimSpace(preset))
	if preset == "" {
		preset = "30d"
	}
	from, err := parseDate(from)
	if err != nil {
		return "", "", "", err
	}
	to, err = parseDate(to)
	if err != nil {
		return "", "", "", err
	}
	switch preset {
	case "custom":
		if from == "" || to == "" {
			return "", "", "", errors.New("custom range needs a from date and a to date")
		}
		if from > to {
			return "", "", "", errors.New("the from date must be before the to date")
		}
		return preset, from, to, nil
	case "7d":
		return preset, addDays(today, -6), today, nil
	case "30d":
		return preset, addDays(today, -29), today, nil
	case "90d":
		return preset, addDays(today, -89), today, nil
	case "month":
		return preset, today[:8] + "01", today, nil
	case "year":
		return preset, today[:4] + "-01-01", today, nil
	case "all":
		return preset, s.earliestDate(today), today, nil
	default:
		return "", "", "", errors.New("unknown date range preset")
	}
}

// earliestDate returns the oldest dated record across the main modules.
func (s *Service) earliestDate(fallback string) string {
	queries := []string{
		`SELECT MIN(date) FROM money_entries`,
		`SELECT MIN(date) FROM habit_logs`,
		`SELECT MIN(date) FROM skill_logs`,
		`SELECT MIN(substr(completed_at, 1, 10)) FROM tasks WHERE completed_at <> ''`,
		`SELECT MIN(substr(created_at, 1, 10)) FROM tasks WHERE created_at <> ''`,
		`SELECT MIN(substr(start_at, 1, 10)) FROM time_entries`,
	}
	best := ""
	for _, q := range queries {
		var raw *string
		if err := s.db.DB().QueryRow(q).Scan(&raw); err != nil || raw == nil {
			continue
		}
		v := strings.TrimSpace(*raw)
		if v == "" {
			continue
		}
		if best == "" || v < best {
			best = v
		}
	}
	if best == "" || best > fallback {
		return fallback
	}
	return best
}

// GetAnalysis builds the cross-module analysis payload for a range.
func (s *Service) GetAnalysis(preset, from, to string) (Analysis, error) {
	today := todayLocal()
	preset, from, to, err := s.resolveRange(preset, from, to, today)
	if err != nil {
		return Analysis{}, err
	}
	out := Analysis{
		Preset:        preset,
		From:          from,
		To:            to,
		Today:         today,
		Currency:      s.currency(),
		TaskFlow:      []TaskPoint{},
		Projects:      []ProjectProgress{},
		Habits:        []HabitAnalysis{},
		HabitHeatmap:  []HeatCell{},
		Monthly:       []MonthMoney{},
		TopClients:    []ClientIncome{},
		Skills:        []SkillActivity{},
		TimeByProject: []ProjectTime{},
		Journal:       JournalAnalysis{MoodTrend: []JournalDayPoint{}},
		Goals:         GoalsAnalysis{TopGoals: []GoalInsight{}},
	}
	summary, err := s.buildStats(from, to, today)
	if err != nil {
		return Analysis{}, err
	}
	out.Summary = summary

	if out.TaskFlow, err = s.taskFlow(from, to); err != nil {
		return Analysis{}, err
	}
	if out.Projects, err = s.projectProgress(); err != nil {
		return Analysis{}, err
	}
	habits, heat, _, _, _, err := s.habitAnalysis(from, to, today)
	if err != nil {
		return Analysis{}, err
	}
	out.Habits = habits
	out.HabitHeatmap = heat
	if out.Monthly, err = s.monthlyMoney(from, to); err != nil {
		return Analysis{}, err
	}
	if out.TopClients, err = s.topClients(from, to); err != nil {
		return Analysis{}, err
	}
	if out.OutstandingTotal, out.OutstandingCount, err = s.outstanding(); err != nil {
		return Analysis{}, err
	}
	if out.PipelineValue, err = s.pipelineValue(); err != nil {
		return Analysis{}, err
	}
	if out.Skills, err = s.skillActivity(from, to); err != nil {
		return Analysis{}, err
	}
	if out.TimeByProject, err = s.timeByProject(from, to); err != nil {
		return Analysis{}, err
	}
	if out.Journal, err = s.journalAnalysis(from, to); err != nil {
		return Analysis{}, err
	}
	if out.Goals, err = s.goalsAnalysis(today); err != nil {
		return Analysis{}, err
	}
	return out, nil
}

func (s *Service) currency() string {
	if cur, ok, _ := s.db.GetSetting("currency"); ok && strings.TrimSpace(cur) != "" {
		return strings.ToUpper(strings.TrimSpace(cur))
	}
	return "USD"
}

func (s *Service) settingBool(key string, def bool) bool {
	raw, ok, _ := s.db.GetSetting(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return def
	}
	raw = strings.ToLower(strings.TrimSpace(raw))
	return raw == "1" || raw == "true" || raw == "on"
}

func (s *Service) setSettingBool(key string, v bool) error {
	val := "0"
	if v {
		val = "1"
	}
	return s.db.SetSetting(key, val)
}

// buildStats computes the report stats for a date range.
func (s *Service) buildStats(from, to, today string) (ReportStats, error) {
	var st ReportStats
	db := s.db.DB()
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM tasks WHERE status = 'done' AND archived_at = '' AND substr(completed_at, 1, 10) BETWEEN ? AND ?`,
		from, to,
	).Scan(&st.TasksCompleted); err != nil {
		return st, err
	}
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM tasks WHERE archived_at = '' AND substr(created_at, 1, 10) BETWEEN ? AND ?`,
		from, to,
	).Scan(&st.TasksCreated); err != nil {
		return st, err
	}
	_ = db.QueryRow(`SELECT COUNT(*) FROM journal_entries WHERE entry_date BETWEEN ? AND ?`, from, to).Scan(&st.JournalEntries)
	_ = db.QueryRow(`SELECT COALESCE(AVG(mood), 0) FROM journal_entries WHERE mood > 0 AND entry_date BETWEEN ? AND ?`, from, to).Scan(&st.AverageMood)
	_ = db.QueryRow(`SELECT COALESCE(AVG(energy), 0) FROM journal_entries WHERE energy > 0 AND entry_date BETWEEN ? AND ?`, from, to).Scan(&st.AverageEnergy)
	_ = db.QueryRow(`SELECT COUNT(*) FROM goals WHERE status = 'active'`).Scan(&st.GoalsActive)
	_ = db.QueryRow(`SELECT COUNT(*) FROM goals WHERE status = 'completed' AND substr(updated_at, 1, 10) BETWEEN ? AND ?`, from, to).Scan(&st.GoalsCompleted)
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM tasks WHERE archived_at = '' AND status = 'open' AND due_date <> '' AND due_date < ?`,
		today,
	).Scan(&st.TasksOverdue); err != nil {
		return st, err
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM projects WHERE archived_at = '' AND status = 'active'`).Scan(&st.ActiveProjects); err != nil {
		return st, err
	}
	_, _, done, eligible, bestStreak, err := s.habitAnalysis(from, to, today)
	if err != nil {
		return st, err
	}
	st.HabitChecksDone = done
	st.HabitChecksTotal = eligible
	if eligible > 0 {
		st.HabitRate = int(math.Round(float64(done) * 100 / float64(eligible)))
	}
	st.BestHabitStreak = bestStreak

	var income, expense float64
	if err := db.QueryRow(
		`SELECT COALESCE(SUM(CASE WHEN kind = 'income' THEN amount ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN kind = 'expense' THEN amount ELSE 0 END), 0)
		 FROM money_entries WHERE date BETWEEN ? AND ?`, from, to,
	).Scan(&income, &expense); err != nil {
		return st, err
	}
	st.Income = round2(income)
	st.Expenses = round2(expense)
	st.Profit = round2(st.Income - st.Expenses)

	if err := db.QueryRow(
		`SELECT COALESCE(SUM(minutes), 0), COALESCE(SUM(progress_delta), 0) FROM skill_logs WHERE date BETWEEN ? AND ?`,
		from, to,
	).Scan(&st.SkillMinutes, &st.SkillProgress); err != nil {
		return st, err
	}
	if err := db.QueryRow(
		`SELECT COALESCE(SUM(duration_minutes), 0),
		        COALESCE(SUM(CASE WHEN billable = 1 THEN duration_minutes ELSE 0 END), 0)
		 FROM time_entries WHERE end_at <> '' AND substr(start_at, 1, 10) BETWEEN ? AND ?`, from, to,
	).Scan(&st.TimeMinutes, &st.BillableMinutes); err != nil {
		return st, err
	}
	return st, nil
}

func (s *Service) taskFlow(from, to string) ([]TaskPoint, error) {
	endWeek := weekStart(to)
	startWeek := weekStart(from)
	minWeek := addDays(endWeek, -7*51)
	if startWeek < minWeek {
		startWeek = minWeek
	}
	counts := map[string]int{}
	rows, err := s.db.DB().Query(
		`SELECT substr(completed_at, 1, 10) FROM tasks
		 WHERE status = 'done' AND archived_at = '' AND completed_at <> ''
		 AND substr(completed_at, 1, 10) BETWEEN ? AND ?`,
		from, to,
	)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var day string
		if err := rows.Scan(&day); err != nil {
			_ = rows.Close()
			return nil, err
		}
		counts[weekStart(day)]++
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	out := []TaskPoint{}
	for w := startWeek; w <= endWeek; w = addDays(w, 7) {
		out = append(out, TaskPoint{Label: shortLabel(w), WeekStart: w, Count: counts[w]})
	}
	return out, nil
}

func (s *Service) projectProgress() ([]ProjectProgress, error) {
	rows, err := s.db.DB().Query(
		`SELECT p.id, p.name, p.color, p.status,
		        COUNT(t.id),
		        COALESCE(SUM(CASE WHEN t.status = 'done' THEN 1 ELSE 0 END), 0)
		 FROM projects p
		 LEFT JOIN tasks t ON t.project_id = p.id AND t.archived_at = ''
		 WHERE p.archived_at = '' AND p.status <> 'archived'
		 GROUP BY p.id
		 ORDER BY p.pinned DESC, p.updated_at DESC
		 LIMIT 12`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProjectProgress{}
	for rows.Next() {
		var p ProjectProgress
		if err := rows.Scan(&p.ID, &p.Name, &p.Color, &p.Status, &p.Total, &p.Done); err != nil {
			return nil, err
		}
		if p.Total > 0 {
			p.Progress = int(math.Round(float64(p.Done) * 100 / float64(p.Total)))
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// --- Habits ---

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

type habitLog struct {
	date  string
	value float64
}

func (s *Service) loadHabits(today string) ([]habitRow, map[int64]map[string]habitLog, error) {
	rows, err := s.db.DB().Query(
		`SELECT id, name, color, kind, target_type, target_value, times_per_week, start_date, created_at
		 FROM habits WHERE archived_at = '' ORDER BY id`,
	)
	if err != nil {
		return nil, nil, err
	}
	habits := []habitRow{}
	for rows.Next() {
		var h habitRow
		if err := rows.Scan(&h.id, &h.name, &h.color, &h.kind, &h.targetType, &h.targetValue, &h.timesPerWeek, &h.startDate, &h.createdAt); err != nil {
			_ = rows.Close()
			return nil, nil, err
		}
		habits = append(habits, h)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, nil, err
	}
	_ = rows.Close()

	logs := map[int64]map[string]habitLog{}
	lrows, err := s.db.DB().Query(`SELECT habit_id, date, value FROM habit_logs WHERE date <= ? ORDER BY date`, today)
	if err != nil {
		return nil, nil, err
	}
	defer lrows.Close()
	for lrows.Next() {
		var hid int64
		var l habitLog
		if err := lrows.Scan(&hid, &l.date, &l.value); err != nil {
			return nil, nil, err
		}
		if logs[hid] == nil {
			logs[hid] = map[string]habitLog{}
		}
		logs[hid][l.date] = l
	}
	if err := lrows.Err(); err != nil {
		return nil, nil, err
	}

	for i := range habits {
		h := &habits[i]
		start := h.startDate
		for date := range logs[h.id] {
			if start == "" || date < start {
				start = date
			}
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
	}
	return habits, logs, nil
}

func habitDayTarget(h habitRow) float64 {
	if (h.targetType == "count" || h.targetType == "duration") && h.targetValue > 0 {
		return h.targetValue
	}
	return 1
}

// habitAnalysis returns per-habit numbers, the heatmap, overall done and
// eligible counts and the best streak.
func (s *Service) habitAnalysis(from, to, today string) ([]HabitAnalysis, []HeatCell, int, int, int, error) {
	habits, logs, err := s.loadHabits(today)
	if err != nil {
		return nil, nil, 0, 0, 0, err
	}
	effectiveTo := to
	if effectiveTo > today {
		effectiveTo = today
	}
	heatFrom := from
	if heatFrom < addDays(effectiveTo, -120) {
		heatFrom = addDays(effectiveTo, -120)
	}

	type habitCalc struct {
		h         habitRow
		success   map[string]bool
		slipped   map[string]bool
		weeklyCnt map[string]int
	}
	calcs := make([]habitCalc, 0, len(habits))
	for _, h := range habits {
		calc := habitCalc{h: h, success: map[string]bool{}, slipped: map[string]bool{}, weeklyCnt: map[string]int{}}
		target := habitDayTarget(h)
		for date, l := range logs[h.id] {
			if h.kind == "avoid" {
				if l.value < 1 {
					calc.slipped[date] = true
				}
				continue
			}
			if l.value >= target {
				calc.success[date] = true
				calc.weeklyCnt[weekStart(date)]++
			}
		}
		calcs = append(calcs, calc)
	}

	out := []HabitAnalysis{}
	totalDone, totalEligible, bestStreak := 0, 0, 0
	heatDone := map[string]int{}
	heatTotal := map[string]int{}

	for _, calc := range calcs {
		h := calc.h
		a := HabitAnalysis{ID: h.id, Name: h.name, Color: h.color, TargetType: h.targetType}
		start := h.effectiveFrom
		if start <= effectiveTo && start != "" {
			eligibleFrom := start
			if eligibleFrom < from {
				eligibleFrom = from
			}
			switch {
			case h.kind == "avoid":
				for d := eligibleFrom; d <= effectiveTo; d = addDays(d, 1) {
					a.EligibleDays++
					if !calc.slipped[d] {
						a.DoneDays++
					}
				}
			case h.targetType == "weekly":
				target := h.timesPerWeek
				if target <= 0 {
					target = int(h.targetValue)
				}
				if target <= 0 {
					target = 1
				}
				for w := weekStart(eligibleFrom); w <= weekStart(effectiveTo); w = addDays(w, 7) {
					a.EligibleDays++
					count := 0
					for i := 0; i < 7; i++ {
						d := addDays(w, i)
						if d < eligibleFrom || d > effectiveTo {
							continue
						}
						if calc.success[d] {
							count++
						}
					}
					if count >= target {
						a.DoneDays++
					}
				}
			default:
				for d := eligibleFrom; d <= effectiveTo; d = addDays(d, 1) {
					a.EligibleDays++
					if calc.success[d] {
						a.DoneDays++
					}
				}
			}
		}
		if a.EligibleDays > 0 {
			a.CompletionRate = int(math.Round(float64(a.DoneDays) * 100 / float64(a.EligibleDays)))
		}
		a.CurrentStreak, a.BestStreak = habitStreak(calc.h, calc.success, calc.slipped, calc.weeklyCnt, today)
		if a.BestStreak > bestStreak {
			bestStreak = a.BestStreak
		}
		totalDone += a.DoneDays
		totalEligible += a.EligibleDays
		out = append(out, a)

		// Heatmap contribution for the visible window.
		for d := heatFrom; d <= effectiveTo; d = addDays(d, 1) {
			if start == "" || d < start {
				continue
			}
			heatTotal[d]++
			done := false
			if h.kind == "avoid" {
				done = !calc.slipped[d]
			} else {
				done = calc.success[d]
			}
			if done {
				heatDone[d]++
			}
		}
	}

	heat := []HeatCell{}
	for d := heatFrom; d <= effectiveTo; d = addDays(d, 1) {
		heat = append(heat, HeatCell{Date: d, Done: heatDone[d], Total: heatTotal[d]})
	}
	return out, heat, totalDone, totalEligible, bestStreak, nil
}

func habitStreak(h habitRow, success, slipped map[string]bool, weeklyCnt map[string]int, today string) (int, int) {
	start := h.effectiveFrom
	if start == "" || start > today {
		return 0, 0
	}
	switch {
	case h.kind == "avoid":
		cur, best := 0, 0
		for d := start; d <= today; d = addDays(d, 1) {
			if slipped[d] {
				cur = 0
			} else {
				cur++
				if cur > best {
					best = cur
				}
			}
		}
		return cur, best
	case h.targetType == "weekly":
		target := h.timesPerWeek
		if target <= 0 {
			target = int(h.targetValue)
		}
		if target <= 0 {
			target = 1
		}
		curWeek := weekStart(today)
		cur, best := 0, 0
		for w := weekStart(start); w <= curWeek; w = addDays(w, 7) {
			if weeklyCnt[w] >= target {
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
		cur, best := 0, 0
		for d := start; d <= today; d = addDays(d, 1) {
			if success[d] {
				cur++
				if cur > best {
					best = cur
				}
			} else if d != today {
				cur = 0
			}
		}
		return cur, best
	}
}

// --- Business ---

func (s *Service) monthlyMoney(from, to string) ([]MonthMoney, error) {
	endMonth := to[:7]
	startMonth := from[:7]
	minMonth := monthAdd(endMonth, -11)
	if startMonth < minMonth {
		startMonth = minMonth
	}
	income := map[string]float64{}
	expense := map[string]float64{}
	rows, err := s.db.DB().Query(
		`SELECT substr(date, 1, 7), kind, COALESCE(SUM(amount), 0)
		 FROM money_entries WHERE date BETWEEN ? AND ? GROUP BY 1, 2`,
		startMonth+"-01", to,
	)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var m, kind string
		var total float64
		if err := rows.Scan(&m, &kind, &total); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if kind == "income" {
			income[m] = round2(total)
		} else {
			expense[m] = round2(total)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	out := []MonthMoney{}
	for m := startMonth; m <= endMonth; m = monthAdd(m, 1) {
		out = append(out, MonthMoney{Month: m, Income: income[m], Expense: expense[m]})
	}
	return out, nil
}

func (s *Service) topClients(from, to string) ([]ClientIncome, error) {
	rows, err := s.db.DB().Query(
		`SELECT c.id, c.name, COALESCE(SUM(m.amount), 0)
		 FROM money_entries m JOIN clients c ON c.id = m.client_id
		 WHERE m.kind = 'income' AND m.date BETWEEN ? AND ?
		 GROUP BY c.id ORDER BY SUM(m.amount) DESC LIMIT 5`,
		from, to,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ClientIncome{}
	for rows.Next() {
		var c ClientIncome
		if err := rows.Scan(&c.ClientID, &c.Name, &c.Income); err != nil {
			return nil, err
		}
		c.Income = round2(c.Income)
		out = append(out, c)
	}
	return out, rows.Err()
}

// outstanding returns the unpaid invoice total and count.
func (s *Service) outstanding() (float64, int, error) {
	rows, err := s.db.DB().Query(
		`SELECT i.discount, i.tax_pct,
		        COALESCE((SELECT SUM(quantity * unit_price) FROM invoice_items WHERE invoice_id = i.id), 0),
		        COALESCE((SELECT SUM(amount) FROM payments WHERE invoice_id = i.id), 0)
		 FROM invoices i WHERE i.status NOT IN ('draft', 'void')`,
	)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	totalOut := 0.0
	count := 0
	for rows.Next() {
		var discount, taxPct, subtotal, paid float64
		if err := rows.Scan(&discount, &taxPct, &subtotal, &paid); err != nil {
			return 0, 0, err
		}
		subtotal = round2(subtotal)
		taxable := subtotal - discount
		total := round2(taxable + taxable*taxPct/100)
		if total < 0 {
			total = 0
		}
		balance := round2(total - paid)
		if balance > 0.005 {
			count++
			totalOut += balance
		}
	}
	return round2(totalOut), count, rows.Err()
}

func (s *Service) pipelineValue() (float64, error) {
	var v float64
	err := s.db.DB().QueryRow(
		`SELECT COALESCE(SUM(d.value * d.probability / 100.0), 0)
		 FROM deals d JOIN deal_stages s ON s.id = d.stage_id
		 WHERE s.is_won = 0 AND s.is_lost = 0`,
	).Scan(&v)
	return round2(v), err
}

// --- Skills and time ---

func (s *Service) skillActivity(from, to string) ([]SkillActivity, error) {
	rows, err := s.db.DB().Query(
		`SELECT s.id, s.name, s.color, s.category, s.progress,
		        COALESCE(SUM(l.minutes), 0), COALESCE(SUM(l.progress_delta), 0), COUNT(l.id)
		 FROM skills s
		 LEFT JOIN skill_logs l ON l.skill_id = s.id AND l.date BETWEEN ? AND ?
		 WHERE s.archived_at = ''
		 GROUP BY s.id
		 ORDER BY COALESCE(SUM(l.minutes), 0) DESC, s.name
		 LIMIT 12`,
		from, to,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SkillActivity{}
	for rows.Next() {
		var sk SkillActivity
		if err := rows.Scan(&sk.ID, &sk.Name, &sk.Color, &sk.Category, &sk.Progress, &sk.Minutes, &sk.ProgressDelta, &sk.LogCount); err != nil {
			return nil, err
		}
		if sk.Minutes == 0 && sk.ProgressDelta == 0 && sk.LogCount == 0 {
			continue
		}
		out = append(out, sk)
	}
	return out, rows.Err()
}

func (s *Service) timeByProject(from, to string) ([]ProjectTime, error) {
	rows, err := s.db.DB().Query(
		`SELECT t.project_id, COALESCE(p.name, ''), COALESCE(p.color, ''),
		        COALESCE(SUM(t.duration_minutes), 0),
		        COALESCE(SUM(CASE WHEN t.billable = 1 THEN t.duration_minutes ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN t.billable = 1 THEN t.duration_minutes * t.hourly_rate / 60.0 ELSE 0 END), 0)
		 FROM time_entries t LEFT JOIN projects p ON p.id = t.project_id
		 WHERE t.end_at <> '' AND substr(t.start_at, 1, 10) BETWEEN ? AND ?
		 GROUP BY t.project_id
		 ORDER BY SUM(t.duration_minutes) DESC
		 LIMIT 10`,
		from, to,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProjectTime{}
	for rows.Next() {
		var p ProjectTime
		if err := rows.Scan(&p.ProjectID, &p.Name, &p.Color, &p.Minutes, &p.BillableMinutes, &p.Amount); err != nil {
			return nil, err
		}
		if p.Name == "" {
			p.Name = "No project"
		}
		if p.Color == "" {
			p.Color = "#4f46e5"
		}
		p.Amount = round2(p.Amount)
		out = append(out, p)
	}
	return out, rows.Err()
}

// FormatMinutes renders minutes as "Xh Ym" for text prompts and Markdown.
func FormatMinutes(minutes int) string {
	if minutes <= 0 {
		return "0m"
	}
	h := minutes / 60
	m := minutes % 60
	if h == 0 {
		return fmt.Sprintf("%dm", m)
	}
	if m == 0 {
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dh %dm", h, m)
}
