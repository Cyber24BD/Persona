package focus

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"persona/internal/store"
)

const (
	dateLayout        = "2006-01-02"
	maxLabelLen       = 200
	defaultLabel      = "Focus session"
	maxDescriptionLen = 1000
	defaultListLimit  = 50
	maxListLimit      = 200
	defaultTick       = 15 * time.Second
	staleBreakWindow  = 12 * time.Hour
)

const sessionSelect = `SELECT id, label, task_id, project_id, planner_block_id, habit_id, planned_min, break_min,
	focus_seconds, state, started_at, ended_at, paused_at, time_entry_id, time_log_error,
	habit_logged, habit_log_error, break_due_at, break_fired_at, created_at, updated_at FROM focus_sessions`

// Service owns focus sessions, timer state, break reminders, settings and the
// optional cross-module effects (time logging, habit check-ins, planner block
// completion).
type Service struct {
	db             *store.Store
	mu             sync.Mutex // serializes timer operations and the background tick
	now            func() time.Time
	cancel         context.CancelFunc
	done           chan struct{}
	tickerInterval time.Duration

	tasks       TaskDirectory
	planner     PlannerDirectory
	timeLogger  TimeLogger
	habitLogger HabitLogger

	hookMu   sync.RWMutex
	reminder func(FocusEvent)
}

// NewService builds the focus service.
func NewService(st *store.Store) *Service {
	return &Service{db: st, tickerInterval: defaultTick}
}

// SetTaskDirectory wires the todos module for linked task metadata.
func (s *Service) SetTaskDirectory(d TaskDirectory) { s.tasks = d }

// SetPlannerDirectory wires the planner module for linked block metadata and
// completion.
func (s *Service) SetPlannerDirectory(d PlannerDirectory) { s.planner = d }

// SetTimeLogger wires Business time-entry logging.
func (s *Service) SetTimeLogger(l TimeLogger) { s.timeLogger = l }

// SetHabitLogger wires optional habit check-in logging.
func (s *Service) SetHabitLogger(l HabitLogger) { s.habitLogger = l }

// SetReminderHook sets the callback invoked for session completion and break
// reminders (from manual completion and from the background ticker).
func (s *Service) SetReminderHook(fn func(FocusEvent)) {
	s.hookMu.Lock()
	s.reminder = fn
	s.hookMu.Unlock()
}

// SetHook is an alias for SetReminderHook.
func (s *Service) SetHook(fn func(FocusEvent)) { s.SetReminderHook(fn) }

func (s *Service) emitEvents(events []FocusEvent) {
	if len(events) == 0 {
		return
	}
	s.hookMu.RLock()
	fn := s.reminder
	s.hookMu.RUnlock()
	if fn == nil {
		return
	}
	for _, ev := range events {
		fn(ev)
	}
}

// --- Time helpers ---

