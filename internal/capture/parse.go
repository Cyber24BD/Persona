package capture

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	prefixRe = regexp.MustCompile(`(?i)^\s*(?:/(note|habit|event|todo|task|meeting|avoid|quit|goal|okr)\s+|(note|habit|event|todo|task|meeting|avoid|quit|goal|okr)\s*:\s*)`)

	eventStrongRe = regexp.MustCompile(`(?i)\b(meeting|appointment|standup|stand-up|interview|presentation|demo|conference|workshop|webinar|concert|party|birthday|reservation|booking|flight|doctor|dentist|checkup|call\s+(?:with|at))\b`)
	eventWeakRe   = regexp.MustCompile(`(?i)(?:^|(?:have|grab|go\s+to|join|at|for|with)\s+)(lunch|dinner|breakfast|coffee|drinks?)\b`)

	habitDurationRe  = regexp.MustCompile(`(?i)(?:^|\s)(?:for\s+)?(\d+(?:\.\d+)?)\s*(hours?|hrs?|h|minutes?|mins?|m)\b`)
	habitEveryDayRe  = regexp.MustCompile(`(?i)(?:^|\s)(?:every\s+day|daily|every\s+(?:morning|afternoon|evening|night))\b`)
	habitTimesWeekRe = regexp.MustCompile(`(?i)(?:^|\s)(\d+|once|twice|thrice|three|four|five|six|seven)\s*(?:x|times?|×)\s*(?:(?:a|per|each|/)\s*)?week\b`)
	habitMorningRe   = regexp.MustCompile(`(?i)(?:^|\s)every\s+(?:morning|afternoon|evening|night)\b`)

	tagRe      = regexp.MustCompile(`(?i)(?:^|\s)#([a-z0-9][a-z0-9_-]*)`)
	priorityRe = regexp.MustCompile(`(?i)(?:^|\s)!(urgent|high|medium|med|low|[1-4])\b`)

	durationRe = regexp.MustCompile(`(?i)(?:^|\s)(?:for\s+)?(\d+(?:\.\d+)?)\s*(hours?|hrs?|h|minutes?|mins?|m)\b`)

	recWeekdayRe   = regexp.MustCompile(`(?i)(?:^|\s)every\s+weekdays?\b`)
	recIntervalRe  = regexp.MustCompile(`(?i)(?:^|\s)every\s+(\d+)\s+(days?|weeks?|months?)\b`)
	recByDayRe     = regexp.MustCompile(`(?i)(?:^|\s)every\s+((?:monday|mon|tuesday|tues|tue|wednesday|wed|thursday|thurs|thur|thu|friday|fri|saturday|sat|sunday|sun)(?:\s*(?:,|and|&|-)\s*(?:monday|mon|tuesday|tues|tue|wednesday|wed|thursday|thurs|thur|thu|friday|fri|saturday|sat|sunday|sun))*)\b`)
	recTimesWeekRe = regexp.MustCompile(`(?i)(?:^|\s)(\d+|once|twice|thrice|three|four|five|six|seven)\s*(?:x|times?|×)\s*(?:(?:a|per|each|/)\s*)?week\b`)
	recPeriodRe    = regexp.MustCompile(`(?i)(?:^|\s)every\s+(morning|afternoon|evening|night)\b`)
	recDailyRe     = regexp.MustCompile(`(?i)(?:^|\s)(?:every\s+day|daily)\b`)
	recWeeklyRe    = regexp.MustCompile(`(?i)(?:^|\s)(?:every\s+week|weekly)\b`)
	recMonthlyRe   = regexp.MustCompile(`(?i)(?:^|\s)(?:every\s+month|monthly)\b`)

	remindBeforeRe = regexp.MustCompile(`(?i)(?:^|\s)(?:remind\s+me|reminder|notification)\s+(\d+)\s*(m|min|mins|minutes|h|hr|hrs|hours)\s+(?:before|earlier)\b`)
	remindMeRe     = regexp.MustCompile(`(?i)(?:^|\s)(?:remind\s+me|set\s+(?:a\s+)?reminder)\b`)

	inTimeRe = regexp.MustCompile(`(?i)(?:^|\s)in\s+(\d+|a|an)\s+(minutes?|mins?|hours?|hrs?)\b`)

	periodRe = regexp.MustCompile(`(?i)(?:^|\s)(?:(tomorrow|today)\s+(morning|afternoon|evening|night)|(?:in\s+the|this)\s+(morning|afternoon|evening|night)|tonight)\b`)

	relDaysRe    = regexp.MustCompile(`(?i)(?:^|\s)(?:(?:on|by|due|until|before)\s+)?(day\s+after\s+tomorrow|today|tomorrow|yesterday)\b`)
	inDateRe     = regexp.MustCompile(`(?i)(?:^|\s)in\s+(\d+|a|an)\s+(days?|weeks?|months?)\b`)
	nextPeriodRe = regexp.MustCompile(`(?i)(?:^|\s)next\s+(week|month)\b`)
	isoDateRe    = regexp.MustCompile(`(?i)(?:^|\s)(?:(?:on|by|due|until|before)\s+)?(\d{4}-\d{2}-\d{2})\b`)
	monthFirstRe = regexp.MustCompile(`(?i)(?:^|\s)(?:(?:on|by|due|until|before)\s+)?(jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|jun(?:e)?|jul(?:y)?|aug(?:ust)?|sep(?:t|tember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)\.?\s+(\d{1,2})(?:st|nd|rd|th)?(?:,?\s*(\d{4}))?\b`)
	dayMonthRe   = regexp.MustCompile(`(?i)(?:^|\s)(?:(?:on|by|due|until|before)\s+)?(\d{1,2})(?:st|nd|rd|th)?\s+(jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|jun(?:e)?|jul(?:y)?|aug(?:ust)?|sep(?:t|tember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)\.?(?:,?\s*(\d{4}))?\b`)
	weekdayRe    = regexp.MustCompile(`(?i)(?:^|\s)(?:(on|by|due|until|before|next)\s+)?(monday|mon|tuesday|tues|tue|wednesday|wed|thursday|thurs|thur|thu|friday|fri|saturday|sat|sunday|sun)\b`)

	amPmAtRe    = regexp.MustCompile(`(?i)(?:^|\s)(?:at\s+|@)(\d{1,2})(?::(\d{2}))?\s*(am|pm)\b`)
	amPmBareRe  = regexp.MustCompile(`(?i)(?:^|\s)(\d{1,2})(?::(\d{2}))?\s*(am|pm)\b`)
	clockAtRe   = regexp.MustCompile(`(?i)(?:^|\s)(?:at\s+|@)(\d{1,2}):(\d{2})\b`)
	clockBareRe = regexp.MustCompile(`(?i)(?:^|\s)(\d{1,2}):(\d{2})\b`)
	namedTimeRe = regexp.MustCompile(`(?i)(?:^|\s)(?:at\s+|@)(noon|midday|midnight)\b`)
)

