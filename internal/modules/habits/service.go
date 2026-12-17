package habits

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"persona/internal/store"
)

const (
	dateLayout      = "2006-01-02"
	defaultColor    = "#157f52"
	defaultIcon     = "flame"
	defaultUnitMin  = "min"
	maxNameLen      = 200
	maxNotesLen     = 4000
	maxLogNoteLen   = 2000
	reminderScanSec = 30
)

// Service owns habits, check-ins, streaks and habit reminders.
type Service struct {
	db *store.Store

	mu       sync.Mutex
	cancel   context.CancelFunc
	reminder func(Habit)
}

// NewService builds the habits service.
func NewService(st *store.Store) *Service {
	return &Service{db: st}
}

// SetReminderHook sets the function called when a habit reminder is due.
func (s *Service) SetReminderHook(fn func(Habit)) { s.reminder = fn }

func nowRFC() string { return time.Now().UTC().Format(time.RFC3339) }

func todayLocal() string { return time.Now().Format(dateLayout) }

func localDateOf(rfc string) string {
	t, err := time.Parse(time.RFC3339, rfc)
	if err != nil {
		return ""
	}
	return t.In(time.Local).Format(dateLayout)
}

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
	wd := (int(t.Weekday()) + 6) % 7
	return t.AddDate(0, 0, -wd).Format(dateLayout)
}

func normDate(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if _, err := time.Parse(dateLayout, raw); err != nil {
		return "", errors.New("date must use YYYY-MM-DD")
	}
	return raw, nil
}

func normTime(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if len(raw) > 5 {
		raw = raw[:5]
	}
	if _, err := time.Parse("15:04", raw); err != nil {
		return "", errors.New("reminder time must use HH:MM")
	}
	return raw, nil
}

func normalizeInput(in HabitInput) (HabitInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return in, errors.New("habit name is required")
	}
	if len(in.Name) > maxNameLen {
		return in, errors.New("habit name is too long")
	}
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	if in.Kind == "" {
		in.Kind = "build"
	}
	if in.Kind != "build" && in.Kind != "avoid" {
		return in, errors.New("kind must be build or avoid")
	}
	in.TargetType = strings.ToLower(strings.TrimSpace(in.TargetType))
	if in.TargetType == "" {
		in.TargetType = "check"
	}
	if in.Kind == "avoid" {
		in.TargetType = "check"
	}
	switch in.TargetType {
	case "check":
		in.TargetValue = 1
		in.TimesPerWeek = 0
		in.Unit = ""
	case "count":
		if in.TargetValue <= 0 {
			return in, errors.New("count target must be greater than zero")
		}
		if in.TargetValue > 1000000 {
			return in, errors.New("count target is too large")
		}
		in.TimesPerWeek = 0
		in.Unit = strings.TrimSpace(in.Unit)
		if len(in.Unit) > 30 {
			return in, errors.New("unit is too long")
		}
	case "duration":
		if in.TargetValue <= 0 {
			return in, errors.New("duration target must be greater than zero minutes")
		}
		if in.TargetValue > 10080 {
			return in, errors.New("duration target is too large")
		}
		in.TimesPerWeek = 0
		in.Unit = defaultUnitMin
	case "weekly":
		if in.TimesPerWeek <= 0 && in.TargetValue > 0 {
			in.TimesPerWeek = int(math.Round(in.TargetValue))
		}
		if in.TimesPerWeek < 1 || in.TimesPerWeek > 7 {
			return in, errors.New("weekly target must be between 1 and 7 times per week")
		}
		in.TargetValue = float64(in.TimesPerWeek)
		in.Unit = ""
	default:
		return in, errors.New("target type must be check, count, duration or weekly")
	}

	in.Icon = strings.TrimSpace(in.Icon)
	if in.Icon == "" {
		in.Icon = defaultIcon
	}
	if len(in.Icon) > 40 {
		return in, errors.New("icon name is too long")
	}
	in.Color = strings.TrimSpace(in.Color)
	if in.Color == "" {
		in.Color = defaultColor
	}
	if !strings.HasPrefix(in.Color, "#") || (len(in.Color) != 4 && len(in.Color) != 7) {
		return in, errors.New("color must be a hex color")
	}
	rt, err := normTime(in.ReminderTime)
	if err != nil {
		return in, err
	}
	in.ReminderTime = rt
	sd, err := normDate(in.StartDate)
	if err != nil {
		return in, fmt.Errorf("start date: %w", err)
	}
	in.StartDate = sd
	in.Notes = strings.TrimSpace(in.Notes)
	if len(in.Notes) > maxNotesLen {
		return in, errors.New("notes are too long")
	}
	return in, nil
}

