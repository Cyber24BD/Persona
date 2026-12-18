package schedule

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"persona/internal/modules"
	"persona/internal/store"
)

type env struct {
	svc      *Service
	store    *store.Store
	dir      string
	personal CalendarBook
}

func newEnv(t *testing.T) env {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	svc := NewService(st)
	reg := modules.NewRegistry(NewModule(svc))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	books, err := svc.ListCalendarBooks()
	if err != nil {
		t.Fatal(err)
	}
	if len(books) != 1 {
		t.Fatalf("expected seeded Personal book, got %+v", books)
	}
	return env{svc: svc, store: st, dir: dir, personal: books[0]}
}

func localRFC(y int, m time.Month, d, hh, mm int) string {
	return time.Date(y, m, d, hh, mm, 0, 0, time.Local).UTC().Format(time.RFC3339)
}

type stubDirectory struct {
	labels map[string]string
}

func (d stubDirectory) DescribeLink(module string, id int64) (string, bool) {
	if label, ok := d.labels[fmt.Sprintf("%s:%d", module, id)]; ok {
		return label, true
	}
	return "", false
}

func TestCalendarBooksAndSeed(t *testing.T) {
	e := newEnv(t)
	if e.personal.Name != "Personal" || e.personal.Kind != "local" || !e.personal.Visible || e.personal.Color != defaultBookColor {
		t.Fatalf("unexpected seed book: %+v", e.personal)
	}
	if _, err := e.svc.CreateCalendarBook(BookInput{Name: "  ", Color: "#123456", Visible: true}); err == nil {
		t.Fatal("expected empty calendar name to fail")
	}
	if _, err := e.svc.CreateCalendarBook(BookInput{Name: "Work", Color: "nope", Visible: true}); err == nil {
		t.Fatal("expected bad color to fail")
	}
	work, err := e.svc.CreateCalendarBook(BookInput{Name: "Work", Color: "#4f46e5", Visible: true})
	if err != nil {
		t.Fatal(err)
	}
	if work.Kind != "local" || work.Name != "Work" || work.Color != "#4f46e5" || !work.Visible {
		t.Fatalf("unexpected work book: %+v", work)
	}
	updated, err := e.svc.UpdateCalendarBook(BookInput{ID: work.ID, Name: "Job", Color: "#2856b8", Visible: false})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Job" || updated.Visible || updated.Color != "#2856b8" {
		t.Fatalf("update failed: %+v", updated)
	}
	if _, err := e.svc.UpdateCalendarBook(BookInput{ID: 99999, Name: "X", Color: "#000000", Visible: true}); err == nil {
		t.Fatal("expected missing book update to fail")
	}
	if err := e.svc.DeleteCalendarBook(work.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.DeleteCalendarBook(work.ID); err == nil {
		t.Fatal("expected deleting missing book to fail")
	}
}