type recurrence struct {
	freq         string // daily | weekly | monthly
	interval     int
	byDays       []string // MO, TU, ...
	timesPerWeek int
	period       string // morning | afternoon | evening | night
}

type parseState struct {
	now  time.Time
	loc  *time.Location
	today time.Time

	kind      Kind
	habitKind string
	working   string

	tags     []string
	priority int

	hasDate bool
	date    time.Time

	timeExplicit bool
	hour         int
	minute       int

	hasPeriod     bool
	periodMinutes int

	durationMin int
	hasDuration bool

	remindMe        bool
	hasRemindBefore bool
	remindBefore    int

	rec     recurrence
	warnings []string
}

// Parse reads a free-form capture sentence using local, deterministic rules.
// It never calls the network and always returns a best-effort draft.
func Parse(raw string, now time.Time) Parsed {
	loc := now.Location()
	st := &parseState{
		now:   now.In(loc),
		loc:   loc,
		today: dayStart(now.In(loc), loc),
		habitKind: "build",
		tags:  []string{},
		warnings: []string{},
	}
	text := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	if text == "" {
		return Parsed{Kind: KindTodo, Tags: []string{}, ReminderMinutes: []int{}, Warnings: []string{}, Summary: "Todo"}
	}

	var explicit Kind
	if locs := prefixRe.FindStringSubmatchIndex(text); locs != nil {
		word := ""
		if locs[2] >= 0 {
			word = strings.ToLower(text[locs[2]:locs[3]])
		} else if locs[4] >= 0 {
			word = strings.ToLower(text[locs[4]:locs[5]])
		}
		switch word {
		case "note":
			explicit = KindNote
		case "habit":
			explicit = KindHabit
		case "avoid", "quit":
			explicit = KindHabit
			st.habitKind = "avoid"
		case "event", "meeting":
			explicit = KindEvent
		case "goal", "okr":
			explicit = KindGoal
		default:
			explicit = KindTodo
		}
		text = strings.TrimLeft(text[locs[1]:], " \t")
		if explicit == KindNote {
			return parseNote(text, st.now)
		}
	}
	st.kind = explicit
	if st.kind == "" {
		lower := strings.ToLower(text)
		switch {
		case looksLikeEvent(lower):
			st.kind = KindEvent
		case looksLikeHabit(text):
			st.kind = KindHabit
		default:
			st.kind = KindTodo
		}
	}
	st.working = text

	// Tags and priority apply to todos, events and habits.
	if st.kind != KindNote {
		seen := map[string]bool{}
		st.working = replaceMatches(st.working, tagRe, func(g []string) bool {
			tag := strings.TrimSpace(g[1])
			if tag == "" {
				return false
			}
			key := strings.ToLower(tag)
			if !seen[key] {
				seen[key] = true
				st.tags = append(st.tags, tag)
			}
			return true
		})
		st.working = replaceMatches(st.working, priorityRe, func(g []string) bool {
			if v := priorityValue(g[1]); v > 0 {
				st.priority = v
				return true
			}
			return false
		})
	}

	// Recurrence phrases.
	st.working = replaceMatches(st.working, recWeekdayRe, func([]string) bool {
		st.setRecFreq("weekly")
		st.rec.byDays = appendUnique(st.rec.byDays, "MO", "TU", "WE", "TH", "FR")
		return true
	})
	st.working = replaceMatches(st.working, recIntervalRe, func(g []string) bool {
		n, err := strconv.Atoi(g[1])
		if err != nil || n < 1 || n > 999 {
			return false
		}
		freq := "daily"
		switch strings.ToLower(g[2]) {
		case "days", "day":
			freq = "daily"
		case "weeks", "week":
			freq = "weekly"
		case "months", "month":
			freq = "monthly"
		}
		st.setRecFreq(freq)
		st.rec.interval = n
		return true
	})
	st.working = replaceMatches(st.working, recByDayRe, func(g []string) bool {
		days := parseWeekdayList(g[1])
		if len(days) == 0 {
			return false
		}
		st.setRecFreq("weekly")
		st.rec.byDays = appendUnique(st.rec.byDays, days...)
		return true
	})
	st.working = replaceMatches(st.working, recTimesWeekRe, func(g []string) bool {
		n := parseWordNumber(g[1])
		if n < 1 || n > 7 {
			return false
		}
		st.setRecFreq("weekly")
		st.rec.timesPerWeek = n
		return true
	})
	st.working = replaceMatches(st.working, recPeriodRe, func(g []string) bool {
		period := strings.ToLower(g[1])
		st.setRecFreq("daily")
		st.rec.period = period
		st.hasPeriod = true
		st.periodMinutes = periodToMinutes(period)
		return true
	})
	st.working = replaceMatches(st.working, recDailyRe, func([]string) bool {
		st.setRecFreq("daily")
		return true
	})
	st.working = replaceMatches(st.working, recWeeklyRe, func([]string) bool {
		st.setRecFreq("weekly")
		return true
	})
	st.working = replaceMatches(st.working, recMonthlyRe, func([]string) bool {
		st.setRecFreq("monthly")
		return true
	})

	// Reminders.
	st.working = replaceMatches(st.working, remindBeforeRe, func(g []string) bool {
		n, err := strconv.Atoi(g[1])
		if err != nil || n < 0 || n > 43200 {
			return false
		}
		unit := strings.ToLower(g[2])
		if strings.HasPrefix(unit, "h") {
			n *= 60
		}
		st.hasRemindBefore = true
		st.remindBefore = n
		st.remindMe = true
		return true
	})
	st.working = replaceMatches(st.working, remindMeRe, func([]string) bool {
		st.remindMe = true
		return true
	})

	// Relative clock times such as "in 30 minutes" or "in 2 hours".
	st.working = replaceMatches(st.working, inTimeRe, func(g []string) bool {
		n := parseWordNumber(g[1])
		if n < 1 {
			return false
		}
		unit := strings.ToLower(g[2])
		var d time.Duration
		if strings.HasPrefix(unit, "h") {
			d = time.Duration(n) * time.Hour
		} else {
			d = time.Duration(n) * time.Minute
		}
		target := st.now.Add(d)
		st.hasDate = true
		st.date = dayStart(target, st.loc)
		st.setExplicitTime(target.Hour(), target.Minute())
		return true
	})

	// Durations ("for 1h", "30 min"). Runs after reminders and relative times
	// so "remind me 15m before" and "in 30 minutes" are not eaten as durations.
	if st.kind == KindEvent || st.kind == KindHabit {
		st.working = replaceMatches(st.working, durationRe, func(g []string) bool {
			n, err := strconv.ParseFloat(g[1], 64)
			if err != nil {
				return false
			}
			unit := strings.ToLower(strings.TrimSpace(g[2]))
			mins := n
			if strings.HasPrefix(unit, "h") {
				mins *= 60
			}
			mins = math.Round(mins)
			if mins < 1 || mins > 10080 {
				return false
			}
			st.durationMin = int(mins)
			st.hasDuration = true
			return true
		})
	}

	// Date/time phrases: period words first ("tomorrow morning", "tonight").
	st.working = replaceMatches(st.working, periodRe, func(g []string) bool {
		if strings.Contains(strings.ToLower(g[0]), "tonight") && g[2] == "" && g[3] == "" {
			st.setPeriod(20 * 60)
			st.setDateIfUnset(st.today)
			return true
		}
		dayWord := strings.ToLower(strings.TrimSpace(g[1]))
		period := strings.ToLower(strings.TrimSpace(g[2]))
		if period == "" {
			period = strings.ToLower(strings.TrimSpace(g[3]))
		}
		if period == "" {
			return false
		}
		if dayWord == "today" {
			st.setDateIfUnset(st.today)
		} else if dayWord == "tomorrow" {
			st.setDateIfUnset(st.today.AddDate(0, 0, 1))
		}
		st.setPeriod(periodToMinutes(period))
		return true
	})
	st.working = replaceMatches(st.working, relDaysRe, func(g []string) bool {
		word := strings.ToLower(strings.TrimSpace(g[1]))
		offset := 0
		switch word {
		case "day after tomorrow":
			offset = 2
		case "today":
			offset = 0
		case "tomorrow":
			offset = 1
		case "yesterday":
			offset = -1
		default:
			return false
		}
		st.setDate(st.today.AddDate(0, 0, offset))
		return true
	})
	st.working = replaceMatches(st.working, inDateRe, func(g []string) bool {
		n := parseWordNumber(g[1])
		if n < 1 || n > 3650 {
			return false
		}
		unit := strings.ToLower(g[2])
		date := st.today
		switch {
		case strings.HasPrefix(unit, "week"):
			date = date.AddDate(0, 0, 7*n)
		case strings.HasPrefix(unit, "month"):
			date = date.AddDate(0, n, 0)
		default:
			date = date.AddDate(0, 0, n)
		}
		st.setDate(date)
		return true
	})
	st.working = replaceMatches(st.working, nextPeriodRe, func(g []string) bool {
		switch strings.ToLower(g[1]) {
		case "week":
			st.setDate(st.today.AddDate(0, 0, 7))
		case "month":
			st.setDate(st.today.AddDate(0, 1, 0))
		default:
			return false
		}
		return true
	})
	st.working = replaceMatches(st.working, isoDateRe, func(g []string) bool {
		t, err := time.ParseInLocation("2006-01-02", g[1], st.loc)
		if err != nil {
			return false
		}
		st.setDate(dayStart(t, st.loc))
		return true
	})
	st.working = replaceMatches(st.working, monthFirstRe, func(g []string) bool {
		t, ok := st.resolveMonthDay(g[1], g[2], g[3])
		if !ok {
			return false
		}
		st.setDate(t)
		return true
	})
	st.working = replaceMatches(st.working, dayMonthRe, func(g []string) bool {
		t, ok := st.resolveMonthDay(g[2], g[1], g[3])
		if !ok {
			return false
		}
		st.setDate(t)
		return true
	})
	st.working = replaceMatches(st.working, weekdayRe, func(g []string) bool {
		prep := strings.ToLower(strings.TrimSpace(g[1]))
		wd, ok := weekdayByName(g[2])
		if !ok {
			return false
		}
		delta := (int(wd) - int(st.today.Weekday()) + 7) % 7
		if prep == "next" && delta == 0 {
			delta = 7
		}
		st.setDate(st.today.AddDate(0, 0, delta))
		return true
	})

	// Clock times.
	st.working = replaceMatches(st.working, amPmAtRe, func(g []string) bool {
		h, m, ok := parseClock(g[1], g[2], g[3])
		if !ok {
			return false
		}
		st.setExplicitTime(h, m)
		return true
	})
	st.working = replaceMatches(st.working, amPmBareRe, func(g []string) bool {
		h, m, ok := parseClock(g[1], g[2], g[3])
		if !ok {
			return false
		}
		st.setExplicitTime(h, m)
		return true
	})
	st.working = replaceMatches(st.working, clockAtRe, func(g []string) bool {
		h, m, ok := parseClock(g[1], g[2], "")
		if !ok {
			return false
		}
		st.setExplicitTime(h, m)
		return true
	})
	st.working = replaceMatches(st.working, clockBareRe, func(g []string) bool {
		h, m, ok := parseClock(g[1], g[2], "")
		if !ok {
			return false
		}
		st.setExplicitTime(h, m)
		return true
	})
	st.working = replaceMatches(st.working, namedTimeRe, func(g []string) bool {
		switch strings.ToLower(g[1]) {
		case "noon", "midday":
			st.setExplicitTime(12, 0)
		case "midnight":
			st.setExplicitTime(0, 0)
		default:
			return false
		}
		return true
	})

	title := cleanTitle(st.working)
	p := Parsed{
		Kind:            st.kind,
		Title:           title,
		Tags:            st.tags,
		ReminderMinutes: []int{},
		Warnings:        st.warnings,
	}
	if p.Tags == nil {
		p.Tags = []string{}
	}
	if p.Warnings == nil {
		p.Warnings = []string{}
	}

	switch st.kind {
	case KindTodo:
		st.fillTodo(&p)
	case KindEvent:
		st.fillEvent(&p)
	case KindHabit:
		st.fillHabit(&p)
	case KindGoal:
		st.fillGoal(&p)
	}
	p.Summary = Summarize(p, st.now)
	return p
}

