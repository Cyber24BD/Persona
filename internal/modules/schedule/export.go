package schedule

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// ExportICS builds an RFC 5545 calendar for the given book, or all local
// events when bookID is zero. Events include summaries, descriptions,
// locations, categories, all-day flags, repeat rules and reminder alarms.
func (s *Service) ExportICS(bookID int64) (ICSExport, error) {
	now := time.Now()
	bookName := ""
	if bookID > 0 {
		var name string
		err := s.db.DB().QueryRow(`SELECT name FROM calendar_books WHERE id = ?`, bookID).Scan(&name)
		if err == sql.ErrNoRows {
			return ICSExport{}, fmt.Errorf("calendar book not found")
		}
		if err != nil {
			return ICSExport{}, err
		}
		bookName = name
	}

	query := `SELECT uid, title, description, location, category, start_at, end_at, all_day, rrule, reminder_minutes_json FROM events`
	args := []any{}
	if bookID > 0 {
		query += ` WHERE book_id = ?`
		args = append(args, bookID)
	} else {
		query += ` WHERE source = 'local'`
	}
	query += ` ORDER BY start_at, id`
	rows, err := s.db.DB().Query(query, args...)
	if err != nil {
		return ICSExport{}, err
	}
	type exportRow struct {
		uid, title, description, location, category string
		startAt, endAt, rrule, reminders             string
		allDay                                       bool
	}
	items := []exportRow{}
	for rows.Next() {
		var r exportRow
		var allDay int
		if err := rows.Scan(&r.uid, &r.title, &r.description, &r.location, &r.category, &r.startAt, &r.endAt, &allDay, &r.rrule, &r.reminders); err != nil {
			_ = rows.Close()
			return ICSExport{}, err
		}
		r.allDay = allDay != 0
		items = append(items, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ICSExport{}, err
	}
	_ = rows.Close()

	var b strings.Builder
	write := func(line string) {
		b.WriteString(foldICSLine(line))
		b.WriteString("\r\n")
	}
	write("BEGIN:VCALENDAR")
	write("VERSION:2.0")
	write("PRODID:-//Persona//AI Personal Manager//EN")
	write("CALSCALE:GREGORIAN")
	write("METHOD:PUBLISH")
	if strings.TrimSpace(bookName) != "" {
		write("X-WR-CALNAME:" + escapeICS(bookName))
	}
	stamp := now.UTC().Format("20060102T150405Z")
	count := 0
	for _, ev := range items {
		start, err := time.Parse(time.RFC3339, ev.startAt)
		if err != nil {
			continue
		}
		end, err := time.Parse(time.RFC3339, ev.endAt)
		if err != nil {
			end = start.Add(time.Hour)
		}
		if !end.After(start) {
			if ev.allDay {
				end = start.Add(24 * time.Hour)
			} else {
				end = start.Add(time.Hour)
			}
		}
		write("BEGIN:VEVENT")
		uid := strings.TrimSpace(ev.uid)
		if uid == "" {
			uid = fmt.Sprintf("event-%d", count+1)
		}
		write("UID:" + escapeICS(uid+"@persona"))
		write("DTSTAMP:" + stamp)
		if ev.allDay {
			startLocal := start.In(time.Local)
			endLocal := end.In(time.Local)
			// All-day DTEND is exclusive; ensure it is at least the next day.
			if !endLocal.After(startLocal) || sameLocalDay(startLocal, endLocal) {
				endLocal = startLocal.AddDate(0, 0, 1)
			}
			write("DTSTART;VALUE=DATE:" + startLocal.Format("20060102"))
			write("DTEND;VALUE=DATE:" + endLocal.Format("20060102"))
		} else {
			write("DTSTART:" + start.UTC().Format("20060102T150405Z"))
			write("DTEND:" + end.UTC().Format("20060102T150405Z"))
		}
		write("SUMMARY:" + escapeICS(ev.title))
		if strings.TrimSpace(ev.description) != "" {
			write("DESCRIPTION:" + escapeICS(ev.description))
		}
		if strings.TrimSpace(ev.location) != "" {
			write("LOCATION:" + escapeICS(ev.location))
		}
		if strings.TrimSpace(ev.category) != "" {
			write("CATEGORIES:" + escapeICS(ev.category))
		}
		if strings.TrimSpace(ev.rrule) != "" {
			write("RRULE:" + strings.TrimSpace(ev.rrule))
		}
		for _, minutes := range decodeReminders(ev.reminders) {
			write("BEGIN:VALARM")
			write("ACTION:DISPLAY")
			write("DESCRIPTION:" + escapeICS("Reminder: "+ev.title))
			if minutes <= 0 {
				write("TRIGGER:PT0S")
			} else {
				write(fmt.Sprintf("TRIGGER:-PT%dM", minutes))
			}
			write("END:VALARM")
		}
		write("END:VEVENT")
		count++
	}
	write("END:VCALENDAR")

	fileName := ""
	if bookID > 0 {
		slug := slugify(bookName)
		if slug == "" {
			slug = "calendar"
		}
		fileName = fmt.Sprintf("persona-%s-%s.ics", slug, now.Format("20060102-150405"))
	} else {
		fileName = fmt.Sprintf("persona-calendar-%s.ics", now.Format("20060102-150405"))
	}
	return ICSExport{Content: b.String(), Count: count, FileName: fileName}, nil
}

func sameLocalDay(a, b time.Time) bool {
	ay, am, ad := a.In(time.Local).Date()
	by, bm, bd := b.In(time.Local).Date()
	return ay == by && am == bm && ad == bd
}

func escapeICS(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	replacer := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\n", `\n`)
	return replacer.Replace(s)
}

func slugify(raw string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case r == ' ' || r == '-' || r == '_' || r == '.':
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
		if b.Len() >= 40 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

// foldICSLine wraps a content line at 75 octets with CRLF + space.
func foldICSLine(line string) string {
	const maxOctets = 75
	if len(line) <= maxOctets {
		return line
	}
	var b strings.Builder
	remaining := line
	first := true
	for len(remaining) > 0 {
		limit := maxOctets
		if !first {
			b.WriteString("\r\n ")
			limit = maxOctets - 1
		}
		first = false
		if len(remaining) <= limit {
			b.WriteString(remaining)
			break
		}
		cut := limit
		for cut > 0 && !utf8.RuneStart(remaining[cut]) {
			cut--
		}
		if cut == 0 {
			cut = limit
		}
		b.WriteString(remaining[:cut])
		remaining = remaining[cut:]
	}
	return b.String()
}
