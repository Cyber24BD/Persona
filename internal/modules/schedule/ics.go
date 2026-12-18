package schedule

import (
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxICSBytes = 10 * 1024 * 1024 // 10 MB per feed

type icsProp struct {
	Name   string
	Params map[string]string
	Value  string
}

type icsParsedEvent struct {
	UID             string
	Title           string
	Description     string
	Location        string
	Category        string
	StartAt         string
	EndAt           string
	AllDay          bool
	RRule           string
	RRuleUntil      string
	ReminderMinutes []int
}

func validICSURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("ICS URL is required")
	}
	if len(raw) > 2000 {
		return errors.New("ICS URL is too long")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("ICS URL is not valid")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("ICS URL must start with http:// or https://")
	}
	if u.Host == "" {
		return errors.New("ICS URL needs a host")
	}
	return nil
}

// fetchICS downloads an ICS feed. It returns HTTP 304 with an empty body when
// the server confirms the stored ETag is still current.
func fetchICS(feedURL, etag string) (status int, body []byte, newETag string, err error) {
	req, err := http.NewRequest(http.MethodGet, feedURL, nil)
	if err != nil {
		return 0, nil, "", errors.New("could not build the calendar request")
	}
	req.Header.Set("User-Agent", "Persona/0.1.0")
	req.Header.Set("Accept", "text/calendar, */*")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, "", fmt.Errorf("could not reach the calendar feed: %w", err)
	}
	defer resp.Body.Close()
	newETag = strings.TrimSpace(resp.Header.Get("ETag"))
	if resp.StatusCode == http.StatusNotModified {
		return resp.StatusCode, nil, etag, nil
	}
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
		return resp.StatusCode, nil, "", fmt.Errorf("calendar feed returned %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxICSBytes+1))
	if err != nil {
		return resp.StatusCode, nil, "", errors.New("could not read the calendar feed")
	}
	if len(data) > maxICSBytes {
		return resp.StatusCode, nil, "", errors.New("calendar feed is larger than the 10 MB limit")
	}
	return resp.StatusCode, data, newETag, nil
}

func unfoldICS(raw string) []string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	lines := []string{}
	for _, line := range strings.Split(raw, "\n") {
		if len(line) > 0 && (line[0] == ' ' || line[0] == '\t') && len(lines) > 0 {
			lines[len(lines)-1] += line[1:]
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

func splitICSHeader(head string) []string {
	parts := []string{}
	start := 0
	inQuotes := false
	for i := 0; i < len(head); i++ {
		switch head[i] {
		case '"':
			inQuotes = !inQuotes
		case ';':
			if !inQuotes {
				parts = append(parts, head[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, head[start:])
	return parts
}

func parseICSProp(line string) (icsProp, bool) {
	idx := -1
	inQuotes := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			inQuotes = !inQuotes
		case ':':
			if !inQuotes {
				idx = i
			}
		}
		if idx >= 0 {
			break
		}
	}
	if idx < 0 {
		return icsProp{}, false
	}
	head := line[:idx]
	value := line[idx+1:]
	parts := splitICSHeader(head)
	name := strings.ToUpper(strings.TrimSpace(parts[0]))
	if name == "" {
		return icsProp{}, false
	}
	params := map[string]string{}
	for _, p := range parts[1:] {
		kv := strings.SplitN(p, "=", 2)
		if len(kv) != 2 {
			continue
		}
		params[strings.ToUpper(strings.TrimSpace(kv[0]))] = strings.Trim(strings.TrimSpace(kv[1]), `"`)
	}
	return icsProp{Name: name, Params: params, Value: value}, true
}

func unescapeICSText(v string) string {
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] == '\\' && i+1 < len(v) {
			i++
			switch v[i] {
			case 'n', 'N':
				b.WriteByte('\n')
			case ',':
				b.WriteByte(',')
			case ';':
				b.WriteByte(';')
			case '\\':
				b.WriteByte('\\')
			default:
				b.WriteByte('\\')
				b.WriteByte(v[i])
			}
			continue
		}
		b.WriteByte(v[i])
	}
	return b.String()
}

func parseICSDate(value string, params map[string]string) (t time.Time, dateOnly bool, err error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return time.Time{}, false, errors.New("empty date")
	}
	if strings.EqualFold(params["VALUE"], "DATE") || (len(v) == 8 && !strings.ContainsAny(v, "T:-")) {
		parsed, err := time.ParseInLocation("20060102", v, time.Local)
		if err != nil {
			return time.Time{}, false, errors.New("invalid ICS date")
		}
		return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.Local), true, nil
	}
	if strings.HasSuffix(v, "Z") {
		for _, layout := range []string{"20060102T150405Z", "20060102T1504Z"} {
			if parsed, err := time.Parse(layout, v); err == nil {
				return parsed.UTC(), false, nil
			}
		}
	}
	loc := time.Local
	if tzid := strings.TrimSpace(params["TZID"]); tzid != "" {
		if l, err := time.LoadLocation(tzid); err == nil {
			loc = l
		}
	}
	for _, layout := range []string{"20060102T150405", "20060102T1504"} {
		if parsed, err := time.ParseInLocation(layout, v, loc); err == nil {
			return parsed.UTC(), false, nil
		}
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if parsed, err := time.ParseInLocation(layout, v, loc); err == nil {
			return parsed.UTC(), false, nil
		}
	}
	return time.Time{}, false, errors.New("invalid ICS date-time")
}

