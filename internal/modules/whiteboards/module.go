package whiteboards

import (
	"context"

	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers the whiteboards module in the app registry.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps a whiteboards service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "whiteboards" }

// Migrations returns the whiteboard tables.
func (m *Module) Migrations() []store.Migration { return migrations }

// Start does nothing; the module has no background workers.
func (m *Module) Start(ctx context.Context) error { return nil }
