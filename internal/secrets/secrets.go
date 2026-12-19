// Package secrets stores API keys and tokens. It uses the OS keychain (or
// Android Keystore-backed secure storage) and falls back to a local file (mode
// 0600) when the platform secure store is not available.
package secrets

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

const serviceName = "persona"

// Store reads and writes secrets by key.
type Store struct {
	fallbackPath string
	fallbackOnly bool
	mu           sync.Mutex
}

// New creates a secret store. fallbackPath is used only when the platform
// secure store cannot be reached.
func New(fallbackPath string) *Store {
	return &Store{fallbackPath: fallbackPath}
}

// NewFallback creates a store that only uses the local fallback file and never
// touches the OS keychain or Android secure storage (useful for tests).
func NewFallback(fallbackPath string) *Store {
	return &Store{fallbackPath: fallbackPath, fallbackOnly: true}
}

func (s *Store) loadFallback() map[string]string {
	out := map[string]string{}
	raw, err := os.ReadFile(s.fallbackPath)
	if err != nil {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func (s *Store) saveFallback(data map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(s.fallbackPath), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.fallbackPath, raw, 0o600)
}

// Get returns a stored secret. An unknown key returns "" and no error.
func (s *Store) Get(key string) (string, error) {
	if key == "" {
		return "", nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.fallbackOnly {
		if v, found, err := secureGet(key); err == nil && found {
			return v, nil
		}
	}
	if data := s.loadFallback(); data[key] != "" {
		return data[key], nil
	}
	return "", nil
}

// Set stores or replaces a secret.
func (s *Store) Set(key, value string) error {
	if key == "" {
		return errors.New("secret key is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.fallbackOnly {
		if err := secureSet(key, value); err == nil {
			// Remove any old fallback copy so no stale secret stays on disk.
			if data := s.loadFallback(); data[key] != "" {
				delete(data, key)
				_ = s.saveFallback(data)
			}
			return nil
		}
	}
	data := s.loadFallback()
	data[key] = value
	return s.saveFallback(data)
}

// Delete removes a secret from both the platform secure store and the fallback file.
func (s *Store) Delete(key string) error {
	if key == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.fallbackOnly {
		_ = secureDelete(key)
	}
	data := s.loadFallback()
	if _, ok := data[key]; ok {
		delete(data, key)
		_ = s.saveFallback(data)
	}
	return nil
}
