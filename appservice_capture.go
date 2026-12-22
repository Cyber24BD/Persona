package main

import (
	"persona/internal/app"
	"persona/internal/capture"
)

// CaptureService exposes the natural-language Quick Capture parser and
// creator to the Wails frontend.
type CaptureService struct {
	rt *app.Runtime
}

func NewCaptureService(rt *app.Runtime) *CaptureService {
	return &CaptureService{rt: rt}
}

// Preview parses a sentence and returns the record it would create, without
// saving anything. The UI calls this on every keystroke for the live preview.
func (s *CaptureService) Preview(text string) (capture.Parsed, error) {
	return s.rt.Capture.Preview(text)
}

// Create parses a sentence and saves the matching todo, event, habit or note.
func (s *CaptureService) Create(text string) (capture.Result, error) {
	return s.rt.Capture.Create(text)
}