func parseNote(rest string, now time.Time) Parsed {
	text := strings.TrimSpace(rest)
	p := Parsed{Kind: KindNote, Tags: []string{}, ReminderMinutes: []int{}, Warnings: []string{}}
	if text == "" {
		p.Summary = Summarize(p, now)
		return p
	}
	lines := strings.Split(text, "\n")
	title := strings.TrimSpace(lines[0])
	body := ""
	if len(lines) > 1 {
		body = strings.TrimSpace(strings.Join(lines[1:], "\n"))
	}
	runes := []rune(title)
	if len(runes) > 120 {
		title = strings.TrimSpace(string(runes[:90])) + "…"
		if body == "" {
			body = text
		}
	}
	p.Title = title
	p.BodyMD = body
	p.Summary = Summarize(p, now)
	return p
}

func looksLikeEvent(lower string) bool {
	if eventStrongRe.MatchString(lower) {
		return true
	}
	return eventWeakRe.MatchString(lower)
}

func looksLikeHabit(text string) bool {
	if habitTimesWeekRe.MatchString(text) {
		return true
	}
	if habitMorningRe.MatchString(text) {
		return true
	}
	return habitDurationRe.MatchString(text) && habitEveryDayRe.MatchString(text)
}

func (st *parseState) setRecFreq(freq string) {
	if st.rec.freq == "" {
		st.rec.freq = freq
	}
}

