package habits

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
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
	maxTriggerLen   = 80
	maxSlipNoteLen  = 2000
	maxHarmWeight   = 100000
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
	in.QuitReason = strings.TrimSpace(in.QuitReason)
	if len(in.QuitReason) > maxNotesLen {
		return in, errors.New("quit reasons are too long")
	}
	if in.Kind == "avoid" {
		if in.HarmPerSlip < 0 || in.HarmPerMinute < 0 {
			return in, errors.New("harm weights cannot be negative")
		}
		if in.HarmPerSlip > maxHarmWeight || in.HarmPerMinute > maxHarmWeight {
			return in, errors.New("harm weight is too large")
		}
		if in.HarmPerSlip == 0 && in.HarmPerMinute == 0 {
			in.HarmPerSlip = 1
		}
	} else {
		in.QuitReason = ""
		in.HarmPerSlip = 0
		in.HarmPerMinute = 0
	}
	return in, nil
}

const habitSelect = `SELECT id, name, icon, color, kind, target_type, unit, target_value,
	times_per_week, reminder_time, start_date, notes, quit_reason, harm_per_slip, harm_per_minute,
	archived_at, created_at, updated_at FROM habits`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanHabit(sc rowScanner) (Habit, error) {
	var h Habit
	err := sc.Scan(
		&h.ID, &h.Name, &h.Icon, &h.Color, &h.Kind, &h.TargetType, &h.Unit,
		&h.TargetValue, &h.TimesPerWeek, &h.ReminderTime, &h.StartDate, &h.Notes,
		&h.QuitReason, &h.HarmPerSlip, &h.HarmPerMinute,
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
		 reminder_time, start_date, notes, quit_reason, harm_per_slip, harm_per_minute, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Name, in.Icon, in.Color, in.Kind, in.TargetType, in.Unit, in.TargetValue, in.TimesPerWeek,
		in.ReminderTime, in.StartDate, in.Notes, in.QuitReason, in.HarmPerSlip, in.HarmPerMinute, now, now,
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
		 start_date = ?, notes = ?, quit_reason = ?, harm_per_slip = ?, harm_per_minute = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.Icon, in.Color, in.Kind, in.TargetType, in.Unit, in.TargetValue, in.TimesPerWeek,
		in.ReminderTime, in.ReminderTime, in.StartDate, in.Notes, in.QuitReason, in.HarmPerSlip, in.HarmPerMinute, now, in.ID,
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
	if _, err := tx.Exec(`DELETE FROM habit_slips WHERE habit_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM habit_urges WHERE habit_id = ?`, id); err != nil {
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
	h, err := s.activeHabit(in.HabitID)
	if err != nil {
		return HabitLog{}, err
	}
	date, err := normLogDate(in.Date)
	if err != nil {
		return HabitLog{}, err
	}
	if h.Kind == "avoid" && in.Value >= 1 {
		n, err := s.slipCount(in.HabitID, date)
		if err != nil {
			return HabitLog{}, err
		}
		if n > 0 {
			return HabitLog{}, errors.New("this day has logged slips; edit or remove them before marking it clean")
		}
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

// --- Slips and resisted urges (avoid habits) ---

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }

func normClock(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if len(raw) > 5 {
		raw = raw[:5]
	}
	if _, err := time.Parse("15:04", raw); err != nil {
		return "", errors.New("time must use HH:MM")
	}
	return raw, nil
}

const slipSelect = `SELECT id, habit_id, date, time, amount, duration_min, severity, trigger,
	mood_before, mood_after, note, created_at, updated_at FROM habit_slips`

func scanSlip(sc rowScanner) (HabitSlip, error) {
	var l HabitSlip
	err := sc.Scan(&l.ID, &l.HabitID, &l.Date, &l.Time, &l.Amount, &l.DurationMin, &l.Severity,
		&l.Trigger, &l.MoodBefore, &l.MoodAfter, &l.Note, &l.CreatedAt, &l.UpdatedAt)
	return l, err
}

func (s *Service) listSlips(habitID int64) ([]HabitSlip, error) {
	rows, err := s.db.DB().Query(slipSelect+` WHERE habit_id = ? ORDER BY date DESC, time DESC, id DESC`, habitID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HabitSlip{}
	for rows.Next() {
		l, err := scanSlip(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) getSlip(id int64) (HabitSlip, error) {
	l, err := scanSlip(s.db.DB().QueryRow(slipSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return HabitSlip{}, errors.New("slip not found")
	}
	return l, err
}

func (s *Service) slipCount(habitID int64, date string) (int, error) {
	var n int
	err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM habit_slips WHERE habit_id = ? AND date = ?`, habitID, date).Scan(&n)
	return n, err
}

// slipHarm is the harm score of one slip, using the habit's harm weights.
func slipHarm(h Habit, sl HabitSlip) float64 {
	return sl.Amount*h.HarmPerSlip + sl.DurationMin*h.HarmPerMinute
}

func applySlipHarm(h Habit, slips []HabitSlip) {
	for i := range slips {
		slips[i].Harm = round2(slipHarm(h, slips[i]))
	}
}

// SaveSlip creates (ID 0) or updates (ID > 0) one slip on an avoid habit.
func (s *Service) SaveSlip(in SlipInput) (HabitSlip, error) {
	updating := in.ID > 0
	if updating {
		cur, err := s.getSlip(in.ID)
		if err != nil {
			return HabitSlip{}, err
		}
		if in.HabitID > 0 && in.HabitID != cur.HabitID {
			return HabitSlip{}, errors.New("slip does not belong to this habit")
		}
		in.HabitID = cur.HabitID
	}
	h, err := s.activeHabit(in.HabitID)
	if err != nil {
		return HabitSlip{}, err
	}
	if h.Kind != "avoid" {
		return HabitSlip{}, errors.New("slips can only be logged for avoid habits")
	}
	date, err := normLogDate(in.Date)
	if err != nil {
		return HabitSlip{}, err
	}
	clock, err := normClock(in.Time)
	if err != nil {
		return HabitSlip{}, err
	}
	amount := in.Amount
	if amount <= 0 {
		amount = 1
	}
	if amount > 1000000 {
		return HabitSlip{}, errors.New("amount is too large")
	}
	if in.DurationMin < 0 {
		return HabitSlip{}, errors.New("duration cannot be negative")
	}
	if in.DurationMin > 10080 {
		return HabitSlip{}, errors.New("duration is too long")
	}
	severity := in.Severity
	if severity == 0 {
		severity = 3
	}
	if severity < 1 || severity > 5 {
		return HabitSlip{}, errors.New("severity must be between 1 and 5")
	}
	trigger := strings.TrimSpace(in.Trigger)
	if len(trigger) > maxTriggerLen {
		return HabitSlip{}, errors.New("trigger is too long")
	}
	if in.MoodBefore < 0 || in.MoodBefore > 5 || in.MoodAfter < 0 || in.MoodAfter > 5 {
		return HabitSlip{}, errors.New("mood must be between 1 and 5")
	}
	note := strings.TrimSpace(in.Note)
	if len(note) > maxSlipNoteLen {
		return HabitSlip{}, errors.New("note is too long")
	}
	now := nowRFC()
	if updating {
		if _, err := s.db.DB().Exec(
			`UPDATE habit_slips SET date = ?, time = ?, amount = ?, duration_min = ?, severity = ?, trigger = ?,
			 mood_before = ?, mood_after = ?, note = ?, updated_at = ? WHERE id = ?`,
			date, clock, amount, in.DurationMin, severity, trigger, in.MoodBefore, in.MoodAfter, note, now, in.ID,
		); err != nil {
			return HabitSlip{}, err
		}
		_ = store.LogActivity(s.db.DB(), "habits", in.HabitID, "slip_updated", "Slip updated for "+date, "user")
	} else {
		res, err := s.db.DB().Exec(
			`INSERT INTO habit_slips(habit_id, date, time, amount, duration_min, severity, trigger,
			 mood_before, mood_after, note, created_at, updated_at)
			 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			in.HabitID, date, clock, amount, in.DurationMin, severity, trigger, in.MoodBefore, in.MoodAfter, note, now, now,
		)
		if err != nil {
			return HabitSlip{}, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return HabitSlip{}, err
		}
		in.ID = id
		_ = store.LogActivity(s.db.DB(), "habits", in.HabitID, "slipped", "Slip logged for "+date, "user")
	}
	sl, err := s.getSlip(in.ID)
	if err != nil {
		return HabitSlip{}, err
	}
	sl.Harm = round2(slipHarm(h, sl))
	return sl, nil
}

// DeleteSlip removes one slip.
func (s *Service) DeleteSlip(id int64) error {
	sl, err := s.getSlip(id)
	if err != nil {
		return err
	}
	if _, err := s.db.DB().Exec(`DELETE FROM habit_slips WHERE id = ?`, id); err != nil {
		return err
	}
	_ = store.LogActivity(s.db.DB(), "habits", sl.HabitID, "slip_removed", "Slip removed for "+sl.Date, "user")
	return nil
}

const urgeSelect = `SELECT id, habit_id, date, time, intensity, trigger, note, created_at FROM habit_urges`

func scanUrge(sc rowScanner) (HabitUrge, error) {
	var u HabitUrge
	err := sc.Scan(&u.ID, &u.HabitID, &u.Date, &u.Time, &u.Intensity, &u.Trigger, &u.Note, &u.CreatedAt)
	return u, err
}

func (s *Service) listUrges(habitID int64) ([]HabitUrge, error) {
	rows, err := s.db.DB().Query(urgeSelect+` WHERE habit_id = ? ORDER BY date DESC, time DESC, id DESC`, habitID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HabitUrge{}
	for rows.Next() {
		u, err := scanUrge(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Service) getUrge(id int64) (HabitUrge, error) {
	u, err := scanUrge(s.db.DB().QueryRow(urgeSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return HabitUrge{}, errors.New("urge entry not found")
	}
	return u, err
}

// SaveUrge logs an urge that was surfed or resisted on an avoid habit.
func (s *Service) SaveUrge(in UrgeInput) (HabitUrge, error) {
	h, err := s.activeHabit(in.HabitID)
	if err != nil {
		return HabitUrge{}, err
	}
	if h.Kind != "avoid" {
		return HabitUrge{}, errors.New("urges can only be logged for avoid habits")
	}
	date, err := normLogDate(in.Date)
	if err != nil {
		return HabitUrge{}, err
	}
	clock, err := normClock(in.Time)
	if err != nil {
		return HabitUrge{}, err
	}
	intensity := in.Intensity
	if intensity == 0 {
		intensity = 3
	}
	if intensity < 1 || intensity > 5 {
		return HabitUrge{}, errors.New("intensity must be between 1 and 5")
	}
	trigger := strings.TrimSpace(in.Trigger)
	if len(trigger) > maxTriggerLen {
		return HabitUrge{}, errors.New("trigger is too long")
	}
	note := strings.TrimSpace(in.Note)
	if len(note) > maxSlipNoteLen {
		return HabitUrge{}, errors.New("note is too long")
	}
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO habit_urges(habit_id, date, time, intensity, trigger, note, created_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?)`,
		in.HabitID, date, clock, intensity, trigger, note, now,
	)
	if err != nil {
		return HabitUrge{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return HabitUrge{}, err
	}
	_ = store.LogActivity(s.db.DB(), "habits", in.HabitID, "urge_resisted", "Urge resisted on "+date, "user")
	return s.getUrge(id)
}

// DeleteUrge removes one resisted-urge entry.
func (s *Service) DeleteUrge(id int64) error {
	u, err := s.getUrge(id)
	if err != nil {
		return err
	}
	if _, err := s.db.DB().Exec(`DELETE FROM habit_urges WHERE id = ?`, id); err != nil {
		return err
	}
	_ = store.LogActivity(s.db.DB(), "habits", u.HabitID, "urge_removed", "Urge entry removed for "+u.Date, "user")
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
func effectiveStart(h Habit, logs []HabitLog, slips []HabitSlip, today string) string {
	start := h.StartDate
	for _, l := range logs {
		if start == "" || l.Date < start {
			start = l.Date
		}
	}
	for _, sl := range slips {
		if start == "" || sl.Date < start {
			start = sl.Date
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

type slipSummary struct {
	Count   int
	Amount  float64
	Minutes float64
	Harm    float64
}

func summarizeSlips(h Habit, slips []HabitSlip) map[string]slipSummary {
	out := map[string]slipSummary{}
	for _, sl := range slips {
		ss := out[sl.Date]
		ss.Count++
		ss.Amount += sl.Amount
		ss.Minutes += sl.DurationMin
		ss.Harm += slipHarm(h, sl)
		out[sl.Date] = ss
	}
	return out
}

func computeStats(h Habit, logs []HabitLog, slips []HabitSlip, urges []HabitUrge, today string) HabitStats {
	idx := indexLogs(h, logs)
	slipIdx := summarizeSlips(h, slips)
	slipped := func(d string) bool { return idx.slipped[d] || slipIdx[d].Count > 0 }
	var stats HabitStats
	stats.TotalLogs = len(logs)

	for _, ss := range slipIdx {
		stats.TotalSlips += ss.Count
		stats.TotalSlipAmount += ss.Amount
		stats.TotalSlipMinutes += ss.Minutes
		stats.TotalHarm += ss.Harm
	}
	if ss, ok := slipIdx[today]; ok {
		stats.SlipsToday = ss.Count
		stats.SlipMinutesToday = ss.Minutes
		stats.HarmToday = ss.Harm
	}
	stats.TotalSlipAmount = round2(stats.TotalSlipAmount)
	stats.TotalSlipMinutes = round1(stats.TotalSlipMinutes)
	stats.TotalHarm = round2(stats.TotalHarm)
	stats.SlipMinutesToday = round1(stats.SlipMinutesToday)
	stats.HarmToday = round2(stats.HarmToday)
	if len(slips) > 0 {
		last := slips[0]
		for _, sl := range slips[1:] {
			if sl.Date > last.Date || (sl.Date == last.Date && sl.Time > last.Time) {
				last = sl
			}
		}
		stats.LastSlipDate = last.Date
		stats.LastSlipTime = last.Time
	}
	stats.UrgesTotal = len(urges)
	for _, u := range urges {
		if u.Date == today {
			stats.UrgesToday++
		}
	}

	todayLog, logged := idx.byDate[today]
	stats.TodayLogged = logged
	if logged {
		stats.TodayValue = todayLog.Value
	}

	ws := weekStart(today)
	we := addDays(ws, 6)
	weekCount := 0
	if h.Kind == "avoid" {
		// Days explicitly checked in as clean this week.
		for d, l := range idx.byDate {
			if d >= ws && d <= we && l.Value >= 1 && !slipped(d) {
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
		stats.TodaySlipped = slipped(today)
		stats.TodayDone = logged && todayLog.Value >= 1 && !stats.TodaySlipped
	case h.TargetType == "weekly":
		stats.TodayDone = stats.WeekDone
	default:
		stats.TodayDone = logged && todayLog.Value >= dayTarget(h)
	}

	start := effectiveStart(h, logs, slips, today)
	if start == "" {
		return stats
	}

	if h.Kind == "avoid" {
		for d := start; d <= today; d = addDays(d, 1) {
			if slipped(d) {
				stats.SlipDays++
			} else {
				stats.CleanDays++
			}
		}
	}

	switch {
	case h.Kind == "avoid":
		cur, best := 0, 0
		for d := start; d <= today; d = addDays(d, 1) {
			if slipped(d) {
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
			if !slipped(d) {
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

func pctOf(part, total float64) int {
	if total <= 0 {
		return 0
	}
	return int(math.Round(part * 100 / total))
}

func timeBucketKey(clock string) string {
	if clock == "" {
		return "unknown"
	}
	t, err := time.Parse("15:04", clock)
	if err != nil {
		return "unknown"
	}
	switch h := t.Hour(); {
	case h >= 5 && h < 12:
		return "morning"
	case h >= 12 && h < 17:
		return "afternoon"
	case h >= 17 && h < 22:
		return "evening"
	default:
		return "night"
	}
}

// buildAnalysis computes the quit and harm dashboard for an avoid habit.
func buildAnalysis(h Habit, logs []HabitLog, slips []HabitSlip, stats HabitStats, today string) *HarmAnalysis {
	if h.Kind != "avoid" {
		return nil
	}
	a := &HarmAnalysis{}
	start := effectiveStart(h, logs, slips, today)
	ws := weekStart(today)
	we := addDays(ws, 6)
	from30 := addDays(today, -29)
	prevFrom := addDays(today, -59)
	prevTo := addDays(today, -30)

	daily := make([]DailyHarm, 30)
	dailyIdx := map[string]int{}
	for i := range daily {
		d := addDays(today, -(29 - i))
		daily[i] = DailyHarm{Date: d}
		dailyIdx[d] = i
	}
	buckets := []HarmBucket{
		{Key: "morning", Label: "Morning · 5am–12pm"},
		{Key: "afternoon", Label: "Afternoon · 12–5pm"},
		{Key: "evening", Label: "Evening · 5–10pm"},
		{Key: "night", Label: "Night · 10pm–5am"},
	}
	unknown := HarmBucket{Key: "unknown", Label: "No time noted"}
	bucketIdx := map[string]int{}
	for i := range buckets {
		bucketIdx[buckets[i].Key] = i
	}

	type triggerAgg struct {
		label   string
		slips   int
		minutes float64
		harm    float64
	}
	triggers := map[string]*triggerAgg{}
	dayAgg := map[string]*DailyHarm{}
	sevSum, sevCount := 0, 0

	for _, sl := range slips {
		harm := slipHarm(h, sl)
		a.TotalSlips++
		a.TotalMinutes += sl.DurationMin
		a.TotalHarm += harm
		if sl.Date == today {
			a.SlipsToday++
			a.MinutesToday += sl.DurationMin
			a.HarmToday += harm
		}
		if sl.Date >= ws && sl.Date <= we {
			a.SlipsThisWeek++
			a.MinutesThisWeek += sl.DurationMin
			a.HarmThisWeek += harm
		}
		if sl.Date >= from30 && sl.Date <= today {
			a.Slips30++
			a.Minutes30 += sl.DurationMin
			a.Harm30 += harm
		}
		if sl.Date >= prevFrom && sl.Date <= prevTo {
			a.SlipsPrev30++
			a.MinutesPrev30 += sl.DurationMin
			a.HarmPrev30 += harm
		}
		if sl.Severity > 0 {
			sevSum += sl.Severity
			sevCount++
		}
		if i, ok := dailyIdx[sl.Date]; ok {
			daily[i].Slips++
			daily[i].Minutes += sl.DurationMin
			daily[i].Harm += harm
		}
		day := dayAgg[sl.Date]
		if day == nil {
			day = &DailyHarm{Date: sl.Date}
			dayAgg[sl.Date] = day
		}
		day.Slips++
		day.Minutes += sl.DurationMin
		day.Harm += harm

		if key := timeBucketKey(sl.Time); key == "unknown" {
			unknown.Slips++
			unknown.Minutes += sl.DurationMin
			unknown.Harm += harm
		} else if i, ok := bucketIdx[key]; ok {
			buckets[i].Slips++
			buckets[i].Minutes += sl.DurationMin
			buckets[i].Harm += harm
		}

		label := strings.TrimSpace(sl.Trigger)
		key := strings.ToLower(label)
		if key == "" {
			key = "not noted"
			label = "Not noted"
		}
		tg := triggers[key]
		if tg == nil {
			tg = &triggerAgg{label: label}
			triggers[key] = tg
		}
		tg.slips++
		tg.minutes += sl.DurationMin
		tg.harm += harm
	}

	a.TotalHarm = round2(a.TotalHarm)
	a.HarmToday = round2(a.HarmToday)
	a.HarmThisWeek = round2(a.HarmThisWeek)
	a.Harm30 = round2(a.Harm30)
	a.HarmPrev30 = round2(a.HarmPrev30)
	a.TotalMinutes = round1(a.TotalMinutes)
	a.MinutesToday = round1(a.MinutesToday)
	a.MinutesThisWeek = round1(a.MinutesThisWeek)
	a.Minutes30 = round1(a.Minutes30)
	a.MinutesPrev30 = round1(a.MinutesPrev30)

	for i := range daily {
		daily[i].Minutes = round1(daily[i].Minutes)
		daily[i].Harm = round2(daily[i].Harm)
	}
	a.Daily = daily

	for i := range buckets {
		buckets[i].Minutes = round1(buckets[i].Minutes)
		buckets[i].Harm = round2(buckets[i].Harm)
		buckets[i].Share = roundPct(buckets[i].Slips, a.TotalSlips)
	}
	if unknown.Slips > 0 {
		unknown.Minutes = round1(unknown.Minutes)
		unknown.Harm = round2(unknown.Harm)
		unknown.Share = roundPct(unknown.Slips, a.TotalSlips)
		buckets = append(buckets, unknown)
	}
	a.TimeBuckets = buckets

	trigList := make([]TriggerStat, 0, len(triggers))
	for _, tg := range triggers {
		trigList = append(trigList, TriggerStat{
			Trigger: tg.label,
			Slips:   tg.slips,
			Minutes: round1(tg.minutes),
			Harm:    round2(tg.harm),
			Share:   pctOf(tg.harm, a.TotalHarm),
		})
	}
	sort.Slice(trigList, func(i, j int) bool {
		if trigList[i].Harm != trigList[j].Harm {
			return trigList[i].Harm > trigList[j].Harm
		}
		if trigList[i].Slips != trigList[j].Slips {
			return trigList[i].Slips > trigList[j].Slips
		}
		return trigList[i].Trigger < trigList[j].Trigger
	})
	a.TopTriggers = trigList

	worstHarm, worstSlips, worstDate := 0.0, 0, ""
	for _, day := range dayAgg {
		if day.Harm > worstHarm ||
			(day.Harm == worstHarm && day.Slips > worstSlips) ||
			(day.Harm == worstHarm && day.Slips == worstSlips && day.Date > worstDate) {
			worstHarm, worstSlips, worstDate = day.Harm, day.Slips, day.Date
		}
	}
	if worstDate != "" {
		a.WorstDay = worstDate
		a.WorstDayHarm = round2(worstHarm)
		a.WorstDaySlips = worstSlips
	}

	a.CleanDays = stats.CleanDays
	a.SlipDays = stats.SlipDays
	if start != "" {
		st, err1 := time.Parse(dateLayout, start)
		en, err2 := time.Parse(dateLayout, today)
		if err1 == nil && err2 == nil {
			a.ElapsedDays = int(en.Sub(st).Hours()/24) + 1
		}
	}
	if a.ElapsedDays > 0 {
		a.CleanRate = roundPct(a.CleanDays, a.ElapsedDays)
		a.AvgSlipsPerWeek = round1(float64(a.TotalSlips) / (float64(a.ElapsedDays) / 7))
	}
	if a.TotalSlips > 0 {
		a.AvgSlipMinutes = round1(a.TotalMinutes / float64(a.TotalSlips))
	}
	if sevCount > 0 {
		a.AvgSeverity = round1(float64(sevSum) / float64(sevCount))
	}

	defs := []struct {
		days  int
		label string
	}{
		{1, "1 day"}, {3, "3 days"}, {7, "1 week"}, {14, "2 weeks"}, {30, "1 month"},
		{60, "2 months"}, {90, "3 months"}, {180, "6 months"}, {365, "1 year"},
	}
	for _, d := range defs {
		reached := stats.BestStreak >= d.days
		prog := 0
		if reached {
			prog = 100
		} else if stats.CurrentStreak > 0 {
			prog = roundPct(stats.CurrentStreak, d.days)
			if prog > 99 {
				prog = 99
			}
		}
		a.Milestones = append(a.Milestones, QuitMilestone{Days: d.days, Label: d.label, Reached: reached, Progress: prog})
	}
	return a
}

func weekDots(h Habit, logs []HabitLog, slips []HabitSlip, today string) []bool {
	dots := make([]bool, 7)
	idx := indexLogs(h, logs)
	slipDates := map[string]bool{}
	for _, sl := range slips {
		slipDates[sl.Date] = true
	}
	ws := weekStart(today)
	for i := 0; i < 7; i++ {
		d := addDays(ws, i)
		if h.Kind == "avoid" {
			if l, ok := idx.byDate[d]; ok && l.Value >= 1 && !slipDates[d] {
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
		slips, err := s.listSlips(h.ID)
		if err != nil {
			return TodayBoard{}, err
		}
		urges, err := s.listUrges(h.ID)
		if err != nil {
			return TodayBoard{}, err
		}
		stats := computeStats(h, logs, slips, urges, today)
		entry := TodayEntry{
			Habit:    h,
			Logged:   stats.TodayLogged,
			Done:     stats.TodayDone,
			WeekDots: weekDots(h, logs, slips, today),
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
	slips, err := s.listSlips(id)
	if err != nil {
		return HabitDetail{}, err
	}
	urges, err := s.listUrges(id)
	if err != nil {
		return HabitDetail{}, err
	}
	stats := computeStats(h, logs, slips, urges, today)
	analysis := buildAnalysis(h, logs, slips, stats, today)
	applySlipHarm(h, slips)
	acts, err := s.db.ListActivity("habits", id, 20)
	if err != nil {
		return HabitDetail{}, err
	}
	if acts == nil {
		acts = []store.Activity{}
	}
	return HabitDetail{
		Habit:      h,
		Stats:      stats,
		Logs:       logs,
		Slips:      slips,
		Urges:      urges,
		Analysis:   analysis,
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
		slips, err := s.listSlips(h.ID)
		if err != nil {
			continue
		}
		urges, err := s.listUrges(h.ID)
		if err != nil {
			continue
		}
		stats := computeStats(h, logs, slips, urges, today)
		// Skip the reminder when the habit is already done or has a check-in today.
		if stats.TodayDone || stats.TodayLogged || stats.WeekDone {
			continue
		}
		if hook := s.reminder; hook != nil {
			hook(h)
		}
	}
}
