package business

import (
	"context"

	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers the business module in the app registry.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps a business service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "business" }

// Migrations returns the business tables.
func (m *Module) Migrations() []store.Migration { return migrations }

// Start begins the recurring money and bill reminder scan loop.
func (m *Module) Start(ctx context.Context) error {
	if m.svc != nil {
		m.svc.startBackground(ctx)
	}
	return nil
}

// Stop ends the background scan loop.
func (m *Module) Stop(context.Context) error {
	if m.svc != nil {
		m.svc.stopBackground()
	}
	return nil
}