func (st *parseState) setDate(t time.Time) {
	st.hasDate = true
	st.date = dayStart(t, st.loc)
}

func (st *parseState) setDateIfUnset(t time.Time) {
	if !st.hasDate {
		st.setDate(t)
	}
}

func (st *parseState) setExplicitTime(h, m int) {
	st.timeExplicit = true
	st.hour = h
	st.minute = m
}

func (st *parseState) setPeriod(minutes int) {
	st.hasPeriod = true
	st.periodMinutes = minutes
}

func (st *parseState) fillTodo(p *Parsed) {
	if st.hasDate {
		p.DueDate = st.date.Format("2006-01-02")
	} else if st.timeExplicit || st.hasPeriod {
		p.DueDate = st.today.Format("2006-01-02")
	}
	if st.timeExplicit {
		p.DueTime = fmtHHMM(st.hour, st.minute)
	} else if st.hasPeriod {
		h, m := splitMinutes(st.periodMinutes)
		p.DueTime = fmtHHMM(h, m)
	}
	p.Priority = st.priority
	if st.rec.freq != "" {
		p.Repeat = st.rec.freq
	} else {
		p.Repeat = "none"
	}
	if st.remindMe {
		if p.DueDate == "" {
			st.warn(p, "Add a date or time to set a reminder.")
		} else {
			h, m := 9, 0
			if p.DueTime != "" {
				h, m = parseHHMM(p.DueTime)
			}
			day, err := time.ParseInLocation("2006-01-02", p.DueDate, st.loc)
			if err == nil {
				reminder := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, st.loc)
				reminder = reminder.Add(-time.Duration(st.remindBefore) * time.Minute)
				if reminder.Before(st.now) {
					st.warn(p, "That reminder time already passed, so no reminder was set.")
				} else {
					p.ReminderAt = reminder.UTC().Format(time.RFC3339)
				}
			}
		}
	}
}

