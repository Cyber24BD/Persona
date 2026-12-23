package planner

import (
	"context"

	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers planner tables with the shared registry.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps the planner service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "planner" }

// Migrations returns planner tables.
func (m *Module) Migrations() []store.Migration { return migrations }

// Start has no background jobs.
func (m *Module) Start(ctx context.Context) error { return nil }
