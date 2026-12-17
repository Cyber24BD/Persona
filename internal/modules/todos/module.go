package todos

import (
	"context"

	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers the todos module in the app registry.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps a todos service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "todos" }

// Migrations returns the todos tables.
func (m *Module) Migrations() []store.Migration { return migrations }

// Start begins the reminder scan loop.
func (m *Module) Start(ctx context.Context) error {
	m.svc.startReminders(ctx)
	return nil
}

// Stop ends the reminder scan loop.
func (m *Module) Stop(context.Context) error {
	m.svc.stopReminders()
	return nil
}