func (s *Service) nowTime() time.Time {
	if s.now != nil {
		return s.now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) todayLocal() string {
	return s.nowTime().In(time.Local).Format(dateLayout)
}

func nowRFCFormatted(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func addDays(date string, n int) string {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, n).Format(dateLayout)
}

func parseDateArg(raw, field string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if _, err := time.Parse(dateLayout, raw); err != nil {
		return "", fmt.Errorf("%s must use YYYY-MM-DD", field)
	}
	return raw, nil
}

// localDayBounds returns the UTC start and exclusive end of a local date.
func localDayBounds(date string) (time.Time, time.Time, error) {
	t, err := time.ParseInLocation(dateLayout, date, time.Local)
	if err != nil {
		return time.Time{}, time.Time{}, errors.New("date must use YYYY-MM-DD")
	}
	return t.UTC(), t.AddDate(0, 0, 1).UTC(), nil
}

func localDateOfRFC(raw string, fallback time.Time) time.Time {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return fallback.In(time.Local)
	}
	return t.In(time.Local)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// minutesForLog rounds up to whole minutes with a minimum of one for any
// positive duration.
func minutesForLog(seconds int) int {
	if seconds <= 0 {
		return 0
	}
	m := (seconds + 59) / 60
	if m < 1 {
		m = 1
	}
	return m
}

// elapsedSeconds returns the accumulated focus seconds including the current
// running segment, capped at the planned duration so a session left open or
// the app closed for a long time never over-logs focus time.
func elapsedSeconds(sess FocusSession, now time.Time) int {
	planned := sess.PlannedMin * 60
	if planned <= 0 {
		planned = DefaultPlannedMin * 60
	}
	elapsed := sess.FocusSeconds
	if elapsed < 0 {
		elapsed = 0
	}
	if sess.State == StateRunning {
		if started, err := time.Parse(time.RFC3339, sess.StartedAt); err == nil && now.After(started) {
			elapsed += int(now.Sub(started) / time.Second)
		}
	}
	if elapsed > planned {
		elapsed = planned
	}
	return elapsed
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// --- Scanning ---

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSession(sc rowScanner) (FocusSession, error) {
	var s FocusSession
	var habitLogged int
	err := sc.Scan(&s.ID, &s.Label, &s.TaskID, &s.ProjectID, &s.PlannerBlockID, &s.HabitID,
		&s.PlannedMin, &s.BreakMin, &s.FocusSeconds, &s.State, &s.StartedAt, &s.EndedAt,
		&s.PausedAt, &s.TimeEntryID, &s.TimeLogError, &habitLogged, &s.HabitLogError,
		&s.BreakDueAt, &s.BreakFiredAt, &s.CreatedAt, &s.UpdatedAt)
	s.HabitLogged = habitLogged != 0
	return s, err
}

func (s *Service) getSession(id int64) (FocusSession, error) {
	if id <= 0 {
		return FocusSession{}, errors.New("focus session not found")
	}
	sess, err := scanSession(s.db.DB().QueryRow(sessionSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return FocusSession{}, errors.New("focus session not found")
	}
	if err != nil {
		return FocusSession{}, err
	}
	return sess, nil
}

// GetSession returns one focus session by id.
func (s *Service) GetSession(id int64) (FocusSession, error) { return s.getSession(id) }

// GetActiveSession returns the running or paused session, or nil when none is
// active.
func (s *Service) GetActiveSession() (*FocusSession, error) {
	sess, err := scanSession(s.db.DB().QueryRow(
		sessionSelect+` WHERE state IN (?, ?) ORDER BY id DESC LIMIT 1`, StateRunning, StatePaused,
	))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sess, nil
}

// --- Settings ---

// GetSettings returns the saved default session lengths (25/5 initially).
func (s *Service) GetSettings() (FocusSettings, error) {
	out := FocusSettings{PlannedMin: DefaultPlannedMin, BreakMin: DefaultBreakMin}
	if raw, ok, err := s.db.GetSetting(SettingPlannedMin); err == nil && ok {
		if n, convErr := strconv.Atoi(strings.TrimSpace(raw)); convErr == nil && n >= MinPlannedMin && n <= MaxPlannedMin {
			out.PlannedMin = n
		}
	}
	if raw, ok, err := s.db.GetSetting(SettingBreakMin); err == nil && ok {
		if n, convErr := strconv.Atoi(strings.TrimSpace(raw)); convErr == nil && n >= MinBreakMin && n <= MaxBreakMin {
			out.BreakMin = n
		}
	}
	if out.PlannedMin == 0 {
		out.PlannedMin = DefaultPlannedMin
	}
	return out, nil
}

// SaveSettings validates and stores the default planned and break minutes.
func (s *Service) SaveSettings(in FocusSettings) (FocusSettings, error) {
	if in.PlannedMin == 0 {
		in.PlannedMin = DefaultPlannedMin
	}
	if in.PlannedMin < MinPlannedMin || in.PlannedMin > MaxPlannedMin {
		return FocusSettings{}, fmt.Errorf("planned minutes must be between %d and %d", MinPlannedMin, MaxPlannedMin)
	}
	if in.BreakMin < 0 {
		in.BreakMin = 0
	}
	if in.BreakMin > MaxBreakMin {
		return FocusSettings{}, fmt.Errorf("break minutes must be between %d and %d", MinBreakMin, MaxBreakMin)
	}
	if err := s.db.SetSetting(SettingPlannedMin, strconv.Itoa(in.PlannedMin)); err != nil {
		return FocusSettings{}, err
	}
	if err := s.db.SetSetting(SettingBreakMin, strconv.Itoa(in.BreakMin)); err != nil {
		return FocusSettings{}, err
	}
	return in, nil
}

// --- Start / validation ---

func (s *Service) normalizeInput(in SessionInput) (SessionInput, error) {
	in.Label = strings.TrimSpace(in.Label)
	if utf8.RuneCountInString(in.Label) > maxLabelLen {
		return in, fmt.Errorf("label must be %d characters or fewer", maxLabelLen)
	}
	if in.TaskID < 0 {
		in.TaskID = 0
	}
	if in.ProjectID < 0 {
		in.ProjectID = 0
	}
	if in.PlannerBlockID < 0 {
		in.PlannerBlockID = 0
	}
	if in.HabitID < 0 {
		in.HabitID = 0
	}
	settings, err := s.GetSettings()
	if err != nil {
		return in, err
	}
	if in.PlannedMin == 0 {
		in.PlannedMin = settings.PlannedMin
	}
	if in.PlannedMin < MinPlannedMin || in.PlannedMin > MaxPlannedMin {
		return in, fmt.Errorf("planned minutes must be between %d and %d", MinPlannedMin, MaxPlannedMin)
	}
	if in.BreakMin < 0 {
		// Explicit "no break" sentinel from the UI.
		in.BreakMin = 0
	} else if in.BreakMin == 0 {
		if settings.BreakMin > 0 {
			in.BreakMin = settings.BreakMin
		}
	}
	if in.BreakMin > MaxBreakMin {
		return in, fmt.Errorf("break minutes must be between %d and %d", MinBreakMin, MaxBreakMin)
	}
	return in, nil
}

// StartSession starts a new focus session. Only one session can be running or
// paused at a time.
func (s *Service) StartSession(in SessionInput) (FocusSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	in, err := s.normalizeInput(in)
	if err != nil {
		return FocusSession{}, err
	}

	var active int
	if err := s.db.DB().QueryRow(
		`SELECT COUNT(*) FROM focus_sessions WHERE state IN (?, ?)`, StateRunning, StatePaused,
	).Scan(&active); err != nil {
		return FocusSession{}, err
	}
	if active > 0 {
		return FocusSession{}, errors.New("another focus session is already running; finish or cancel it first")
	}

	// Optional enrichment from a linked planner block.
	if in.PlannerBlockID > 0 && s.planner != nil {
		block, err := s.planner.BlockInfo(in.PlannerBlockID)
		if err != nil {
			return FocusSession{}, errors.New("linked planner block not found")
		}
		if in.Label == "" {
			in.Label = strings.TrimSpace(block.Title)
		}
		if in.TaskID == 0 && block.TaskID > 0 {
			in.TaskID = block.TaskID
		}
	}

	// Optional enrichment from a linked task.
	if in.TaskID > 0 && s.tasks != nil {
		brief, err := s.tasks.TaskBrief(in.TaskID)
		if err != nil {
			return FocusSession{}, errors.New("linked task not found")
		}
		if in.Label == "" {
			in.Label = strings.TrimSpace(brief.Title)
		}
		if in.ProjectID == 0 && brief.ProjectID > 0 {
			in.ProjectID = brief.ProjectID
		}
	}

	if in.Label == "" {
		in.Label = defaultLabel
	}
	if utf8.RuneCountInString(in.Label) > maxLabelLen {
		in.Label = string([]rune(in.Label)[:maxLabelLen])
	}

	nowStr := nowRFCFormatted(s.nowTime())
	res, err := s.db.DB().Exec(
		`INSERT INTO focus_sessions(label, task_id, project_id, planner_block_id, habit_id, planned_min, break_min,
		 focus_seconds, state, started_at, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?)`,
		in.Label, in.TaskID, in.ProjectID, in.PlannerBlockID, in.HabitID, in.PlannedMin, in.BreakMin,
		StateRunning, nowStr, nowStr, nowStr,
	)
	if err != nil {
		return FocusSession{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return FocusSession{}, err
	}
	return s.getSession(id)
}

// --- Pause / resume ---

// PauseSession pauses a running session, accumulating elapsed seconds.
func (s *Service) PauseSession(id int64) (FocusSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cur, err := s.getSession(id)
	if err != nil {
		return FocusSession{}, err
	}
	if cur.State != StateRunning {
		return FocusSession{}, errors.New("only a running focus session can be paused")
	}
	now := s.nowTime()
	elapsed := elapsedSeconds(cur, now)
	nowStr := nowRFCFormatted(now)
	res, err := s.db.DB().Exec(
		`UPDATE focus_sessions SET state = ?, focus_seconds = ?, paused_at = ?, updated_at = ? WHERE id = ? AND state = ?`,
		StatePaused, elapsed, nowStr, nowStr, id, StateRunning,
	)
	if err != nil {
		return FocusSession{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return FocusSession{}, errors.New("focus session is not running")
	}
	return s.getSession(id)
}

// ResumeSession resumes a paused session with a fresh running segment.
func (s *Service) ResumeSession(id int64) (FocusSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cur, err := s.getSession(id)
	if err != nil {
		return FocusSession{}, err
	}
	if cur.State != StatePaused {
		return FocusSession{}, errors.New("only a paused focus session can be resumed")
	}
	nowStr := nowRFCFormatted(s.nowTime())
	res, err := s.db.DB().Exec(
		`UPDATE focus_sessions SET state = ?, started_at = ?, paused_at = '', updated_at = ? WHERE id = ? AND state = ?`,
		StateRunning, nowStr, nowStr, id, StatePaused,
	)
	if err != nil {
		return FocusSession{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return FocusSession{}, errors.New("focus session is not paused")
	}
	return s.getSession(id)
}

// --- Complete / cancel ---

func stateError(state string) error {
	switch state {
	case StateCompleted:
		return errors.New("focus session is already completed")
	case StateCancelled:
		return errors.New("focus session was cancelled")
	default:
		return errors.New("focus session is not active")
	}
}

func (s *Service) timeInputFor(cur FocusSession, elapsed int) FocusTimeInput {
	start := localDateOfRFC(cur.CreatedAt, s.nowTime())
	desc := strings.TrimSpace(cur.Label)
	if desc == "" {
		desc = defaultLabel
	}
	if utf8.RuneCountInString(desc) > maxDescriptionLen {
		desc = string([]rune(desc)[:maxDescriptionLen])
	}
	return FocusTimeInput{
		Date:            start.Format(dateLayout),
		StartTime:       start.Format("15:04"),
		DurationMinutes: minutesForLog(elapsed),
		Description:     desc,
		ProjectID:       cur.ProjectID,
		TaskID:          cur.TaskID,
	}
}

// completeSessionLocked marks a running/paused session completed, logs time
// and optional habit check-in, and builds the reminder events. The caller must
// hold s.mu and emit the returned events after releasing it.
func (s *Service) completeSessionLocked(cur FocusSession, now time.Time) (FocusSession, []FocusEvent, error) {
	if cur.State != StateRunning && cur.State != StatePaused {
		return FocusSession{}, nil, stateError(cur.State)
	}
	now = now.UTC()
	elapsed := elapsedSeconds(cur, now)
	ended := nowRFCFormatted(now)
	breakDueAt := ""
	if cur.BreakMin > 0 {
		breakDueAt = nowRFCFormatted(now.Add(time.Duration(cur.BreakMin) * time.Minute))
	}
	res, err := s.db.DB().Exec(
		`UPDATE focus_sessions SET state = ?, focus_seconds = ?, ended_at = ?, paused_at = '',
		 break_due_at = ?, updated_at = ? WHERE id = ? AND state IN (?, ?)`,
		StateCompleted, elapsed, ended, breakDueAt, ended, cur.ID, StateRunning, StatePaused,
	)
	if err != nil {
		return FocusSession{}, nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return FocusSession{}, nil, errors.New("focus session is not active")
	}
	cur.State = StateCompleted
	cur.FocusSeconds = elapsed
	cur.EndedAt = ended
	cur.PausedAt = ""
	cur.BreakDueAt = breakDueAt
	cur.UpdatedAt = ended

	// Time logging only for sessions of at least one minute, once.
	if elapsed >= 60 && cur.TimeEntryID == 0 && s.timeLogger != nil {
		in := s.timeInputFor(cur, elapsed)
		id, logErr := s.timeLogger.LogFocusTime(in)
		if logErr != nil {
			cur.TimeLogError = logErr.Error()
		} else {
			cur.TimeEntryID = id
			cur.TimeLogError = ""
		}
	}

	// Optional habit check-in, once.
	if cur.HabitID > 0 && !cur.HabitLogged && elapsed > 0 && s.habitLogger != nil {
		date := now.In(time.Local).Format(dateLayout)
		minutes := minutesForLog(elapsed)
		if minutes < 1 {
			minutes = 1
		}
		logged, habitErr := s.habitLogger.LogFocusHabit(cur.HabitID, date, minutes, cur.Label)
		if habitErr != nil {
			cur.HabitLogError = habitErr.Error()
		} else if logged {
			cur.HabitLogged = true
			cur.HabitLogError = ""
		}
	}

	if cur.TimeEntryID != 0 || cur.TimeLogError != "" || cur.HabitLogged || cur.HabitLogError != "" {
		if _, err := s.db.DB().Exec(
			`UPDATE focus_sessions SET time_entry_id = ?, time_log_error = ?, habit_logged = ?, habit_log_error = ?, updated_at = ? WHERE id = ?`,
			cur.TimeEntryID, cur.TimeLogError, boolInt(cur.HabitLogged), cur.HabitLogError, ended, cur.ID,
		); err != nil {
			return FocusSession{}, nil, err
		}
	}

	// Best-effort: completing the linked planner block too.
	if cur.PlannerBlockID > 0 && s.planner != nil {
		_ = s.planner.CompleteBlock(cur.PlannerBlockID)
	}

	label := strings.TrimSpace(cur.Label)
	if label == "" {
		label = defaultLabel
	}
	msg := fmt.Sprintf("%s — %d min focused.", label, minutesForLog(elapsed))
	if elapsed < 60 {
		msg = label + " — session complete."
	}
	localNow := now.In(time.Local)
	events := []FocusEvent{{
		Module:    ModuleName,
		Type:      EventSessionComplete,
		SessionID: cur.ID,
		Title:     "Focus session complete",
		Message:   msg,
		DueDate:   localNow.Format(dateLayout),
		DueTime:   localNow.Format("15:04"),
	}}
	if cur.BreakMin > 0 && breakDueAt != "" {
		if due, parseErr := time.Parse(time.RFC3339, breakDueAt); parseErr == nil {
			localDue := due.In(time.Local)
			events = append(events, FocusEvent{
				Module:    ModuleName,
				Type:      EventBreakStart,
				SessionID: cur.ID,
				Title:     "Break time",
				Message:   fmt.Sprintf("Take a %d-minute break until %s.", cur.BreakMin, localDue.Format("15:04")),
				DueDate:   localNow.Format(dateLayout),
				DueTime:   localNow.Format("15:04"),
			})
		}
	}
	return cur, events, nil
}

// CompleteSession finishes a running or paused session, auto-logs a Business
// time entry and optional habit check-in, and prepares break reminders. Time
// or habit logging failures are recorded on the session and never prevent it
// from completing.
func (s *Service) CompleteSession(id int64) (FocusSession, error) {
	s.mu.Lock()
	cur, err := s.getSession(id)
	if err != nil {
		s.mu.Unlock()
		return FocusSession{}, err
	}
	done, events, err := s.completeSessionLocked(cur, s.nowTime())
	s.mu.Unlock()
	if err != nil {
		return FocusSession{}, err
	}
	s.emitEvents(events)
	return done, nil
}

// CancelSession cancels a running or paused session without logging time or a
// habit check-in.
func (s *Service) CancelSession(id int64) (FocusSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cur, err := s.getSession(id)
	if err != nil {
		return FocusSession{}, err
	}
	if cur.State != StateRunning && cur.State != StatePaused {
		return FocusSession{}, stateError(cur.State)
	}
	now := s.nowTime()
	elapsed := elapsedSeconds(cur, now)
	nowStr := nowRFCFormatted(now)
	res, err := s.db.DB().Exec(
		`UPDATE focus_sessions SET state = ?, focus_seconds = ?, ended_at = ?, paused_at = '', updated_at = ?
		 WHERE id = ? AND state IN (?, ?)`,
		StateCancelled, elapsed, nowStr, nowStr, id, StateRunning, StatePaused,
	)
	if err != nil {
		return FocusSession{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return FocusSession{}, errors.New("focus session is not active")
	}
	return s.getSession(id)
}

// --- List / summary / stats ---

// ListSessions returns focus sessions newest first, filtered by local start
// date, soft links and state.
func (s *Service) ListSessions(filter SessionFilter) ([]FocusSession, error) {
	where := []string{"1=1"}
	args := []any{}

	from, err := parseDateArg(filter.From, "from date")
	if err != nil {
		return nil, err
	}
	to, err := parseDateArg(filter.To, "to date")
	if err != nil {
		return nil, err
	}
	if from != "" && to != "" && from > to {
		return nil, errors.New("the from date must be before the to date")
	}
	if from != "" {
		start, _, err := localDayBounds(from)
		if err != nil {
			return nil, err
		}
		where = append(where, "created_at >= ?")
		args = append(args, nowRFCFormatted(start))
	}
	if to != "" {
		_, end, err := localDayBounds(to)
		if err != nil {
			return nil, err
		}
		where = append(where, "created_at < ?")
		args = append(args, nowRFCFormatted(end))
	}
	if filter.TaskID > 0 {
		where = append(where, "task_id = ?")
		args = append(args, filter.TaskID)
	}
	if filter.ProjectID > 0 {
		where = append(where, "project_id = ?")
		args = append(args, filter.ProjectID)
	}
	state := strings.ToLower(strings.TrimSpace(filter.State))
	if state != "" {
		switch state {
		case StateRunning, StatePaused, StateCompleted, StateCancelled:
			where = append(where, "state = ?")
			args = append(args, state)
		default:
			return nil, errors.New("state must be running, paused, completed or cancelled")
		}
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}

	rows, err := s.db.DB().Query(
		sessionSelect+" WHERE "+strings.Join(where, " AND ")+` ORDER BY created_at DESC, id DESC LIMIT ?`,
		append(args, limit)...,
	)
	if err != nil {
		return nil, err
	}
	out := []FocusSession{}
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, sess)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return out, nil
}

func (s *Service) completedStreakDays() (int, error) {
	// Walk the (state, created_at) index newest-first and stop at the first gap.
	// On large histories this reads only the current streak instead of every
	// completed session.
	rows, err := s.db.DB().Query(
		`SELECT created_at FROM focus_sessions WHERE state = ? ORDER BY created_at DESC`, StateCompleted,
	)
	if err != nil {
		return 0, err
	}
	today := s.todayLocal()
	yesterday := addDays(today, -1)
	seen := map[string]bool{}
	expected := ""
	started := false
	streak := 0
	for rows.Next() {
		var created string
		if err := rows.Scan(&created); err != nil {
			_ = rows.Close()
			return 0, err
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
			streak = 1
			expected = addDays(day, -1)
			continue
		}
		if day != expected {
			break
		}
		streak++
		expected = addDays(day, -1)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()
	return streak, nil
}

// Stats aggregates sessions whose local start date falls between from and to.
// Empty from/to default to the last 30 days ending today.
func (s *Service) Stats(from, to string) (FocusStats, error) {
	from, err := parseDateArg(from, "from date")
	if err != nil {
		return FocusStats{}, err
	}
	to, err = parseDateArg(to, "to date")
	if err != nil {
		return FocusStats{}, err
	}
	if to == "" {
		to = s.todayLocal()
	}
	if from == "" {
		from = addDays(to, -29)
	}
	if from > to {
		return FocusStats{}, errors.New("the from date must be before the to date")
	}
	start, _, err := localDayBounds(from)
	if err != nil {
		return FocusStats{}, err
	}
	_, end, err := localDayBounds(to)
	if err != nil {
		return FocusStats{}, err
	}

	out := FocusStats{From: from, To: to}
	rows, err := s.db.DB().Query(
		`SELECT created_at, state, focus_seconds FROM focus_sessions WHERE created_at >= ? AND created_at < ?`,
		nowRFCFormatted(start), nowRFCFormatted(end),
	)
	if err != nil {
		return FocusStats{}, err
	}
	bestSeconds := 0
	for rows.Next() {
		var created, state string
		var seconds int
		if err := rows.Scan(&created, &state, &seconds); err != nil {
			_ = rows.Close()
			return FocusStats{}, err
		}
		out.TotalSessions++
		switch state {
		case StateCompleted:
			out.CompletedSessions++
			if seconds < 0 {
				seconds = 0
			}
			out.FocusSeconds += seconds
			if seconds > bestSeconds {
				bestSeconds = seconds
			}
		case StateCancelled:
			out.CancelledSessions++
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return FocusStats{}, err
	}
	_ = rows.Close()

	out.FocusMinutes = minutesForLog(out.FocusSeconds)
	if out.CompletedSessions > 0 {
		out.AvgMinutes = round1(float64(out.FocusMinutes) / float64(out.CompletedSessions))
	}
	if finished := out.CompletedSessions + out.CancelledSessions; finished > 0 {
		out.CompletionRate = int(math.Round(float64(out.CompletedSessions) * 100 / float64(finished)))
	}
	out.BestSessionMinutes = minutesForLog(bestSeconds)
	streak, err := s.completedStreakDays()
	if err != nil {
		return FocusStats{}, err
	}
	out.CurrentStreakDays = streak
	return out, nil
}

// TodaySummary returns the focus summary for one local date (empty means
// today) plus the currently active session if any.
func (s *Service) TodaySummary(date string) (TodaySummary, error) {
	date = strings.TrimSpace(date)
	if date == "" {
		date = s.todayLocal()
	}
	if _, err := time.Parse(dateLayout, date); err != nil {
		return TodaySummary{}, errors.New("date must use YYYY-MM-DD")
	}
	stats, err := s.Stats(date, date)
	if err != nil {
		return TodaySummary{}, err
	}
	active, err := s.GetActiveSession()
	if err != nil {
		return TodaySummary{}, err
	}
	return TodaySummary{
		Date:               date,
		Sessions:           stats.TotalSessions,
		Completed:          stats.CompletedSessions,
		Cancelled:          stats.CancelledSessions,
		FocusMinutes:       stats.FocusMinutes,
		FocusSeconds:       stats.FocusSeconds,
		BestSessionMinutes: stats.BestSessionMinutes,
		CurrentStreakDays:  stats.CurrentStreakDays,
		Active:             active,
	}, nil
}

// --- Background ticker, auto-complete and break reminders ---

// CheckSessionsAt completes active sessions whose planned duration has elapsed
// at now and returns break-start and break-end reminder events without firing
// the hook. It is deterministic and safe to call from tests.
func (s *Service) CheckSessionsAt(now time.Time) ([]FocusEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now = now.UTC()
	rows, err := s.db.DB().Query(
		sessionSelect+` WHERE state IN (?, ?) ORDER BY id`, StateRunning, StatePaused,
	)
	if err != nil {
		return nil, err
	}
	active := []FocusSession{}
	for rows.Next() {
		sess, scanErr := scanSession(rows)
		if scanErr != nil {
			_ = rows.Close()
			return nil, scanErr
		}
		active = append(active, sess)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	events := []FocusEvent{}
	for _, cur := range active {
		planned := cur.PlannedMin * 60
		if planned <= 0 {
			planned = DefaultPlannedMin * 60
		}
		if elapsedSeconds(cur, now) < planned {
			continue
		}
		_, evs, err := s.completeSessionLocked(cur, now)
		if err != nil {
			return events, err
		}
		events = append(events, evs...)
	}

	// Break-end reminders: one per completed session. Very old pending breaks
	// (for example after the app was closed for days, or after syncing old
	// sessions) are marked fired in one bulk update without notifications; only
	// recent due breaks are read and updated individually.
	nowStr := nowRFCFormatted(now)
	cutoffStr := nowRFCFormatted(now.Add(-staleBreakWindow))
	if _, err := s.db.DB().Exec(
		`UPDATE focus_sessions INDEXED BY idx_focus_sessions_break_due SET break_fired_at = ?, updated_at = ?
		 WHERE state = 'completed' AND break_due_at <> '' AND break_fired_at = '' AND break_due_at < ?`,
		nowStr, nowStr, cutoffStr,
	); err != nil {
		return events, err
	}
	rows2, err := s.db.DB().Query(
		`SELECT id, label, break_due_at FROM focus_sessions INDEXED BY idx_focus_sessions_break_due
		 WHERE state = 'completed' AND break_due_at <> '' AND break_fired_at = ''
		   AND break_due_at >= ? AND break_due_at <= ?
		 ORDER BY id`,
		cutoffStr, nowStr,
	)
	if err != nil {
		return events, err
	}
	type pendingBreak struct {
		id    int64
		label string
		due   string
	}
	breaks := []pendingBreak{}
	for rows2.Next() {
		var b pendingBreak
		if err := rows2.Scan(&b.id, &b.label, &b.due); err != nil {
			_ = rows2.Close()
			return events, err
		}
		breaks = append(breaks, b)
	}
	if err := rows2.Err(); err != nil {
		_ = rows2.Close()
		return events, err
	}
	_ = rows2.Close()

	for _, b := range breaks {
		due, parseErr := time.Parse(time.RFC3339, b.due)
		if _, err := s.db.DB().Exec(
			`UPDATE focus_sessions SET break_fired_at = ?, updated_at = ? WHERE id = ? AND break_fired_at = ''`,
			nowStr, nowStr, b.id,
		); err != nil {
			return events, err
		}
		if parseErr != nil {
			continue
		}
		localDue := due.In(time.Local)
		msg := "Your break has ended. Ready for the next focus session?"
		if label := strings.TrimSpace(b.label); label != "" {
			msg = "Break after \"" + label + "\" has ended. Ready for the next focus session?"
		}
		events = append(events, FocusEvent{
			Module:    ModuleName,
			Type:      EventBreakEnd,
			SessionID: b.id,
			Title:     "Break is over",
			Message:   msg,
			DueDate:   localDue.Format(dateLayout),
			DueTime:   localDue.Format("15:04"),
		})
	}
	return events, nil
}

func (s *Service) runTick() {
	events, err := s.CheckSessionsAt(s.nowTime())
	if err != nil {
		return
	}
	s.emitEvents(events)
}

// StartBackground starts (or restarts) the background ticker that auto-completes
// due sessions and fires break reminders. Stopping is safe and the ticker works
// even when no reminder hook is wired.
func (s *Service) StartBackground(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	s.StopBackground()
	child, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	interval := s.tickerInterval
	if interval <= 0 {
		interval = defaultTick
	}
	s.mu.Lock()
	s.cancel = cancel
	s.done = done
	s.mu.Unlock()

	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		s.runTick()
		for {
			select {
			case <-child.Done():
				return
			case <-ticker.C:
				s.runTick()
			}
		}
	}()
}

// StopBackground stops the background ticker and waits for it to exit. It is
// safe to call when the ticker is not running.
func (s *Service) StopBackground() {
	s.mu.Lock()
	cancel, done := s.cancel, s.done
	s.cancel, s.done = nil, nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}
