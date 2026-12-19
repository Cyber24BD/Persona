package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestHealthEndpointAndShutdown(t *testing.T) {
	s := New(Options{Host: "127.0.0.1", Port: 0, Version: "1.2.3", Modules: []string{"todos", "notes"}})
	done := make(chan error, 1)
	go func() { done <- s.Start() }()

	deadline := time.Now().Add(2 * time.Second)
	for {
		s.mu.RLock()
		ln := s.ln
		s.mu.RUnlock()
		if s.Running() && ln != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("server did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}

	s.mu.RLock()
	addr := s.ln.Addr().String()
	s.mu.RUnlock()
	resp, err := http.Get(fmt.Sprintf("http://%s/health", addr))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" || body["name"] != "persona" || body["version"] != "1.2.3" {
		t.Fatalf("unexpected health body: %v", body)
	}
	mods, _ := body["modules"].([]any)
	if len(mods) != 2 || mods[0] != "todos" || mods[1] != "notes" {
		t.Fatalf("unexpected modules: %v", body["modules"])
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Start returned error after shutdown: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server did not stop")
	}
	if s.Running() {
		t.Fatal("server still reports running after shutdown")
	}
}

func TestDefaultHostIsLocalhostOnly(t *testing.T) {
	s := New(Options{Port: 11436})
	if s.Host() != "127.0.0.1" {
		t.Fatalf("default host = %q, want 127.0.0.1", s.Host())
	}
	if s.BaseURL() != "http://127.0.0.1:11436" {
		t.Fatalf("base URL = %q", s.BaseURL())
	}
}

func TestDisabledServerRefusesToStart(t *testing.T) {
	s := New(Options{Host: "127.0.0.1", Port: 0, Disabled: true})
	if err := s.Start(); err == nil {
		t.Fatal("disabled server should not start")
	}
	if s.Running() {
		t.Fatal("disabled server reported running")
	}
}
