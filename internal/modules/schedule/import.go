package schedule

import (
	"strings"
	"unicode/utf8"
)

// ImportICS imports VEVENT blocks from .ics content into a local calendar.
// With bookID zero a new local calendar is created with bookName and color.
// Existing events are merged by UID; new ones become normal editable local
// events. Invalid blocks are skipped and counted.
func (s *Service) ImportICS(raw string, bookID int64, bookName, color string) (ImportICSResult, error) {
	raw = strings.TrimPrefix(raw, "\ufeff")
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ImportICSResult{}, wrapImportError("ICS file is empty")
	}
	if len(raw) > maxICSBytes {
		return ImportICSResult{}, wrapImportError("ICS file is larger than the 10 MB limit")
	}
	events, err := parseICS(raw)
	if err != nil {
		return ImportICSResult{}, err
	}
	if len(events) == 0 {
		return ImportICSResult{}, wrapImportError("no events found in the ICS file")
	}
	if len(events) > 5000 {
		return ImportICSResult{}, wrapImportError("ICS file has too many events (maximum 5000)")
	}

	var book CalendarBook
	if bookID > 0 {
		books, err := s.ListCalendarBooks()
		if err != nil {
			return ImportICSResult{}, err
		}
		found := false
		for i := range books {
			if books[i].ID == bookID {
				book = books[i]
				found = true
				break
			}
		}
		if !found {
			return ImportICSResult{}, wrapImportError("calendar book not found")
		}
		if book.Kind != "local" {
			return ImportICSResult{}, wrapImportError("events in ICS calendars are read-only")
		}
	} else {
		name := strings.TrimSpace(bookName)
		if name == "" {
			name = "Imported calendar"
		}
		if utf8.RuneCountInString(name) > 80 {
			name = string([]rune(name)[:80])
		}
		c := strings.TrimSpace(color)
		if c == "" {
			c = "#4f46e5"
		}
		book, err = s.CreateCalendarBook(BookInput{Name: name, Color: c, Visible: true})
		if err != nil {
			return ImportICSResult{}, err
		}
	}

	existing := map[string]int64{}
	rows, err := s.db.DB().Query(`SELECT id, uid FROM events WHERE book_id = ?`, book.ID)
	if err != nil {
		return ImportICSResult{}, err
	}
	for rows.Next() {
		var id int64
		var uid string
		if err := rows.Scan(&id, &uid); err != nil {
			_ = rows.Close()
			return ImportICSResult{}, err
		}
		existing[uid] = id
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ImportICSResult{}, err
	}
	_ = rows.Close()

	tx, err := s.db.DB().Begin()
	if err != nil {
		return ImportICSResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	now := nowRFC()
	created, updated, skipped := 0, 0, 0
	seen := map[string]bool{}
	for _, ev := range events {
		uid := strings.TrimSpace(ev.UID)
		if uid == "" || seen[uid] || len(uid) > 300 {
			skipped++
			continue
		}
		seen[uid] = true
		in := EventInput{
			ID:              existing[uid],
			BookID:          book.ID,
			Title:           ev.Title,
			Description:     ev.Description,
			Location:        ev.Location,
			Category:        ev.Category,
			StartAt:         ev.StartAt,
			EndAt:           ev.EndAt,
			AllDay:          ev.AllDay,
			RRule:           ev.RRule,
			RRuleUntil:      ev.RRuleUntil,
			ReminderMinutes: ev.ReminderMinutes,
		}
		in, err = normalizeEventInput(in)
		if err != nil {
			skipped++
			continue
		}
		if id, ok := existing[uid]; ok {
			if _, err := tx.Exec(
				`UPDATE events SET title = ?, description = ?, location = ?, category = ?, start_at = ?, end_at = ?,
				 all_day = ?, rrule = ?, rrule_until = ?, reminder_minutes_json = ?, updated_at = ? WHERE id = ?`,
				in.Title, in.Description, in.Location, in.Category, in.StartAt, in.EndAt,
				boolInt(in.AllDay), in.RRule, in.RRuleUntil, encodeReminders(in.ReminderMinutes), now, id,
			); err != nil {
				return ImportICSResult{}, err
			}
			if _, err := tx.Exec(`DELETE FROM event_reminder_fires WHERE event_id = ?`, id); err != nil {
				return ImportICSResult{}, err
			}
			if _, err := tx.Exec(
				`INSERT INTO activity_log(entity_module, entity_id, kind, message, actor, created_at) VALUES('schedule', ?, 'imported', ?, 'user', ?)`,
				id, "Event updated from ICS import: "+in.Title, now,
			); err != nil {
				return ImportICSResult{}, err
			}
			updated++
		} else {
			// Use the original UID so re-importing the same file updates rows.
			res, err := tx.Exec(
				`INSERT INTO events(book_id, uid, source, title, description, location, category, start_at, end_at, all_day, color, rrule, rrule_until, reminder_minutes_json, created_at, updated_at)
				 VALUES(?, ?, 'local', ?, ?, ?, ?, ?, ?, ?, '', ?, ?, ?, ?, ?)`,
				book.ID, uid, in.Title, in.Description, in.Location, in.Category, in.StartAt, in.EndAt, boolInt(in.AllDay),
				in.RRule, in.RRuleUntil, encodeReminders(in.ReminderMinutes), now, now,
			)
			if err != nil {
				return ImportICSResult{}, err
			}
			id, err := res.LastInsertId()
			if err != nil {
				return ImportICSResult{}, err
			}
			existing[uid] = id
			if _, err := tx.Exec(
				`INSERT INTO activity_log(entity_module, entity_id, kind, message, actor, created_at) VALUES('schedule', ?, 'imported', ?, 'user', ?)`,
				id, "Event imported from ICS: "+in.Title, now,
			); err != nil {
				return ImportICSResult{}, err
			}
			created++
		}
	}
	if err := tx.Commit(); err != nil {
		return ImportICSResult{}, err
	}
	return ImportICSResult{
		BookID:   book.ID,
		BookName: book.Name,
		Created:  created,
		Updated:  updated,
		Skipped:  skipped,
		Total:    len(events),
	}, nil
}

func wrapImportError(msg string) error {
	return &importError{msg: msg}
}

type importError struct{ msg string }

func (e *importError) Error() string { return e.msg }
