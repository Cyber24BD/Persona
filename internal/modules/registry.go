package modules

import (
	"context"

	"persona/internal/store"
)

// Module is one self-contained Persona feature. Each module owns its tables,
// migrations, services and (from M8) AI/MCP tools.
type Module interface {
	Name() string
	Migrations() []store.Migration
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

// Registry holds the registered modules in fixed order.
type Registry struct {
	modules []Module
}

// NewRegistry builds a registry from the given modules.
func NewRegistry(modules ...Module) *Registry {
	return &Registry{modules: modules}
}

// Modules returns the registered modules in order.
func (r *Registry) Modules() []Module { return r.modules }

// Names returns the module names in order.
func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.modules))
	for _, m := range r.modules {
		names = append(names, m.Name())
	}
	return names
}

// ApplyMigrations applies each module's own migrations.
func (r *Registry) ApplyMigrations(st *store.Store) error {
	for _, m := range r.modules {
		if err := st.ApplyModuleMigrations(m.Name(), m.Migrations()); err != nil {
			return err
		}
	}
	return nil
}

// StartAll starts modules in order. On failure it stops the already started ones.
func (r *Registry) StartAll(ctx context.Context) error {
	for i, m := range r.modules {
		if err := m.Start(ctx); err != nil {
			for j := i - 1; j >= 0; j-- {
				_ = r.modules[j].Stop(ctx)
			}
			return err
		}
	}
	return nil
}

// StopAll stops modules in reverse order.
func (r *Registry) StopAll(ctx context.Context) error {
	for i := len(r.modules) - 1; i >= 0; i-- {
		_ = r.modules[i].Stop(ctx)
	}
	return nil
}

// Base provides no-op lifecycle methods for modules without background jobs.
type Base struct{}

// Start does nothing.
func (Base) Start(context.Context) error { return nil }

// Stop does nothing.
func (Base) Stop(context.Context) error { return nil }