// fillTodo fills todo fields. ReminderAt lives on Parsed.
func (st *parseState) fillHabit(p *Parsed) {
	p.HabitKind = st.habitKind
	weekly := 0
	if st.rec.freq == "weekly" {
		weekly = st.rec.timesPerWeek
		if weekly <= 0 {
			weekly = len(st.rec.byDays)
		}
		if weekly <= 0 {
			weekly = 1
		}
		if weekly > 7 {
			weekly = 7
		}
	}
	if st.rec.freq == "monthly" {
		st.warn(p, "Habits support daily or weekly targets; created as a daily check.")
	}
	if st.rec.interval > 1 {
		st.warn(p, "Custom repeat intervals are not stored on habits; the target was kept simple.")
	}
	switch {
	case st.habitKind == "avoid":
		p.TargetType = "check"
		p.TargetValue = 1
	case weekly > 0:
		p.TargetType = "weekly"
		p.TimesPerWeek = weekly
		p.TargetValue = float64(weekly)
	case st.hasDuration:
		p.TargetType = "duration"
		p.TargetValue = float64(st.durationMin)
		p.Unit = "min"
	default:
		p.TargetType = "check"
		p.TargetValue = 1
	}
	switch {
	case st.timeExplicit:
		p.ReminderTime = fmtHHMM(st.hour, st.minute)
	case st.remindMe && st.hasPeriod:
		h, m := splitMinutes(st.periodMinutes)
		p.ReminderTime = fmtHHMM(h, m)
	case st.remindMe:
		p.ReminderTime = "09:00"
	}
}

