package habits_test

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	"persona/internal/modules"
	"persona/internal/modules/habits"
	"persona/internal/store"
)

func newEnv(t *testing.T) *habits.Service {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	svc := habits.NewService(st)
	reg := modules.NewRegistry(habits.NewModule(svc))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	return svc
}

func day(offset int) string {
	return time.Now().AddDate(0, 0, offset).Format("2006-01-02")
}

func today() string { return time.Now().Format("2006-01-02") }

// weekStart returns the Monday of the week of date.
func weekStart(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		panic(err)
	}
	wd := (int(t.Weekday()) + 6) % 7
	return t.AddDate(0, 0, -wd).Format("2006-01-02")
}

func mustSet(t *testing.T, svc *habits.Service, habitID int64, date string, value float64, note string, mood int) {
	t.Helper()
	if _, err := svc.SetLog(habits.LogInput{HabitID: habitID, Date: date, Value: value, Note: note, Mood: mood}); err != nil {
		t.Fatalf("SetLog(%s, %v): %v", date, value, err)
	}
}

func statsFor(t *testing.T, svc *habits.Service, id int64) habits.HabitStats {
	t.Helper()
	d, err := svc.GetHabit(id, today())
	if err != nil {
		t.Fatal(err)
	}
	return d.Stats
}

func TestHabitCRUDAndValidation(t *testing.T) {
	svc := newEnv(t)

	if _, err := svc.CreateHabit(habits.HabitInput{Name: "  "}); err == nil {
		t.Fatal("expected empty name to fail")
	}
	if _, err := svc.CreateHabit(habits.HabitInput{Name: "Walk", TargetType: "count"}); err == nil {
		t.Fatal("expected count without target to fail")
	}
	if _, err := svc.CreateHabit(habits.HabitInput{Name: "Walk", TargetType: "duration", TargetValue: -5}); err == nil {
		t.Fatal("expected negative duration to fail")
	}
	if _, err := svc.CreateHabit(habits.HabitInput{Name: "Gym", TargetType: "weekly", TimesPerWeek: 9}); err == nil {
		t.Fatal("expected weekly target over 7 to fail")
	}
	if _, err := svc.CreateHabit(habits.HabitInput{Name: "Read", ReminderTime: "25:99"}); err == nil {
		t.Fatal("expected bad reminder time to fail")
	}
	if _, err := svc.CreateHabit(habits.HabitInput{Name: "Read", Color: "green"}); err == nil {
		t.Fatal("expected bad color to fail")
	}

	// Avoid habits always use a simple check target.
	avoid, err := svc.CreateHabit(habits.HabitInput{Name: "No sugar", Kind: "avoid", TargetType: "count", TargetValue: 5, Unit: "g"})
	if err != nil {
		t.Fatal(err)
	}
	if avoid.Kind != "avoid" || avoid.TargetType != "check" || avoid.TargetValue != 1 || avoid.Unit != "" {
		t.Fatalf("unexpected avoid habit: %+v", avoid)
	}
	if avoid.Color != "#157f52" || avoid.Icon != "flame" || avoid.StartDate != "" {
		t.Fatalf("unexpected defaults: %+v", avoid)
	}

	// Weekly habit accepts either timesPerWeek or targetValue.
	weekly, err := svc.CreateHabit(habits.HabitInput{Name: "Gym", TargetType: "weekly", TargetValue: 3})
	if err != nil {
		t.Fatal(err)
	}
	if weekly.TimesPerWeek != 3 || weekly.TargetValue != 3 {
		t.Fatalf("weekly normalization failed: %+v", weekly)
	}

	// Count + duration.
	count, err := svc.CreateHabit(habits.HabitInput{Name: "Water", TargetType: "count", TargetValue: 8, Unit: "glasses", StartDate: day(-2)})
	if err != nil {
		t.Fatal(err)
	}
	dur, err := svc.CreateHabit(habits.HabitInput{Name: "Read", TargetType: "duration", TargetValue: 30, ReminderTime: "08:30"})
	if err != nil {
		t.Fatal(err)
	}
	if dur.Unit != "min" || dur.ReminderTime != "08:30" {
		t.Fatalf("unexpected duration habit: %+v", dur)
	}

	list, err := svc.ListHabits(false)
	if err != nil || len(list) != 4 {
		t.Fatalf("expected 4 habits, got %d (%v)", len(list), err)
	}

	// Update.
	updated, err := svc.UpdateHabit(habits.HabitInput{ID: count.ID, Name: "Drink water", TargetType: "count", TargetValue: 6, Unit: "cups", StartDate: day(-2)})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Drink water" || updated.TargetValue != 6 || updated.Unit != "cups" {
		t.Fatalf("update failed: %+v", updated)
	}

	// Log guards.
	if _, err := svc.SetLog(habits.LogInput{HabitID: count.ID, Date: day(1), Value: 1}); err == nil {
		t.Fatal("expected future log date to fail")
	}
	if _, err := svc.SetLog(habits.LogInput{HabitID: count.ID, Date: today(), Value: 1, Mood: 6}); err == nil {
		t.Fatal("expected bad mood to fail")
	}
	if _, err := svc.SetLog(habits.LogInput{HabitID: count.ID, Date: today(), Value: -1}); err == nil {
		t.Fatal("expected negative value to fail")
	}
	mustSet(t, svc, count.ID, today(), 6, "nice", 4)

	// Archive hides from the default list and blocks logging.
	if _, err := svc.SetHabitArchived(count.ID, true); err != nil {
		t.Fatal(err)
	}
	active, _ := svc.ListHabits(false)
	if len(active) != 3 {
		t.Fatalf("archived habit should be hidden: %d", len(active))
	}
	all, _ := svc.ListHabits(true)
	if len(all) != 4 {
		t.Fatalf("all should include archived: %d", len(all))
	}
	if _, err := svc.SetLog(habits.LogInput{HabitID: count.ID, Date: today(), Value: 1}); err == nil {
		t.Fatal("expected archived habit log to fail")
	}
	if _, err := svc.SetHabitArchived(count.ID, false); err != nil {
		t.Fatal(err)
	}

	// Delete removes the habit and its logs.
	if err := svc.DeleteHabit(count.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetHabit(count.ID, today()); err == nil {
		t.Fatal("expected deleted habit to be gone")
	}
	if err := svc.DeleteHabit(99999); err == nil {
		t.Fatal("expected delete of unknown habit to fail")
	}
	_ = avoid
	_ = weekly
}

