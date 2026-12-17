package schedule

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

type weekdayOffset int // Monday=0 .. Sunday=6

type rruleSpec struct {
	Freq          string // daily | weekly | monthly | yearly
	Interval      int
	ByDay         []time.Weekday
	Count         int
	HasCount      bool
	Until         time.Time
	HasUntil      bool
	UntilDateOnly bool
}

func weekdayOffsetOf(w time.Weekday) int {
	if w == time.Sunday {
		return 6
	}
	return int(w) - 1
}

func weekdayCode(w time.Weekday) string {
	switch w {
	case time.Monday:
		return "MO"
	case time.Tuesday:
		return "TU"
	case time.Wednesday:
		return "WE"
	case time.Thursday:
		return "TH"
	case time.Friday:
		return "FR"
	case time.Saturday:
		return "SA"
	default:
		return "SU"
	}
}

func parseWeekdayCode(raw string) (time.Weekday, bool) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "MO":
		return time.Monday, true
	case "TU":
		return time.Tuesday, true
	case "WE":
		return time.Wednesday, true
	case "TH":
		return time.Thursday, true
	case "FR":
		return time.Friday, true
	case "SA":
		return time.Saturday, true
	case "SU":
		return time.Sunday, true
	default:
		return time.Sunday, false
	}
}

// parseUntilValue accepts compact iCalendar values as well as ISO dates and
// datetimes. Date-only values are treated as the end of that local day.
func parseUntilValue(raw string) (time.Time, bool, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return time.Time{}, false, errors.New("repeat end date is empty")
	}
	allDigits := func(s string) bool {
		if s == "" {
			return false
		}
		for _, r := range s {
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	}
	if len(v) == 8 && allDigits(v) {
		t, err := time.ParseInLocation("20060102", v, time.Local)
		if err != nil {
			return time.Time{}, false, errors.New("repeat end date is invalid")
		}
		return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, time.Local), true, nil
	}
	if len(v) == 16 && v[8] == 'T' && strings.HasSuffix(v, "Z") {
		t, err := time.Parse("20060102T150405Z", v)
		if err != nil {
			return time.Time{}, false, errors.New("repeat end date is invalid")
		}
		return t.UTC(), false, nil
	}
	if len(v) == 15 && v[8] == 'T' {
		t, err := time.ParseInLocation("20060102T150405", v, time.Local)
		if err != nil {
			return time.Time{}, false, errors.New("repeat end date is invalid")
		}
		return t, false, nil
	}
	if len(v) == 10 {
		t, err := time.ParseInLocation("2006-01-02", v, time.Local)
		if err != nil {
			return time.Time{}, false, errors.New("repeat end date is invalid")
		}
		return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, time.Local), true, nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, v, time.Local); err == nil {
			return t, false, nil
		}
	}
	return time.Time{}, false, errors.New("repeat end date must be a date or date-time")
}

// parseRRule parses the subset of RFC 5545 RRULE used by Persona.
func parseRRule(raw string) (rruleSpec, error) {
	spec := rruleSpec{Interval: 1}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return spec, nil
	}
	for _, part := range strings.Split(raw, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			return spec, fmt.Errorf("invalid repeat rule part %q", part)
		}
		key := strings.ToUpper(strings.TrimSpace(kv[0]))
		val := strings.TrimSpace(kv[1])
		switch key {
		case "FREQ":
			spec.Freq = strings.ToLower(val)
		case "INTERVAL":
			n, err := strconv.Atoi(val)
			if err != nil || n <= 0 {
				return spec, errors.New("repeat interval must be a positive number")
			}
			if n > 999 {
				return spec, errors.New("repeat interval is too large")
			}
			spec.Interval = n
		case "BYDAY":
			seen := map[time.Weekday]bool{}
			for _, code := range strings.Split(val, ",") {
				// Ignore ordinal prefixes such as 1MO; Persona does not model
				// nth-weekday monthly rules.
				code = strings.TrimSpace(code)
				for len(code) > 2 {
					code = code[1:]
				}
				w, ok := parseWeekdayCode(code)
				if !ok {
					return spec, fmt.Errorf("invalid weekday %q in repeat rule", code)
				}
				if !seen[w] {
					seen[w] = true
					spec.ByDay = append(spec.ByDay, w)
				}
			}
			sort.Slice(spec.ByDay, func(i, j int) bool {
				return weekdayOffsetOf(spec.ByDay[i]) < weekdayOffsetOf(spec.ByDay[j])
			})
		case "COUNT":
			n, err := strconv.Atoi(val)
			if err != nil || n <= 0 {
				return spec, errors.New("repeat count must be a positive number")
			}
			if n > 10000 {
				return spec, errors.New("repeat count is too large")
			}
			spec.Count = n
			spec.HasCount = true
		case "UNTIL":
			t, dateOnly, err := parseUntilValue(val)
			if err != nil {
				return spec, err
			}
			spec.Until = t
			spec.HasUntil = true
			spec.UntilDateOnly = dateOnly
		case "WKST", "BYMONTHDAY", "BYMONTH", "BYSETPOS":
			// Accepted but not interpreted by the view expander.
		default:
			// Unknown RRULE extensions are ignored for forward compatibility.
		}
	}
	if spec.Freq == "" {
		return spec, errors.New("repeat rule needs FREQ")
	}
	switch spec.Freq {
	case "daily", "weekly", "monthly", "yearly":
	default:
		return spec, errors.New("repeat rule frequency must be daily, weekly, monthly or yearly")
	}
	if spec.Interval <= 0 {
		spec.Interval = 1
	}
	return spec, nil
}

