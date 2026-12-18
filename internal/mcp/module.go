package mcp

import (
	"context"

	"persona/internal/modules"
	"persona/internal/store"
)

// Module registers the MCP tables in the app registry.
type Module struct {
	modules.Base
	svc *Service
}

// NewModule wraps an MCP service as a module.
func NewModule(svc *Service) *Module { return &Module{svc: svc} }

// Name is the module name.
func (m *Module) Name() string { return "mcp" }

// Migrations returns the MCP tables.
func (m *Module) Migrations() []store.Migration { return migrations }

// Start prepares the bearer token and registers enabled client tools.
func (m *Module) Start(context.Context) error {
	if _, err := m.svc.ensureToken(); err != nil {
		return err
	}
	m.svc.SyncTools()
	return nil
}
