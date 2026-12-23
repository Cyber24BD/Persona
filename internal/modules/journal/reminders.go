package journal

import (
	"context"
	"strings"
	"time"
)

const (
	reminderScanSec    = 30
	reminderFiredKey   = "journal_reminder_fired_date"
	reminderTimeLayout = "15:04"
)

// Reminder is emitted when a daily journal reminder is due and today's entry
// has not been written yet.
type Reminder struct {
	Date   string `json:"date"`
	Time   string `json:"time"`
	Prompt string `json:"prompt"`
}

// SetReminderHook sets the callback used when a journal reminder fires.
func (s *Service) SetReminderHook(fn func(Reminder)) {
	s.mu.Lock()
	s.reminder = fn
	s.mu.Unlock()
}

func (s *Service) startReminders(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	s.cancel = cancel
	s.mu.Unlock()
	go func() {
		s.checkRemindersAt(time.Now())
		ticker := time.NewTicker(reminderScanSec * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				s.checkRemindersAt(now)
			}
		}
	}()
}

func (s *Service) stopReminders() {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.mu.Unlock()
}

// CheckReminderAt evaluates the journal reminder at a local time and returns
// the reminder when it fires. It records the daily fire so it runs at most
// once per day, and skips days that already have an entry.
func (s *Service) CheckReminderAt(now time.Time) (Reminder, bool) {
	settings, err := s.GetSettings()
	if err != nil || !settings.ReminderEnabled {
		return Reminder{}, false
	}
	today := now.Format(dateLayout)
	clock := now.Format(reminderTimeLayout)
	if clock < settings.ReminderTime {
		return Reminder{}, false
	}
	if fired, ok, _ := s.db.GetSetting(reminderFiredKey); ok && strings.TrimSpace(fired) == today {
		return Reminder{}, false
	}
	// Record the fire before checking the entry so a failing query cannot
	// retrigger the reminder every scan tick.
	_ = s.db.SetSetting(reminderFiredKey, today)
	var count int
	if err := s.db.DB().QueryRow(`SELECT COUNT(*) FROM journal_entries WHERE entry_date = ?`, today).Scan(&count); err != nil {
		return Reminder{}, false
	}
	if count > 0 {
		return Reminder{}, false
	}
	prompt := strings.TrimSpace(settings.ReflectionPrompt)
	if prompt == "" {
		prompt = "Take a minute to capture how today felt."
	}
	return Reminder{Date: today, Time: settings.ReminderTime, Prompt: prompt}, true
}

func (s *Service) checkRemindersAt(now time.Time) {
	s.mu.Lock()
	hook := s.reminder
	s.mu.Unlock()
	// Skip claiming the day's reminder until the app has wired its delivery
	// hook (the scheduler starts before the Wails shell wires hooks).
	if hook == nil {
		return
	}
	rem, ok := s.CheckReminderAt(now)
	if !ok {
		return
	}
	hook(rem)
}