func formatRRule(spec rruleSpec) string {
	parts := []string{"FREQ=" + strings.ToUpper(spec.Freq)}
	interval := spec.Interval
	if interval <= 0 {
		interval = 1
	}
	parts = append(parts, fmt.Sprintf("INTERVAL=%d", interval))
	if spec.Freq == "weekly" && len(spec.ByDay) > 0 {
		codes := make([]string, 0, len(spec.ByDay))
		for _, w := range spec.ByDay {
			codes = append(codes, weekdayCode(w))
		}
		parts = append(parts, "BYDAY="+strings.Join(codes, ","))
	}
	if spec.HasCount && spec.Count > 0 {
		parts = append(parts, fmt.Sprintf("COUNT=%d", spec.Count))
	}
	if spec.HasUntil && !spec.Until.IsZero() {
		if spec.UntilDateOnly {
			parts = append(parts, "UNTIL="+spec.Until.In(time.Local).Format("20060102"))
		} else {
			parts = append(parts, "UNTIL="+spec.Until.UTC().Format("20060102T150405Z"))
		}
	}
	return strings.Join(parts, ";")
}

func rruleUntilDate(spec rruleSpec) string {
	if !spec.HasUntil || spec.Until.IsZero() {
		return ""
	}
	if spec.UntilDateOnly {
		return spec.Until.In(time.Local).Format(dateLayout)
	}
	return spec.Until.In(time.Local).Format(dateLayout)
}

// normalizeRRule validates and canonicalizes a rule for an event starting at
// startLocal. rruleUntil (when set) overrides any UNTIL embedded in rrule.
func normalizeRRule(raw, untilRaw string, startLocal time.Time) (string, string, error) {
	raw = strings.TrimSpace(raw)
	if strings.EqualFold(raw, "none") {
		raw = ""
	}
	if raw == "" {
		return "", "", nil
	}
	spec, err := parseRRule(raw)
	if err != nil {
		return "", "", err
	}
	untilRaw = strings.TrimSpace(untilRaw)
	if untilRaw != "" {
		t, dateOnly, err := parseUntilValue(untilRaw)
		if err != nil {
			return "", "", err
		}
		spec.Until = t
		spec.HasUntil = true
		spec.UntilDateOnly = dateOnly
	}
	if spec.Freq == "weekly" {
		if len(spec.ByDay) == 0 {
			spec.ByDay = []time.Weekday{startLocal.Weekday()}
		}
	} else {
		spec.ByDay = nil
	}
	if spec.HasUntil && spec.Until.Before(startLocal) {
		return "", "", errors.New("repeat end must not be before the event start")
	}
	return formatRRule(spec), rruleUntilDate(spec), nil
}

// occurrenceTimes holds absolute start/end instants of one expanded instance.
type occurrenceTimes struct {
	Start time.Time
	End   time.Time
}

func sameLocalDate(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func daysBetweenLocal(start, end time.Time) int {
	a := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	b := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)
	return int(b.Sub(a).Hours() / 24)
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.Local).Day()
}

func combineLocalDate(baseLocal, date time.Time) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), baseLocal.Hour(), baseLocal.Minute(), baseLocal.Second(), baseLocal.Nanosecond(), time.Local)
}

