package business

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"persona/internal/store"
)

const timeSelect = `SELECT t.id, t.project_id, t.task_id, COALESCE(t.client_id, 0), COALESCE(cl.name, ''), t.description,
	t.start_at, t.end_at, t.duration_minutes, t.billable, t.hourly_rate, t.invoiced, t.created_at, t.updated_at
	FROM time_entries t LEFT JOIN clients cl ON cl.id = t.client_id`

func (s *Service) scanTimeEntry(sc interface{ Scan(dest ...any) error }) (TimeEntry, error) {
	var t TimeEntry
	var billable, invoiced int
	err := sc.Scan(&t.ID, &t.ProjectID, &t.TaskID, &t.ClientID, &t.ClientName, &t.Description,
		&t.StartAt, &t.EndAt, &t.DurationMinutes, &billable, &t.HourlyRate, &invoiced, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return t, err
	}
	t.Billable = billable != 0
	t.Invoiced = invoiced != 0
	t.Running = t.EndAt == ""
	if start, err := time.Parse(time.RFC3339, t.StartAt); err == nil {
		l := start.In(time.Local)
		t.Date = l.Format(dateLayout)
		t.StartTime = l.Format(timeLayout)
	}
	if t.Billable && t.HourlyRate > 0 {
		t.Amount = round2(float64(t.DurationMinutes) / 60 * t.HourlyRate)
	}
	return t, nil
}

// decorateTimeEntry resolves soft project/task links. It must run only after
// the scan's rows are closed: the store uses a single connection, so querying
// while a result set is still open would deadlock.
func (s *Service) decorateTimeEntry(t *TimeEntry) {
	if s.dir == nil {
		return
	}
	if t.ProjectID > 0 {
		t.ProjectName, _ = s.dir.ProjectName(t.ProjectID)
	}
	if t.TaskID > 0 {
		t.TaskTitle, _ = s.dir.TaskTitle(t.TaskID)
	}
}

func (s *Service) getTimeEntry(id int64) (TimeEntry, error) {
	if id <= 0 {
		return TimeEntry{}, errors.New("time entry not found")
	}
	t, err := s.scanTimeEntry(s.db.DB().QueryRow(timeSelect+` WHERE t.id = ?`, id))
	if err == sql.ErrNoRows {
		return TimeEntry{}, errors.New("time entry not found")
	}
	if err != nil {
		return t, err
	}
	s.decorateTimeEntry(&t)
	return t, nil
}

func normalizeRate(rate float64) (float64, error) {
	if math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 {
		return 0, errors.New("hourly rate must be zero or more")
	}
	return round2(rate), nil
}