func (st *parseState) fillEvent(p *Parsed) {
	timed := st.timeExplicit
	hh, mm := st.hour, st.minute
	if !timed && st.hasPeriod {
		hh, mm = splitMinutes(st.periodMinutes)
		timed = true
	}
	if !timed {
		if def, ok := eventDefaultTime(p.Title); ok {
			hh, mm = def, 0
			timed = true
		}
	}
	date := st.today
	if st.hasDate {
		date = st.date
	}
	if timed && !st.hasDate && st.timeExplicit {
		cand := time.Date(date.Year(), date.Month(), date.Day(), hh, mm, 0, 0, st.loc)
		if !cand.After(st.now) {
			date = date.AddDate(0, 0, 1)
			st.warn(p, "That time already passed today, so the event was moved to tomorrow.")
		}
	}
	if timed {
		dur := st.durationMin
		if dur <= 0 {
			dur = 60
		}
		start := time.Date(date.Year(), date.Month(), date.Day(), hh, mm, 0, 0, st.loc)
		end := start.Add(time.Duration(dur) * time.Minute)
		p.AllDay = false
		p.StartAt = start.UTC().Format(time.RFC3339)
		p.EndAt = end.UTC().Format(time.RFC3339)
		p.DurationMin = dur
	} else {
		start := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, st.loc)
		end := start.AddDate(0, 0, 1)
		p.AllDay = true
		p.StartAt = start.UTC().Format(time.RFC3339)
		p.EndAt = end.UTC().Format(time.RFC3339)
	}
	p.RRule = st.rec.rrule()
	if st.hasRemindBefore {
		p.ReminderMinutes = []int{st.remindBefore}
	} else if st.remindMe {
		p.ReminderMinutes = []int{10}
	}
}

