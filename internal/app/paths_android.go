//go:build android

package app

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// defaultDataDir uses the Android app sandbox for persistent data. The Wails
// runtime exposes getFilesDir() as the mobile storage path; PERSONA_DATA_DIR
// still wins in ResolvePaths when explicitly set.
func defaultDataDir() (string, error) {
	if base := application.Mobile.StoragePath(); base != "" {
		return filepath.Join(base, "Persona"), nil
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, "Persona"), nil
	}
	return "", errors.New("could not resolve the Android app storage directory")
}
