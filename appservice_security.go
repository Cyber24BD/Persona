package main

import (
	"persona/internal/app"
)

// SecurityService exposes the optional on-device PIN app lock to the UI.
type SecurityService struct {
	rt *app.Runtime
}

func NewSecurityService(rt *app.Runtime) *SecurityService {
	return &SecurityService{rt: rt}
}

// Status returns whether app lock is enabled, locked, and its auto-lock time.
func (s *SecurityService) Status() (app.LockStatus, error) {
	return s.rt.LockStatus()
}

// Unlock verifies a PIN and unlocks the app when correct.
func (s *SecurityService) Unlock(pin string) (app.UnlockResult, error) {
	return s.rt.VerifyAppPin(pin)
}

// Lock locks the app immediately when app lock is enabled.
func (s *SecurityService) Lock() (app.LockStatus, error) {
	return s.rt.LockApp()
}

// SetPin enables app lock or changes the PIN. Current PIN is required when
// app lock is already enabled.
func (s *SecurityService) SetPin(currentPin, newPin string) (app.LockStatus, error) {
	return s.rt.SetAppPin(currentPin, newPin)
}

// ClearPin disables app lock. Current PIN is required when enabled.
func (s *SecurityService) ClearPin(currentPin string) (app.LockStatus, error) {
	return s.rt.ClearAppPin(currentPin)
}

// SetTimeout stores the idle auto-lock timeout in minutes (0 = manual only).
func (s *SecurityService) SetTimeout(minutes int) (app.LockStatus, error) {
	return s.rt.SetAppLockTimeout(minutes)
}