func (st *parseState) fillGoal(p *Parsed) {
	if st.hasDate {
		p.DueDate = st.date.Format("2006-01-02")
	}
}

func (st *parseState) warn(p *Parsed, msg string) {
	for _, w := range p.Warnings {
		if w == msg {
			return
		}
	}
	p.Warnings = append(p.Warnings, msg)
}

func (r recurrence) rrule() string {
	if r.freq == "" {
		return ""
	}
	interval := r.interval
	if interval < 1 {
		interval = 1
	}
	parts := []string{"FREQ=" + strings.ToUpper(r.freq), fmt.Sprintf("INTERVAL=%d", interval)}
	if r.freq == "weekly" && len(r.byDays) > 0 {
		parts = append(parts, "BYDAY="+strings.Join(r.byDays, ","))
	}
	return strings.Join(parts, ";")
}

func (st *parseState) resolveMonthDay(monthName, dayRaw, yearRaw string) (time.Time, bool) {
	month := monthNumber(monthName)
	day, err := strconv.Atoi(strings.TrimSpace(dayRaw))
	if month < 1 || err != nil || day < 1 || day > 31 {
		return time.Time{}, false
	}
	year := st.today.Year()
	if y := strings.TrimSpace(yearRaw); y != "" {
		n, err := strconv.Atoi(y)
		if err != nil || n < 1900 || n > 2200 {
			return time.Time{}, false
		}
		year = n
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, st.loc)
	if t.Month() != time.Month(month) || t.Day() != day {
		return time.Time{}, false
	}
	// A month/day without a year that already passed means next year.
	if strings.TrimSpace(yearRaw) == "" && t.Before(st.today) {
		t = t.AddDate(1, 0, 0)
	}
	return t, true
}

func replaceMatches(s string, re *regexp.Regexp, fn func(groups []string) bool) string {
	locs := re.FindAllStringSubmatchIndex(s, -1)
	if len(locs) == 0 {
		return s
	}
	out := []byte(s)
	for _, loc := range locs {
		groups := make([]string, len(loc)/2)
		for g := range groups {
			if loc[2*g] >= 0 && loc[2*g+1] >= 0 {
				groups[g] = s[loc[2*g]:loc[2*g+1]]
			}
		}
		if !fn(groups) {
			continue
		}
		for i := loc[0]; i < loc[1] && i < len(out); i++ {
			if out[i] != '\n' && out[i] != '\r' {
				out[i] = ' '
			}
		}
	}
	return string(out)
}

func cleanTitle(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimSpace(s)
	s = strings.Trim(s, ",;:-–—|")
	s = strings.TrimSpace(s)
	return s
}

func priorityValue(raw string) int {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "urgent", "4":
		return 4
	case "high", "3":
		return 3
	case "medium", "med", "2":
		return 2
	case "low", "1":
		return 1
	}
	return 0
}

func parseWordNumber(raw string) int {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "a", "an", "once":
		return 1
	case "twice":
		return 2
	case "thrice", "three":
		return 3
	case "four":
		return 4
	case "five":
		return 5
	case "six":
		return 6
	case "seven":
		return 7
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0
	}
	return n
}

