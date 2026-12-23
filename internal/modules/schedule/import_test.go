package schedule

import (
	"strings"
	"testing"
	"time"
)

const sampleICS = "BEGIN:VCALENDAR\r\n" +
	"VERSION:2.0\r\n" +
	"PRODID:-//Test//Test//EN\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:test-event-1@example.com\r\n" +
	"DTSTART:20261224T150000Z\r\n" +
	"DTEND:20261224T160000Z\r\n" +
	"SUMMARY:Imported planning\r\n" +
	"DESCRIPTION:Line one\\nLine two\r\n" +
	"LOCATION:Room 1\r\n" +
	"CATEGORIES:Work\r\n" +
	"BEGIN:VALARM\r\n" +
	"ACTION:DISPLAY\r\n" +
	"TRIGGER:-PT15M\r\n" +
	"END:VALARM\r\n" +
	"END:VEVENT\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:test-event-2@example.com\r\n" +
	"DTSTART;VALUE=DATE:20261225\r\n" +
	"DTEND;VALUE=DATE:20261226\r\n" +
	"SUMMARY:Holiday\r\n" +
	"END:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

func TestImportICSIntoNewBookAndMerge(t *testing.T) {
	e := newEnv(t)
	res, err := e.svc.ImportICS(sampleICS, 0, "Imported Test", "#4f46e5")
	if err != nil {
		t.Fatal(err)
	}
	if res.BookID <= 0 || res.BookName != "Imported Test" || res.Created != 2 || res.Updated != 0 || res.Total != 2 || res.Skipped != 0 {
		t.Fatalf("import result = %+v", res)
	}
	books, _ := e.svc.ListCalendarBooks()
	foundBook := false
	for _, b := range books {
		if b.ID == res.BookID && b.Name == "Imported Test" && b.Kind == "local" {
			foundBook = true
		}
	}
	if !foundBook {
		t.Fatalf("new book not listed: %+v", books)
	}
	start := time.Date(2026, 12, 24, 0, 0, 0, 0, time.Local)
	end := start.AddDate(0, 0, 3)
	events, err := e.svc.ListEvents(EventFilter{Start: start.UTC().Format(time.RFC3339), End: end.UTC().Format(time.RFC3339), IncludeHidden: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("events = %+v", events)
	}
	foundAlarm := false
	for _, ev := range events {
		if ev.Title == "Imported planning" {
			if ev.Location != "Room 1" || ev.Category != "Work" || len(ev.ReminderMinutes) != 1 || ev.ReminderMinutes[0] != 15 {
				t.Fatalf("imported event fields = %+v", ev)
			}
			foundAlarm = true
		}
	}
	if !foundAlarm {
		t.Fatal("imported planning event not found")
	}
	// Re-importing updates the two events instead of creating duplicates.
	updatedICS := strings.Replace(sampleICS, "Imported planning", "Imported planning v2", 1)
	res2, err := e.svc.ImportICS(updatedICS, res.BookID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if res2.Created != 0 || res2.Updated != 2 {
		t.Fatalf("reimport result = %+v", res2)
	}
	events, _ = e.svc.ListEvents(EventFilter{Start: start.UTC().Format(time.RFC3339), End: end.UTC().Format(time.RFC3339), IncludeHidden: true})
	if len(events) != 2 {
		t.Fatalf("expected still 2 events, got %d", len(events))
	}
	// Empty or invalid input is rejected.
	if _, err := e.svc.ImportICS("", 0, "", ""); err == nil {
		t.Fatal("expected empty ICS error")
	}
	if _, err := e.svc.ImportICS("BEGIN:VEVENT\r\nEND:VEVENT", 0, "", ""); err == nil {
		t.Fatal("expected invalid calendar error")
	}
	if _, err := e.svc.ImportICS(sampleICS, 99999, "", ""); err == nil {
		t.Fatal("expected missing book error")
	}
}
