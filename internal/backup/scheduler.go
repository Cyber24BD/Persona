package backup

import (
	"context"
	"strings"
	"time"
)

// StartScheduler starts the background backup scheduler. On start it handles
// the "on app start" schedule (a backup when the last one is older than 24
// hours or missing), then checks every 60 seconds for daily and weekly times.
func (s *Service) StartScheduler() {
	s.schedStartOnce.Do(func() {
		go func() {
			s.checkOnStart(s.now())
			ticker := time.NewTicker(60 * time.Second)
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

// StopScheduler stops the background scheduler.
func (s *Service) StopScheduler() {
	s.schedStopOnce.Do(func() {
		close(s.schedStop)
	})
}

func parseLocalTime(rfc string) time.Time {
	if strings.TrimSpace(rfc) == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(rfc))
	if err != nil {
		return time.Time{}
	}
	return t.In(time.Local)
}

func localMonday(now time.Time) string {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	offset := (int(day.Weekday()) + 6) % 7
	return day.AddDate(0, 0, -offset).Format("2006-01-02")
}

// checkOnStart makes a backup if the schedule is "on_app_start" and the last
// backup is missing or older than 24 hours.
func (s *Service) checkOnStart(now time.Time) {
	s.schedMu.Lock()
	defer s.schedMu.Unlock()
	sch, err := s.GetSchedule()
	if err != nil || sch.Folder == "" || sch.Schedule != scheduleOnStart {
		return
	}
	last := parseLocalTime(sch.LastBackupAt)
	if last.IsZero() || now.Sub(last) >= 24*time.Hour {
		_, _ = s.createBackupIn(context.Background(), sch.Folder, backupPrefix, true)
	}
}

// runScheduled creates a backup when a daily or weekly time is due. It uses
// the last backup date so each day or week gets one automatic backup.
func (s *Service) runScheduled(now time.Time) {
	s.schedMu.Lock()
	defer s.schedMu.Unlock()
	sch, err := s.GetSchedule()
	if err != nil || sch.Folder == "" {
		return
	}
	clock := now.Format("15:04")
	today := now.Format("2006-01-02")
	lastDate := ""
	if last := parseLocalTime(sch.LastBackupAt); !last.IsZero() {
		lastDate = last.Format("2006-01-02")
	}
	switch sch.Schedule {
	case scheduleDaily:
		if clock < sch.Time || lastDate == today {
			return
		}
		_, _ = s.createBackupIn(context.Background(), sch.Folder, backupPrefix, true)
	case scheduleWeekly:
		weekdayName := weekdays[int(now.Weekday())]
		if !strings.EqualFold(weekdayName, sch.Weekday) || clock < sch.Time {
			return
		}
		if lastDate != "" && lastDate >= localMonday(now) {
			return
		}
		_, _ = s.createBackupIn(context.Background(), sch.Folder, backupPrefix, true)
	}
}
