package schedule

import (
	"strings"
	"testing"
	"time"
)

func TestExportICSLocalEvents(t *testing.T) {
	e := newEnv(t)
	ev, err := e.svc.CreateEvent(EventInput{
		BookID:          e.personal.ID,
		Title:           "Design review, Q1; planning",
		Description:     "Line one\nLine two",
		Location:        "Room 4B",
		Category:        "Work",
		StartAt:         localRFC(2026, 12, 24, 15, 0),
		EndAt:           localRFC(2026, 12, 24, 16, 30),
		ReminderMinutes: []int{15},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateEvent(EventInput{
		BookID:  e.personal.ID,
		Title:   "Holiday",
		StartAt: localRFC(2026, 12, 25, 0, 0),
		EndAt:   localRFC(2026, 12, 25, 0, 0),
		AllDay:  true,
	}); err != nil {
		t.Fatal(err)
	}
	out, err := e.svc.ExportICS(0)
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 2 || !strings.HasSuffix(out.FileName, ".ics") {
		t.Fatalf("export = count %d file %q", out.Count, out.FileName)
	}
	content := out.Content
	for _, want := range []string{
		"BEGIN:VCALENDAR", "END:VCALENDAR", "VERSION:2.0", "PRODID:-//Persona",
		"BEGIN:VEVENT", "SUMMARY:Design review\\, Q1\\; planning",
		"DESCRIPTION:Line one\\nLine two", "LOCATION:Room 4B", "CATEGORIES:Work",
		"BEGIN:VALARM", "TRIGGER:-PT15M", "END:VALARM",
		"DTSTART;VALUE=DATE:20261225", "DTEND;VALUE=DATE:20261226",
		"SUMMARY:Holiday", "UID:", "DTSTAMP:",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("export missing %q\n%s", want, content)
		}
	}
	if !strings.Contains(content, "DTSTART:"+time.Date(2026, 12, 24, 15, 0, 0, 0, time.Local).UTC().Format("20060102T150405Z")) {
		t.Errorf("missing timed DTSTART:\n%s", content)
	}
	if _, err := e.svc.ExportICS(ev.BookID); err != nil {
		t.Fatalf("book export: %v", err)
	}
	// Every non-empty line must stay within RFC 5545's 75-octet folding limit.
	for _, line := range strings.Split(content, "\r\n") {
		if len(line) > 75 {
			t.Errorf("unfolded line too long: %q", line)
		}
	}
	if _, err := e.svc.ExportICS(9999); err == nil {
		t.Fatal("expected error for an unknown book")
	}
}

func TestICSFoldingAndEscaping(t *testing.T) {
	long := "A very long calendar title that should be folded because it easily exceeds seventy five octets in length with ünïcödé"
	folded := foldICSLine("SUMMARY:" + escapeICS(long))
	lines := strings.Split(folded, "\r\n")
	if len(lines) < 2 {
		t.Fatalf("expected folded lines, got %q", folded)
	}
	for _, line := range lines {
		if len(line) > 75 {
			t.Errorf("line length %d > 75: %q", len(line), line)
		}
	}
	if got := escapeICS(`a\b;c,d` + "\n" + "e"); got != `a\\b\;c\,d\ne` {
		t.Fatalf("escape = %q", got)
	}
}
