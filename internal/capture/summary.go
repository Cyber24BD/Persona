package capture

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Summarize builds the one-line human preview shown under the capture input.
func Summarize(p Parsed, now time.Time) string {
	switch p.Kind {
	case KindEvent:
		parts := []string{"Event", eventWhenText(p, now)}
		if rr := rruleLabel(p.RRule); rr != "" {
			parts = append(parts, rr)
		}
		if len(p.ReminderMinutes) > 0 {
			m := p.ReminderMinutes[0]
			if m == 0 {
				parts = append(parts, "reminder at start")
			} else {
				parts = append(parts, fmt.Sprintf("reminder %d min before", m))
			}
		}
		if p.BookName != "" {
			parts = append(parts, p.BookName)
		}
		return strings.Join(parts, " · ")
	case KindHabit:
		parts := []string{"Habit"}
		switch p.TargetType {
		case "weekly":
			parts = append(parts, fmt.Sprintf("%d×/week", p.TimesPerWeek))
		case "duration":
			parts = append(parts, fmt.Sprintf("%d min/day", int(p.TargetValue)))
		case "count":
			parts = append(parts, fmt.Sprintf("%d %s/day", int(p.TargetValue), p.Unit))
		default:
			parts = append(parts, "daily check")
		}
		if p.ReminderTime != "" {
			parts = append(parts, "reminder "+p.ReminderTime)
		}
		return strings.Join(parts, " · ")
	case KindGoal:
		parts := []string{"Goal"}
		if p.DueDate != "" {
			parts = append(parts, "target "+friendlyDate(p.DueDate, now))
		}
		if len(p.Tags) > 0 {
			tags := make([]string, len(p.Tags))
			for i, t := range p.Tags {
				tags[i] = "#" + t
			}
			parts = append(parts, strings.Join(tags, " "))
		}
		return strings.Join(parts, " · ")
	case KindNote:
		words := len(strings.Fields(p.BodyMD))
		title := p.Title
		if title == "" {
			title = "Untitled note"
		}
		if words > 0 {
			return fmt.Sprintf("Note · %s · %d words", title, words+len(strings.Fields(p.Title)))
		}
		return "Note · " + title
	default:
		parts := []string{"Todo"}
		if p.DueDate != "" {
			due := "due " + friendlyDate(p.DueDate, now)
			if p.DueTime != "" {
				due += " " + p.DueTime
			}
			parts = append(parts, due)
		}
		switch p.Priority {
		case 1:
			parts = append(parts, "low priority")
		case 2:
			parts = append(parts, "medium priority")
		case 3:
			parts = append(parts, "high priority")
		case 4:
			parts = append(parts, "urgent")
		}
		if p.Repeat != "" && p.Repeat != "none" {
			parts = append(parts, "repeats "+p.Repeat)
		}
		if p.ReminderAt != "" {
			parts = append(parts, "reminder set")
		}
		if len(p.Tags) > 0 {
			tags := make([]string, len(p.Tags))
			for i, t := range p.Tags {
				tags[i] = "#" + t
			}
			parts = append(parts, strings.Join(tags, " "))
		}
		return strings.Join(parts, " · ")
	}
}

func eventWhenText(p Parsed, now time.Time) string {
	loc := now.Location()
	start, err := time.Parse(time.RFC3339, p.StartAt)
	if err != nil {
		return "scheduled"
	}
	startLocal := start.In(loc)
	dateKey := startLocal.Format("2006-01-02")
	if p.AllDay {
		return friendlyDate(dateKey, now) + " · all day"
	}
	end, err := time.Parse(time.RFC3339, p.EndAt)
	endText := ""
	if err == nil {
		endLocal := end.In(loc)
		if endLocal.Format("2006-01-02") == dateKey {
			endText = endLocal.Format("15:04")
		} else {
			endText = friendlyDate(endLocal.Format("2006-01-02"), now) + " " + endLocal.Format("15:04")
		}
	}
	if endText != "" {
		return friendlyDate(dateKey, now) + " " + startLocal.Format("15:04") + "–" + endText
	}
	return friendlyDate(dateKey, now) + " " + startLocal.Format("15:04")
}

func friendlyDate(dateKey string, now time.Time) string {
	loc := now.Location()
	t, err := time.ParseInLocation("2006-01-02", dateKey, loc)
	if err != nil {
		return dateKey
	}
	today := dayStart(now.In(loc), loc)
	todayKey := today.Format("2006-01-02")
	switch dateKey {
	case todayKey:
		return "today"
	case today.AddDate(0, 0, 1).Format("2006-01-02"):
		return "tomorrow"
	case today.AddDate(0, 0, -1).Format("2006-01-02"):
		return "yesterday"
	default:
		return t.Format("Mon, Jan 2")
	}
}

func rruleLabel(rrule string) string {
	if strings.TrimSpace(rrule) == "" {
		return ""
	}
	var freq string
	interval := 1
	byDay := ""
	for _, part := range strings.Split(rrule, ";") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch strings.ToUpper(strings.TrimSpace(kv[0])) {
		case "FREQ":
			freq = strings.ToLower(strings.TrimSpace(kv[1]))
		case "INTERVAL":
			if n, err := strconv.Atoi(strings.TrimSpace(kv[1])); err == nil && n > 0 {
				interval = n
			}
		case "BYDAY":
			byDay = strings.TrimSpace(kv[1])
		}
	}
	if freq == "" {
		return ""
	}
	label := ""
	suffix := ""
	switch freq {
	case "daily":
		label, suffix = "day", "days"
	case "weekly":
		label, suffix = "week", "weeks"
	case "monthly":
		label, suffix = "month", "months"
	default:
		return ""
	}
	if byDay != "" && freq == "weekly" {
		names := map[string]string{"MO": "Mon", "TU": "Tue", "WE": "Wed", "TH": "Thu", "FR": "Fri", "SA": "Sat", "SU": "Sun"}
		codes := strings.Split(byDay, ",")
		labels := make([]string, 0, len(codes))
		for _, c := range codes {
			if name, ok := names[strings.ToUpper(strings.TrimSpace(c))]; ok {
				labels = append(labels, name)
			}
		}
		if len(labels) > 0 {
			if interval > 1 {
				return fmt.Sprintf("every %d weeks on %s", interval, strings.Join(labels, ", "))
			}
			if len(labels) == 5 && strings.Join(labels, ",") == "Mon,Tue,Wed,Thu,Fri" {
				return "every weekday"
			}
			return "every " + strings.Join(labels, ", ")
		}
	}
	if interval == 1 {
		return "repeats " + label + "ly"
	}
	return fmt.Sprintf("every %d %s", interval, suffix)
}
