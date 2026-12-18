package secrets

import (
	"path/filepath"
	"testing"
)

func TestFallbackRoundTrip(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "secrets.fallback"))
	if v, err := s.Get("missing"); err != nil || v != "" {
		t.Fatalf("missing key: got %q, %v", v, err)
	}
	if err := s.Set("k1", "secret-value"); err != nil {
		t.Fatalf("set: %v", err)
	}
	if v, err := s.Get("k1"); err != nil || v != "secret-value" {
		t.Fatalf("get: got %q, %v", v, err)
	}
	if err := s.Delete("k1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if v, _ := s.Get("k1"); v != "" {
		t.Fatalf("value still present: %q", v)
	}
	if err := s.Set("", "x"); err == nil {
		t.Fatal("empty key must fail")
	}
}