const habitSelect = `SELECT id, name, icon, color, kind, target_type, unit, target_value,
	times_per_week, reminder_time, start_date, notes, archived_at, created_at, updated_at FROM habits`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanHabit(sc rowScanner) (Habit, error) {
	var h Habit
	err := sc.Scan(
		&h.ID, &h.Name, &h.Icon, &h.Color, &h.Kind, &h.TargetType, &h.Unit,
		&h.TargetValue, &h.TimesPerWeek, &h.ReminderTime, &h.StartDate, &h.Notes,
		&h.ArchivedAt, &h.CreatedAt, &h.UpdatedAt,
	)
	return h, err
}

func (s *Service) habitExists(id int64) error {
	var one int
	err := s.db.DB().QueryRow(`SELECT 1 FROM habits WHERE id = ?`, id).Scan(&one)
	if err == sql.ErrNoRows {
		return errors.New("habit not found")
	}
	return err
}

func (s *Service) getHabit(id int64) (Habit, error) {
	if id <= 0 {
		return Habit{}, errors.New("habit not found")
	}
	h, err := scanHabit(s.db.DB().QueryRow(habitSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return Habit{}, errors.New("habit not found")
	}
	return h, err
}

// ListHabits returns habits in creation order. Archived habits are included
// only when includeArchived is true.
func (s *Service) ListHabits(includeArchived bool) ([]Habit, error) {
	query := habitSelect + ` WHERE archived_at = '' ORDER BY id`
	if includeArchived {
		query = habitSelect + ` ORDER BY CASE WHEN archived_at = '' THEN 0 ELSE 1 END, id`
	}
	rows, err := s.db.DB().Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Habit{}
	for rows.Next() {
		h, err := scanHabit(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// CreateHabit creates a habit.
func (s *Service) CreateHabit(in HabitInput) (Habit, error) {
	in, err := normalizeInput(in)
	if err != nil {
		return Habit{}, err
	}
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO habits(name, icon, color, kind, target_type, unit, target_value, times_per_week,
		 reminder_time, start_date, notes, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Name, in.Icon, in.Color, in.Kind, in.TargetType, in.Unit, in.TargetValue, in.TimesPerWeek,
		in.ReminderTime, in.StartDate, in.Notes, now, now,
	)
	if err != nil {
		return Habit{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Habit{}, err
	}
	_ = store.LogActivity(s.db.DB(), "habits", id, "created", "Habit created", "user")
	return s.getHabit(id)
}

// UpdateHabit updates every editable field of a habit.
func (s *Service) UpdateHabit(in HabitInput) (Habit, error) {
	if in.ID <= 0 {
		return Habit{}, errors.New("habit is required")
	}
	if err := s.habitExists(in.ID); err != nil {
		return Habit{}, err
	}
	in, err := normalizeInput(in)
	if err != nil {
		return Habit{}, err
	}
	now := nowRFC()
	if _, err := s.db.DB().Exec(
		`UPDATE habits SET name = ?, icon = ?, color = ?, kind = ?, target_type = ?, unit = ?, target_value = ?,
		 times_per_week = ?, reminder_time = ?,
		 reminder_fired_date = CASE WHEN reminder_time != ? THEN '' ELSE reminder_fired_date END,
		 start_date = ?, notes = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.Icon, in.Color, in.Kind, in.TargetType, in.Unit, in.TargetValue, in.TimesPerWeek,
		in.ReminderTime, in.ReminderTime, in.StartDate, in.Notes, now, in.ID,
	); err != nil {
		return Habit{}, err
	}
	_ = store.LogActivity(s.db.DB(), "habits", in.ID, "updated", "Habit updated", "user")
	return s.getHabit(in.ID)
}

// SetHabitArchived archives or restores a habit.
func (s *Service) SetHabitArchived(id int64, archived bool) (Habit, error) {
	if err := s.habitExists(id); err != nil {
		return Habit{}, err
	}
	now := nowRFC()
	archivedAt := ""
	if archived {
		archivedAt = now
	}
	if _, err := s.db.DB().Exec(`UPDATE habits SET archived_at = ?, updated_at = ? WHERE id = ?`, archivedAt, now, id); err != nil {
		return Habit{}, err
	}
	kind := "restored"
	message := "Habit restored"
	if archived {
		kind = "archived"
		message = "Habit archived"
	}
	_ = store.LogActivity(s.db.DB(), "habits", id, kind, message, "user")
	return s.getHabit(id)
}

// DeleteHabit deletes a habit with all of its check-ins and activity.
func (s *Service) DeleteHabit(id int64) error {
	if err := s.habitExists(id); err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM habit_logs WHERE habit_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM activity_log WHERE entity_module = 'habits' AND entity_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM habits WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// --- Check-ins ---

const logSelect = `SELECT id, habit_id, date, value, note, mood, created_at, updated_at FROM habit_logs`

func scanLog(sc rowScanner) (HabitLog, error) {
	var l HabitLog
	err := sc.Scan(&l.ID, &l.HabitID, &l.Date, &l.Value, &l.Note, &l.Mood, &l.CreatedAt, &l.UpdatedAt)
	return l, err
}

func (s *Service) listLogs(habitID int64) ([]HabitLog, error) {
	rows, err := s.db.DB().Query(logSelect+` WHERE habit_id = ? ORDER BY date DESC, id DESC`, habitID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HabitLog{}
	for rows.Next() {
		l, err := scanLog(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) getLog(habitID int64, date string) (HabitLog, bool, error) {
	l, err := scanLog(s.db.DB().QueryRow(logSelect+` WHERE habit_id = ? AND date = ?`, habitID, date))
	if err == sql.ErrNoRows {
		return HabitLog{}, false, nil
	}
	if err != nil {
		return HabitLog{}, false, err
	}
	return l, true, nil
}

func (s *Service) activeHabit(id int64) (Habit, error) {
	h, err := s.getHabit(id)
	if err != nil {
		return Habit{}, err
	}
	if h.ArchivedAt != "" {
		return Habit{}, errors.New("habit is archived")
	}
	return h, nil
}

func normLogDate(raw string) (string, error) {
	date, err := normDate(raw)
	if err != nil {
		return "", err
	}
	if date == "" {
		date = todayLocal()
	}
	if date > todayLocal() {
		return "", errors.New("cannot log a future date")
	}
	return date, nil
}

// SetLog sets the value, note and mood of one check-in (one per habit per day).
func (s *Service) SetLog(in LogInput) (HabitLog, error) {
	if _, err := s.activeHabit(in.HabitID); err != nil {
		return HabitLog{}, err
	}
	date, err := normLogDate(in.Date)
	if err != nil {
		return HabitLog{}, err
	}
	if in.Value < 0 {
		return HabitLog{}, errors.New("value cannot be negative")
	}
	if in.Mood < 0 || in.Mood > 5 {
		return HabitLog{}, errors.New("mood must be between 1 and 5")
	}
	note := strings.TrimSpace(in.Note)
	if len(note) > maxLogNoteLen {
		return HabitLog{}, errors.New("note is too long")
	}
	existing, had, err := s.getLog(in.HabitID, date)
	if err != nil {
		return HabitLog{}, err
	}
	createdAt := nowRFC()
	if had {
		createdAt = existing.CreatedAt
	}
	now := nowRFC()
	if _, err := s.db.DB().Exec(
		`INSERT INTO habit_logs(habit_id, date, value, note, mood, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(habit_id, date) DO UPDATE SET
		   value = excluded.value, note = excluded.note, mood = excluded.mood, updated_at = excluded.updated_at`,
		in.HabitID, date, in.Value, note, in.Mood, createdAt, now,
	); err != nil {
		return HabitLog{}, err
	}
	if !had {
		_ = store.LogActivity(s.db.DB(), "habits", in.HabitID, "logged", "Check-in saved for "+date, "user")
	}
	l, _, err := s.getLog(in.HabitID, date)
	return l, err
}

// IncrementLog adds delta to the value of one check-in. A value that reaches
// zero removes the check-in. The note and mood are kept.
func (s *Service) IncrementLog(habitID int64, date string, delta float64) (HabitLog, error) {
	if _, err := s.activeHabit(habitID); err != nil {
		return HabitLog{}, err
	}
	date, err := normLogDate(date)
	if err != nil {
		return HabitLog{}, err
	}
	if delta == 0 {
		return HabitLog{}, errors.New("increment cannot be zero")
	}
	cur, had, err := s.getLog(habitID, date)
	if err != nil {
		return HabitLog{}, err
	}
	newVal := cur.Value + delta
	if newVal <= 0 {
		if _, err := s.db.DB().Exec(`DELETE FROM habit_logs WHERE habit_id = ? AND date = ?`, habitID, date); err != nil {
			return HabitLog{}, err
		}
		if had {
			_ = store.LogActivity(s.db.DB(), "habits", habitID, "unlogged", "Check-in removed for "+date, "user")
		}
		return HabitLog{}, nil
	}
	now := nowRFC()
	if _, err := s.db.DB().Exec(
		`INSERT INTO habit_logs(habit_id, date, value, note, mood, created_at, updated_at)
		 VALUES(?, ?, ?, '', 0, ?, ?)
		 ON CONFLICT(habit_id, date) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		habitID, date, newVal, now, now,
	); err != nil {
		return HabitLog{}, err
	}
	l, _, err := s.getLog(habitID, date)
	return l, err
}

// DeleteLog removes the check-in of a habit for one date.
func (s *Service) DeleteLog(habitID int64, date string) error {
	date, err := normDate(date)
	if err != nil {
		return err
	}
	if date == "" {
		date = todayLocal()
	}
	res, err := s.db.DB().Exec(`DELETE FROM habit_logs WHERE habit_id = ? AND date = ?`, habitID, date)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("check-in not found")
	}
	_ = store.LogActivity(s.db.DB(), "habits", habitID, "unlogged", "Check-in removed for "+date, "user")
	return nil
}

// --- Stats ---

// dayTarget is the value that marks a successful day.
func dayTarget(h Habit) float64 {
	if h.TargetType == "count" || h.TargetType == "duration" {
		if h.TargetValue > 0 {
			return h.TargetValue
		}
	}
	return 1
}

// effectiveStart is the first day that counts for streaks and rates.
func effectiveStart(h Habit, logs []HabitLog, today string) string {
	start := h.StartDate
	for _, l := range logs {
		if start == "" || l.Date < start {
			start = l.Date
		}
	}
	if start == "" {
		if d := localDateOf(h.CreatedAt); d != "" {
			start = d
		} else {
			start = today
		}
	}
	if start > today {
		return ""
	}
	return start
}

type logIndex struct {
	byDate    map[string]HabitLog
	success   map[string]bool // build habits: day reached target
	slipped   map[string]bool // avoid habits: day logged as slipped
	weeklyCnt map[string]int  // Monday week start -> successful days
}

func indexLogs(h Habit, logs []HabitLog) logIndex {
	idx := logIndex{
		byDate:    map[string]HabitLog{},
		success:   map[string]bool{},
		slipped:   map[string]bool{},
		weeklyCnt: map[string]int{},
	}
	target := dayTarget(h)
	for _, l := range logs {
		idx.byDate[l.Date] = l
		if h.Kind == "avoid" {
			if l.Value < 1 {
				idx.slipped[l.Date] = true
			}
			continue
		}
		if l.Value >= target {
			idx.success[l.Date] = true
			idx.weeklyCnt[weekStart(l.Date)]++
		}
	}
	return idx
}

func roundPct(part, whole int) int {
	if whole <= 0 {
		return 0
	}
	return int(math.Round(float64(part) * 100 / float64(whole)))
}

func computeStats(h Habit, logs []HabitLog, today string) HabitStats {
	idx := indexLogs(h, logs)
	var stats HabitStats
	stats.TotalLogs = len(logs)

	todayLog, logged := idx.byDate[today]
	stats.TodayLogged = logged
	if logged {
		stats.TodayValue = todayLog.Value
	}

	ws := weekStart(today)
	we := addDays(ws, 6)
	weekCount := 0
	if h.Kind == "avoid" {
		// Clean days logged this week.
		for d, l := range idx.byDate {
			if d >= ws && d <= we && l.Value >= 1 {
				weekCount++
			}
		}
	} else {
		weekCount = idx.weeklyCnt[ws]
	}
	stats.ThisWeek = weekCount
	if h.TargetType == "weekly" {
		stats.WeekTarget = h.TimesPerWeek
		stats.WeekDone = weekCount >= h.TimesPerWeek
	}

	switch {
	case h.Kind == "avoid":
		stats.TodaySlipped = logged && todayLog.Value < 1
		stats.TodayDone = logged && todayLog.Value >= 1
	case h.TargetType == "weekly":
		stats.TodayDone = stats.WeekDone
	default:
		stats.TodayDone = logged && todayLog.Value >= dayTarget(h)
	}

	start := effectiveStart(h, logs, today)
	if start == "" {
		return stats
	}

	switch {
	case h.Kind == "avoid":
		cur, best := 0, 0
		for d := start; d <= today; d = addDays(d, 1) {
			if idx.slipped[d] {
				cur = 0
			} else {
				cur++
				if cur > best {
					best = cur
				}
			}
		}
		stats.CurrentStreak, stats.BestStreak = cur, best

		window := addDays(today, -29)
		from := start
		if from < window {
			from = window
		}
		eligible, okDays := 0, 0
		for d := from; d <= today; d = addDays(d, 1) {
			eligible++
			if !idx.slipped[d] {
				okDays++
			}
		}
		stats.Rate30 = roundPct(okDays, eligible)

	case h.TargetType == "weekly":
		curWeek := weekStart(today)
		cur, best := 0, 0
		for w := weekStart(start); w <= curWeek; w = addDays(w, 7) {
			if idx.weeklyCnt[w] >= h.TimesPerWeek {
				cur++
				if cur > best {
					best = cur
				}
			} else if w == curWeek {
				// The current week is still open: it does not break the streak yet.
			} else {
				cur = 0
			}
		}
		stats.CurrentStreak, stats.BestStreak = cur, best

		// Last four weeks, current week included.
		won := 0
		for i := 3; i >= 0; i-- {
			w := addDays(curWeek, -7*i)
			if idx.weeklyCnt[w] >= h.TimesPerWeek {
				won++
			}
		}
		stats.Rate30 = roundPct(won, 4)

	default:
		cur, best := 0, 0
		for d := start; d <= today; d = addDays(d, 1) {
			if idx.success[d] {
				cur++
				if cur > best {
					best = cur
				}
			} else if d == today {
				// Today is not finished yet: it does not break the streak.
			} else {
				cur = 0
			}
		}
		stats.CurrentStreak, stats.BestStreak = cur, best

		window := addDays(today, -29)
		from := start
		if from < window {
			from = window
		}
		eligible, okDays := 0, 0
		for d := from; d <= today; d = addDays(d, 1) {
			eligible++
			if idx.success[d] {
				okDays++
			}
		}
		stats.Rate30 = roundPct(okDays, eligible)
	}
	return stats
}

func weekDots(h Habit, logs []HabitLog, today string) []bool {
	dots := make([]bool, 7)
	idx := indexLogs(h, logs)
	ws := weekStart(today)
	for i := 0; i < 7; i++ {
		d := addDays(ws, i)
		if h.Kind == "avoid" {
			if l, ok := idx.byDate[d]; ok && l.Value >= 1 {
				dots[i] = true
			}
		} else if idx.success[d] {
			dots[i] = true
		}
	}
	return dots
}

// TodayBoard returns the habit checklist for one date.
func (s *Service) TodayBoard(today string) (TodayBoard, error) {
	today = strings.TrimSpace(today)
	if today == "" {
		today = todayLocal()
	}
	if _, err := time.Parse(dateLayout, today); err != nil {
		return TodayBoard{}, errors.New("today must use YYYY-MM-DD")
	}
	list, err := s.ListHabits(false)
	if err != nil {
		return TodayBoard{}, err
	}
	board := TodayBoard{Date: today, Entries: []TodayEntry{}}
	for _, h := range list {
		logs, err := s.listLogs(h.ID)
		if err != nil {
			return TodayBoard{}, err
		}
		stats := computeStats(h, logs, today)
		entry := TodayEntry{
			Habit:    h,
			Logged:   stats.TodayLogged,
			Done:     stats.TodayDone,
			WeekDots: weekDots(h, logs, today),
			Stats:    stats,
		}
		if l, ok := logIndexByDate(logs, today); ok {
			entry.Log = l
		}
		if stats.BestStreak > board.BestStreak {
			board.BestStreak = stats.BestStreak
		}
		if entry.Done {
			board.DoneCount++
		}
		board.Entries = append(board.Entries, entry)
	}
	board.Total = len(board.Entries)
	return board, nil
}

func logIndexByDate(logs []HabitLog, date string) (HabitLog, bool) {
	for _, l := range logs {
		if l.Date == date {
			return l, true
		}
	}
	return HabitLog{}, false
}

// GetHabit returns one habit with stats, full history and recent activity.
func (s *Service) GetHabit(id int64, today string) (HabitDetail, error) {
	h, err := s.getHabit(id)
	if err != nil {
		return HabitDetail{}, err
	}
	today = strings.TrimSpace(today)
	if today == "" {
		today = todayLocal()
	}
	if _, err := time.Parse(dateLayout, today); err != nil {
		return HabitDetail{}, errors.New("today must use YYYY-MM-DD")
	}
	logs, err := s.listLogs(id)
	if err != nil {
		return HabitDetail{}, err
	}
	acts, err := s.db.ListActivity("habits", id, 20)
	if err != nil {
		return HabitDetail{}, err
	}
	if acts == nil {
		acts = []store.Activity{}
	}
	return HabitDetail{
		Habit:      h,
		Stats:      computeStats(h, logs, today),
		Logs:       logs,
		Activities: acts,
	}, nil
}

// --- Reminders ---

func (s *Service) startReminders(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.cancel = cancel
	s.mu.Unlock()
	go func() {
		s.checkReminders()
		ticker := time.NewTicker(reminderScanSec * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.checkReminders()
			}
		}
	}()
}

func (s *Service) stopReminders() {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.mu.Unlock()
}

func (s *Service) checkReminders() {
	now := time.Now()
	today := now.Format(dateLayout)
	hhmm := now.Format("15:04")
	rows, err := s.db.DB().Query(
		habitSelect+` WHERE archived_at = '' AND reminder_time != '' AND reminder_fired_date != ?
		 AND reminder_time <= ? AND (start_date = '' OR start_date <= ?) ORDER BY id`,
		today, hhmm, today,
	)
	if err != nil {
		return
	}
	due := []Habit{}
	for rows.Next() {
		h, err := scanHabit(rows)
		if err != nil {
			_ = rows.Close()
			return
		}
		due = append(due, h)
	}
	_ = rows.Close()
	for _, h := range due {
		if _, err := s.db.DB().Exec(`UPDATE habits SET reminder_fired_date = ? WHERE id = ?`, today, h.ID); err != nil {
			continue
		}
		logs, err := s.listLogs(h.ID)
		if err != nil {
			continue
		}
		stats := computeStats(h, logs, today)
		// Skip the reminder when the habit is already done or has a check-in today.
		if stats.TodayDone || stats.TodayLogged || stats.WeekDone {
			continue
		}
		if hook := s.reminder; hook != nil {
			hook(h)
		}
	}
}