// parseISODuration parses iCalendar DURATION values such as -PT15M or P1D.
func parseISODuration(raw string) (time.Duration, error) {
	v := strings.ToUpper(strings.TrimSpace(raw))
	if v == "" {
		return 0, errors.New("empty duration")
	}
	sign := time.Duration(1)
	if strings.HasPrefix(v, "-") {
		sign = -1
		v = v[1:]
	} else if strings.HasPrefix(v, "+") {
		v = v[1:]
	}
	if !strings.HasPrefix(v, "P") {
		return 0, errors.New("invalid duration")
	}
	v = v[1:]
	var total time.Duration
	inTime := false
	for len(v) > 0 {
		if strings.HasPrefix(v, "T") {
			inTime = true
			v = v[1:]
			continue
		}
		i := 0
		for i < len(v) && v[i] >= '0' && v[i] <= '9' {
			i++
		}
		if i == 0 || i >= len(v) {
			return 0, errors.New("invalid duration")
		}
		n, err := strconv.Atoi(v[:i])
		if err != nil {
			return 0, errors.New("invalid duration")
		}
		unit := v[i]
		v = v[i+1:]
		switch unit {
		case 'W':
			total += time.Duration(n) * 7 * 24 * time.Hour
		case 'D':
			total += time.Duration(n) * 24 * time.Hour
		case 'H':
			if !inTime {
				return 0, errors.New("invalid duration")
			}
			total += time.Duration(n) * time.Hour
		case 'M':
			if !inTime {
				return 0, errors.New("invalid duration")
			}
			total += time.Duration(n) * time.Minute
		case 'S':
			if !inTime {
				return 0, errors.New("invalid duration")
			}
			total += time.Duration(n) * time.Second
		default:
			return 0, errors.New("invalid duration")
		}
	}
	return sign * total, nil
}

func alarmMinutes(prop icsProp) (int, bool) {
	if !strings.EqualFold(strings.TrimSpace(prop.Params["RELATED"]), "") &&
		strings.EqualFold(strings.TrimSpace(prop.Params["RELATED"]), "END") {
		// End-relative alarms are not modeled; skip them rather than firing
		// at the wrong time.
		return 0, false
	}
	dur, err := parseISODuration(prop.Value)
	if err != nil {
		return 0, false
	}
	if dur < 0 {
		dur = -dur
	}
	mins := int(dur / time.Minute)
	if mins < 0 || mins > 43200 {
		return 0, false
	}
	return mins, true
}

func attachReminder(list []int, m int) []int {
	for _, x := range list {
		if x == m {
			return list
		}
	}
	list = append(list, m)
	sort.Ints(list)
	return list
}

