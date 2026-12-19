package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"
)

// Options configures the local HTTP server.
type Options struct {
	Host    string
	Port    int
	Version string
	Modules []string
	// MCP handles the /mcp endpoint when set.
	MCP http.Handler
	// Disabled builds the server in a non-listening configuration. Start
	// refuses to bind; used on platforms where a loopback endpoint is not safe.
	Disabled bool
}

// Server is Persona's local HTTP endpoint (health now; MCP later).
type Server struct {
	opts Options
	http *http.Server

	mu      sync.RWMutex
	running bool
	ln      net.Listener
}

// New builds the local server with its routes.
func New(opts Options) *Server {
	if opts.Host == "" {
		opts.Host = "127.0.0.1"
	}
	s := &Server{opts: opts}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	if opts.MCP != nil && !opts.Disabled {
		mux.Handle("/mcp", opts.MCP)
	}
	s.http = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	return s
}

// Host returns the bind address.
func (s *Server) Host() string { return s.opts.Host }

// Port returns the listen port.
func (s *Server) Port() int { return s.opts.Port }

// BaseURL returns the full local base URL.
func (s *Server) BaseURL() string {
	return fmt.Sprintf("http://%s:%d", s.opts.Host, s.opts.Port)
}

// Start listens on the configured address and serves until Shutdown.
func (s *Server) Start() error {
	if s.opts.Disabled {
		return errors.New("local server is disabled on this platform")
	}
	addr := fmt.Sprintf("%s:%d", s.opts.Host, s.opts.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	s.mu.Lock()
	s.ln = ln
	s.running = true
	s.mu.Unlock()

	err = s.http.Serve(ln)
	s.mu.Lock()
	s.running = false
	s.mu.Unlock()
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

// Running reports whether the server is listening.
func (s *Server) Running() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running
}

// Shutdown gracefully stops the server.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"name":    "persona",
		"version": s.opts.Version,
		"modules": s.opts.Modules,
		"time":    time.Now().UTC().Format(time.RFC3339),
	})
}
