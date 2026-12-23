package ai

import (
	"context"

	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers the AI tables in the app registry.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps an AI service as a module (for migrations).
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "ai" }

// Migrations returns the AI tables.
func (m *Module) Migrations() []store.Migration { return migrations }

// Start starts the automation scheduler ticker.
func (m *Module) Start(context.Context) error {
	m.svc.StartAutomationScheduler()
	return nil
}

// Stop stops the automation scheduler and cancels running automation and chat
// turns.
func (m *Module) Stop(context.Context) error {
	m.svc.StopAutomationScheduler()
	m.svc.StopAll()
	return nil
}
