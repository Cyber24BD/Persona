package ai

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Automation schedule kinds and approval policies.
const (
	AutomationScheduleDaily    = "daily"
	AutomationScheduleWeekdays = "weekdays"
	AutomationScheduleWeekly   = "weekly"
	AutomationScheduleMonthly  = "monthly"

	AutomationPolicyReadOnly    = "read_only"
	AutomationPolicyAutoApprove = "auto_approve"

	automationDefaultTime   = "08:00"
	automationNextRunLayout = "2006-01-02 15:04"
	automationDateLayout    = "2006-01-02"
)

// Automation is one user-defined scheduled AI job.
type Automation struct {
	ID                  int64  `json:"id"`
	Name                string `json:"name"`
	Prompt              string `json:"prompt"`
	ScheduleKind        string `json:"scheduleKind"` // daily | weekdays | weekly | monthly
	TimeOfDay           string `json:"timeOfDay"`    // HH:MM (24-hour, local)
	Weekday             int    `json:"weekday"`      // 0 = Sunday .. 6 = Saturday (used by weekly)
	DayOfMonth          int    `json:"dayOfMonth"`   // 1..31 (used by monthly, clamped to the month length)
	ProviderID          int64  `json:"providerId"`   // 0 = first enabled provider
	Model               string `json:"model"`
	ApprovalPolicy      string `json:"approvalPolicy"` // read_only | auto_approve
	DeliverNotification bool   `json:"deliverNotification"`
	DeliverToday        bool   `json:"deliverToday"`
	DeliverJournal      bool   `json:"deliverJournal"`
	Enabled             bool   `json:"enabled"`
	LastSlot            string `json:"lastSlot"`
	NextRunAt           string `json:"nextRunAt"` // local "YYYY-MM-DD HH:MM", empty when disabled
	CreatedAt           string `json:"createdAt"`
	UpdatedAt           string `json:"updatedAt"`
}

// AutomationInput creates (ID = 0) or updates one automation.
type AutomationInput struct {
	ID                  int64  `json:"id"`
	Name                string `json:"name"`
	Prompt              string `json:"prompt"`
	ScheduleKind        string `json:"scheduleKind"`
	TimeOfDay           string `json:"timeOfDay"`
	Weekday             int    `json:"weekday"`
	DayOfMonth          int    `json:"dayOfMonth"`
	ProviderID          int64  `json:"providerId"`
	Model               string `json:"model"`
	ApprovalPolicy      string `json:"approvalPolicy"`
	DeliverNotification bool   `json:"deliverNotification"`
	DeliverToday        bool   `json:"deliverToday"`
	DeliverJournal      bool   `json:"deliverJournal"`
	Enabled             bool   `json:"enabled"`
}

// AutomationRun is one recorded execution of an automation.
type AutomationRun struct {
	ID             int64  `json:"id"`
	AutomationID   int64  `json:"automationId"`
	AutomationName string `json:"automationName"`
	Trigger        string `json:"trigger"` // schedule | manual
	Status         string `json:"status"`  // running | ok | error | skipped
	OutputMD       string `json:"outputMd"`
	Error          string `json:"error"`
	ToolCalls      int    `json:"toolCalls"`
	RunDate        string `json:"runDate"` // local YYYY-MM-DD
	StartedAt      string `json:"startedAt"`
	FinishedAt     string `json:"finishedAt"`
	Acknowledged   bool   `json:"acknowledged"`
}

// AutomationResult bundles a finished run with the automation's delivery flags
// and name. It is emitted as the "automation:result" event and passed to the
// delivery hooks.
type AutomationResult struct {
	Run                 AutomationRun `json:"run"`
	AutomationID        int64         `json:"automationId"`
	AutomationName      string        `json:"automationName"`
	DeliverNotification bool          `json:"deliverNotification"`
	DeliverToday        bool          `json:"deliverToday"`
	DeliverJournal      bool          `json:"deliverJournal"`
	Acknowledged        bool          `json:"acknowledged"`
}

// SetAutomationResultHook registers a callback invoked after every automation
// run finishes (ok or error). Delivery flags tell the wiring layer what to do
// (for example emit a reminder notification). The callback must not block.
func (s *Service) SetAutomationResultHook(fn func(AutomationResult)) {
	s.hookMu.Lock()
	s.autoHook = fn
	s.hookMu.Unlock()
}

