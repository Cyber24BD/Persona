package schedule

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	errRemoteNotFound = errors.New("remote event not found")
	errRemoteConflict = errors.New("remote event changed")
	errGoogleGone     = errors.New("google sync token expired")
)

// remoteItem is the provider-neutral representation of one remote event.
type remoteItem struct {
	RemoteID        string
	UID             string
	ETag            string
	UpdatedAt       string
	Deleted         bool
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

// remoteFetch is one provider polling result. Snapshot means ActiveIDs is the
// complete set of currently existing remote objects, so mappings absent from
// it were deleted remotely.
type remoteFetch struct {
	Items     []remoteItem
	ActiveIDs []string
	Snapshot  bool
	NextToken string
}

type eventMapping struct {
	AccountID       int64
	EventID         int64
	RemoteID        string
	RemoteETag      string
	RemoteUpdatedAt string
	LocalHash       string
	LastSyncedAt    string
}

type calendarProvider interface {
	fetch(ctx context.Context, acc CalendarAccount, mappings map[string]eventMapping) (remoteFetch, error)
	create(ctx context.Context, acc CalendarAccount, row eventRow) (remoteItem, error)
	update(ctx context.Context, acc CalendarAccount, m eventMapping, row eventRow) (remoteItem, error)
	remove(ctx context.Context, acc CalendarAccount, remoteID, etag string) error
	get(ctx context.Context, acc CalendarAccount, remoteID string) (remoteItem, error)
}

func (s *Service) providerFor(acc CalendarAccount) (calendarProvider, error) {
	switch acc.Provider {
	case providerGoogle:
		return &googleProvider{svc: s}, nil
	case providerCalDAV:
		return &caldavProvider{svc: s}, nil
	default:
		return nil, errors.New("unsupported calendar provider")
	}
}

func (s *Service) loadMappings(accountID int64) ([]eventMapping, error) {
	rows, err := s.db.DB().Query(
		`SELECT account_id, event_id, remote_id, remote_etag, remote_updated_at, local_hash, last_synced_at
		 FROM calendar_event_map WHERE account_id = ? ORDER BY event_id`, accountID,
	)
	if err != nil {
		return nil, err
	}
	out := []eventMapping{}
	for rows.Next() {
		var m eventMapping
		if err := rows.Scan(&m.AccountID, &m.EventID, &m.RemoteID, &m.RemoteETag, &m.RemoteUpdatedAt, &m.LocalHash, &m.LastSyncedAt); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return out, nil
}

func (s *Service) upsertMapping(m eventMapping) error {
	_, err := s.db.DB().Exec(
		`INSERT INTO calendar_event_map(account_id, event_id, remote_id, remote_etag, remote_updated_at, local_hash, last_synced_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(account_id, event_id) DO UPDATE SET
		   remote_id = excluded.remote_id, remote_etag = excluded.remote_etag,
		   remote_updated_at = excluded.remote_updated_at, local_hash = excluded.local_hash,
		   last_synced_at = excluded.last_synced_at`,
		m.AccountID, m.EventID, m.RemoteID, m.RemoteETag, m.RemoteUpdatedAt, m.LocalHash, m.LastSyncedAt,
	)
	return err
}

func (s *Service) deleteMapping(accountID, eventID int64) error {
	_, err := s.db.DB().Exec(`DELETE FROM calendar_event_map WHERE account_id = ? AND event_id = ?`, accountID, eventID)
	return err
}

func (s *Service) deleteMappingByRemote(accountID int64, remoteID string) error {
	_, err := s.db.DB().Exec(`DELETE FROM calendar_event_map WHERE account_id = ? AND remote_id = ?`, accountID, remoteID)
	return err
}

// eventSyncHash hashes the fields that participate in two-way sync. Local-only
// presentation fields such as color and category are intentionally excluded.
func eventSyncHash(title, description, location, startAt, endAt string, allDay bool, rrule, rruleUntil string, reminders []int) string {
	parts := []string{
		strings.TrimSpace(title),
		strings.TrimSpace(description),
		strings.TrimSpace(location),
		strings.TrimSpace(startAt),
		strings.TrimSpace(endAt),
		"0",
		strings.TrimSpace(rrule),
		strings.TrimSpace(rruleUntil),
		encodeReminders(reminders),
	}
	if allDay {
		parts[5] = "1"
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:16])
}

func (s *Service) rowHash(row eventRow) string {
	return eventSyncHash(row.Title, row.Description, row.Location, row.StartAt, row.EndAt, row.AllDay, row.RRule, row.RRuleUntil, decodeReminders(row.ReminderJSON))
}

// normalizeRemoteItem converts a provider event into Persona's canonical
// normalized fields. It returns an EventInput ready for local storage.
func normalizeRemoteItem(acc CalendarAccount, bookID int64, item remoteItem, source string) (EventInput, []int, error) {
	title := strings.TrimSpace(item.Title)
	if title == "" {
		title = "Untitled event"
	}
	category := strings.Join(strings.Fields(item.Category), " ")
	if category == "" {
		category = defaultCategory
	}
	startRaw, endRaw := item.StartAt, item.EndAt
	if item.AllDay {
		// Remote all-day end dates are exclusive midnights. Persona's
		// normalizeEventTimes expects an inclusive end date in the input.
		startDay, err := extractLocalDay(startRaw)
		if err != nil {
			return EventInput{}, nil, err
		}
		endDay := startDay.AddDate(0, 0, 1)
		if parsedEnd, err := extractLocalDay(endRaw); err == nil && parsedEnd.After(startDay) {
			endDay = parsedEnd
		}
		startRaw = startDay.Format(dateLayout)
		endRaw = endDay.AddDate(0, 0, -1).Format(dateLayout)
	}
	in := EventInput{
		BookID:          bookID,
		Title:           title,
		Description:     strings.TrimSpace(item.Description),
		Location:        strings.TrimSpace(item.Location),
		Category:        category,
		StartAt:         startRaw,
		EndAt:           endRaw,
		AllDay:          item.AllDay,
		RRule:           item.RRule,
		RRuleUntil:      item.RRuleUntil,
		ReminderMinutes: item.ReminderMinutes,
	}
	reminders, err := normalizeReminderMinutes(item.ReminderMinutes)
	if err != nil {
		return in, nil, err
	}
	in.ReminderMinutes = reminders
	in, err = normalizeEventInput(in)
	if err != nil {
		return in, nil, err
	}
	return in, in.ReminderMinutes, nil
}

func (s *Service) listBookRows(bookID int64) ([]eventRow, error) {
	rows, err := s.db.DB().Query(eventSelect+` WHERE e.book_id = ? AND e.source != 'ics' ORDER BY e.id`, bookID)
	if err != nil {
		return nil, err
	}
	out := []eventRow{}
	for rows.Next() {
		row, err := scanEventRow(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return out, nil
}

func (s *Service) eventExists(id int64) (bool, error) {
	var n int
	err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM events WHERE id = ?`, id).Scan(&n)
	return n > 0, err
}

func (s *Service) deleteLocalEventDirect(id int64) error {
	if _, err := s.db.DB().Exec(`DELETE FROM event_reminder_fires WHERE event_id = ?`, id); err != nil {
		return err
	}
	if _, err := s.db.DB().Exec(`DELETE FROM event_links WHERE event_id = ?`, id); err != nil {
		return err
	}
	_, err := s.db.DB().Exec(`DELETE FROM events WHERE id = ?`, id)
	return err
}

func (s *Service) updateLocalFromRemote(row eventRow, acc CalendarAccount, item remoteItem, now string) (eventRow, string, error) {
	in, reminders, err := normalizeRemoteItem(acc, row.BookID, item, acc.Provider)
	if err != nil {
		return row, "", err
	}
	scheduleChanged := row.StartAt != in.StartAt || row.EndAt != in.EndAt || row.AllDay != in.AllDay ||
		row.RRule != in.RRule || row.RRuleUntil != in.RRuleUntil || !remindersEqual(decodeReminders(row.ReminderJSON), reminders)
	category := row.Category
	if strings.TrimSpace(in.Category) != "" && in.Category != defaultCategory {
		category = in.Category
	} else if row.Category == "" {
		category = in.Category
	}
	if _, err := s.db.DB().Exec(
		`UPDATE events SET source = ?, title = ?, description = ?, location = ?, category = ?, start_at = ?, end_at = ?,
		 all_day = ?, rrule = ?, rrule_until = ?, reminder_minutes_json = ?, updated_at = ? WHERE id = ?`,
		acc.Provider, in.Title, in.Description, in.Location, category, in.StartAt, in.EndAt,
		boolInt(in.AllDay), in.RRule, in.RRuleUntil, encodeReminders(reminders), now, row.ID,
	); err != nil {
		return row, "", err
	}
	if scheduleChanged {
		if _, err := s.db.DB().Exec(`DELETE FROM event_reminder_fires WHERE event_id = ?`, row.ID); err != nil {
			return row, "", err
		}
	}
	updated, err := s.getEventRow(row.ID)
	if err != nil {
		return row, "", err
	}
	return updated, s.rowHash(updated), nil
}

func (s *Service) insertLocalFromRemote(acc CalendarAccount, item remoteItem, now string) (eventRow, string, error) {
	in, reminders, err := normalizeRemoteItem(acc, acc.BookID, item, acc.Provider)
	if err != nil {
		return eventRow{}, "", err
	}
	uid := strings.TrimSpace(item.UID)
	if uid == "" {
		uid = item.RemoteID
	}
	if len(uid) > 300 {
		uid = uid[:300]
	}
	if uid == "" {
		uid = randomUID()
	}
	// If an event with this remote UID exists without a mapping (for example
	// after clearing local sync metadata), map it instead of violating the
	// UNIQUE(book_id, uid) constraint.
	var existingID int64
	if err := s.db.DB().QueryRow(`SELECT id FROM events WHERE book_id = ? AND uid = ?`, acc.BookID, uid).Scan(&existingID); err == nil && existingID > 0 {
		row, err := s.getEventRow(existingID)
		if err != nil {
			return eventRow{}, "", err
		}
		return row, s.rowHash(row), nil
	}
	category := in.Category
	if category == "" {
		category = defaultCategory
	}
	res, err := s.db.DB().Exec(
		`INSERT INTO events(book_id, uid, source, title, description, location, category, start_at, end_at, all_day, color, rrule, rrule_until, reminder_minutes_json, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, ?, ?, ?)`,
		acc.BookID, uid, acc.Provider, in.Title, in.Description, in.Location, category, in.StartAt, in.EndAt,
		boolInt(in.AllDay), in.RRule, in.RRuleUntil, encodeReminders(reminders), now, now,
	)
	if err != nil {
		return eventRow{}, "", err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return eventRow{}, "", err
	}
	row, err := s.getEventRow(id)
	if err != nil {
		return eventRow{}, "", err
	}
	return row, s.rowHash(row), nil
}

func parseEventTime(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func (s *Service) rowToEventInput(row eventRow) EventInput {
	return EventInput{
		ID:              row.ID,
		BookID:          row.BookID,
		Title:           row.Title,
		Description:     row.Description,
		Location:        row.Location,
		Category:        row.Category,
		StartAt:         row.StartAt,
		EndAt:           row.EndAt,
		AllDay:          row.AllDay,
		Color:           row.Color,
		RRule:           row.RRule,
		RRuleUntil:      row.RRuleUntil,
		ReminderMinutes: decodeReminders(row.ReminderJSON),
	}
}

// SyncCalendarAccount runs one full two-way sync cycle for an account:
// deletes propagate first, remote changes are applied with newer-wins conflict
// handling, then local creates/edits are pushed to the remote calendar.
func (s *Service) SyncCalendarAccount(id int64) (CalendarSyncSummary, error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	acc, err := s.getAccount(id)
	if err != nil {
		return CalendarSyncSummary{}, err
	}
	sum := CalendarSyncSummary{
		AccountID: acc.ID, BookID: acc.BookID, Provider: acc.Provider,
		ConflictTitles: []string{}, Account: acc,
	}
	fail := func(err error) (CalendarSyncSummary, error) {
		s.recordAccountError(acc.ID, err)
		sum.Error = err.Error()
		if latest, getErr := s.getAccount(acc.ID); getErr == nil {
			sum.Account = latest
		}
		return sum, err
	}
	if _, err := s.bookKind(acc.BookID); err != nil {
		return fail(errors.New("synced calendar book is missing"))
	}
	prov, err := s.providerFor(acc)
	if err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	mappings, err := s.loadMappings(acc.ID)
	if err != nil {
		return fail(err)
	}
	mappingByRemote := map[string]eventMapping{}
	for _, m := range mappings {
		mappingByRemote[m.RemoteID] = m
	}

	// 1) Push local deletions (mapping rows whose event no longer exists).
	liveMappings := make([]eventMapping, 0, len(mappings))
	for _, m := range mappings {
		exists, err := s.eventExists(m.EventID)
		if err != nil {
			return fail(err)
		}
		if exists {
			// Make sure the event still belongs to this book.
			var bookID int64
			if err := s.db.DB().QueryRow(`SELECT book_id FROM events WHERE id = ?`, m.EventID).Scan(&bookID); err == nil && bookID != acc.BookID {
				exists = false
			}
		}
		if exists {
			liveMappings = append(liveMappings, m)
			continue
		}
		err = prov.remove(ctx, acc, m.RemoteID, m.RemoteETag)
		if errors.Is(err, errRemoteConflict) {
			sum.Conflicts++
			// Local deletion is explicit; retry without If-Match.
			err = prov.remove(ctx, acc, m.RemoteID, "")
		}
		if err != nil && !errors.Is(err, errRemoteNotFound) {
			return fail(err)
		}
		if err := s.deleteMapping(acc.ID, m.EventID); err != nil {
			return fail(err)
		}
		delete(mappingByRemote, m.RemoteID)
		sum.DeletedRemote++
	}

	// 2) Fetch remote changes using the saved incremental token when present.
	fetch, err := prov.fetch(ctx, acc, mappingByRemote)
	if err != nil {
		if errors.Is(err, errGoogleGone) {
			// Clear the stale Google sync token and retry as a full sync.
			if _, dbErr := s.db.DB().Exec(`UPDATE calendar_accounts SET sync_token = '' WHERE id = ?`, acc.ID); dbErr != nil {
				return fail(dbErr)
			}
			acc.SyncToken = ""
			fetch, err = prov.fetch(ctx, acc, mappingByRemote)
		}
		if err != nil {
			return fail(err)
		}
	}

	now := nowRFC()
	// 3) Apply remote updates, creates and deletions.
	seenRemote := map[string]bool{}
	snapshotActive := map[string]bool{}
	if fetch.Snapshot {
		for _, rid := range fetch.ActiveIDs {
			snapshotActive[rid] = true
		}
	}
	for _, item := range fetch.Items {
		seenRemote[item.RemoteID] = true
		if item.Deleted {
			m, ok := mappingByRemote[item.RemoteID]
			if !ok {
				continue
			}
			row, rowErr := s.getEventRow(m.EventID)
			if rowErr != nil {
				_ = s.deleteMappingByRemote(acc.ID, item.RemoteID)
				delete(mappingByRemote, item.RemoteID)
				continue
			}
			if s.rowHash(row) != m.LocalHash {
				// Both sides changed: remote deleted while local edited. Keep
				// the local edit as a new remote event and flag a conflict.
				sum.Conflicts++
				sum.ConflictTitles = appendUniqueTitle(sum.ConflictTitles, row.Title)
				if err := s.deleteMapping(acc.ID, m.EventID); err != nil {
					return fail(err)
				}
				delete(mappingByRemote, item.RemoteID)
				continue
			}
			if err := s.deleteLocalEventDirect(row.ID); err != nil {
				return fail(err)
			}
			if err := s.deleteMappingByRemote(acc.ID, item.RemoteID); err != nil {
				return fail(err)
			}
			delete(mappingByRemote, item.RemoteID)
			sum.DeletedLocal++
			continue
		}

		m, mapped := mappingByRemote[item.RemoteID]
		if mapped {
			if m.RemoteETag != "" && item.ETag != "" && m.RemoteETag == item.ETag {
				continue // unchanged remote object
			}
			if m.RemoteETag == "" && item.ETag == "" && m.RemoteUpdatedAt != "" && item.UpdatedAt == m.RemoteUpdatedAt {
				continue
			}
			row, rowErr := s.getEventRow(m.EventID)
			if rowErr != nil {
				// Local row vanished without a mapping cleanup: create it again.
				newRow, hash, err := s.insertLocalFromRemote(acc, item, now)
				if err != nil {
					sum.Skipped++
					continue
				}
				newM := eventMapping{AccountID: acc.ID, EventID: newRow.ID, RemoteID: item.RemoteID, RemoteETag: item.ETag, RemoteUpdatedAt: item.UpdatedAt, LocalHash: hash, LastSyncedAt: now}
				if err := s.upsertMapping(newM); err != nil {
					return fail(err)
				}
				mappingByRemote[item.RemoteID] = newM
				sum.Pulled++
				continue
			}
			localChanged := s.rowHash(row) != m.LocalHash
			if !localChanged {
				updated, hash, err := s.updateLocalFromRemote(row, acc, item, now)
				if err != nil {
					sum.Skipped++
					continue
				}
				newM := eventMapping{AccountID: acc.ID, EventID: updated.ID, RemoteID: item.RemoteID, RemoteETag: item.ETag, RemoteUpdatedAt: item.UpdatedAt, LocalHash: hash, LastSyncedAt: now}
				if err := s.upsertMapping(newM); err != nil {
					return fail(err)
				}
				mappingByRemote[item.RemoteID] = newM
				sum.Pulled++
				continue
			}
			// Conflict: both sides changed. Newer timestamp wins; when the
			// remote has no timestamp, keep the local edit.
			localTime := parseEventTime(row.UpdatedAt)
			remoteTime := parseEventTime(item.UpdatedAt)
			sum.Conflicts++
			sum.ConflictTitles = appendUniqueTitle(sum.ConflictTitles, row.Title)
			if !remoteTime.IsZero() && !localTime.After(remoteTime) {
				updated, hash, err := s.updateLocalFromRemote(row, acc, item, now)
				if err != nil {
					sum.Skipped++
					continue
				}
				newM := eventMapping{AccountID: acc.ID, EventID: updated.ID, RemoteID: item.RemoteID, RemoteETag: item.ETag, RemoteUpdatedAt: item.UpdatedAt, LocalHash: hash, LastSyncedAt: now}
				if err := s.upsertMapping(newM); err != nil {
					return fail(err)
				}
				mappingByRemote[item.RemoteID] = newM
				sum.Pulled++
			} else {
				// Keep local content but advance the mapping's remote etag so
				// the push step can update with If-Match without a false 412.
				m.RemoteETag = item.ETag
				m.RemoteUpdatedAt = item.UpdatedAt
				if err := s.upsertMapping(m); err != nil {
					return fail(err)
				}
				mappingByRemote[item.RemoteID] = m
			}
			continue
		}

		// New remote event.
		newRow, hash, err := s.insertLocalFromRemote(acc, item, now)
		if err != nil {
			sum.Skipped++
			continue
		}
		newM := eventMapping{AccountID: acc.ID, EventID: newRow.ID, RemoteID: item.RemoteID, RemoteETag: item.ETag, RemoteUpdatedAt: item.UpdatedAt, LocalHash: hash, LastSyncedAt: now}
		if err := s.upsertMapping(newM); err != nil {
			return fail(err)
		}
		mappingByRemote[item.RemoteID] = newM
		sum.Pulled++
	}

	// Snapshot deletions: mappings for remote IDs absent from a full listing.
	if fetch.Snapshot {
		for remoteID, m := range mappingByRemote {
			if snapshotActive[remoteID] || seenRemote[remoteID] {
				continue
			}
			row, rowErr := s.getEventRow(m.EventID)
			if rowErr != nil {
				_ = s.deleteMappingByRemote(acc.ID, remoteID)
				delete(mappingByRemote, remoteID)
				continue
			}
			if s.rowHash(row) != m.LocalHash {
				sum.Conflicts++
				sum.ConflictTitles = appendUniqueTitle(sum.ConflictTitles, row.Title)
				if err := s.deleteMapping(acc.ID, m.EventID); err != nil {
					return fail(err)
				}
				delete(mappingByRemote, remoteID)
				continue
			}
			if err := s.deleteLocalEventDirect(row.ID); err != nil {
				return fail(err)
			}
			if err := s.deleteMappingByRemote(acc.ID, remoteID); err != nil {
				return fail(err)
			}
			delete(mappingByRemote, remoteID)
			sum.DeletedLocal++
		}
	}

	// 4) Push local creates and edits.
	rows, err := s.listBookRows(acc.BookID)
	if err != nil {
		return fail(err)
	}
	mappingByEvent := map[int64]eventMapping{}
	for _, m := range mappingByRemote {
		mappingByEvent[m.EventID] = m
	}
	for _, row := range rows {
		hash := s.rowHash(row)
		if m, ok := mappingByEvent[row.ID]; ok {
			if m.LocalHash == hash {
				continue
			}
			item, err := prov.update(ctx, acc, m, row)
			if errors.Is(err, errRemoteConflict) {
				// Remote changed since we last saw it. Fetch and resolve.
				remote, getErr := prov.get(ctx, acc, m.RemoteID)
				if errors.Is(getErr, errRemoteNotFound) {
					item, err = prov.create(ctx, acc, row)
				} else if getErr != nil {
					return fail(getErr)
				} else {
					remoteTime := parseEventTime(remote.UpdatedAt)
					localTime := parseEventTime(row.UpdatedAt)
					sum.Conflicts++
					sum.ConflictTitles = appendUniqueTitle(sum.ConflictTitles, row.Title)
					if !remoteTime.IsZero() && !localTime.After(remoteTime) {
						updated, newHash, updErr := s.updateLocalFromRemote(row, acc, remote, now)
						if updErr != nil {
							sum.Skipped++
							continue
						}
						newM := eventMapping{AccountID: acc.ID, EventID: updated.ID, RemoteID: m.RemoteID, RemoteETag: remote.ETag, RemoteUpdatedAt: remote.UpdatedAt, LocalHash: newHash, LastSyncedAt: now}
						if err := s.upsertMapping(newM); err != nil {
							return fail(err)
						}
						mappingByEvent[row.ID] = newM
						mappingByRemote[m.RemoteID] = newM
						sum.Pulled++
						continue
					}
					m.RemoteETag = remote.ETag
					item, err = prov.update(ctx, acc, m, row)
				}
			}
			if errors.Is(err, errRemoteNotFound) {
				item, err = prov.create(ctx, acc, row)
			}
			if err != nil {
				return fail(err)
			}
			newM := eventMapping{AccountID: acc.ID, EventID: row.ID, RemoteID: item.RemoteID, RemoteETag: item.ETag, RemoteUpdatedAt: item.UpdatedAt, LocalHash: hash, LastSyncedAt: now}
			if err := s.upsertMapping(newM); err != nil {
				return fail(err)
			}
			mappingByEvent[row.ID] = newM
			mappingByRemote[item.RemoteID] = newM
			sum.Pushed++
			continue
		}
		// New local event -> create remotely.
		item, err := prov.create(ctx, acc, row)
		if err != nil {
			return fail(err)
		}
		newM := eventMapping{AccountID: acc.ID, EventID: row.ID, RemoteID: item.RemoteID, RemoteETag: item.ETag, RemoteUpdatedAt: item.UpdatedAt, LocalHash: hash, LastSyncedAt: now}
		if err := s.upsertMapping(newM); err != nil {
			return fail(err)
		}
		mappingByEvent[row.ID] = newM
		mappingByRemote[item.RemoteID] = newM
		sum.Pushed++
	}

	// 5) Save incremental token and sync status.
	tokenCol := "sync_token"
	if acc.Provider == providerCalDAV {
		tokenCol = "delta_token"
	}
	query := fmt.Sprintf(`UPDATE calendar_accounts SET %s = ?, last_synced_at = ?, last_error = '', updated_at = ? WHERE id = ?`, tokenCol)
	if _, err := s.db.DB().Exec(query, fetch.NextToken, now, now, acc.ID); err != nil {
		return fail(err)
	}
	_, _ = s.db.DB().Exec(`UPDATE calendar_books SET updated_at = ? WHERE id = ?`, now, acc.BookID)
	latest, err := s.getAccount(acc.ID)
	if err == nil {
		sum.Account = latest
	}
	sum.LastSyncedAt = now
	return sum, nil
}

func appendUniqueTitle(list []string, title string) []string {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Untitled event"
	}
	if utf8.RuneCountInString(title) > 80 {
		title = string([]rune(title)[:80])
	}
	for _, t := range list {
		if t == title {
			return list
		}
	}
	if len(list) >= 8 {
		return list
	}
	return append(list, title)
}

var _ = sql.ErrNoRows
