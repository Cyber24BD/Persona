package skills

import (
	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers the skills module in the app registry.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps a skills service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "skills" }

// Migrations returns the skills tables.
func (m *Module) Migrations() []store.Migration { return migrations }