// SetJournalDraftHook registers the adapter used when an automation has
// deliver_journal enabled and finishes successfully. date is the run's local
// date (YYYY-MM-DD), title the automation name and body the Markdown output.
func (s *Service) SetJournalDraftHook(fn func(date, title, body string) error) {
	s.hookMu.Lock()
	s.journalFn = fn
	s.hookMu.Unlock()
}

func (s *Service) automationResultHook() func(AutomationResult) {
	s.hookMu.RLock()
	defer s.hookMu.RUnlock()
	return s.autoHook
}

func (s *Service) automationJournalHook() func(date, title, body string) error {
	s.hookMu.RLock()
	defer s.hookMu.RUnlock()
	return s.journalFn
}

// --- Validation and normalization ---

func normalizeAutomationTimeOfDay(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return automationDefaultTime, nil
	}
	parts := strings.Split(s, ":")
	if len(parts) != 2 || len(parts[0]) < 1 || len(parts[0]) > 2 || len(parts[1]) != 2 {
		return "", errors.New("timeOfDay must be HH:MM in 24-hour time")
	}
	for _, p := range parts {
		for _, r := range p {
			if r < '0' || r > '9' {
				return "", errors.New("timeOfDay must be HH:MM in 24-hour time")
			}
		}
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil {
		return "", errors.New("timeOfDay must be HH:MM in 24-hour time")
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil {
		return "", errors.New("timeOfDay must be HH:MM in 24-hour time")
	}
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return "", errors.New("timeOfDay must be between 00:00 and 23:59")
	}
	return fmt.Sprintf("%02d:%02d", hour, minute), nil
}

func automationClockMinutes(raw string) (int, int) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 {
		return 8, 0
	}
	hour, err1 := strconv.Atoi(parts[0])
	minute, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return 8, 0
	}
	return hour, minute
}

func (s *Service) normalizeAutomationInput(in AutomationInput) (AutomationInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return in, errors.New("name is required")
	}
	if utf8.RuneCountInString(in.Name) > 120 {
		return in, errors.New("name cannot exceed 120 characters")
	}
	in.Prompt = strings.TrimSpace(in.Prompt)
	if in.Prompt == "" {
		return in, errors.New("prompt is required")
	}
	if utf8.RuneCountInString(in.Prompt) > 40000 {
		return in, errors.New("prompt cannot exceed 40000 characters")
	}
	kind := strings.ToLower(strings.TrimSpace(in.ScheduleKind))
	if kind == "" {
		kind = AutomationScheduleDaily
	}
	switch kind {
	case AutomationScheduleDaily, AutomationScheduleWeekdays, AutomationScheduleWeekly, AutomationScheduleMonthly:
	default:
		return in, errors.New("scheduleKind must be daily, weekdays, weekly or monthly")
	}
	in.ScheduleKind = kind
	t, err := normalizeAutomationTimeOfDay(in.TimeOfDay)
	if err != nil {
		return in, err
	}
	in.TimeOfDay = t
	if in.Weekday < 0 || in.Weekday > 6 {
		return in, errors.New("weekday must be between 0 (Sunday) and 6 (Saturday)")
	}
	if in.DayOfMonth == 0 {
		in.DayOfMonth = 1
	}
	if in.DayOfMonth < 1 || in.DayOfMonth > 31 {
		return in, errors.New("dayOfMonth must be between 1 and 31")
	}
	if in.ProviderID < 0 {
		return in, errors.New("providerId cannot be negative")
	}
	if in.ProviderID > 0 {
		if _, err := s.GetProvider(in.ProviderID); err != nil {
			return in, errors.New("the selected provider was not found")
		}
	}
	in.Model = strings.TrimSpace(in.Model)
	if utf8.RuneCountInString(in.Model) > 200 {
		return in, errors.New("model cannot exceed 200 characters")
	}
	policy := strings.ToLower(strings.TrimSpace(in.ApprovalPolicy))
	if policy == "" {
		policy = AutomationPolicyReadOnly
	}
	switch policy {
	case AutomationPolicyReadOnly, AutomationPolicyAutoApprove:
	default:
		return in, errors.New("approvalPolicy must be read_only or auto_approve")
	}
	in.ApprovalPolicy = policy
	if !in.DeliverNotification && !in.DeliverToday && !in.DeliverJournal {
		return in, errors.New("enable at least one delivery: notification, Today or journal")
	}
	return in, nil
}

// --- Schedule logic (pure helpers) ---

func clampDayOfMonth(year int, month time.Month, day int) int {
	if day < 1 {
		day = 1
	}
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if day > last {
		return last
	}
	return day
}

