package journal

import (
	"context"

	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers the journal module in the app registry.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps a journal service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "journal" }

// Migrations returns the journal tables.
func (m *Module) Migrations() []store.Migration { return migrations }

// Start begins the daily journal reminder scan loop.
func (m *Module) Start(ctx context.Context) error {
	m.svc.startReminders(ctx)
	return nil
}

// Stop ends the reminder scan loop.
func (m *Module) Stop(context.Context) error {
	m.svc.stopReminders()
	return nil
}
