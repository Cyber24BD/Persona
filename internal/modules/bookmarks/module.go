package bookmarks

import (
	"context"

	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers the bookmarks module in the app registry.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps a bookmarks service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "bookmarks" }

// Migrations returns the bookmarks tables.
func (m *Module) Migrations() []store.Migration { return migrations }

// Start prepares the full-text index once the tables exist.
func (m *Module) Start(ctx context.Context) error {
	m.svc.ensureFTS()
	return nil
}