// AutomationSlot returns the once-per-period slot key for the automation at
// the given local time. daily/weekdays/weekly use YYYY-MM-DD; monthly uses
// YYYY-MM.
func AutomationSlot(a Automation, now time.Time) string {
	if a.ScheduleKind == AutomationScheduleMonthly {
		return now.Format("2006-01")
	}
	return now.Format(automationDateLayout)
}

// AutomationMatchesDay reports whether the automation's schedule falls on the
// local calendar day of now. Monthly days past the month length clamp to the
// last day of the month.
func AutomationMatchesDay(a Automation, now time.Time) bool {
	switch a.ScheduleKind {
	case AutomationScheduleDaily:
		return true
	case AutomationScheduleWeekdays:
		wd := int(now.Weekday())
		return wd >= 1 && wd <= 5
	case AutomationScheduleWeekly:
		return int(now.Weekday()) == a.Weekday
	case AutomationScheduleMonthly:
		day := a.DayOfMonth
		if day < 1 {
			day = 1
		}
		return now.Day() == clampDayOfMonth(now.Year(), now.Month(), day)
	default:
		return false
	}
}

// AutomationIsDue reports whether the automation should fire at the given
// local time: it must be enabled, on a matching day, at or after its time, and
// its current slot must not have been claimed yet. Missed earlier days are not
// caught up.
func AutomationIsDue(a Automation, now time.Time) bool {
	if !a.Enabled {
		return false
	}
	if !AutomationMatchesDay(a, now) {
		return false
	}
	hour, minute := automationClockMinutes(a.TimeOfDay)
	if now.Hour()*60+now.Minute() < hour*60+minute {
		return false
	}
	slot := AutomationSlot(a, now)
	if slot == "" || a.LastSlot == slot {
		return false
	}
	return true
}

// AutomationNextRunAt returns the next local time the automation will fire, or
// the zero time when it is disabled. It never returns a slot that was already
// claimed.
func AutomationNextRunAt(a Automation, now time.Time) time.Time {
	if !a.Enabled {
		return time.Time{}
	}
	hour, minute := automationClockMinutes(a.TimeOfDay)
	loc := now.Location()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	for i := 0; i < 400; i++ {
		cand := time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, loc)
		if !cand.Before(now) && AutomationMatchesDay(a, cand) {
			if AutomationSlot(a, cand) != a.LastSlot {
				return cand
			}
		}
		day = day.AddDate(0, 0, 1)
	}
	return time.Time{}
}

func automationNextRunString(a Automation, now time.Time) string {
	t := AutomationNextRunAt(a, now)
	if t.IsZero() {
		return ""
	}
	return t.Format(automationNextRunLayout)
}

// --- CRUD ---

const automationSelect = `SELECT id, name, prompt, schedule_kind, time_of_day, weekday, day_of_month,
	provider_id, model, approval_policy, deliver_notification, deliver_today, deliver_journal,
	enabled, last_slot, created_at, updated_at FROM ai_automations`

func scanAutomation(sc interface{ Scan(dest ...any) error }) (Automation, error) {
	var a Automation
	var deliverNotification, deliverToday, deliverJournal, enabled int
	err := sc.Scan(
		&a.ID, &a.Name, &a.Prompt, &a.ScheduleKind, &a.TimeOfDay, &a.Weekday, &a.DayOfMonth,
		&a.ProviderID, &a.Model, &a.ApprovalPolicy, &deliverNotification, &deliverToday, &deliverJournal,
		&enabled, &a.LastSlot, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		return a, err
	}
	a.DeliverNotification = deliverNotification != 0
	a.DeliverToday = deliverToday != 0
	a.DeliverJournal = deliverJournal != 0
	a.Enabled = enabled != 0
	return a, nil
}