func parseClock(hourRaw, minRaw, ampm string) (int, int, bool) {
	h, err := strconv.Atoi(strings.TrimSpace(hourRaw))
	if err != nil {
		return 0, 0, false
	}
	m := 0
	if s := strings.TrimSpace(minRaw); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			return 0, 0, false
		}
		m = n
	}
	if m < 0 || m > 59 {
		return 0, 0, false
	}
	ampm = strings.ToLower(strings.TrimSpace(ampm))
	if ampm == "" {
		if h < 0 || h > 23 {
			return 0, 0, false
		}
		return h, m, true
	}
	if h < 1 || h > 12 {
		return 0, 0, false
	}
	if ampm == "am" {
		if h == 12 {
			h = 0
		}
	} else {
		if h != 12 {
			h += 12
		}
	}
	return h, m, true
}

func parseHHMM(raw string) (int, int) {
	t, err := time.Parse("15:04", raw)
	if err != nil {
		return 9, 0
	}
	return t.Hour(), t.Minute()
}

func fmtHHMM(h, m int) string {
	return fmt.Sprintf("%02d:%02d", h, m)
}

func splitMinutes(mins int) (int, int) {
	if mins < 0 {
		mins = 0
	}
	mins = ((mins % (24 * 60)) + 24*60) % (24 * 60)
	return mins / 60, mins % 60
}

func periodToMinutes(period string) int {
	switch strings.ToLower(period) {
	case "morning":
		return 9 * 60
	case "afternoon":
		return 14 * 60
	case "evening":
		return 19 * 60
	case "night":
		return 21 * 60
	}
	return 9 * 60
}

func eventDefaultTime(title string) (int, bool) {
	words := map[string]bool{}
	for _, f := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return !(r >= 'a' && r <= 'z')
	}) {
		words[f] = true
	}
	switch {
	case words["breakfast"]:
		return 8, true
	case words["standup"]:
		return 9, true
	case words["coffee"]:
		return 10, true
	case words["lunch"], words["brunch"]:
		return 12, true
	case words["dinner"]:
		return 18, true
	case words["drinks"], words["drink"]:
		return 18, true
	}
	return 0, false
}

func dayStart(t time.Time, loc *time.Location) time.Time {
	l := t.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, loc)
}

func weekdayByName(raw string) (time.Weekday, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "sunday", "sun":
		return time.Sunday, true
	case "monday", "mon":
		return time.Monday, true
	case "tuesday", "tues", "tue":
		return time.Tuesday, true
	case "wednesday", "wed":
		return time.Wednesday, true
	case "thursday", "thurs", "thur", "thu":
		return time.Thursday, true
	case "friday", "fri":
		return time.Friday, true
	case "saturday", "sat":
		return time.Saturday, true
	}
	return 0, false
}

func parseWeekdayList(raw string) []string {
	parts := regexp.MustCompile(`(?i)\s*(?:,|and|&|-)\s*`).Split(raw, -1)
	// The split expression also splits the "-" inside no code; day names do
	// not contain hyphens, so every part is a day name.
	out := []string{}
	for _, part := range parts {
		for _, token := range strings.Fields(part) {
			wd, ok := weekdayByName(token)
			if !ok {
				continue
			}
			out = appendUnique(out, weekdayCode(wd))
		}
	}
	return out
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

func appendUnique(list []string, items ...string) []string {
	for _, it := range items {
		found := false
		for _, cur := range list {
			if cur == it {
				found = true
				break
			}
		}
		if !found {
			list = append(list, it)
		}
	}
	return list
}

func monthNumber(raw string) int {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "jan", "january":
		return 1
	case "feb", "february":
		return 2
	case "mar", "march":
		return 3
	case "apr", "april":
		return 4
	case "may":
		return 5
	case "jun", "june":
		return 6
	case "jul", "july":
		return 7
	case "aug", "august":
		return 8
	case "sep", "sept", "september":
		return 9
	case "oct", "october":
		return 10
	case "nov", "november":
		return 11
	case "dec", "december":
		return 12
	}
	return 0
}
