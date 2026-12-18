package backupsync

import (
	"context"

	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers Cloud Sync metadata migrations and starts the scheduler.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps the sync service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "backupsync" }

// Migrations creates the device-local sync metadata tables.
func (m *Module) Migrations() []store.Migration { return Migrations }

// Start starts the automatic sync scheduler.
func (m *Module) Start(context.Context) error {
	m.svc.StartScheduler()
	return nil
}

// Stop stops the automatic sync scheduler.
func (m *Module) Stop(context.Context) error {
	m.svc.StopScheduler()
	return nil
}
