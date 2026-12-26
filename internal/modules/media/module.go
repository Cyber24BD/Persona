package media

import (
	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers the media/library module in the app registry.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps a library service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "media" }

// Migrations returns the media tables.
func (m *Module) Migrations() []store.Migration { return migrations }
