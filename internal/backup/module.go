package backup

import (
	"context"

	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers backup lifecycle and runs the backup scheduler.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps the backup service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "backup" }

// Migrations returns no tables; backup settings live in the settings table.
func (m *Module) Migrations() []store.Migration { return nil }

// Start starts the backup scheduler.
func (m *Module) Start(context.Context) error {
	m.svc.StartScheduler()
	return nil
}

// Stop stops the backup scheduler.
func (m *Module) Stop(context.Context) error {
	m.svc.StopScheduler()
	return nil
}
