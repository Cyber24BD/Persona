package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"persona/internal/ai"
	"persona/internal/app"
	"persona/internal/modules/journal"
)

const (
	automationNotifyRunes = 220
	// journalBodyLimit mirrors the journal module's reflection limit. Drafts
	// preserve the user's own reflection and only trim the appended automation
	// section when space runs out.
	journalBodyLimit     = 100000
	minJournalDraftRunes = 200
	journalTruncatedMark = "\n\n_(truncated)_"
)

// wireAutomationHooks connects AI automation results to native notifications
// and journal drafts through the shared app services.
func wireAutomationHooks(rt *app.Runtime) {
	rt.AI.SetAutomationResultHook(func(r ai.AutomationResult) {
		if !r.DeliverNotification {
			return
		}
		msg := automationNotificationText(r)
		if msg == "" {
			return
		}
		emitReminder(ReminderEvent{
			Module:   "automation",
			EntityID: r.AutomationID,
			Title:    automationNotificationTitle(r.AutomationName),
			Message:  msg,
			DueDate:  r.Run.RunDate,
		})
	})
	rt.AI.SetJournalDraftHook(func(date, title, body string) error {
		return saveAutomationJournalDraft(rt.Journal, date, title, body)
	})
}

// cleanPlainLine flattens control characters and whitespace into single
// spaces so notification/journal headings stay plain single-line text.
func cleanPlainLine(text string) string {
	text = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, text)
	return strings.Join(strings.Fields(text), " ")
}

func automationNotificationTitle(title string) string {
	clean := cleanPlainLine(title)
	if clean == "" {
		return "Automation"
	}
	if utf8.RuneCountInString(clean) > 120 {
		clean = string([]rune(clean)[:120])
	}
	return clean
}

// automationNotificationText converts a finished automation run into a concise
// plain notification body.
func automationNotificationText(r ai.AutomationResult) string {
	text := strings.TrimSpace(r.Run.OutputMD)
	if r.Run.Status != "ok" || text == "" {
		text = strings.TrimSpace(r.Run.Error)
	}
	if text == "" {
		return ""
	}
	// Collapse Markdown noise to a clean single line for notifications.
	lines := strings.Split(text, "\n")
	clean := make([]string, 0, 3)
	for _, line := range lines {
		line = strings.TrimSpace(strings.TrimLeft(line, "#>*-+` "))
		line = cleanPlainLine(line)
		if line == "" {
			continue
		}
		clean = append(clean, line)
		if len(clean) == 3 {
			break
		}
	}
	out := strings.Join(clean, " ")
	if utf8.RuneCountInString(out) > automationNotifyRunes {
		out = string([]rune(out)[:automationNotifyRunes]) + "…"
	}
	return out
}

// truncateRunesWithMarker cuts text to at most max runes, including the
// truncation marker, on rune boundaries.
func truncateRunesWithMarker(text string, max int, marker string) string {
	if max <= 0 {
		return ""
	}
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	runes := []rune(text)
	markerRunes := utf8.RuneCountInString(marker)
	if max <= markerRunes {
		return string(runes[:max])
	}
	return string(runes[:max-markerRunes]) + marker
}

// saveAutomationJournalDraft merges automation output into the day's journal
// entry without overwriting the user's existing reflection or fields. It keeps
// the user's reflection intact; when the entry is near the journal limit only
// the new automation section is truncated, and if there is not enough room the
// draft is refused with an error instead of silently dropping user content.
func saveAutomationJournalDraft(svc *journal.Service, date, title, body string) error {
	date = strings.TrimSpace(date)
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	body = strings.TrimSpace(body)
	if body == "" {
		body = "(the automation returned no text)"
	}
	title = cleanPlainLine(title)
	if title == "" {
		title = "AI automation"
	}

	var in journal.EntryInput
	existing, err := svc.GetEntryByDate(date)
	switch {
	case err == nil:
		in = journal.EntryInput{
			ID:           existing.ID,
			Date:         existing.Date,
			Title:        existing.Title,
			Mood:         existing.Mood,
			Energy:       existing.Energy,
			Gratitude:    existing.Gratitude,
			Highlights:   existing.Highlights,
			Challenges:   existing.Challenges,
			ReflectionMD: existing.ReflectionMD,
			Tags:         existing.Tags,
		}
	case errors.Is(err, journal.ErrNotFound):
		in = journal.EntryInput{Date: date}
	default:
		// Never fall back to a blank entry on lookup errors: SaveEntry upserts
		// by date and would wipe the existing entry's fields and tags.
		return fmt.Errorf("load journal draft: %w", err)
	}

	if strings.TrimSpace(in.Title) == "" {
		in.Title = title
	}
	section := "## " + title + "\n\n" + body
	prior := strings.TrimSpace(in.ReflectionMD)
	var merged string
	if prior == "" {
		merged = truncateRunesWithMarker(section, journalBodyLimit, journalTruncatedMark)
	} else {
		available := journalBodyLimit - utf8.RuneCountInString(prior) - 2 // "\n\n" separator
		if available < minJournalDraftRunes {
			return fmt.Errorf("the journal reflection for %s is full; automation draft was not saved", date)
		}
		section = truncateRunesWithMarker(section, available, journalTruncatedMark)
		merged = prior + "\n\n" + section
	}
	in.ReflectionMD = merged
	if _, err := svc.SaveEntry(in); err != nil {
		return fmt.Errorf("save journal draft: %w", err)
	}
	return nil
}