func parseLocalDateTime(date, clock string) (time.Time, error) {
	clock = strings.TrimSpace(clock)
	if clock == "" {
		clock = "09:00"
	}
	if len(clock) > 5 {
		clock = clock[:5]
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", date+" "+clock, time.Local)
	if err != nil {
		return time.Time{}, errors.New("start time must use HH:MM")
	}
	return t, nil
}

// GetTimeEntry returns one time entry.
func (s *Service) GetTimeEntry(id int64) (TimeEntry, error) { return s.getTimeEntry(id) }

// ListTimeEntries returns time entries in newest-first order.
func (s *Service) ListTimeEntries(filter TimeEntryFilter) ([]TimeEntry, error) {
	where := []string{"1=1"}
	args := []any{}
	if filter.ProjectID > 0 {
		where = append(where, "t.project_id = ?")
		args = append(args, filter.ProjectID)
	}
	if filter.ClientID > 0 {
		where = append(where, "t.client_id = ?")
		args = append(args, filter.ClientID)
	}
	if filter.Billable {
		where = append(where, "t.billable = 1")
	}
	if from, err := normOptionalDate(filter.From, "from date"); err != nil {
		return nil, err
	} else if from != "" {
		start, _ := parseLocalDateTime(from, "00:00")
		where = append(where, "t.start_at >= ?")
		args = append(args, start.UTC().Format(time.RFC3339))
	}
	if to, err := normOptionalDate(filter.To, "to date"); err != nil {
		return nil, err
	} else if to != "" {
		end, _ := parseLocalDateTime(to, "00:00")
		where = append(where, "t.start_at < ?")
		args = append(args, end.AddDate(0, 0, 1).UTC().Format(time.RFC3339))
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		where = append(where, "(t.description LIKE ? OR COALESCE(cl.name, '') LIKE ?)")
		like := "%" + q + "%"
		args = append(args, like, like)
	}
	rows, err := s.db.DB().Query(timeSelect+" WHERE "+strings.Join(where, " AND ")+` ORDER BY t.start_at DESC, t.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	out := []TimeEntry{}
	for rows.Next() {
		t, err := s.scanTimeEntry(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	for i := range out {
		s.decorateTimeEntry(&out[i])
	}
	return out, nil
}

// CreateTimeEntry adds a manual time entry.
func (s *Service) CreateTimeEntry(in TimeEntryInput) (TimeEntry, error) {
	date, err := normRequiredDate(in.Date, "date", todayStr())
	if err != nil {
		return TimeEntry{}, err
	}
	if in.DurationMinutes <= 0 || in.DurationMinutes > 24*60*60 {
		return TimeEntry{}, errors.New("duration must be more than zero minutes")
	}
	start, err := parseLocalDateTime(date, in.StartTime)
	if err != nil {
		return TimeEntry{}, err
	}
	rate, err := normalizeRate(in.HourlyRate)
	if err != nil {
		return TimeEntry{}, err
	}
	desc, err := normText(in.Description, 1000, "description")
	if err != nil {
		return TimeEntry{}, err
	}
	if err := s.checkClient(in.ClientID); err != nil {
		return TimeEntry{}, err
	}
	now := nowRFC()
	startUTC := start.UTC().Format(time.RFC3339)
	endUTC := start.Add(time.Duration(in.DurationMinutes) * time.Minute).UTC().Format(time.RFC3339)
	tx, err := s.db.DB().Begin()
	if err != nil {
		return TimeEntry{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO time_entries(project_id, task_id, client_id, description, start_at, end_at, duration_minutes, billable, hourly_rate, invoiced, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.ProjectID, in.TaskID, nullID(in.ClientID), desc, startUTC, endUTC, in.DurationMinutes, boolInt(in.Billable), rate, boolInt(in.Invoiced), now, now,
	)
	if err != nil {
		return TimeEntry{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return TimeEntry{}, err
	}
	if err := storeLog(tx, "business_time", id, "created", "Time entry added"); err != nil {
		return TimeEntry{}, err
	}
	if err := tx.Commit(); err != nil {
		return TimeEntry{}, err
	}
	return s.getTimeEntry(id)
}

// UpdateTimeEntry edits a manual entry. A running timer only accepts changes
// to description, links, billable flag and rate.
func (s *Service) UpdateTimeEntry(in TimeEntryInput) (TimeEntry, error) {
	cur, err := s.getTimeEntry(in.ID)
	if err != nil {
		return TimeEntry{}, err
	}
	rate, err := normalizeRate(in.HourlyRate)
	if err != nil {
		return TimeEntry{}, err
	}
	desc, err := normText(in.Description, 1000, "description")
	if err != nil {
		return TimeEntry{}, err
	}
	if err := s.checkClient(in.ClientID); err != nil {
		return TimeEntry{}, err
	}
	startAt, endAt, duration := cur.StartAt, cur.EndAt, cur.DurationMinutes
	if !cur.Running {
		date, err := normRequiredDate(in.Date, "date", todayStr())
		if err != nil {
			return TimeEntry{}, err
		}
		if in.DurationMinutes <= 0 || in.DurationMinutes > 24*60*60 {
			return TimeEntry{}, errors.New("duration must be more than zero minutes")
		}
		start, err := parseLocalDateTime(date, in.StartTime)
		if err != nil {
			return TimeEntry{}, err
		}
		startAt = start.UTC().Format(time.RFC3339)
		endAt = start.Add(time.Duration(in.DurationMinutes) * time.Minute).UTC().Format(time.RFC3339)
		duration = in.DurationMinutes
	}
	if _, err := s.db.DB().Exec(
		`UPDATE time_entries SET project_id = ?, task_id = ?, client_id = ?, description = ?, start_at = ?, end_at = ?,
		 duration_minutes = ?, billable = ?, hourly_rate = ?, invoiced = ?, updated_at = ? WHERE id = ?`,
		in.ProjectID, in.TaskID, nullID(in.ClientID), desc, startAt, endAt, duration, boolInt(in.Billable), rate, boolInt(in.Invoiced), nowRFC(), in.ID,
	); err != nil {
		return TimeEntry{}, err
	}
	_ = store.LogActivity(s.db.DB(), "business_time", in.ID, "updated", "Time entry updated", "user")
	return s.getTimeEntry(in.ID)
}

// DeleteTimeEntry removes one time entry.
func (s *Service) DeleteTimeEntry(id int64) error {
	if _, err := s.getTimeEntry(id); err != nil {
		return err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM time_entries WHERE id = ?`, id); err != nil {
		return err
	}
	if err := storeLog(tx, "business_time", id, "deleted", "Time entry deleted"); err != nil {
		return err
	}
	return tx.Commit()
}

// StartTimer starts a running timer. Only one timer can run at a time.
func (s *Service) StartTimer(in TimerStartInput) (TimeEntry, error) {
	desc, err := normText(in.Description, 1000, "description")
	if err != nil {
		return TimeEntry{}, err
	}
	rate, err := normalizeRate(in.HourlyRate)
	if err != nil {
		return TimeEntry{}, err
	}
	if err := s.checkClient(in.ClientID); err != nil {
		return TimeEntry{}, err
	}
	var running int
	if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM time_entries WHERE end_at = ''`).Scan(&running); err != nil {
		return TimeEntry{}, err
	}
	if running > 0 {
		return TimeEntry{}, errors.New("a timer is already running; stop it first")
	}
	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)
	tx, err := s.db.DB().Begin()
	if err != nil {
		return TimeEntry{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO time_entries(project_id, task_id, client_id, description, start_at, end_at, duration_minutes, billable, hourly_rate, invoiced, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, '', 0, ?, ?, 0, ?, ?)`,
		in.ProjectID, in.TaskID, nullID(in.ClientID), desc, nowStr, boolInt(in.Billable), rate, nowStr, nowStr,
	)
	if err != nil {
		return TimeEntry{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return TimeEntry{}, err
	}
	if err := storeLog(tx, "business_time", id, "timer_started", "Timer started"); err != nil {
		return TimeEntry{}, err
	}
	if err := tx.Commit(); err != nil {
		return TimeEntry{}, err
	}
	return s.getTimeEntry(id)
}

// StopTimer stops a running timer and stores its duration in minutes.
func (s *Service) StopTimer(id int64) (TimeEntry, error) {
	cur, err := s.getTimeEntry(id)
	if err != nil {
		return TimeEntry{}, err
	}
	if !cur.Running {
		return TimeEntry{}, errors.New("this timer is not running")
	}
	start, err := time.Parse(time.RFC3339, cur.StartAt)
	if err != nil {
		return TimeEntry{}, errors.New("timer start time is invalid")
	}
	now := time.Now().UTC()
	minutes := int(math.Round(now.Sub(start).Minutes()))
	if minutes < 1 {
		minutes = 1
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return TimeEntry{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`UPDATE time_entries SET end_at = ?, duration_minutes = ?, updated_at = ? WHERE id = ?`,
		now.Format(time.RFC3339), minutes, now.Format(time.RFC3339), id,
	); err != nil {
		return TimeEntry{}, err
	}
	if err := storeLog(tx, "business_time", id, "timer_stopped", fmt.Sprintf("Timer stopped: %d min", minutes)); err != nil {
		return TimeEntry{}, err
	}
	if err := tx.Commit(); err != nil {
		return TimeEntry{}, err
	}
	return s.getTimeEntry(id)
}

// SetTimeEntryInvoiced marks an entry as billed or not billed.
func (s *Service) SetTimeEntryInvoiced(id int64, invoiced bool) (TimeEntry, error) {
	cur, err := s.getTimeEntry(id)
	if err != nil {
		return TimeEntry{}, err
	}
	if cur.Running {
		return TimeEntry{}, errors.New("stop the timer before marking it invoiced")
	}
	if _, err := s.db.DB().Exec(`UPDATE time_entries SET invoiced = ?, updated_at = ? WHERE id = ?`, boolInt(invoiced), nowRFC(), id); err != nil {
		return TimeEntry{}, err
	}
	return s.getTimeEntry(id)
}

// RunningTimer returns the running timer, if any.
func (s *Service) RunningTimer() (*TimeEntry, error) {
	t, err := s.scanTimeEntry(s.db.DB().QueryRow(timeSelect + ` WHERE t.end_at = '' ORDER BY t.id DESC LIMIT 1`))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.decorateTimeEntry(&t)
	return &t, nil
}
