package analysis

import (
	"strings"
	"time"
)

// StartScheduler starts the background report scheduler. It checks every 30
// seconds and creates a report once per period when the scheduled time passes.
func (s *Service) StartScheduler() {
	s.schedStartOnce.Do(func() {
		go func() {
			s.runScheduled(time.Now())
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-s.schedStop:
					return
				case now := <-ticker.C:
					s.runScheduled(now)
				}
			}
		}()
	})
}

// StopScheduler stops the background report scheduler.
func (s *Service) StopScheduler() {
	s.schedStopOnce.Do(func() {
		close(s.schedStop)
	})
}

// runScheduled creates due reports for the given local time. It does nothing
// when a report for that period already exists.
func (s *Service) runScheduled(now time.Time) {
	s.schedMu.Lock()
	defer s.schedMu.Unlock()
	settings, err := s.GetSchedule()
	if err != nil {
		return
	}
	today := now.Format(dateLayout)
	clock := now.Format("15:04")

	if settings.DailyEnabled && clock >= settings.DailyTime {
		if !s.reportExists(kindDaily, today) {
			_, _ = s.generateFor(kindDaily, now, settings.AutoAI)
		}
	}
	if settings.WeeklyEnabled && strings.EqualFold(weekdays[int(now.Weekday())], settings.WeeklyDay) && clock >= settings.WeeklyTime {
		ws := weekStart(today)
		if !s.reportExists(kindWeekly, ws) {
			_, _ = s.generateFor(kindWeekly, now, settings.AutoAI)
		}
	}
	s.runWeeklyReviewNudge(now, settings)
}

func (s *Service) reportExists(kind, periodStart string) bool {
	var id int64
	err := s.db.DB().QueryRow(`SELECT id FROM reports WHERE kind = ? AND period_start = ?`, kind, periodStart).Scan(&id)
	return err == nil
}
