package app

import (
	"os"
	"path/filepath"
	"runtime"
)

// Paths holds all filesystem locations Persona uses at runtime.
type Paths struct {
	DataDir     string
	Database    string
	Attachments string
	LogDir      string
	LogFile     string
	Fallback    string
}

// ResolvePaths determines the OS-appropriate data directory for Persona.
// An explicit override wins; otherwise it follows platform conventions:
//   - Windows: %APPDATA%\Persona
//   - Linux:   $XDG_DATA_HOME/persona or ~/.local/share/persona
//   - macOS:   ~/Library/Application Support/Persona
func ResolvePaths(override string) (Paths, error) {
	base := override
	if base == "" {
		base = os.Getenv("PERSONA_DATA_DIR")
	}
	if base == "" {
		var err error
		base, err = defaultDataDir()
		if err != nil {
			return Paths{}, err
		}
	}
	abs, err := filepath.Abs(base)
	if err != nil {
		return Paths{}, err
	}
	p := Paths{
		DataDir:     abs,
		Database:    filepath.Join(abs, "persona.db"),
		Attachments: filepath.Join(abs, "attachments"),
		LogDir:      filepath.Join(abs, "logs"),
		LogFile:     filepath.Join(abs, "logs", "persona.log"),
		Fallback:    filepath.Join(abs, "secrets.fallback"),
	}
	for _, dir := range []string{p.DataDir, p.Attachments, p.LogDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return Paths{}, err
		}
	}
	return p, nil
}

func defaultDataDir() (string, error) {
	switch runtime.GOOS {
	case "windows":
		if appData := os.Getenv("APPDATA"); appData != "" {
			return filepath.Join(appData, "Persona"), nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "AppData", "Roaming", "Persona"), nil
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support", "Persona"), nil
	default:
		if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
			return filepath.Join(xdg, "persona"), nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".local", "share", "persona"), nil
	}
}
