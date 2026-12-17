package schedule

import (
	"context"

	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers the schedule module in the app registry.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps a schedule service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "schedule" }

// Migrations returns the schedule tables.
func (m *Module) Migrations() []store.Migration { return migrations }

// Start begins the reminder scan and ICS refresh loops.
func (m *Module) Start(ctx context.Context) error {
	m.svc.startBackground(ctx)
	return nil
}

// Stop ends the background loops.
func (m *Module) Stop(context.Context) error {
	m.svc.stopBackground()
	return nil
}
