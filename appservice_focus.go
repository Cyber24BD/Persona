package main

import (
	"errors"

	"persona/internal/app"
	"persona/internal/modules/focus"
)

// FocusService exposes focus/Pomodoro sessions to the UI.
type FocusService struct {
	rt *app.Runtime
}

func NewFocusService(rt *app.Runtime) *FocusService {
	return &FocusService{rt: rt}
}

func emitFocusChanged(action string, id int64) {
	emitChanged("focus", action, id)
}

func (s *FocusService) svc() (*focus.Service, error) {
	if s == nil || s.rt == nil || s.rt.Focus == nil {
		return nil, errors.New("focus module is not available")
	}
	return s.rt.Focus, nil
}

// GetActiveFocusSession returns the running or paused session, or null.
func (s *FocusService) GetActiveFocusSession() (*focus.FocusSession, error) {
	svc, err := s.svc()
	if err != nil {
		return nil, err
	}
	return svc.GetActiveSession()
}

// GetFocusSession returns one focus session by id.
func (s *FocusService) GetFocusSession(id int64) (focus.FocusSession, error) {
	svc, err := s.svc()
	if err != nil {
		return focus.FocusSession{}, err
	}
	return svc.GetSession(id)
}

// StartFocusSession starts a new focus session.
func (s *FocusService) StartFocusSession(in focus.SessionInput) (focus.FocusSession, error) {
	svc, err := s.svc()
	if err != nil {
		return focus.FocusSession{}, err
	}
	sess, err := svc.StartSession(in)
	if err != nil {
		return focus.FocusSession{}, err
	}
	emitFocusChanged("started", sess.ID)
	return sess, nil
}

// PauseFocusSession pauses a running focus session.
func (s *FocusService) PauseFocusSession(id int64) (focus.FocusSession, error) {
	svc, err := s.svc()
	if err != nil {
		return focus.FocusSession{}, err
	}
	sess, err := svc.PauseSession(id)
	if err != nil {
		return focus.FocusSession{}, err
	}
	emitFocusChanged("paused", sess.ID)
	return sess, nil
}

// ResumeFocusSession resumes a paused focus session.
func (s *FocusService) ResumeFocusSession(id int64) (focus.FocusSession, error) {
	svc, err := s.svc()
	if err != nil {
		return focus.FocusSession{}, err
	}
	sess, err := svc.ResumeSession(id)
	if err != nil {
		return focus.FocusSession{}, err
	}
	emitFocusChanged("resumed", sess.ID)
	return sess, nil
}

// CompleteFocusSession finishes a running or paused session, logging time and
// optional habit check-in.
func (s *FocusService) CompleteFocusSession(id int64) (focus.FocusSession, error) {
	svc, err := s.svc()
	if err != nil {
		return focus.FocusSession{}, err
	}
	sess, err := svc.CompleteSession(id)
	if err != nil {
		return focus.FocusSession{}, err
	}
	emitFocusChanged("completed", sess.ID)
	if sess.TimeEntryID > 0 {
		emitChanged("business", "logged", sess.TimeEntryID)
	}
	if sess.HabitLogged {
		emitChanged("habits", "logged", sess.HabitID)
	}
	if sess.PlannerBlockID > 0 {
		emitChanged("planner", "done", sess.PlannerBlockID)
	}
	return sess, nil
}

// CancelFocusSession cancels a running or paused focus session.
func (s *FocusService) CancelFocusSession(id int64) (focus.FocusSession, error) {
	svc, err := s.svc()
	if err != nil {
		return focus.FocusSession{}, err
	}
	sess, err := svc.CancelSession(id)
	if err != nil {
		return focus.FocusSession{}, err
	}
	emitFocusChanged("cancelled", sess.ID)
	return sess, nil
}

// ListFocusSessions returns focus history newest first.
func (s *FocusService) ListFocusSessions(filter focus.SessionFilter) ([]focus.FocusSession, error) {
	svc, err := s.svc()
	if err != nil {
		return nil, err
	}
	return svc.ListSessions(filter)
}

// TodayFocusSummary returns today's (or the given local date's) focus summary.
func (s *FocusService) TodayFocusSummary(date string) (focus.TodaySummary, error) {
	svc, err := s.svc()
	if err != nil {
		return focus.TodaySummary{}, err
	}
	return svc.TodaySummary(date)
}

// GetFocusSettings returns the default planned/break minutes.
func (s *FocusService) GetFocusSettings() (focus.FocusSettings, error) {
	svc, err := s.svc()
	if err != nil {
		return focus.FocusSettings{}, err
	}
	return svc.GetSettings()
}

// SaveFocusSettings saves the default planned/break minutes.
func (s *FocusService) SaveFocusSettings(in focus.FocusSettings) (focus.FocusSettings, error) {
	svc, err := s.svc()
	if err != nil {
		return focus.FocusSettings{}, err
	}
	saved, err := svc.SaveSettings(in)
	if err != nil {
		return focus.FocusSettings{}, err
	}
	emitFocusChanged("settings", 0)
	return saved, nil
}