// expandEvent returns all occurrence start/end times overlapping [from, to).
func expandEvent(baseStart, baseEnd time.Time, allDay bool, rrule string, from, to time.Time) []occurrenceTimes {
	out := []occurrenceTimes{}
	loc := time.Local
	startLocal := baseStart.In(loc)
	endLocal := baseEnd.In(loc)
	if !endLocal.After(startLocal) {
		return out
	}
	allDaySpan := 0
	if allDay {
		allDaySpan = daysBetweenLocal(startLocal, endLocal)
		if allDaySpan < 1 {
			allDaySpan = 1
		}
	}
	duration := baseEnd.Sub(baseStart)

	occEnd := func(occStart time.Time) time.Time {
		if allDay {
			l := occStart.In(loc)
			return time.Date(l.Year(), l.Month(), l.Day()+allDaySpan, 0, 0, 0, 0, loc).UTC()
		}
		return occStart.Add(duration).UTC()
	}

	addIfOverlap := func(occStart time.Time) {
		occEndT := occEnd(occStart)
		if occStart.Before(to) && occEndT.After(from) {
			out = append(out, occurrenceTimes{Start: occStart.UTC(), End: occEndT})
		}
	}

	if strings.TrimSpace(rrule) == "" {
		addIfOverlap(baseStart.In(loc))
		return out
	}
	spec, err := parseRRule(rrule)
	if err != nil || spec.Freq == "" {
		// An unreadable rule should not hide the master event entirely.
		addIfOverlap(baseStart.In(loc))
		return out
	}

	const maxIterations = 200000
	const maxOccurrences = 1000
	produced := 0
	iterations := 0

	// emit handles count, until and range stop conditions. It returns true
	// when generation should stop.
	emit := func(occStart time.Time) bool {
		iterations++
		if iterations > maxIterations {
			return true
		}
		if spec.HasUntil && occStart.After(spec.Until) {
			return true
		}
		if spec.HasCount && produced >= spec.Count {
			return true
		}
		produced++
		if occStart.Before(to) && occEnd(occStart).After(from) {
			out = append(out, occurrenceTimes{Start: occStart.UTC(), End: occEnd(occStart)})
		}
		if !occStart.Before(to) || len(out) >= maxOccurrences {
			return true
		}
		return false
	}

	baseDate := time.Date(startLocal.Year(), startLocal.Month(), startLocal.Day(), 0, 0, 0, 0, loc)
	switch spec.Freq {
	case "daily":
		for i := 0; ; i++ {
			date := baseDate.AddDate(0, 0, i*spec.Interval)
			if emit(combineLocalDate(startLocal, date)) {
				break
			}
		}
	case "weekly":
		weekdays := spec.ByDay
		if len(weekdays) == 0 {
			weekdays = []time.Weekday{startLocal.Weekday()}
		}
		baseWeek := baseDate.AddDate(0, 0, -weekdayOffsetOf(startLocal.Weekday()))
		for weekIdx := 0; ; weekIdx++ {
			week := baseWeek.AddDate(0, 0, weekIdx*7*spec.Interval)
			stop := false
			for _, w := range weekdays {
				date := week.AddDate(0, 0, weekdayOffsetOf(w))
				if date.Before(baseDate) {
					continue
				}
				occStart := combineLocalDate(startLocal, date)
				if emit(occStart) {
					stop = true
					break
				}
			}
			if stop {
				break
			}
		}
	case "monthly":
		baseMonth := time.Date(startLocal.Year(), startLocal.Month(), 1, 0, 0, 0, 0, loc)
		for i := 0; ; i++ {
			monthStart := baseMonth.AddDate(0, i*spec.Interval, 0)
			if startLocal.Day() > daysInMonth(monthStart.Year(), monthStart.Month()) {
				iterations++
				if iterations > maxIterations {
					break
				}
				continue
			}
			date := time.Date(monthStart.Year(), monthStart.Month(), startLocal.Day(), 0, 0, 0, 0, loc)
			if date.Before(baseDate) {
				continue
			}
			if emit(combineLocalDate(startLocal, date)) {
				break
			}
		}
	case "yearly":
		for i := 0; ; i++ {
			year := startLocal.Year() + i*spec.Interval
			if startLocal.Day() > daysInMonth(year, startLocal.Month()) {
				iterations++
				if iterations > maxIterations {
					break
				}
				continue
			}
			date := time.Date(year, startLocal.Month(), startLocal.Day(), 0, 0, 0, 0, loc)
			if emit(combineLocalDate(startLocal, date)) {
				break
			}
		}
	default:
		addIfOverlap(startLocal)
	}
	return out
}