func parseICSEvent(props []icsProp, reminders []int) (icsParsedEvent, bool) {
	byName := map[string]icsProp{}
	for _, p := range props {
		if _, exists := byName[p.Name]; !exists {
			byName[p.Name] = p
		}
	}
	summary := byName["SUMMARY"]
	title := summarizeICS(summary.Value)
	if title == "" {
		title = "Untitled event"
	}
	startProp, ok := byName["DTSTART"]
	if !ok {
		return icsParsedEvent{}, false
	}
	start, startDateOnly, err := parseICSDate(startProp.Value, startProp.Params)
	if err != nil {
		return icsParsedEvent{}, false
	}
	allDay := startDateOnly
	end := time.Time{}
	hasEnd := false
	if endProp, ok := byName["DTEND"]; ok {
		e, _, err := parseICSDate(endProp.Value, endProp.Params)
		if err == nil {
			end = e
			hasEnd = true
		}
	}
	if !hasEnd {
		if durProp, ok := byName["DURATION"]; ok {
			if d, err := parseISODuration(durProp.Value); err == nil && d > 0 {
				end = start.Add(d)
				hasEnd = true
			}
		}
	}
	if !hasEnd || !end.After(start) {
		if allDay {
			end = start.AddDate(0, 0, 1)
		} else {
			end = start.Add(time.Hour)
		}
	}

	description := ""
	if p, ok := byName["DESCRIPTION"]; ok {
		description = strings.TrimSpace(unescapeICSText(p.Value))
	}
	if utf8.RuneCountInString(description) > 20000 {
		description = string([]rune(description)[:20000])
	}
	location := ""
	if p, ok := byName["LOCATION"]; ok {
		location = strings.TrimSpace(unescapeICSText(p.Value))
	}
	if utf8.RuneCountInString(location) > 300 {
		location = string([]rune(location)[:300])
	}
	if utf8.RuneCountInString(title) > 300 {
		title = string([]rune(title)[:300])
	}
	category := ""
	if p, ok := byName["CATEGORIES"]; ok {
		for _, raw := range strings.Split(unescapeICSText(p.Value), ",") {
			c := strings.Join(strings.Fields(raw), " ")
			if c != "" {
				category = c
				break
			}
		}
	}
	if category == "" {
		category = defaultCategory
	}
	if utf8.RuneCountInString(category) > maxEventCategory {
		category = string([]rune(category)[:maxEventCategory])
	}

	uid := strings.TrimSpace(byName["UID"].Value)
	if uid == "" {
		sum := sha1.Sum([]byte(title + "|" + start.UTC().Format(time.RFC3339) + "|" + location))
		uid = "ics-" + hex.EncodeToString(sum[:10])
	}
	if len(uid) > 300 {
		uid = uid[:300]
	}

	rrule := ""
	rruleUntil := ""
	if p, ok := byName["RRULE"]; ok {
		if spec, err := parseRRule(p.Value); err == nil && spec.Freq != "" {
			if spec.Freq == "weekly" {
				if len(spec.ByDay) == 0 {
					spec.ByDay = []time.Weekday{start.In(time.Local).Weekday()}
				}
			} else {
				spec.ByDay = nil
			}
			rrule = formatRRule(spec)
			rruleUntil = rruleUntilDate(spec)
		}
	}

	if reminders == nil {
		reminders = []int{}
	}
	sort.Ints(reminders)
	return icsParsedEvent{
		UID:             uid,
		Title:           title,
		Description:     description,
		Location:        location,
		Category:        category,
		StartAt:         start.UTC().Format(time.RFC3339),
		EndAt:           end.UTC().Format(time.RFC3339),
		AllDay:          allDay,
		RRule:           rrule,
		RRuleUntil:      rruleUntil,
		ReminderMinutes: reminders,
	}, true
}

func summarizeICS(v string) string {
	return strings.TrimSpace(strings.ReplaceAll(unescapeICSText(v), "\r", ""))
}

