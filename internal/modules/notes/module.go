package notes

import (
	"context"

	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers the notes module in the app registry.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps a notes service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "notes" }

// Migrations returns the notes tables.
func (m *Module) Migrations() []store.Migration { return migrations }

// Start prepares the full-text index once the tables exist and starts the
// background Obsidian vault sync loop.
func (m *Module) Start(ctx context.Context) error {
	m.svc.ensureFTS()
	m.svc.StartObsidianSyncLoop()
	return nil
}

// Stop stops the background Obsidian vault sync loop.
func (m *Module) Stop(ctx context.Context) error {
	m.svc.StopObsidianSyncLoop()
	return nil
}
