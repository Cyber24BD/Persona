package habits_test

import (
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
