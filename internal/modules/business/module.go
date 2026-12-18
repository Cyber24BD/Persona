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

// Start does nothing: business has no background jobs yet.
func (m *Module) Start(context.Context) error { return nil }

// Stop does nothing.
func (m *Module) Stop(context.Context) error { return nil }