// parseICS parses VEVENT blocks out of an iCalendar feed.
func parseICS(raw string) ([]icsParsedEvent, error) {
	lines := unfoldICS(raw)
	foundCalendar := false
	events := []icsParsedEvent{}
	inEvent := false
	inAlarm := false
	props := []icsProp{}
	reminders := []int{}
	var alarmTrigger icsProp
	hasAlarmTrigger := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		prop, ok := parseICSProp(trimmed)
		if !ok {
			continue
		}
		if prop.Name == "BEGIN" && strings.EqualFold(prop.Value, "VCALENDAR") {
			foundCalendar = true
			continue
		}
		if prop.Name == "BEGIN" && strings.EqualFold(prop.Value, "VEVENT") {
			inEvent = true
			inAlarm = false
			props = nil
			reminders = []int{}
			continue
		}
		if prop.Name == "END" && strings.EqualFold(prop.Value, "VEVENT") {
			if inEvent {
				if ev, ok := parseICSEvent(props, reminders); ok {
					events = append(events, ev)
				}
			}
			inEvent = false
			inAlarm = false
			props = nil
			reminders = []int{}
			continue
		}
		if !inEvent {
			continue
		}
		if prop.Name == "BEGIN" && strings.EqualFold(prop.Value, "VALARM") {
			inAlarm = true
			alarmTrigger = icsProp{}
			hasAlarmTrigger = false
			continue
		}
		if prop.Name == "END" && strings.EqualFold(prop.Value, "VALARM") {
			if inAlarm && hasAlarmTrigger {
				if m, ok := alarmMinutes(alarmTrigger); ok {
					reminders = attachReminder(reminders, m)
				}
			}
			inAlarm = false
			alarmTrigger = icsProp{}
			hasAlarmTrigger = false
			continue
		}
		if inAlarm {
			if prop.Name == "TRIGGER" {
				if strings.EqualFold(prop.Params["VALUE"], "DATE-TIME") || strings.EqualFold(prop.Params["VALUE"], "DATE") {
					hasAlarmTrigger = false
				} else {
					alarmTrigger = prop
					hasAlarmTrigger = true
				}
			}
			continue
		}
		props = append(props, prop)
	}
	if !foundCalendar {
		return nil, errors.New("the URL did not return an iCalendar feed")
	}
	// Deduplicate UIDs inside one feed so the UNIQUE(book_id, uid) constraint
	// cannot fail on a malformed subscription.
	seen := map[string]int{}
	for i := range events {
		seen[events[i].UID]++
		if seen[events[i].UID] > 1 {
			events[i].UID = fmt.Sprintf("%s#%d", events[i].UID, seen[events[i].UID])
		}
	}
	return events, nil
}

// recordSyncError stores the latest sync failure on the subscription.
func (s *Service) recordSyncError(bookID int64, err error) {
	msg := err.Error()
	if utf8.RuneCountInString(msg) > 500 {
		msg = string([]rune(msg)[:500])
	}
	_, _ = s.db.DB().Exec(
		`UPDATE ics_subscriptions SET last_error = ?, updated_at = ? WHERE book_id = ?`,
		msg, nowRFC(), bookID,
	)
}

