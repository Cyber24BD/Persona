package money

import (
	"context"

	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers the personal money workspace in the app registry.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps a money service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "money" }

// Migrations returns the money tables and initial currency/category catalog.
func (m *Module) Migrations() []store.Migration { return migrations }

// Start launches the shared background scanner for charges, reminders and auto rates.
func (m *Module) Start(ctx context.Context) error {
	m.svc.StartBackground()
	return nil
}

// Stop stops the background scanner.
func (m *Module) Stop(ctx context.Context) error {
	m.svc.StopBackground()
	return nil
}
