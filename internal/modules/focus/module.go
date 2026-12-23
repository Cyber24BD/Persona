package focus

import (
	"context"

	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers focus tables and runs the auto-complete/break ticker.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps the focus service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return ModuleName }

// Migrations returns focus tables.
func (m *Module) Migrations() []store.Migration { return migrations }

// Start begins the background timer/break ticker.
func (m *Module) Start(ctx context.Context) error {
	m.svc.StartBackground(ctx)
	return nil
}

// Stop ends the background ticker.
func (m *Module) Stop(context.Context) error {
	m.svc.StopBackground()
	return nil
}