// SyncICSSubscription fetches a feed and replaces its read-only events.
func (s *Service) SyncICSSubscription(bookID int64) (CalendarBook, error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	var sub ICSSubscription
	var kind string
	err := s.db.DB().QueryRow(
		`SELECT b.kind, s.id, s.book_id, s.url, s.refresh_minutes, s.etag, s.last_synced_at, s.last_error, s.created_at, s.updated_at
		 FROM ics_subscriptions s JOIN calendar_books b ON b.id = s.book_id WHERE s.book_id = ?`,
		bookID,
	).Scan(&kind, &sub.ID, &sub.BookID, &sub.URL, &sub.RefreshMinutes, &sub.ETag, &sub.LastSyncedAt, &sub.LastError, &sub.CreatedAt, &sub.UpdatedAt)
	if err == sql.ErrNoRows {
		return CalendarBook{}, errors.New("ICS subscription not found")
	}
	if err != nil {
		return CalendarBook{}, err
	}
	if kind != "ics" {
		return CalendarBook{}, errors.New("calendar book is not an ICS subscription")
	}

	status, body, newETag, fetchErr := fetchICS(sub.URL, sub.ETag)
	if fetchErr != nil {
		s.recordSyncError(bookID, fetchErr)
		return CalendarBook{}, fetchErr
	}
	now := nowRFC()
	if status == http.StatusNotModified {
		if _, err := s.db.DB().Exec(
			`UPDATE ics_subscriptions SET last_synced_at = ?, last_error = '', updated_at = ? WHERE book_id = ?`,
			now, now, bookID,
		); err != nil {
			return CalendarBook{}, err
		}
		return s.getBook(bookID)
	}

	events, parseErr := parseICS(string(body))
	if parseErr != nil {
		s.recordSyncError(bookID, parseErr)
		return CalendarBook{}, parseErr
	}

	tx, err := s.db.DB().Begin()
	if err != nil {
		return CalendarBook{}, err
	}
	parsedByUID := map[string]icsParsedEvent{}
	for _, ev := range events {
		parsedByUID[ev.UID] = ev
	}
	rows, err := tx.Query(`SELECT id, uid FROM events WHERE book_id = ?`, bookID)
	if err != nil {
		_ = tx.Rollback()
		return CalendarBook{}, err
	}
	existing := map[string]int64{}
	for rows.Next() {
		var id int64
		var uid string
		if err := rows.Scan(&id, &uid); err != nil {
			_ = rows.Close()
			_ = tx.Rollback()
			return CalendarBook{}, err
		}
		existing[uid] = id
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		_ = tx.Rollback()
		return CalendarBook{}, err
	}
	_ = rows.Close()
	// Remove events that disappeared from the feed, and update existing UIDs in
	// place so their IDs and reminder-fire history survive a refresh.
	for uid, id := range existing {
		if _, ok := parsedByUID[uid]; !ok {
			if _, err := tx.Exec(`DELETE FROM events WHERE id = ?`, id); err != nil {
				_ = tx.Rollback()
				return CalendarBook{}, err
			}
		}
	}
	for _, ev := range events {
		if id, ok := existing[ev.UID]; ok {
			if _, err := tx.Exec(
				`UPDATE events SET source = 'ics', title = ?, description = ?, location = ?, category = ?, start_at = ?, end_at = ?,
				 all_day = ?, rrule = ?, rrule_until = ?, reminder_minutes_json = ?, updated_at = ?
				 WHERE id = ?`,
				ev.Title, ev.Description, ev.Location, ev.Category, ev.StartAt, ev.EndAt, boolInt(ev.AllDay),
				ev.RRule, ev.RRuleUntil, encodeReminders(ev.ReminderMinutes), now, id,
			); err != nil {
				_ = tx.Rollback()
				return CalendarBook{}, err
			}
			continue
		}
		if _, err := tx.Exec(
			`INSERT INTO events(book_id, uid, source, title, description, location, category, start_at, end_at, all_day, color, rrule, rrule_until, reminder_minutes_json, created_at, updated_at)
			 VALUES(?, ?, 'ics', ?, ?, ?, ?, ?, ?, ?, '', ?, ?, ?, ?, ?)`,
			bookID, ev.UID, ev.Title, ev.Description, ev.Location, ev.Category, ev.StartAt, ev.EndAt, boolInt(ev.AllDay),
			ev.RRule, ev.RRuleUntil, encodeReminders(ev.ReminderMinutes), now, now,
		); err != nil {
			_ = tx.Rollback()
			return CalendarBook{}, err
		}
	}
	if _, err := tx.Exec(
		`UPDATE ics_subscriptions SET etag = ?, last_synced_at = ?, last_error = '', updated_at = ? WHERE book_id = ?`,
		newETag, now, now, bookID,
	); err != nil {
		_ = tx.Rollback()
		return CalendarBook{}, err
	}
	if _, err := tx.Exec(`UPDATE calendar_books SET updated_at = ? WHERE id = ?`, now, bookID); err != nil {
		_ = tx.Rollback()
		return CalendarBook{}, err
	}
	if err := tx.Commit(); err != nil {
		return CalendarBook{}, err
	}
	return s.getBook(bookID)
}
