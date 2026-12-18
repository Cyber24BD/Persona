package analysis

import (
	"context"

	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers the report tables and runs the report scheduler.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps the analysis service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "analysis" }

// Migrations returns the analysis tables.
func (m *Module) Migrations() []store.Migration { return migrations }

// Start starts the report scheduler.
func (m *Module) Start(context.Context) error {
	m.svc.StartScheduler()
	return nil
}

// Stop stops the report scheduler.
func (m *Module) Stop(context.Context) error {
	m.svc.StopScheduler()
	return nil
}
