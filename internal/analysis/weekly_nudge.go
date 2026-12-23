package analysis

import (
	"strings"
	"time"
)

const weeklyNudgeFiredKey = "weekly_review_nudge_fired_date"

// runWeeklyReviewNudge fires the weekly review reminder once per day on the
// configured weekday/time when the current week's review has not been saved.
func (s *Service) runWeeklyReviewNudge(now time.Time, settings ReportSettings) {
	s.nudgeMu.Lock()
	hook := s.nudge
	s.nudgeMu.Unlock()
	// Don't claim the day's nudge before the app wires its hook; the next
	// scheduler tick will pick it up.
	if hook == nil {
		return
	}
	if !weeklyNudgeDue(now, settings) {
		return
	}
	nudge, ok := s.claimWeeklyNudge(now, settings)
	if !ok {
		return
	}
	hook(nudge)
	s.emitEvent("analysis:weekly-nudge", nudge)
}

// CheckWeeklyNudgeAt evaluates the weekly review nudge for a local time and
// returns it when due. Exposed for tests and diagnostics.
func (s *Service) CheckWeeklyNudgeAt(now time.Time) (WeeklyReviewNudge, bool) {
	settings, err := s.GetSchedule()
	if err != nil || !weeklyNudgeDue(now, settings) {
		return WeeklyReviewNudge{}, false
	}
	return s.claimWeeklyNudge(now, settings)
}

func weeklyNudgeDue(now time.Time, settings ReportSettings) bool {
	if !settings.WeeklyNudgeEnabled {
		return false
	}
	if !strings.EqualFold(weekdays[int(now.Weekday())], settings.WeeklyNudgeDay) {
		return false
	}
	return now.Format("15:04") >= settings.WeeklyNudgeTime
}

func (s *Service) claimWeeklyNudge(now time.Time, settings ReportSettings) (WeeklyReviewNudge, bool) {
	today := now.Format(dateLayout)
	if fired, ok, _ := s.db.GetSetting(weeklyNudgeFiredKey); ok && strings.TrimSpace(fired) == today {
		return WeeklyReviewNudge{}, false
	}
	// Record the fire before the review lookup so a query failure cannot
	// retrigger the nudge every scan tick.
	_ = s.db.SetSetting(weeklyNudgeFiredKey, today)
	ws := weekStart(today)
	var saved int
	if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM weekly_reviews WHERE week_start = ?`, ws).Scan(&saved); err != nil || saved > 0 {
		// Already reviewed this week; wait for next week's nudge.
		return WeeklyReviewNudge{}, false
	}
	return WeeklyReviewNudge{
		WeekStart: ws,
		WeekEnd:   addDays(ws, 6),
		Day:       settings.WeeklyNudgeDay,
		Time:      settings.WeeklyNudgeTime,
	}, true
}
