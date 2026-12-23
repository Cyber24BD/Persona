package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"

	"persona/internal/app"
)

// AppService exposes Persona's backend operations to the Wails frontend.
type AppService struct {
	runtime *app.Runtime
}

func NewAppService(rt *app.Runtime) *AppService {
	return &AppService{runtime: rt}
}

// SharedContent is text/URLs shared into Persona from another Android app.
type SharedContent struct {
	Texts      []string `json:"texts"`
	Subject    string   `json:"subject"`
	ReceivedAt int64    `json:"receivedAt"`
}

// ConsumeSharedContent returns and clears the pending Android share payload
// written by the native host. It returns an empty result when nothing is
// pending (on desktop this is always empty).
func (s *AppService) ConsumeSharedContent() (SharedContent, error) {
	out := SharedContent{Texts: []string{}}
	if s == nil || s.runtime == nil || s.runtime.Paths.DataDir == "" {
		return out, nil
	}
	path := filepath.Join(s.runtime.Paths.DataDir, "pending_share.json")
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() <= 0 || info.Size() > 512*1024 {
		if err == nil && info.IsDir() {
			return out, nil
		}
		if err != nil && !os.IsNotExist(err) {
			return out, err
		}
		return out, nil
	}
	raw, err := os.ReadFile(path)
	_ = os.Remove(path)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return out, err
	}
	var payload SharedContent
	if err := json.Unmarshal(raw, &payload); err != nil {
		return out, errors.New("shared content is malformed")
	}
	if len(payload.Texts) > 20 {
		payload.Texts = payload.Texts[:20]
	}
	clean := make([]string, 0, len(payload.Texts))
	for _, text := range payload.Texts {
		text = strings.ReplaceAll(text, "\x00", "")
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		if utf8.RuneCountInString(text) > 50000 {
			text = string([]rune(text)[:50000]) + "…"
		}
		clean = append(clean, text)
	}
	subject := strings.TrimSpace(strings.ReplaceAll(payload.Subject, "\x00", ""))
	if utf8.RuneCountInString(subject) > 500 {
		subject = string([]rune(subject)[:500])
	}
	out.Texts = clean
	out.Subject = subject
	out.ReceivedAt = payload.ReceivedAt
	return out, nil
}

// Status is the Today screen and shell header payload.
type Status struct {
	AppName         string            `json:"appName"`
	Version         string            `json:"version"`
	Platform        string            `json:"platform"`
	ServerURL       string            `json:"serverUrl"`
	MCPServerURL    string            `json:"mcpServerUrl"`
	Host            string            `json:"host"`
	Port            int               `json:"port"`
	ServerRunning   bool              `json:"serverRunning"`
	ServerSupported bool              `json:"serverSupported"`
	DataDir         string            `json:"dataDir"`
	Database        string            `json:"database"`
	Attachments     string            `json:"attachmentsDir"`
	SchemaVersion   int               `json:"schemaVersion"`
	Modules         []string          `json:"modules"`
	Settings        map[string]string `json:"settings"`
}

func (s *AppService) GetStatus() (Status, error) {
	rt := s.runtime
	schema, _ := rt.Store.AppliedMigrations()
	settings, _ := rt.Store.AllSettings()
	if settings == nil {
		settings = map[string]string{}
	}
	mods := rt.Registry.Names()
	if mods == nil {
		mods = []string{}
	}
	supported := app.LocalServerSupported()
	serverURL, mcpServerURL := "", ""
	running := false
	if supported {
		serverURL = rt.Server.BaseURL()
		mcpServerURL = serverURL + "/mcp"
		running = rt.Server.Running()
	}
	return Status{
		AppName:         "Persona",
		Version:         app.Version,
		Platform:        runtime.GOOS,
		ServerURL:       serverURL,
		MCPServerURL:    mcpServerURL,
		Host:            rt.Server.Host(),
		Port:            rt.Server.Port(),
		ServerRunning:   running,
		ServerSupported: supported,
		DataDir:         rt.Paths.DataDir,
		Database:        rt.Paths.Database,
		Attachments:     rt.Paths.Attachments,
		SchemaVersion:   schema,
		Modules:         mods,
		Settings:        settings,
	}, nil
}

func (s *AppService) GetSettings() (map[string]string, error) {
	settings, err := s.runtime.Store.AllSettings()
	if err != nil {
		return nil, err
	}
	if settings == nil {
		settings = map[string]string{}
	}
	return settings, nil
}

// SearchAll searches the workspace for the command palette universal search.
func (s *AppService) SearchAll(query string, limit int) ([]app.SearchHit, error) {
	return s.runtime.SearchAll(query, limit)
}

// SearchAllFiltered searches the workspace with an optional module filter
// (projects, todos, journal, goals, notes, habits or business).
func (s *AppService) SearchAllFiltered(query string, module string, limit int) ([]app.SearchHit, error) {
	return s.runtime.SearchAllFiltered(query, module, limit)
}

func (s *AppService) SetSetting(key, value string) error {
	if key == "" {
		return errors.New("setting key is required")
	}
	switch key {
	case "mcp_port":
		p, err := strconv.Atoi(value)
		if err != nil || p < 1024 || p > 65535 {
			return errors.New("port must be a number between 1024 and 65535")
		}
	case "week_start":
		if value != "monday" && value != "sunday" {
			return errors.New("week start must be monday or sunday")
		}
	case "currency":
		value = strings.ToUpper(strings.TrimSpace(value))
		if len(value) != 3 {
			return errors.New("currency must be a 3-letter code")
		}
		for _, r := range value {
			if r < 'A' || r > 'Z' {
				return errors.New("currency must be a 3-letter code")
			}
		}
	}
	return s.runtime.Store.SetSetting(key, value)
}