func TestCheckCountDurationStreaks(t *testing.T) {
	svc := newEnv(t)

	// Build check habit started 4 days ago, done on the 4 days before today.
	h, err := svc.CreateHabit(habits.HabitInput{Name: "Meditate", StartDate: day(-4)})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{day(-4), day(-3), day(-2), day(-1)} {
		mustSet(t, svc, h.ID, d, 1, "", 0)
	}
	st := statsFor(t, svc, h.ID)
	if st.CurrentStreak != 4 || st.BestStreak != 4 {
		t.Fatalf("today unfinished should keep streak 4: %+v", st)
	}
	if st.TodayDone || st.TodayLogged {
		t.Fatalf("today should not be done: %+v", st)
	}
	if st.Rate30 != 80 {
		t.Fatalf("rate30 = %d, want 80", st.Rate30)
	}

	// Finishing today continues the streak.
	mustSet(t, svc, h.ID, today(), 1, "calm", 5)
	st = statsFor(t, svc, h.ID)
	if st.CurrentStreak != 5 || st.BestStreak != 5 || !st.TodayDone || st.Rate30 != 100 {
		t.Fatalf("after today: %+v", st)
	}

	// Removing today's check-in goes back to 4.
	if err := svc.DeleteLog(h.ID, today()); err != nil {
		t.Fatal(err)
	}
	if st = statsFor(t, svc, h.ID); st.CurrentStreak != 4 || st.TodayDone {
		t.Fatalf("after delete today: %+v", st)
	}

	// A missing day in the past breaks the streak: days -4 and -3 done, -2 missing, -1 done.
	if err := svc.DeleteLog(h.ID, day(-2)); err != nil {
		t.Fatal(err)
	}
	st = statsFor(t, svc, h.ID)
	if st.CurrentStreak != 1 || st.BestStreak != 2 {
		t.Fatalf("broken streak: %+v", st)
	}

	// Count habit: 8 glasses.
	water, err := svc.CreateHabit(habits.HabitInput{Name: "Water", TargetType: "count", TargetValue: 8, Unit: "glasses"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.IncrementLog(water.ID, today(), 3); err != nil {
		t.Fatal(err)
	}
	st = statsFor(t, svc, water.ID)
	if !st.TodayLogged || st.TodayDone || st.TodayValue != 3 || st.CurrentStreak != 0 {
		t.Fatalf("partial count should not be done: %+v", st)
	}
	if _, err := svc.IncrementLog(water.ID, today(), 5); err != nil {
		t.Fatal(err)
	}
	st = statsFor(t, svc, water.ID)
	if !st.TodayDone || st.TodayValue != 8 || st.CurrentStreak != 1 || st.BestStreak != 1 {
		t.Fatalf("count target reached: %+v", st)
	}
	// Extra value stays done; subtracting to zero removes the check-in.
	if _, err := svc.IncrementLog(water.ID, today(), 2); err != nil {
		t.Fatal(err)
	}
	if st = statsFor(t, svc, water.ID); st.TodayValue != 10 || st.TotalLogs != 1 {
		t.Fatalf("overflow check-in: %+v", st)
	}
	if _, err := svc.IncrementLog(water.ID, today(), -10); err != nil {
		t.Fatal(err)
	}
	st = statsFor(t, svc, water.ID)
	if st.TodayLogged || st.TodayValue != 0 || st.TotalLogs != 0 || st.CurrentStreak != 0 {
		t.Fatalf("zero check-in should be removed: %+v", st)
	}

	// Duration habit: 30 minutes. A small log keeps note and mood when incremented.
	read, err := svc.CreateHabit(habits.HabitInput{Name: "Read", TargetType: "duration", TargetValue: 30})
	if err != nil {
		t.Fatal(err)
	}
	mustSet(t, svc, read.ID, today(), 15, "evening", 4)
	if _, err := svc.IncrementLog(read.ID, today(), 15); err != nil {
		t.Fatal(err)
	}
	detail, err := svc.GetHabit(read.ID, today())
	if err != nil {
		t.Fatal(err)
	}
	if !detail.Stats.TodayDone || detail.Stats.TodayValue != 30 {
		t.Fatalf("duration should be done: %+v", detail.Stats)
	}
	if len(detail.Logs) != 1 || detail.Logs[0].Note != "evening" || detail.Logs[0].Mood != 4 {
		t.Fatalf("increment should keep note and mood: %+v", detail.Logs)
	}
	if len(detail.Activities) == 0 {
		t.Fatal("expected activity rows")
	}
}

func TestWeeklyStreaksAndAvoid(t *testing.T) {
	svc := newEnv(t)

	ws := weekStart(today())
	// How many days of the current week have already passed (1..7, Monday = 1).
	cur := time.Now()
	idx := (int(cur.Weekday()) + 6) % 7
	available := idx + 1

	gym, err := svc.CreateHabit(habits.HabitInput{Name: "Gym", TargetType: "weekly", TimesPerWeek: 3, StartDate: ws + ""})
	if err != nil {
		t.Fatal(err)
	}
	// Start date set in the past (two weeks ago) so the earlier weeks count.
	startDate := time.Now().AddDate(0, 0, -14).Format("2006-01-02")
	gym, err = svc.UpdateHabit(habits.HabitInput{ID: gym.ID, Name: "Gym", TargetType: "weekly", TimesPerWeek: 3, StartDate: weekStart(startDate)})
	if err != nil {
		t.Fatal(err)
	}

	// Two earlier weeks reached the target; one week in between was missed.
	prevWeek := func(n int) []string {
		w := weekStart(time.Now().AddDate(0, 0, -7*n).Format("2006-01-02"))
		t, _ := time.Parse("2006-01-02", w)
		out := []string{}
		for i := 0; i < 7; i++ {
			out = append(out, t.AddDate(0, 0, i).Format("2006-01-02"))
		}
		return out
	}
	// Week -3: missed. Weeks -2 and -1: reached 3 times.
	for _, d := range prevWeek(2)[:3] {
		mustSet(t, svc, gym.ID, d, 1, "", 0)
	}
	for _, d := range prevWeek(1)[:3] {
		mustSet(t, svc, gym.ID, d, 1, "", 0)
	}
	// Current week: log min(3, available) days.
	wsTime, _ := time.Parse("2006-01-02", ws)
	for i := 0; i < available && i < 3; i++ {
		mustSet(t, svc, gym.ID, wsTime.AddDate(0, 0, i).Format("2006-01-02"), 1, "", 0)
	}
	st := statsFor(t, svc, gym.ID)
	if st.WeekTarget != 3 {
		t.Fatalf("week target = %d, want 3", st.WeekTarget)
	}
	if available >= 3 {
		if st.ThisWeek != 3 || !st.WeekDone || !st.TodayDone || st.CurrentStreak != 3 || st.BestStreak != 3 {
			t.Fatalf("weekly target reached: avail=%d %+v", available, st)
		}
		if st.Rate30 != 75 {
			t.Fatalf("rate30 = %d, want 75", st.Rate30)
		}
	} else {
		if st.ThisWeek != available || st.WeekDone || st.CurrentStreak != 2 || st.BestStreak != 2 {
			t.Fatalf("weekly unfinished week should not break streak: avail=%d %+v", available, st)
		}
		if st.Rate30 != 50 {
			t.Fatalf("rate30 = %d, want 50", st.Rate30)
		}
	}

	// TodayBoard exposes week dots (Monday..Sunday).
	board, err := svc.TodayBoard(today())
	if err != nil {
		t.Fatal(err)
	}
	var entry *habits.TodayEntry
	for i := range board.Entries {
		if board.Entries[i].Habit.ID == gym.ID {
			entry = &board.Entries[i]
		}
	}
	if entry == nil {
		t.Fatal("gym habit missing from TodayBoard")
	}
	if len(entry.WeekDots) != 7 {
		t.Fatalf("week dots = %d, want 7", len(entry.WeekDots))
	}
	for i := 0; i < available && i < 3; i++ {
		if !entry.WeekDots[i] {
			t.Fatalf("week dot %d should be filled", i)
		}
	}
	if entry.WeekDots[6] && available < 7 {
		t.Fatal("future day dot should be empty")
	}

	// Avoid habit: clean days by default, a slip breaks the streak.
	avoid, err := svc.CreateHabit(habits.HabitInput{Name: "No sugar", Kind: "avoid", StartDate: day(-5)})
	if err != nil {
		t.Fatal(err)
	}
	st = statsFor(t, svc, avoid.ID)
	if st.CurrentStreak != 6 || st.BestStreak != 6 || st.TodayDone || st.TodayLogged {
		t.Fatalf("avoid before any log: %+v", st)
	}
	mustSet(t, svc, avoid.ID, today(), 0, "ate cake", 0)
	st = statsFor(t, svc, avoid.ID)
	if !st.TodaySlipped || st.TodayDone || st.CurrentStreak != 0 || st.BestStreak != 5 {
		t.Fatalf("avoid slipped today: %+v", st)
	}
	mustSet(t, svc, avoid.ID, today(), 1, "", 0)
	st = statsFor(t, svc, avoid.ID)
	if st.TodaySlipped || !st.TodayDone || st.CurrentStreak != 6 || st.BestStreak != 6 || st.Rate30 != 100 {
		t.Fatalf("avoid clean today: %+v", st)
	}
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.011 }

func TestSlipsHarmAnalysisAndUrges(t *testing.T) {
	svc := newEnv(t)

	h, err := svc.CreateHabit(habits.HabitInput{
		Name: "Quit porn", Kind: "avoid", StartDate: day(-9), QuitReason: "Clear head and more energy",
		HarmPerSlip: 5, HarmPerMinute: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if h.HarmPerSlip != 5 || h.HarmPerMinute != 1 || h.QuitReason == "" {
		t.Fatalf("quit settings not saved: %+v", h)
	}

	// Default harm weight for avoid habits when nothing is set.
	def, err := svc.CreateHabit(habits.HabitInput{Name: "No sugar", Kind: "avoid"})
	if err != nil {
		t.Fatal(err)
	}
	if def.HarmPerSlip != 1 || def.HarmPerMinute != 0 {
		t.Fatalf("default harm weights: %+v", def)
	}
	if _, err := svc.CreateHabit(habits.HabitInput{Name: "Bad", Kind: "avoid", HarmPerSlip: -1}); err == nil {
		t.Fatal("expected negative harm weight to fail")
	}

	// Build habits ignore quit settings.
	build, err := svc.CreateHabit(habits.HabitInput{Name: "Walk", QuitReason: "x", HarmPerSlip: 5, HarmPerMinute: 2})
	if err != nil {
		t.Fatal(err)
	}
	if build.HarmPerSlip != 0 || build.HarmPerMinute != 0 || build.QuitReason != "" {
		t.Fatalf("build habit should drop quit settings: %+v", build)
	}

	logSlip := func(date, clock string, amount, minutes float64, sev int, trigger string) habits.HabitSlip {
		t.Helper()
		sl, err := svc.SaveSlip(habits.SlipInput{
			HabitID: h.ID, Date: date, Time: clock, Amount: amount, DurationMin: minutes,
			Severity: sev, Trigger: trigger, MoodBefore: 2, MoodAfter: 1, Note: "note",
		})
		if err != nil {
			t.Fatalf("SaveSlip(%s %s): %v", date, clock, err)
		}
		return sl
	}

	s1 := logSlip(day(-6), "22:30", 1, 20, 4, "Late night") // harm 25
	logSlip(day(-2), "07:15", 1, 10, 3, "Stress")           // harm 15
	logSlip(day(-2), "21:45", 2, 40, 5, "stress")           // harm 50
	s4 := logSlip(today(), "08:00", 1, 30, 2, "Boredom")    // harm 35
	if !near(s1.Harm, 25) || !near(s4.Harm, 35) {
		t.Fatalf("slip harm: s1=%v s4=%v", s1.Harm, s4.Harm)
	}

	// Guards: future date, bad values, build habits and unknown ids.
	if _, err := svc.SaveSlip(habits.SlipInput{HabitID: h.ID, Date: day(1)}); err == nil {
		t.Fatal("expected future slip to fail")
	}
	if _, err := svc.SaveSlip(habits.SlipInput{HabitID: h.ID, DurationMin: -1}); err == nil {
		t.Fatal("expected negative duration to fail")
	}
	if _, err := svc.SaveSlip(habits.SlipInput{HabitID: h.ID, Severity: 6}); err == nil {
		t.Fatal("expected bad severity to fail")
	}
	if _, err := svc.SaveSlip(habits.SlipInput{HabitID: h.ID, Time: "25:00"}); err == nil {
		t.Fatal("expected bad time to fail")
	}
	if _, err := svc.SaveSlip(habits.SlipInput{HabitID: build.ID}); err == nil {
		t.Fatal("expected slip on build habit to fail")
	}
	if err := svc.DeleteSlip(99999); err == nil {
		t.Fatal("expected unknown slip delete to fail")
	}

	// A day with slips cannot be marked clean until slips are removed.
	if _, err := svc.SetLog(habits.LogInput{HabitID: h.ID, Date: today(), Value: 1}); err == nil {
		t.Fatal("expected clean check-in on slipped day to fail")
	}

	// Urges.
	if _, err := svc.SaveUrge(habits.UrgeInput{HabitID: build.ID}); err == nil {
		t.Fatal("expected urge on build habit to fail")
	}
	u1, err := svc.SaveUrge(habits.UrgeInput{HabitID: h.ID, Date: today(), Time: "09:00", Intensity: 4, Trigger: "Stress", Note: "walked instead"})
	if err != nil {
		t.Fatal(err)
	}
	u2, err := svc.SaveUrge(habits.UrgeInput{HabitID: h.ID, Date: day(-1), Time: "20:00", Intensity: 3})
	if err != nil {
		t.Fatal(err)
	}
	if u1.Intensity != 4 || u2.Intensity != 3 {
		t.Fatalf("urge save: %+v %+v", u1, u2)
	}

	detail, err := svc.GetHabit(h.ID, today())
	if err != nil {
		t.Fatal(err)
	}
	st := detail.Stats
	if st.TotalSlips != 4 || st.TotalSlipAmount != 5 || !near(st.TotalSlipMinutes, 100) || !near(st.TotalHarm, 125) {
		t.Fatalf("slip totals: %+v", st)
	}
	if st.SlipsToday != 1 || !near(st.SlipMinutesToday, 30) || !near(st.HarmToday, 35) {
		t.Fatalf("today slip totals: %+v", st)
	}
	if !st.TodaySlipped || st.TodayDone || st.TodayLogged {
		t.Fatalf("today slip state: %+v", st)
	}
	if st.LastSlipDate != today() || st.LastSlipTime != "08:00" {
		t.Fatalf("last slip: %s %s", st.LastSlipDate, st.LastSlipTime)
	}
	if st.CurrentStreak != 0 || st.BestStreak != 3 {
		t.Fatalf("streaks: current=%d best=%d", st.CurrentStreak, st.BestStreak)
	}
	if st.CleanDays != 7 || st.SlipDays != 3 {
		t.Fatalf("clean/slip days: %d/%d", st.CleanDays, st.SlipDays)
	}
	if st.UrgesTotal != 2 || st.UrgesToday != 1 {
		t.Fatalf("urges: %+v", st)
	}
	if len(detail.Slips) != 4 || len(detail.Urges) != 2 {
		t.Fatalf("detail rows: slips=%d urges=%d", len(detail.Slips), len(detail.Urges))
	}
	if detail.Slips[0].ID != s4.ID {
		t.Fatalf("slips should be newest first: %+v", detail.Slips[0])
	}

	a := detail.Analysis
	if a == nil {
		t.Fatal("expected harm analysis for avoid habit")
	}
	if !near(a.TotalHarm, 125) || !near(a.HarmToday, 35) || !near(a.Harm30, 125) || a.Slips30 != 4 || a.SlipsPrev30 != 0 {
		t.Fatalf("harm summary: %+v", a)
	}
	if a.ElapsedDays != 10 || a.CleanDays != 7 || a.SlipDays != 3 || a.CleanRate != 70 {
		t.Fatalf("elapsed/clean: %+v", a)
	}
	if a.WorstDay != day(-2) || !near(a.WorstDayHarm, 65) || a.WorstDaySlips != 2 {
		t.Fatalf("worst day: %s %v %d", a.WorstDay, a.WorstDayHarm, a.WorstDaySlips)
	}
	if !near(a.AvgSlipMinutes, 25) || !near(a.AvgSeverity, 3.5) || !near(a.AvgSlipsPerWeek, 2.8) {
		t.Fatalf("averages: %+v", a)
	}
	if len(a.Daily) != 30 || !near(a.Daily[29].Harm, 35) || !near(a.Daily[27].Harm, 65) {
		t.Fatalf("daily series: len=%d today=%v d-2=%v", len(a.Daily), a.Daily[29], a.Daily[27])
	}
	buckets := map[string]habits.HarmBucket{}
	for _, b := range a.TimeBuckets {
		buckets[b.Key] = b
	}
	if buckets["morning"].Slips != 2 || !near(buckets["morning"].Harm, 50) ||
		buckets["evening"].Slips != 1 || !near(buckets["evening"].Harm, 50) ||
		buckets["night"].Slips != 1 || !near(buckets["night"].Harm, 25) ||
		buckets["afternoon"].Slips != 0 {
		t.Fatalf("time buckets: %+v", a.TimeBuckets)
	}
	if _, hasUnknown := buckets["unknown"]; hasUnknown {
		t.Fatal("no unknown bucket expected when every slip has a time")
	}
	if len(a.TopTriggers) != 3 || a.TopTriggers[0].Trigger != "stress" || a.TopTriggers[0].Slips != 2 || !near(a.TopTriggers[0].Harm, 65) {
		t.Fatalf("top triggers: %+v", a.TopTriggers)
	}
	reached := map[int]bool{}
	for _, m := range a.Milestones {
		reached[m.Days] = m.Reached
	}
	if !reached[1] || !reached[3] || reached[7] || len(a.Milestones) != 9 {
		t.Fatalf("milestones: %+v", a.Milestones)
	}

	// Update a slip: duration moves from 20 to 30 minutes, harm 25 -> 35.
	upd, err := svc.SaveSlip(habits.SlipInput{ID: s1.ID, HabitID: h.ID, Date: day(-6), Time: "22:30", Amount: 1, DurationMin: 30, Severity: 4, Trigger: "Late night"})
	if err != nil {
		t.Fatal(err)
	}
	if !near(upd.Harm, 35) || upd.CreatedAt == "" {
		t.Fatalf("updated slip: %+v", upd)
	}
	if _, err := svc.SaveSlip(habits.SlipInput{ID: s1.ID, HabitID: def.ID}); err == nil {
		t.Fatal("expected slip/habit mismatch to fail")
	}

	// Deleting today's slip lets today be marked clean again.
	if err := svc.DeleteSlip(s4.ID); err != nil {
		t.Fatal(err)
	}
	st = statsFor(t, svc, h.ID)
	if st.TodaySlipped || st.TotalSlips != 3 || !near(st.TotalHarm, 100) {
		t.Fatalf("after slip delete: %+v", st)
	}
	mustSet(t, svc, h.ID, today(), 1, "", 0)
	st = statsFor(t, svc, h.ID)
	if st.TodaySlipped || !st.TodayDone || st.CurrentStreak != 2 {
		t.Fatalf("clean after removing slips: %+v", st)
	}

	// Build habits have no analysis.
	bd, err := svc.GetHabit(build.ID, today())
	if err != nil {
		t.Fatal(err)
	}
	if bd.Analysis != nil {
		t.Fatal("build habit should not have harm analysis")
	}

	// Deleting a habit removes slips and urges with it.
	if err := svc.DeleteHabit(h.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetHabit(h.ID, today()); err == nil {
		t.Fatal("expected deleted habit to be gone")
	}
}

func TestTodayBoardAndReminders(t *testing.T) {
	svc := newEnv(t)

	check, err := svc.CreateHabit(habits.HabitInput{Name: "Stretch", ReminderTime: "00:00"})
	if err != nil {
		t.Fatal(err)
	}
	done, err := svc.CreateHabit(habits.HabitInput{Name: "Water", TargetType: "count", TargetValue: 2, ReminderTime: "00:00"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := svc.CreateHabit(habits.HabitInput{Name: "Read", ReminderTime: ""})
	if err != nil {
		t.Fatal(err)
	}
	mustSet(t, svc, check.ID, today(), 1, "", 0)
	mustSet(t, svc, done.ID, today(), 2, "", 0)

	fired := []habits.Habit{}
	svc.SetReminderHook(func(h habits.Habit) { fired = append(fired, h) })
	// checkReminders is private; start the module to run the first scan
	// immediately, then wait briefly for it.
	reg := modules.NewRegistry(habits.NewModule(svc))
	if err := reg.StartAll(t.Context()); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for len(fired) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	// Both habits with a 00:00 reminder are already logged today, so no
	// reminder should fire.
	time.Sleep(100 * time.Millisecond)
	if len(fired) != 0 {
		t.Fatalf("logged habits should not remind: %+v", fired)
	}
	_ = other

	// Third habit with a 00:00 reminder and no check-in today.
	third, err := svc.CreateHabit(habits.HabitInput{Name: "Journal", ReminderTime: "00:00"})
	if err != nil {
		t.Fatal(err)
	}
	// Start the module again after the habit exists so the first scan sees it.
	_ = reg.StopAll(t.Context())
	fired = nil
	reg = modules.NewRegistry(habits.NewModule(svc))
	if err := reg.StartAll(t.Context()); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for len(fired) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if len(fired) != 1 || fired[0].ID != third.ID {
		t.Fatalf("expected one reminder for Journal, got %+v", fired)
	}
	time.Sleep(150 * time.Millisecond)
	if len(fired) != 1 {
		t.Fatalf("reminder should fire once per day, got %d", len(fired))
	}
	_ = reg.StopAll(t.Context())

	board, err := svc.TodayBoard(today())
	if err != nil {
		t.Fatal(err)
	}
	if board.Total != 4 || board.DoneCount != 2 {
		t.Fatalf("board counts: %+v", board)
	}
	if board.BestStreak < 1 {
		t.Fatalf("expected best streak >= 1: %+v", board.BestStreak)
	}
}