func (s *Service) listAutomationsAt(now time.Time) ([]Automation, error) {
	rows, err := s.db.DB().Query(automationSelect + ` ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Automation{}
	for rows.Next() {
		a, err := scanAutomation(rows)
		if err != nil {
			return nil, err
		}
		a.NextRunAt = automationNextRunString(a, now)
		out = append(out, a)
	}
	return out, rows.Err()
}

// listEnabledAutomations scans only enabled automations without computing
// NextRunAt for each row. The scheduler ticker calls it every 30 seconds and
// only needs the fields used by AutomationIsDue/AutomationSlot.
func (s *Service) listEnabledAutomations() ([]Automation, error) {
	rows, err := s.db.DB().Query(automationSelect + ` WHERE enabled = 1 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Automation{}
	for rows.Next() {
		a, err := scanAutomation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListAutomations returns all automations ordered by id with their next run
// computed against the current local time.
func (s *Service) ListAutomations() ([]Automation, error) {
	return s.listAutomationsAt(time.Now())
}

// GetAutomation returns one automation.
func (s *Service) GetAutomation(id int64) (Automation, error) {
	if id <= 0 {
		return Automation{}, errors.New("automation not found")
	}
	a, err := scanAutomation(s.db.DB().QueryRow(automationSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return Automation{}, errors.New("automation not found")
	}
	if err != nil {
		return Automation{}, err
	}
	a.NextRunAt = automationNextRunString(a, time.Now())
	return a, nil
}

// SaveAutomation creates (ID = 0) or updates one automation after validation.
func (s *Service) SaveAutomation(in AutomationInput) (Automation, error) {
	if in.ID < 0 {
		return Automation{}, errors.New("invalid automation id")
	}
	if in.ID > 0 {
		if _, err := s.GetAutomation(in.ID); err != nil {
			return Automation{}, err
		}
	}
	norm, err := s.normalizeAutomationInput(in)
	if err != nil {
		return Automation{}, err
	}
	in = norm
	now := nowRFC()
	if in.ID == 0 {
		res, err := s.db.DB().Exec(
			`INSERT INTO ai_automations(name, prompt, schedule_kind, time_of_day, weekday, day_of_month,
			   provider_id, model, approval_policy, deliver_notification, deliver_today, deliver_journal,
			   enabled, last_slot, created_at, updated_at)
			 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?)`,
			in.Name, in.Prompt, in.ScheduleKind, in.TimeOfDay, in.Weekday, in.DayOfMonth,
			in.ProviderID, in.Model, in.ApprovalPolicy, boolInt(in.DeliverNotification), boolInt(in.DeliverToday),
			boolInt(in.DeliverJournal), boolInt(in.Enabled), now, now,
		)
		if err != nil {
			return Automation{}, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return Automation{}, err
		}
		return s.GetAutomation(id)
	}
	if _, err := s.db.DB().Exec(
		`UPDATE ai_automations SET name = ?, prompt = ?, schedule_kind = ?, time_of_day = ?, weekday = ?,
		   day_of_month = ?, provider_id = ?, model = ?, approval_policy = ?, deliver_notification = ?,
		   deliver_today = ?, deliver_journal = ?, enabled = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.Prompt, in.ScheduleKind, in.TimeOfDay, in.Weekday, in.DayOfMonth,
		in.ProviderID, in.Model, in.ApprovalPolicy, boolInt(in.DeliverNotification), boolInt(in.DeliverToday),
		boolInt(in.DeliverJournal), boolInt(in.Enabled), now, in.ID,
	); err != nil {
		return Automation{}, err
	}
	return s.GetAutomation(in.ID)
}

// DeleteAutomation removes an automation, cancels any active run and cascades
// its run history.
func (s *Service) DeleteAutomation(id int64) error {
	if _, err := s.GetAutomation(id); err != nil {
		return err
	}
	s.mu.Lock()
	cancels := make([]context.CancelFunc, 0)
	for _, r := range s.autoRuns {
		if r.automationID == id {
			cancels = append(cancels, r.cancel)
		}
	}
	s.mu.Unlock()
	for _, c := range cancels {
		c()
	}
	_, err := s.db.DB().Exec(`DELETE FROM ai_automations WHERE id = ?`, id)
	return err
}

// --- Run history ---

const automationRunSelect = `SELECT id, automation_id, automation_name, trigger, status, output_md, error,
	tool_calls, run_date, started_at, finished_at, acknowledged FROM ai_automation_runs`

func scanAutomationRun(sc interface{ Scan(dest ...any) error }) (AutomationRun, error) {
	var r AutomationRun
	var ack int
	err := sc.Scan(
		&r.ID, &r.AutomationID, &r.AutomationName, &r.Trigger, &r.Status, &r.OutputMD, &r.Error,
		&r.ToolCalls, &r.RunDate, &r.StartedAt, &r.FinishedAt, &ack,
	)
	r.Acknowledged = ack != 0
	return r, err
}

func (s *Service) insertAutomationRun(r AutomationRun) (int64, error) {
	if r.Status == "" {
		r.Status = "running"
	}
	if r.Trigger == "" {
		r.Trigger = "manual"
	}
	res, err := s.db.DB().Exec(
		`INSERT INTO ai_automation_runs(automation_id, automation_name, trigger, status, output_md, error,
		   tool_calls, run_date, started_at, finished_at, acknowledged)
		 VALUES(?, ?, ?, ?, '', '', 0, ?, ?, '', 0)`,
		r.AutomationID, r.AutomationName, r.Trigger, r.Status, r.RunDate, r.StartedAt,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Service) finishAutomationRun(id int64, status, output, errMsg string, toolCalls int, finishedAt string, acknowledged bool) (int64, error) {
	res, err := s.db.DB().Exec(
		`UPDATE ai_automation_runs SET status = ?, output_md = ?, error = ?, tool_calls = ?, finished_at = ?, acknowledged = CASE WHEN ? THEN 1 ELSE acknowledged END WHERE id = ?`,
		status, output, errMsg, toolCalls, finishedAt, boolInt(acknowledged), id,
	)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func (s *Service) automationRunExists(id int64) bool {
	var one int
	err := s.db.DB().QueryRow(`SELECT 1 FROM ai_automation_runs WHERE id = ?`, id).Scan(&one)
	return err == nil && one == 1
}

// ListAutomationRuns returns recent runs (newest first). automationID 0 lists
// runs for all automations. limit defaults to 20 and is capped at 100.
func (s *Service) ListAutomationRuns(automationID int64, limit int) ([]AutomationRun, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	var (
		rows *sql.Rows
		err  error
	)
	if automationID > 0 {
		rows, err = s.db.DB().Query(automationRunSelect+` WHERE automation_id = ? ORDER BY id DESC LIMIT ?`, automationID, limit)
	} else {
		rows, err = s.db.DB().Query(automationRunSelect+` ORDER BY id DESC LIMIT ?`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AutomationRun{}
	for rows.Next() {
		r, err := scanAutomationRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func normalizeAutomationRunDate(date string) (string, error) {
	date = strings.TrimSpace(date)
	if date == "" {
		return time.Now().Format(automationDateLayout), nil
	}
	if _, err := time.Parse(automationDateLayout, date); err != nil {
		return "", errors.New("date must use YYYY-MM-DD")
	}
	return date, nil
}

// ListVisibleAutomationResults returns finished runs from automations with
// deliver_today on that have not been acknowledged, newest first (max 20).
// An empty date means today in local time.
func (s *Service) ListVisibleAutomationResults(date string) ([]AutomationResult, error) {
	day, err := normalizeAutomationRunDate(date)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.DB().Query(
		`SELECT r.id, r.automation_id, COALESCE(NULLIF(r.automation_name, ''), a.name), r.trigger, r.status,
		        r.output_md, r.error, r.tool_calls, r.run_date, r.started_at, r.finished_at, r.acknowledged,
		        a.deliver_notification, a.deliver_today, a.deliver_journal
		 FROM ai_automation_runs r
		 JOIN ai_automations a ON a.id = r.automation_id
		 WHERE a.deliver_today = 1 AND r.acknowledged = 0 AND r.run_date = ? AND r.status IN ('ok', 'error')
		 ORDER BY r.id DESC LIMIT 20`, day,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AutomationResult{}
	for rows.Next() {
		var res AutomationResult
		var ack, notify, today, journal int
		if err := rows.Scan(
			&res.Run.ID, &res.Run.AutomationID, &res.Run.AutomationName, &res.Run.Trigger, &res.Run.Status,
			&res.Run.OutputMD, &res.Run.Error, &res.Run.ToolCalls, &res.Run.RunDate, &res.Run.StartedAt,
			&res.Run.FinishedAt, &ack, &notify, &today, &journal,
		); err != nil {
			return nil, err
		}
		res.Run.Acknowledged = ack != 0
		res.AutomationID = res.Run.AutomationID
		res.AutomationName = res.Run.AutomationName
		res.DeliverNotification = notify != 0
		res.DeliverToday = today != 0
		res.DeliverJournal = journal != 0
		res.Acknowledged = res.Run.Acknowledged
		out = append(out, res)
	}
	return out, rows.Err()
}

// AcknowledgeAutomationRun marks a visible run as dismissed from Today.
func (s *Service) AcknowledgeAutomationRun(id int64) error {
	if id <= 0 {
		return errors.New("automation run not found")
	}
	var existing int64
	err := s.db.DB().QueryRow(`SELECT id FROM ai_automation_runs WHERE id = ?`, id).Scan(&existing)
	if err == sql.ErrNoRows {
		return errors.New("automation run not found")
	}
	if err != nil {
		return err
	}
	_, err = s.db.DB().Exec(`UPDATE ai_automation_runs SET acknowledged = 1 WHERE id = ?`, id)
	return err
}
