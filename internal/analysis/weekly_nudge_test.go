package analysis

import (
	"testing"
	"time"
)

func TestWeeklyReviewNudge(t *testing.T) {
	svc, st, _, _ := setup(t)
	settings := ReportSettings{
		DailyEnabled: false, DailyTime: "21:00",
		WeeklyEnabled: false, WeeklyTime: "18:00", WeeklyDay: "sunday",
		WeeklyNudgeEnabled: true, WeeklyNudgeDay: "saturday", WeeklyNudgeTime: "17:00",
	}
	if err := svc.SetSchedule(settings); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetSchedule()
	if err != nil || !got.WeeklyNudgeEnabled || got.WeeklyNudgeDay != "saturday" || got.WeeklyNudgeTime != "17:00" {
		t.Fatalf("schedule = %+v err=%v", got, err)
	}

	nudges := []WeeklyReviewNudge{}
	svc.SetNudgeHook(func(n WeeklyReviewNudge) { nudges = append(nudges, n) })
	// 2026-12-19 is a Saturday; its week starts Monday 2026-12-14.
	early := time.Date(2026, 12, 19, 16, 59, 0, 0, time.Local)
	svc.runScheduled(early)
	if len(nudges) != 0 {
		t.Fatalf("nudge fired before its time: %+v", nudges)
	}
	// A different weekday does not fire.
	svc.runScheduled(time.Date(2026, 12, 18, 18, 0, 0, 0, time.Local))
	if len(nudges) != 0 {
		t.Fatalf("nudge fired on the wrong weekday: %+v", nudges)
	}
	due := time.Date(2026, 12, 19, 17, 5, 0, 0, time.Local)
	svc.runScheduled(due)
	if len(nudges) != 1 || nudges[0].WeekStart != "2026-12-14" || nudges[0].WeekEnd != "2026-12-20" || nudges[0].Time != "17:00" {
		t.Fatalf("nudges = %+v", nudges)
	}
	// Same day fires only once.
	svc.runScheduled(due.Add(time.Hour))
	if len(nudges) != 1 {
		t.Fatalf("nudge fired twice on the same day: %+v", nudges)
	}

	// CheckWeeklyNudgeAt is side-effect free for already-fired days.
	if _, ok := svc.CheckWeeklyNudgeAt(due); ok {
		t.Fatal("CheckWeeklyNudgeAt refired a claimed day")
	}

	// A saved review suppresses that week's nudge on a later day/time.
	if _, err := st.DB().Exec(
		`INSERT INTO weekly_reviews(week_start, week_end, created_at, updated_at) VALUES('2026-12-21', '2026-12-27', '', '')`,
	); err != nil {
		t.Fatal(err)
	}
	svc.runScheduled(time.Date(2026, 12, 26, 18, 0, 0, 0, time.Local))
	if len(nudges) != 1 {
		t.Fatalf("nudge fired despite a saved weekly review: %+v", nudges)
	}

	// An unreviewed next week fires again on the following Saturday.
	svc.runScheduled(time.Date(2027, 1, 2, 18, 0, 0, 0, time.Local))
	if len(nudges) != 2 || nudges[1].WeekStart != "2026-12-28" {
		t.Fatalf("next week nudge = %+v", nudges)
	}

	// Disabled nudge never fires; empty fields normalize to defaults.
	off := settings
	off.WeeklyNudgeEnabled = false
	if err := svc.SetSchedule(off); err != nil {
		t.Fatal(err)
	}
	_ = st.SetSetting(weeklyNudgeFiredKey, "")
	svc.runScheduled(time.Date(2027, 1, 9, 18, 0, 0, 0, time.Local))
	if len(nudges) != 2 {
		t.Fatalf("disabled nudge fired: %+v", nudges)
	}

	legacy := ReportSettings{DailyEnabled: true, DailyTime: "21:00", WeeklyEnabled: true, WeeklyTime: "18:00", WeeklyDay: "sunday"}
	if err := svc.SetSchedule(legacy); err != nil {
		t.Fatal(err)
	}
	got, _ = svc.GetSchedule()
	if got.WeeklyNudgeDay != "saturday" || got.WeeklyNudgeTime != "17:00" || got.WeeklyNudgeEnabled {
		t.Fatalf("legacy defaults = %+v", got)
	}
	if err := svc.SetSchedule(ReportSettings{DailyTime: "21:00", WeeklyTime: "18:00", WeeklyDay: "sunday", WeeklyNudgeDay: "funday", WeeklyNudgeTime: "17:00"}); err == nil {
		t.Fatal("expected invalid nudge day error")
	}
	if err := svc.SetSchedule(ReportSettings{DailyTime: "21:00", WeeklyTime: "18:00", WeeklyDay: "sunday", WeeklyNudgeDay: "saturday", WeeklyNudgeTime: "5pm"}); err == nil {
		t.Fatal("expected invalid nudge time error")
	}
}
