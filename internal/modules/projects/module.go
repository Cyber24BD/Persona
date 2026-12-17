package projects

import (
	"context"

	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers the projects module in the app registry.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps a projects service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "projects" }

// Migrations returns the projects tables.
func (m *Module) Migrations() []store.Migration { return migrations }

// Start has no background jobs yet.
func (m *Module) Start(context.Context) error { return nil }

// Stop has no background jobs yet.
func (m *Module) Stop(context.Context) error { return nil }
