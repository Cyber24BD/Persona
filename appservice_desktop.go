package main

import (
	"persona/internal/app"
)

// DesktopStatus describes desktop shell features for Settings.
type DesktopStatus struct {
	Desktop            bool   `json:"desktop"`
	Tray               bool   `json:"tray"`
	GlobalHotkey       string `json:"globalHotkey"`
	AutostartSupported bool   `json:"autostartSupported"`
	AutostartEnabled   bool   `json:"autostartEnabled"`
	CurrentVersion     string `json:"currentVersion"`
}

// DesktopService exposes tray/autostart/update-check controls to the UI.
type DesktopService struct {
	rt *app.Runtime
}

func NewDesktopService(rt *app.Runtime) *DesktopService {
	return &DesktopService{rt: rt}
}

func (s *DesktopService) Status() (DesktopStatus, error) {
	supported, enabled, err := platformAutostartState()
	if err != nil {
		return DesktopStatus{}, err
	}
	return DesktopStatus{
		Desktop:            platformDesktopSupported(),
		Tray:               platformTrayEnabled(),
		GlobalHotkey:       platformGlobalHotkey(),
		AutostartSupported: supported,
		AutostartEnabled:   enabled,
		CurrentVersion:     app.Version,
	}, nil
}

func (s *DesktopService) SetAutostart(enabled bool) (DesktopStatus, error) {
	if err := platformSetAutostart(enabled); err != nil {
		return DesktopStatus{}, err
	}
	return s.Status()
}

func (s *DesktopService) CheckForUpdates() (app.UpdateInfo, error) {
	return s.rt.CheckForUpdates()
}
