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
	nudgeMu        sync.Mutex
	nudge          func(WeeklyReviewNudge)

	cacheMu sync.Mutex
	cache   map[string]Analysis
}

// NewService builds the analysis service. exportsDir is where Markdown reports
// are written.
func NewService(st *store.Store, aiSvc *ai.Service, exportsDir string) *Service {
	return &Service{
		db:         st,
		ai:         aiSvc,
		exportsDir: exportsDir,
		schedStop:  make(chan struct{}),
		cache:      map[string]Analysis{},
	}
}

// SetEmit wires the UI event emitter.
func (s *Service) SetEmit(fn func(name string, payload any)) { s.emit = fn }

// SetNudgeHook sets the callback invoked when a weekly review nudge fires.
func (s *Service) SetNudgeHook(fn func(WeeklyReviewNudge)) {
	s.nudgeMu.Lock()
	s.nudge = fn
	s.nudgeMu.Unlock()
}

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
	// focus_sessions.created_at is indexed; MIN(created_at) is answered from
	// the index instead of scanning/substr()-ing every session row.
	var focusRaw *string
	if err := s.db.DB().QueryRow(`SELECT MIN(created_at) FROM focus_sessions`).Scan(&focusRaw); err == nil && focusRaw != nil {
		v := strings.TrimSpace(*focusRaw)
		if len(v) > 10 {
			v = v[:10]
		}
		if v != "" && (best == "" || v < best) {
			best = v
		}
	}
	if best == "" || best > fallback {
		return fallback
	}
	return best
}

// GetAnalysis builds the cross-module analysis payload for a range. Results
// are cached per range and database write version so repeated tab switches are
// instant even on multi-year databases.
func (s *Service) GetAnalysis(preset, from, to string) (Analysis, error) {
	today := todayLocal()
	preset, from, to, err := s.resolveRange(preset, from, to, today)
	if err != nil {
		return Analysis{}, err
	}
	key := fmt.Sprintf("%s|%s|%s|%s|%d", preset, from, to, today, s.db.DataVersion())
	s.cacheMu.Lock()
	if cached, ok := s.cache[key]; ok {
		s.cacheMu.Unlock()
		return cached, nil
	}
	s.cacheMu.Unlock()

	out, err := s.computeAnalysis(preset, from, to, today)
	if err != nil {
		return Analysis{}, err
	}
	s.cacheMu.Lock()
	if len(s.cache) >= 8 {
		s.cache = map[string]Analysis{}
	}
	s.cache[key] = out
	s.cacheMu.Unlock()
	return out, nil
}

func (s *Service) computeAnalysis(preset, from, to, today string) (Analysis, error) {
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
		HabitTrend:    []WeeklyRatePoint{},
		HabitForecast: []ForecastPoint{},
		Correlations:  []Correlation{},
		Insights:      []string{},
		Monthly:       []MonthMoney{},
		TopClients:    []ClientIncome{},
		Skills:        []SkillActivity{},
		TimeByProject: []ProjectTime{},
		Journal:       JournalAnalysis{MoodTrend: []JournalDayPoint{}, MoodForecast: []ForecastPoint{}, EnergyForecast: []ForecastPoint{}},
		Goals:         GoalsAnalysis{TopGoals: []GoalInsight{}, CompletedByMonth: []MonthlyCount{}},
		SpendForecast: SpendForecast{Budgets: []ForecastBudget{}, UpcomingBills: []ForecastBill{}},
		Focus:         FocusAnalysis{Daily: []FocusDayPoint{}, TopTasks: []FocusTaskInsight{}, TopProjects: []FocusProjectInsight{}},
	}
	hr, err := s.habitAnalysis(from, to, today)
	if err != nil {
		return Analysis{}, err
	}
	summary, err := s.buildStats(from, to, today, &hr)
	if err != nil {
		return Analysis{}, err
	}
	out.Summary = summary
	out.Habits = hr.habits
	out.HabitHeatmap = hr.heat
	out.HabitTrend = hr.weekly
	out.HabitForecast = hr.weeklyForecast

	if out.TaskFlow, err = s.taskFlow(from, to); err != nil {
		return Analysis{}, err
	}
	if out.Projects, err = s.projectProgress(); err != nil {
		return Analysis{}, err
	}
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
	if out.Goals, err = s.goalsAnalysis(from, to, today); err != nil {
		return Analysis{}, err
	}
	if out.SpendForecast, err = s.spendForecast(today, from, to); err != nil {
		return Analysis{}, err
	}
	if out.Focus, err = s.focusAnalysis(from, to, today); err != nil {
		return Analysis{}, err
	}
	if out.Correlations, err = s.correlations(from, to, today, &hr, out.Journal); err != nil {
		return Analysis{}, err
	}
	out.Insights = buildInsights(out)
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

// buildStats computes the report stats for a date range. A precomputed habit
// result can be passed to avoid loading habit data twice.
func (s *Service) buildStats(from, to, today string, hr *habitResult) (ReportStats, error) {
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
	st.AverageMood = round2(st.AverageMood)
	st.AverageEnergy = round2(st.AverageEnergy)
	if days := daysBetween(from, to) + 1; days > 0 {
		pct := int(math.Round(float64(st.JournalEntries) * 100 / float64(days)))
		if pct > 100 {
			pct = 100
		}
		st.JournalWrittenPct = pct
	}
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
	if hr == nil {
		computed, err := s.habitAnalysis(from, to, today)
		if err != nil {
			return st, err
		}
		hr = &computed
	}
	st.HabitChecksDone = hr.done
	st.HabitChecksTotal = hr.eligible
	st.HabitSlipDays = hr.slipDays
	if hr.eligible > 0 {
		st.HabitRate = int(math.Round(float64(hr.done) * 100 / float64(hr.eligible)))
	}
	st.BestHabitStreak = hr.bestStreak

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