func TestEventCRUDValidationAndLinks(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	svc.SetLinkDirectory(stubDirectory{labels: map[string]string{"projects:5": "Website Redesign"}})

	base := EventInput{
		BookID:          e.personal.ID,
		Title:           "  Team standup  ",
		StartAt:         localRFC(2026, 1, 5, 9, 0),
		EndAt:           localRFC(2026, 1, 5, 9, 30),
		Location:        "Room 2",
		ReminderMinutes: []int{30, 5, 30, 0},
		Links:           []EventLinkInput{{Module: "projects", EntityID: 5}},
	}
	if _, err := svc.CreateEvent(EventInput{BookID: e.personal.ID, Title: " "}); err == nil {
		t.Fatal("expected empty title to fail")
	}
	if _, err := svc.CreateEvent(EventInput{BookID: e.personal.ID, Title: "X", StartAt: base.StartAt, EndAt: base.StartAt}); err == nil {
		t.Fatal("expected end equal to start to fail")
	}
	if _, err := svc.CreateEvent(EventInput{BookID: e.personal.ID, Title: "X", StartAt: base.StartAt, EndAt: base.EndAt, Color: "red"}); err == nil {
		t.Fatal("expected bad color to fail")
	}
	if _, err := svc.CreateEvent(EventInput{BookID: e.personal.ID, Title: "X", StartAt: base.StartAt, EndAt: base.EndAt, ReminderMinutes: []int{-1}}); err == nil {
		t.Fatal("expected negative reminder to fail")
	}
	if _, err := svc.CreateEvent(EventInput{BookID: e.personal.ID, Title: "X", StartAt: base.StartAt, EndAt: base.EndAt, RRule: "FREQ=HOURLY"}); err == nil {
		t.Fatal("expected unsupported repeat frequency to fail")
	}
	if _, err := svc.CreateEvent(EventInput{BookID: e.personal.ID, Title: "X", StartAt: base.StartAt, EndAt: base.EndAt, Links: []EventLinkInput{{Module: "bogus", EntityID: 1}}}); err == nil {
		t.Fatal("expected unsupported link module to fail")
	}
	if _, err := svc.CreateEvent(EventInput{BookID: 9999, Title: "X", StartAt: base.StartAt, EndAt: base.EndAt}); err == nil {
		t.Fatal("expected missing book to fail")
	}

	ev, err := svc.CreateEvent(base)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Title != "Team standup" || ev.Source != "local" || ev.UID == "" || ev.BookName != "Personal" || ev.Color != defaultBookColor {
		// ev.Color is the stored override; BookColor carries the book color.
		if ev.Title != "Team standup" || ev.Source != "local" || ev.UID == "" || ev.BookName != "Personal" || ev.BookColor != defaultBookColor {
			t.Fatalf("unexpected event: %+v", ev)
		}
	}
	if len(ev.ReminderMinutes) != 3 || ev.ReminderMinutes[0] != 0 || ev.ReminderMinutes[1] != 5 || ev.ReminderMinutes[2] != 30 {
		t.Fatalf("expected sorted unique reminders, got %v", ev.ReminderMinutes)
	}
	if len(ev.Links) != 1 || ev.Links[0].Label != "Website Redesign" || !ev.Links[0].Found {
		t.Fatalf("link label not resolved: %+v", ev.Links)
	}

	// Occurrence listing carries links and computed book metadata.
	occs, err := svc.ListEvents(EventFilter{Start: "2026-01-05", End: "2026-01-06"})
	if err != nil || len(occs) != 1 {
		t.Fatalf("expected one occurrence, got %d (%v)", len(occs), err)
	}
	if occs[0].EventID != ev.ID || occs[0].Title != "Team standup" || len(occs[0].Links) != 1 || occs[0].BookColor != defaultBookColor {
		t.Fatalf("unexpected occurrence: %+v", occs[0])
	}

	in := EventInput{
		ID:              ev.ID,
		BookID:          e.personal.ID,
		Title:           "Standup updated",
		StartAt:         localRFC(2026, 1, 5, 10, 0),
		EndAt:           localRFC(2026, 1, 5, 10, 15),
		Description:     "New notes",
		Links:           []EventLinkInput{{Module: "todos", EntityID: 7}},
		ReminderMinutes: []int{5},
	}
	upd, err := svc.UpdateEvent(in)
	if err != nil {
		t.Fatal(err)
	}
	if upd.Title != "Standup updated" || upd.Description != "New notes" || upd.StartAt != localRFC(2026, 1, 5, 10, 0) {
		t.Fatalf("update failed: %+v", upd)
	}
	if len(upd.Links) != 1 || upd.Links[0].Module != "todos" || upd.Links[0].Label != "#7" || upd.Links[0].Found {
		t.Fatalf("expected unresolved fallback label, got %+v", upd.Links)
	}
	if err := svc.DeleteEvent(ev.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetEvent(ev.ID); err == nil {
		t.Fatal("expected deleted event to be missing")
	}
}

func TestEventCategoriesAndYearlyBirthday(t *testing.T) {
	e := newEnv(t)
	svc := e.svc

	plain, err := svc.CreateEvent(EventInput{
		BookID: e.personal.ID, Title: "Lunch", Category: "   ",
		StartAt: localRFC(2026, 4, 2, 12, 0), EndAt: localRFC(2026, 4, 2, 13, 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	if plain.Category != defaultCategory {
		t.Fatalf("expected default category %q, got %q", defaultCategory, plain.Category)
	}
	if _, err := svc.CreateEvent(EventInput{
		BookID: e.personal.ID, Title: "Too long", Category: strings.Repeat("x", maxEventCategory+1),
		StartAt: localRFC(2026, 4, 2, 12, 0), EndAt: localRFC(2026, 4, 2, 13, 0),
	}); err == nil {
		t.Fatal("expected overlong category to fail")
	}

	birthday, err := svc.CreateEvent(EventInput{
		BookID: e.personal.ID, Title: "Sara's birthday", Category: "  Birthday  ", AllDay: true,
		StartAt: "1992-05-10", EndAt: "1992-05-10",
		RRule: "FREQ=YEARLY;INTERVAL=1", ReminderMinutes: []int{1440},
	})
	if err != nil {
		t.Fatal(err)
	}
	if birthday.Category != "Birthday" || !strings.Contains(birthday.RRule, "FREQ=YEARLY") {
		t.Fatalf("unexpected birthday event: %+v", birthday)
	}

	occs, err := svc.ListEvents(EventFilter{Start: "2026-05-01", End: "2026-05-15", Category: "birthday"})
	if err != nil {
		t.Fatal(err)
	}
	if len(occs) != 1 || occs[0].Title != "Sara's birthday" || occs[0].Category != "Birthday" {
		t.Fatalf("expected one birthday occurrence, got %+v", occs)
	}
	if occs[0].StartAt != localRFC(2026, 5, 10, 0, 0) {
		t.Fatalf("expected birthday occurrence on 2026-05-10, got %s", occs[0].StartAt)
	}
	occs, err = svc.ListEvents(EventFilter{Start: "2027-05-01", End: "2027-05-15", Category: "Birthday"})
	if err != nil {
		t.Fatal(err)
	}
	if len(occs) != 1 || occs[0].StartAt != localRFC(2027, 5, 10, 0, 0) {
		t.Fatalf("expected birthday to repeat in 2027, got %+v", occs)
	}

	// Category search and update carry through to occurrences.
	occs, err = svc.ListEvents(EventFilter{Start: "2026-04-01", End: "2026-04-03", Search: "lunch"})
	if err != nil || len(occs) != 1 || occs[0].Category != defaultCategory {
		t.Fatalf("expected default category occurrence, got %+v (%v)", occs, err)
	}
	updated, err := svc.UpdateEvent(EventInput{
		ID: plain.ID, BookID: e.personal.ID, Title: "Lunch", Category: "  Family   meal ",
		StartAt: plain.StartAt, EndAt: plain.EndAt,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Category != "Family meal" {
		t.Fatalf("category not normalized on update: %q", updated.Category)
	}
	occs, err = svc.ListEvents(EventFilter{Start: "2026-04-01", End: "2026-04-03", Category: "family meal"})
	if err != nil || len(occs) != 1 || occs[0].Category != "Family meal" {
		t.Fatalf("expected updated category occurrence, got %+v (%v)", occs, err)
	}
}

func TestAllDayAndRepeatExpansion(t *testing.T) {
	e := newEnv(t)
	svc := e.svc

	// All-day end date is inclusive in input and stored as exclusive midnight.
	allDay, err := svc.CreateEvent(EventInput{
		BookID: e.personal.ID, Title: "Conference", AllDay: true,
		StartAt: "2026-02-10", EndAt: "2026-02-12",
	})
	if err != nil {
		t.Fatal(err)
	}
	startLocal, _ := time.ParseInLocation(dateLayout, "2026-02-10", time.Local)
	endLocal, _ := time.ParseInLocation(dateLayout, "2026-02-13", time.Local)
	if allDay.StartAt != startLocal.UTC().Format(time.RFC3339) || allDay.EndAt != endLocal.UTC().Format(time.RFC3339) {
		t.Fatalf("unexpected all-day bounds: %+v", allDay)
	}

	daily, err := svc.CreateEvent(EventInput{
		BookID: e.personal.ID, Title: "Daily", StartAt: localRFC(2026, 1, 5, 9, 0), EndAt: localRFC(2026, 1, 5, 10, 0),
		RRule: "FREQ=DAILY;INTERVAL=1;COUNT=3",
	})
	if err != nil {
		t.Fatal(err)
	}
	occs, err := svc.ListEvents(EventFilter{Start: "2026-01-01", End: "2026-01-10", BookIDs: []int64{e.personal.ID}, Search: "Daily"})
	if err != nil {
		t.Fatal(err)
	}
	if len(occs) != 3 {
		t.Fatalf("expected 3 daily occurrences, got %d", len(occs))
	}
	for i, wantDay := range []int{5, 6, 7} {
		want := localRFC(2026, 1, wantDay, 9, 0)
		if occs[i].StartAt != want || occs[i].EventID != daily.ID {
			t.Fatalf("daily occurrence %d: got %+v want start %s", i, occs[i], want)
		}
	}

	// Weekly on Mon/Wed with count; Jan 5 2026 is a Monday.
	weekly, err := svc.CreateEvent(EventInput{
		BookID: e.personal.ID, Title: "Weekly", StartAt: localRFC(2026, 1, 5, 8, 0), EndAt: localRFC(2026, 1, 5, 8, 45),
		RRule: "FREQ=WEEKLY;INTERVAL=1;BYDAY=MO,WE;COUNT=4",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(weekly.RRule, "BYDAY=MO,WE") || !strings.Contains(weekly.RRule, "COUNT=4") || weekly.RRuleUntil != "" {
		t.Fatalf("unexpected canonical weekly rule: %q", weekly.RRule)
	}
	occs, err = svc.ListEvents(EventFilter{Start: "2026-01-01", End: "2026-01-20", Search: "Weekly"})
	if err != nil {
		t.Fatal(err)
	}
	wantDays := []int{5, 7, 12, 14}
	if len(occs) != len(wantDays) {
		t.Fatalf("expected %d weekly occurrences, got %d", len(wantDays), len(occs))
	}
	for i, d := range wantDays {
		if occs[i].StartAt != localRFC(2026, 1, d, 8, 0) {
			t.Fatalf("weekly occurrence %d: got %s want day %d", i, occs[i].StartAt, d)
		}
	}

	// Weekly without BYDAY defaults to the event's weekday.
	defaultWeekly, err := svc.CreateEvent(EventInput{
		BookID: e.personal.ID, Title: "Default weekly", StartAt: localRFC(2026, 1, 6, 11, 0), EndAt: localRFC(2026, 1, 6, 12, 0),
		RRule: "FREQ=WEEKLY;INTERVAL=2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(defaultWeekly.RRule, "BYDAY=TU") {
		t.Fatalf("expected default BYDAY=TU, got %q", defaultWeekly.RRule)
	}
	occs, _ = svc.ListEvents(EventFilter{Start: "2026-01-01", End: "2026-01-31", Search: "Default weekly"})
	if len(occs) != 2 || occs[0].StartAt != localRFC(2026, 1, 6, 11, 0) || occs[1].StartAt != localRFC(2026, 1, 20, 11, 0) {
		t.Fatalf("unexpected interval weekly occurrences: %+v", occs)
	}

	// Monthly repeat and UNTIL date.
	monthly, err := svc.CreateEvent(EventInput{
		BookID: e.personal.ID, Title: "Rent", StartAt: localRFC(2026, 1, 15, 12, 0), EndAt: localRFC(2026, 1, 15, 12, 30),
		RRule: "FREQ=MONTHLY;INTERVAL=1", RRuleUntil: "2026-03-15",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(monthly.RRule, "UNTIL=20260315") || monthly.RRuleUntil != "2026-03-15" {
		t.Fatalf("unexpected monthly rule: %q until=%q", monthly.RRule, monthly.RRuleUntil)
	}
	occs, _ = svc.ListEvents(EventFilter{Start: "2026-01-01", End: "2026-12-31", Search: "Rent"})
	if len(occs) != 3 || occs[2].StartAt != localRFC(2026, 3, 15, 12, 0) {
		t.Fatalf("expected Jan/Feb/Mar monthly occurrences, got %+v", occs)
	}

	// Monthly on the 31st skips months without that day.
	if _, err := svc.CreateEvent(EventInput{
		BookID: e.personal.ID, Title: "Month end", StartAt: localRFC(2026, 1, 31, 9, 0), EndAt: localRFC(2026, 1, 31, 10, 0),
		RRule: "FREQ=MONTHLY;INTERVAL=1;COUNT=3",
	}); err != nil {
		t.Fatal(err)
	}
	occs, _ = svc.ListEvents(EventFilter{Start: "2026-01-01", End: "2026-06-30", Search: "Month end"})
	if len(occs) != 3 || occs[1].StartAt != localRFC(2026, 3, 31, 9, 0) || occs[2].StartAt != localRFC(2026, 5, 31, 9, 0) {
		t.Fatalf("expected Jan/Mar/May 31 occurrences, got %+v", occs)
	}

	// Range clipping: a multi-day all-day event overlaps the queried day.
	occs, _ = svc.ListEvents(EventFilter{Start: "2026-02-11", End: "2026-02-12", Search: "Conference"})
	if len(occs) != 1 || !occs[0].AllDay {
		t.Fatalf("expected all-day occurrence on Feb 11, got %+v", occs)
	}
}

func TestListEventsVisibilityAndSearch(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	hidden, err := svc.CreateCalendarBook(BookInput{Name: "Hidden", Color: "#2856b8", Visible: false})
	if err != nil {
		t.Fatal(err)
	}
	visibleEv, err := svc.CreateEvent(EventInput{
		BookID: e.personal.ID, Title: "Dentist", Location: "Clinic",
		StartAt: localRFC(2026, 3, 2, 14, 0), EndAt: localRFC(2026, 3, 2, 15, 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateEvent(EventInput{
		BookID: hidden.ID, Title: "Secret", StartAt: localRFC(2026, 3, 2, 9, 0), EndAt: localRFC(2026, 3, 2, 10, 0),
	}); err != nil {
		t.Fatal(err)
	}
	occs, err := svc.ListEvents(EventFilter{Start: "2026-03-01", End: "2026-03-04"})
	if err != nil {
		t.Fatal(err)
	}
	if len(occs) != 1 || occs[0].Title != "Dentist" {
		t.Fatalf("hidden book event should be excluded: %+v", occs)
	}
	occs, err = svc.ListEvents(EventFilter{Start: "2026-03-01", End: "2026-03-04", IncludeHidden: true})
	if err != nil || len(occs) != 2 {
		t.Fatalf("expected both events with IncludeHidden, got %d (%v)", len(occs), err)
	}
	occs, err = svc.ListEvents(EventFilter{Start: "2026-03-01", End: "2026-03-04", Search: "clinic"})
	if err != nil || len(occs) != 1 || occs[0].EventID != visibleEv.ID {
		t.Fatalf("search by location failed: %+v (%v)", occs, err)
	}
	occs, err = svc.ListEvents(EventFilter{Start: "2026-03-01", End: "2026-03-04", BookIDs: []int64{hidden.ID}})
	if err != nil || len(occs) != 0 {
		t.Fatalf("hidden book filter should still exclude hidden: %+v (%v)", occs, err)
	}
	if _, err := svc.ListEvents(EventFilter{Start: "2026-03-04", End: "2026-03-01"}); err == nil {
		t.Fatal("expected reversed range to fail")
	}

	// Deleting a book cascades its events.
	if err := svc.DeleteCalendarBook(e.personal.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetEvent(visibleEv.ID); err == nil {
		t.Fatal("expected event to be deleted with its book")
	}
}

func TestRemindersFireOnce(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	start := time.Now().Add(-time.Minute)
	ev, err := svc.CreateEvent(EventInput{
		BookID:          e.personal.ID,
		Title:           "Call Alex",
		StartAt:         start.In(time.Local).Format("2006-01-02T15:04:05"),
		EndAt:           start.Add(time.Hour).In(time.Local).Format("2006-01-02T15:04:05"),
		ReminderMinutes: []int{0, 15},
	})
	if err != nil {
		t.Fatal(err)
	}
	fired := []Reminder{}
	svc.SetReminderHook(func(r Reminder) { fired = append(fired, r) })
	svc.checkReminders()
	if len(fired) != 2 {
		t.Fatalf("expected 2 reminders fired, got %+v", fired)
	}
	for _, r := range fired {
		if r.EventID != ev.ID || r.Title != "Call Alex" {
			t.Fatalf("unexpected reminder: %+v", r)
		}
	}
	svc.checkReminders()
	if len(fired) != 2 {
		t.Fatalf("reminders should fire once, got %d", len(fired))
	}
	// Changing only the title must not reset already-fired reminders.
	if _, err := svc.UpdateEvent(EventInput{
		ID: ev.ID, BookID: e.personal.ID, Title: "Call Alex B",
		StartAt:         start.In(time.Local).Format("2006-01-02T15:04:05"),
		EndAt:           start.Add(time.Hour).In(time.Local).Format("2006-01-02T15:04:05"),
		ReminderMinutes: []int{0, 15},
	}); err != nil {
		t.Fatal(err)
	}
	svc.checkReminders()
	if len(fired) != 2 {
		t.Fatalf("title-only edit refired reminders: %+v", fired)
	}
}

func TestICSParseAndSync(t *testing.T) {
	var etagHits int32
	feed := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//EN
BEGIN:VEVENT
UID:evt-1
SUMMARY:Team Sync
DESCRIPTION:Line one\nLine two
LOCATION:Room A
CATEGORIES:Work
DTSTART:20260105T140000Z
DTEND:20260105T150000Z
RRULE:FREQ=WEEKLY;INTERVAL=1;BYDAY=MO,WE;COUNT=4
BEGIN:VALARM
ACTION:DISPLAY
TRIGGER:-PT15M
END:VALARM
END:VEVENT
BEGIN:VEVENT
UID:evt-2
SUMMARY:Holiday
DTSTART;VALUE=DATE:20260110
DTEND;VALUE=DATE:20260111
END:VEVENT
END:VCALENDAR
`
	var mode int32 = 200
	var body atomic.Value
	body.Store(feed)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.LoadInt32(&mode) == 500 {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		if r.Header.Get("If-None-Match") == `"v1"` {
			atomic.AddInt32(&etagHits, 1)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Content-Type", "text/calendar")
		_, _ = w.Write([]byte(body.Load().(string)))
	}))
	defer server.Close()

	e := newEnv(t)
	svc := e.svc
	if _, err := svc.AddICSSubscription(ICSSubscriptionInput{Name: "Bad", URL: "ftp://example.com/cal.ics"}); err == nil {
		t.Fatal("expected non-http URL to fail")
	}
	if _, err := svc.AddICSSubscription(ICSSubscriptionInput{Name: "Bad", URL: server.URL, RefreshMinutes: 1}); err == nil {
		t.Fatal("expected too-small refresh interval to fail")
	}
	book, err := svc.AddICSSubscription(ICSSubscriptionInput{Name: "Team", Color: "#b83a6b", URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if book.Kind != "ics" || book.Subscription == nil || book.Subscription.RefreshMinutes != 60 ||
		book.Subscription.LastSyncedAt == "" || book.Subscription.LastError != "" || book.Subscription.ETag != `"v1"` {
		t.Fatalf("unexpected ICS book after add: %+v sub=%+v", book, book.Subscription)
	}

	occs, err := svc.ListEvents(EventFilter{Start: "2026-01-05", End: "2026-01-20"})
	if err != nil {
		t.Fatal(err)
	}
	// Four weekly syncs plus the all-day holiday.
	if len(occs) != 5 {
		t.Fatalf("expected 5 ICS occurrences, got %d: %+v", len(occs), occs)
	}
	var syncOcc *EventOccurrence
	var holiday *EventOccurrence
	for i := range occs {
		switch occs[i].Title {
		case "Team Sync":
			if syncOcc == nil {
				syncOcc = &occs[i]
			}
		case "Holiday":
			holiday = &occs[i]
		}
	}
	if syncOcc == nil || syncOcc.Source != "ics" || syncOcc.BookKind != "ics" || syncOcc.Location != "Room A" ||
		syncOcc.Category != "Work" || !strings.Contains(syncOcc.Description, "Line one\nLine two") || len(syncOcc.ReminderMinutes) != 1 || syncOcc.ReminderMinutes[0] != 15 {
		t.Fatalf("unexpected ICS event: %+v", syncOcc)
	}
	if holiday == nil || !holiday.AllDay || holiday.Category != defaultCategory || holiday.StartAt != localRFC(2026, 1, 10, 0, 0) || holiday.EndAt != localRFC(2026, 1, 11, 0, 0) {
		t.Fatalf("unexpected all-day ICS event: %+v", holiday)
	}

	// ICS events are read-only.
	if _, err := svc.CreateEvent(EventInput{BookID: book.ID, Title: "Nope", StartAt: localRFC(2026, 1, 5, 9, 0), EndAt: localRFC(2026, 1, 5, 10, 0)}); err == nil {
		t.Fatal("expected create in ICS book to fail")
	}
	icsEvent, err := svc.GetEvent(syncOcc.EventID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateEvent(EventInput{ID: icsEvent.ID, BookID: book.ID, Title: "Changed", StartAt: icsEvent.StartAt, EndAt: icsEvent.EndAt}); err == nil {
		t.Fatal("expected update of ICS event to fail")
	}
	if err := svc.DeleteEvent(icsEvent.ID); err == nil {
		t.Fatal("expected delete of ICS event to fail")
	}

	// Second sync sends If-None-Match and keeps events on 304.
	if _, err := svc.SyncICSSubscription(book.ID); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&etagHits) != 1 {
		t.Fatalf("expected one conditional GET, got %d", etagHits)
	}
	occs, _ = svc.ListEvents(EventFilter{Start: "2026-01-05", End: "2026-01-20"})
	if len(occs) != 5 {
		t.Fatalf("304 sync should keep events, got %d", len(occs))
	}

	// A failed sync records last_error and keeps existing events.
	atomic.StoreInt32(&mode, 500)
	if _, err := svc.SyncICSSubscription(book.ID); err == nil {
		t.Fatal("expected sync failure")
	}
	books, _ := svc.ListCalendarBooks()
	var refreshed *CalendarBook
	for i := range books {
		if books[i].ID == book.ID {
			refreshed = &books[i]
		}
	}
	if refreshed == nil || refreshed.Subscription == nil || refreshed.Subscription.LastError == "" {
		t.Fatalf("expected last_error to be stored: %+v", refreshed)
	}
	occs, _ = svc.ListEvents(EventFilter{Start: "2026-01-05", End: "2026-01-20"})
	if len(occs) != 5 {
		t.Fatalf("failed sync should keep events, got %d", len(occs))
	}

	// Recover with a new feed body and ETag; removed events disappear while
	// kept UIDs retain their row IDs.
	atomic.StoreInt32(&mode, 200)
	body.Store(strings.ReplaceAll(strings.ReplaceAll(feed, "evt-1", "evt-new"), "COUNT=4", "COUNT=1"))
	updated, err := svc.UpdateICSSubscription(ICSSubscriptionUpdateInput{
		BookID: book.ID, Name: "Team Calendar", Color: "#0f7a7a", Visible: false,
		URL: server.URL + "?v=2", RefreshMinutes: 30,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Team Calendar" || updated.Visible || updated.Subscription == nil || updated.Subscription.RefreshMinutes != 30 || updated.Subscription.LastError != "" {
		t.Fatalf("unexpected updated ICS book: %+v sub=%+v", updated, updated.Subscription)
	}
	// Book is hidden now, so request IncludeHidden to inspect synced events.
	occs, _ = svc.ListEvents(EventFilter{Start: "2026-01-05", End: "2026-01-20", IncludeHidden: true})
	if len(occs) != 2 {
		t.Fatalf("expected 2 events after refresh (one sync + holiday), got %d: %+v", len(occs), occs)
	}
	var holidayAfter *EventOccurrence
	for i := range occs {
		if occs[i].Title == "Holiday" {
			holidayAfter = &occs[i]
		}
	}
	if holidayAfter == nil || holidayAfter.EventID != holiday.EventID {
		t.Fatalf("kept ICS event should preserve its row id: before %d after %+v", holiday.EventID, holidayAfter)
	}
	if err := svc.DeleteCalendarBook(book.ID); err != nil {
		t.Fatal(err)
	}
}
