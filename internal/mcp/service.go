package mcp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"persona/internal/ai"
	"persona/internal/secrets"
	"persona/internal/store"
)

const (
	tokenKey        = "mcp_token"
	settingEnabled  = "mcp_enabled"
	settingReadOnly = "mcp_readonly"
	moduleName      = "mcp"
)

// ServerStatus describes the local MCP server.
type ServerStatus struct {
	// Available is false when the platform does not allow the local loopback
	// HTTP server (for example Android). When false, URL and Token are empty.
	Available bool   `json:"available"`
	Enabled   bool   `json:"enabled"`
	ReadOnly  bool   `json:"readOnly"`
	URL       string `json:"url"`
	Token     string `json:"token"`
	Tools     int    `json:"tools"`
}

// CallLog is one recent MCP call (server or client).
type CallLog struct {
	ID         int64  `json:"id"`
	Source     string `json:"source"`
	ToolName   string `json:"toolName"`
	ServerName string `json:"serverName"`
	Status     string `json:"status"`
	DurationMS int64  `json:"durationMs"`
	Error      string `json:"error"`
	CreatedAt  string `json:"createdAt"`
}

// ServerInput adds or edits an outside MCP server used as a client.
type ServerInput struct {
	ID        int64             `json:"id"`
	Name      string            `json:"name"`
	Transport string            `json:"transport"`
	Command   string            `json:"command"`
	Args      []string          `json:"args"`
	Env       map[string]string `json:"env"`
	Cwd       string            `json:"cwd"`
	URL       string            `json:"url"`
	Headers   map[string]string `json:"headers"`
	Enabled   bool              `json:"enabled"`
}

// ClientServer is a stored outside MCP server.
type ClientServer struct {
	ID               int64             `json:"id"`
	Name             string            `json:"name"`
	Transport        string            `json:"transport"`
	Command          string            `json:"command"`
	Args             []string          `json:"args"`
	Env              map[string]string `json:"env"`
	Cwd              string            `json:"cwd"`
	URL              string            `json:"url"`
	Headers          map[string]string `json:"headers"`
	Enabled          bool              `json:"enabled"`
	ToolCount        int               `json:"toolCount"`
	EnabledToolCount int               `json:"enabledToolCount"`
	CreatedAt        string            `json:"createdAt"`
	UpdatedAt        string            `json:"updatedAt"`
}

// ClientTool is one discovered tool of an outside MCP server.
type ClientTool struct {
	ID           int64  `json:"id"`
	ServerID     int64  `json:"serverId"`
	ServerName   string `json:"serverName"`
	ToolName     string `json:"toolName"`
	FullName     string `json:"fullName"`
	Description  string `json:"description"`
	InputSchema  string `json:"inputSchema"`
	ReadOnly     bool   `json:"readOnly"`
	Enabled      bool   `json:"enabled"`
	DiscoveredAt string `json:"discoveredAt"`
}

// Service owns the local MCP server, the MCP client and their call log.
type Service struct {
	db      *store.Store
	secrets *secrets.Store
	ai      *ai.Service
	version string

	mu      sync.Mutex
	baseURL func() string
	emit    func(name string, payload any)

	serverAvailable atomic.Bool
}

// NewService builds the MCP service around the shared AI tool registry.
func NewService(st *store.Store, sec *secrets.Store, aiSvc *ai.Service, version string) *Service {
	svc := &Service{
		db:      st,
		secrets: sec,
		ai:      aiSvc,
		version: version,
		baseURL: func() string { return "http://127.0.0.1:11436" },
	}
	svc.serverAvailable.Store(true)
	return svc
}

// SetLocalServerAvailable records whether this platform can expose the local
// loopback HTTP server. When false, Status reports the server unavailable and
// does not mint or reveal a token.
func (s *Service) SetLocalServerAvailable(v bool) { s.serverAvailable.Store(v) }

// SetBaseURL wires the live local server address.
func (s *Service) SetBaseURL(fn func() string) {
	if fn != nil {
		s.baseURL = fn
	}
}

// SetEmit wires the UI event emitter.
func (s *Service) SetEmit(fn func(name string, payload any)) { s.emit = fn }

func (s *Service) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

func nowRFC() string { return time.Now().UTC().Format(time.RFC3339) }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// --- Settings and token ---

func (s *Service) settingBool(key string, def bool) bool {
	raw, ok, _ := s.db.GetSetting(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return def
	}
	raw = strings.ToLower(strings.TrimSpace(raw))
	return raw == "1" || raw == "true" || raw == "on"
}

func (s *Service) setSettingBool(key string, v bool) error {
	val := "0"
	if v {
		val = "1"
	}
	return s.db.SetSetting(key, val)
}

func (s *Service) enabled() bool  { return s.settingBool(settingEnabled, true) }
func (s *Service) readonly() bool { return s.settingBool(settingReadOnly, false) }

// ServerURL returns the local MCP endpoint.
func (s *Service) ServerURL() string {
	base := "http://127.0.0.1:11436"
	if s.baseURL != nil {
		if v := strings.TrimRight(strings.TrimSpace(s.baseURL()), "/"); v != "" {
			base = v
		}
	}
	return base + "/mcp"
}

func generateToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (s *Service) ensureToken() (string, error) {
	if tok, _ := s.secrets.Get(tokenKey); strings.TrimSpace(tok) != "" {
		return tok, nil
	}
	tok, err := generateToken()
	if err != nil {
		return "", err
	}
	if err := s.secrets.Set(tokenKey, tok); err != nil {
		return "", err
	}
	return tok, nil
}

// RotateToken generates and stores a new bearer token.
func (s *Service) RotateToken() (string, error) {
	tok, err := generateToken()
	if err != nil {
		return "", err
	}
	if err := s.secrets.Set(tokenKey, tok); err != nil {
		return "", err
	}
	s.emitEvent("mcp:servers", map[string]any{"action": "token"})
	return tok, nil
}

// Status returns the server settings and current token.
func (s *Service) Status() (ServerStatus, error) {
	if !s.serverAvailable.Load() {
		return ServerStatus{
			Available: false,
			Enabled:   false,
			ReadOnly:  s.readonly(),
		}, nil
	}
	tok, err := s.ensureToken()
	if err != nil {
		return ServerStatus{}, err
	}
	count := 0
	for _, t := range s.ai.Tools().List() {
		if s.readonly() && t.Kind != ai.KindRead {
			continue
		}
		count++
	}
	return ServerStatus{
		Available: true,
		Enabled:   s.enabled(),
		ReadOnly:  s.readonly(),
		URL:       s.ServerURL(),
		Token:     tok,
		Tools:     count,
	}, nil
}

// SetEnabled turns the local MCP server on or off.
func (s *Service) SetEnabled(v bool) error {
	if err := s.setSettingBool(settingEnabled, v); err != nil {
		return err
	}
	s.emitEvent("mcp:servers", map[string]any{"action": "enabled"})
	return nil
}

// SetReadOnly turns read-only mode on or off.
func (s *Service) SetReadOnly(v bool) error {
	if err := s.setSettingBool(settingReadOnly, v); err != nil {
		return err
	}
	s.emitEvent("mcp:servers", map[string]any{"action": "readonly"})
	return nil
}

// --- Call log ---

func (s *Service) logCall(source, toolName, serverName, status string, dur time.Duration, errMsg string) {
	_, _ = s.db.DB().Exec(
		`INSERT INTO mcp_call_log(source, tool_name, server_name, status, duration_ms, error, created_at) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		source, toolName, serverName, status, dur.Milliseconds(), errMsg, nowRFC(),
	)
	s.emitEvent("mcp:calls", map[string]any{"source": source, "tool": toolName})
}

// ListCallLog returns recent MCP calls, newest first.
func (s *Service) ListCallLog(limit int) ([]CallLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.DB().Query(
		`SELECT id, source, tool_name, server_name, status, duration_ms, error, created_at
		 FROM mcp_call_log ORDER BY id DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CallLog{}
	for rows.Next() {
		var c CallLog
		if err := rows.Scan(&c.ID, &c.Source, &c.ToolName, &c.ServerName, &c.Status, &c.DurationMS, &c.Error, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ClearCallLog removes all call log rows.
func (s *Service) ClearCallLog() error {
	_, err := s.db.DB().Exec(`DELETE FROM mcp_call_log`)
	if err == nil {
		s.emitEvent("mcp:calls", map[string]any{"action": "cleared"})
	}
	return err
}

// --- Client server storage ---

func normalizeServerInput(in ServerInput) (ServerInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return in, errors.New("server name is required")
	}
	if utf8.RuneCountInString(in.Name) > 80 {
		return in, errors.New("server name is too long")
	}
	in.Transport = strings.ToLower(strings.TrimSpace(in.Transport))
	if in.Transport == "" {
		in.Transport = "http"
	}
	if in.Transport != "http" && in.Transport != "stdio" {
		return in, errors.New("transport must be http or stdio")
	}
	in.Command = strings.TrimSpace(in.Command)
	in.Cwd = strings.TrimSpace(in.Cwd)
	in.URL = strings.TrimSpace(in.URL)
	if in.Transport == "http" {
		if !strings.HasPrefix(in.URL, "http://") && !strings.HasPrefix(in.URL, "https://") {
			return in, errors.New("URL must start with http:// or https://")
		}
	} else if in.Command == "" {
		return in, errors.New("command is required for a stdio server")
	}
	if in.Args == nil {
		in.Args = []string{}
	}
	if in.Env == nil {
		in.Env = map[string]string{}
	}
	if in.Headers == nil {
		in.Headers = map[string]string{}
	}
	return in, nil
}

func (s *Service) checkNameFree(name string, exceptID int64) error {
	var id int64
	err := s.db.DB().QueryRow(`SELECT id FROM mcp_servers WHERE lower(name) = lower(?) AND id <> ? LIMIT 1`, name, exceptID).Scan(&id)
	if err == nil {
		return fmt.Errorf("a server named %q already exists", name)
	}
	if err != sql.ErrNoRows {
		return err
	}
	return nil
}

const clientServerSelect = `SELECT s.id, s.name, s.transport, s.command, s.args_json, s.env_json, s.cwd, s.url, s.headers_json, s.enabled, s.created_at, s.updated_at,
	(SELECT COUNT(*) FROM mcp_server_tools t WHERE t.server_id = s.id),
	(SELECT COUNT(*) FROM mcp_server_tools t WHERE t.server_id = s.id AND t.enabled = 1)
	FROM mcp_servers s`

func scanClientServer(sc interface{ Scan(dest ...any) error }) (ClientServer, error) {
	var cs ClientServer
	var argsJSON, envJSON, headersJSON string
	var enabled int
	if err := sc.Scan(&cs.ID, &cs.Name, &cs.Transport, &cs.Command, &argsJSON, &envJSON, &cs.Cwd, &cs.URL, &headersJSON, &enabled, &cs.CreatedAt, &cs.UpdatedAt, &cs.ToolCount, &cs.EnabledToolCount); err != nil {
		return cs, err
	}
	cs.Enabled = enabled != 0
	cs.Args = []string{}
	_ = json.Unmarshal([]byte(argsJSON), &cs.Args)
	cs.Env = map[string]string{}
	_ = json.Unmarshal([]byte(envJSON), &cs.Env)
	cs.Headers = map[string]string{}
	_ = json.Unmarshal([]byte(headersJSON), &cs.Headers)
	return cs, nil
}

// ListServers returns all outside MCP servers.
func (s *Service) ListServers() ([]ClientServer, error) {
	rows, err := s.db.DB().Query(clientServerSelect + ` ORDER BY s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ClientServer{}
	for rows.Next() {
		cs, err := scanClientServer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, cs)
	}
	return out, rows.Err()
}

// GetServer returns one outside MCP server.
func (s *Service) GetServer(id int64) (ClientServer, error) {
	if id <= 0 {
		return ClientServer{}, errors.New("server not found")
	}
	cs, err := scanClientServer(s.db.DB().QueryRow(clientServerSelect+` WHERE s.id = ?`, id))
	if err == sql.ErrNoRows {
		return ClientServer{}, errors.New("server not found")
	}
	return cs, err
}

// CreateServer stores a new outside MCP server.
func (s *Service) CreateServer(in ServerInput) (ClientServer, error) {
	in.ID = 0
	in, err := normalizeServerInput(in)
	if err != nil {
		return ClientServer{}, err
	}
	if err := s.checkNameFree(in.Name, 0); err != nil {
		return ClientServer{}, err
	}
	argsJSON, _ := json.Marshal(in.Args)
	envJSON, _ := json.Marshal(in.Env)
	headersJSON, _ := json.Marshal(in.Headers)
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO mcp_servers(name, transport, command, args_json, env_json, cwd, url, headers_json, enabled, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Name, in.Transport, in.Command, string(argsJSON), string(envJSON), in.Cwd, in.URL, string(headersJSON), boolInt(in.Enabled), now, now,
	)
	if err != nil {
		return ClientServer{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return ClientServer{}, err
	}
	s.emitEvent("mcp:servers", map[string]any{"action": "created", "id": id})
	return s.GetServer(id)
}

// UpdateServer edits an outside MCP server.
func (s *Service) UpdateServer(in ServerInput) (ClientServer, error) {
	if in.ID <= 0 {
		return ClientServer{}, errors.New("server is required")
	}
	if _, err := s.GetServer(in.ID); err != nil {
		return ClientServer{}, err
	}
	in, err := normalizeServerInput(in)
	if err != nil {
		return ClientServer{}, err
	}
	if err := s.checkNameFree(in.Name, in.ID); err != nil {
		return ClientServer{}, err
	}
	argsJSON, _ := json.Marshal(in.Args)
	envJSON, _ := json.Marshal(in.Env)
	headersJSON, _ := json.Marshal(in.Headers)
	if _, err := s.db.DB().Exec(
		`UPDATE mcp_servers SET name = ?, transport = ?, command = ?, args_json = ?, env_json = ?, cwd = ?, url = ?, headers_json = ?, enabled = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.Transport, in.Command, string(argsJSON), string(envJSON), in.Cwd, in.URL, string(headersJSON), boolInt(in.Enabled), nowRFC(), in.ID,
	); err != nil {
		return ClientServer{}, err
	}
	s.SyncTools()
	s.emitEvent("mcp:servers", map[string]any{"action": "updated", "id": in.ID})
	return s.GetServer(in.ID)
}

// DeleteServer removes an outside MCP server and its tools.
func (s *Service) DeleteServer(id int64) error {
	if _, err := s.GetServer(id); err != nil {
		return err
	}
	if _, err := s.db.DB().Exec(`DELETE FROM mcp_servers WHERE id = ?`, id); err != nil {
		return err
	}
	s.SyncTools()
	s.emitEvent("mcp:servers", map[string]any{"action": "deleted", "id": id})
	return nil
}

// SetServerEnabled turns an outside MCP server on or off.
func (s *Service) SetServerEnabled(id int64, enabled bool) error {
	if _, err := s.GetServer(id); err != nil {
		return err
	}
	if _, err := s.db.DB().Exec(`UPDATE mcp_servers SET enabled = ?, updated_at = ? WHERE id = ?`, boolInt(enabled), nowRFC(), id); err != nil {
		return err
	}
	s.SyncTools()
	s.emitEvent("mcp:servers", map[string]any{"action": "server_enabled", "id": id})
	return nil
}

// --- Discovered tools ---

// ListTools returns discovered tools. serverID 0 returns tools of all servers.
func (s *Service) ListTools(serverID int64) ([]ClientTool, error) {
	query := `SELECT t.id, t.server_id, s.name, t.tool_name, t.description, t.input_schema, t.read_only, t.enabled, t.discovered_at
		FROM mcp_server_tools t JOIN mcp_servers s ON s.id = t.server_id`
	args := []any{}
	if serverID > 0 {
		query += ` WHERE t.server_id = ?`
		args = append(args, serverID)
	}
	query += ` ORDER BY s.name, t.tool_name`
	rows, err := s.db.DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ClientTool{}
	for rows.Next() {
		var t ClientTool
		var readOnly, enabled int
		if err := rows.Scan(&t.ID, &t.ServerID, &t.ServerName, &t.ToolName, &t.Description, &t.InputSchema, &readOnly, &enabled, &t.DiscoveredAt); err != nil {
			return nil, err
		}
		t.ReadOnly = readOnly != 0
		t.Enabled = enabled != 0
		t.FullName = toolFullName(t.ServerName, t.ToolName)
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetToolEnabled enables or disables one discovered tool.
func (s *Service) SetToolEnabled(serverID int64, toolName string, enabled bool) error {
	res, err := s.db.DB().Exec(
		`UPDATE mcp_server_tools SET enabled = ? WHERE server_id = ? AND tool_name = ?`,
		boolInt(enabled), serverID, strings.TrimSpace(toolName),
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("tool not found")
	}
	s.SyncTools()
	s.emitEvent("mcp:servers", map[string]any{"action": "tool_enabled", "id": serverID})
	return nil
}

// sanitizePart turns a name into lowercase snake_case.
func sanitizePart(raw string) string {
	var b strings.Builder
	lastUnderscore := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastUnderscore = false
		} else if !lastUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		out = "tool"
	}
	return out
}

// toolFullName builds the chat tool name mcp_<server>_<tool>.
func toolFullName(serverName, toolName string) string {
	name := "mcp_" + sanitizePart(serverName) + "_" + sanitizePart(toolName)
	if len(name) > 61 {
		name = strings.TrimRight(name[:61], "_")
	}
	return name
}

// SyncTools replaces the MCP tools in the shared registry with the enabled
// tools of enabled client servers.
func (s *Service) SyncTools() {
	if s.ai == nil {
		return
	}
	reg := s.ai.Tools()
	servers, err := s.ListServers()
	if err != nil {
		return
	}
	out := []ai.Tool{}
	used := map[string]bool{}
	for _, srv := range servers {
		if !srv.Enabled {
			continue
		}
		tools, err := s.ListTools(srv.ID)
		if err != nil {
			continue
		}
		for _, t := range tools {
			if !t.Enabled {
				continue
			}
			base := toolFullName(srv.Name, t.ToolName)
			name := base
			for i := 2; used[name]; i++ {
				suffix := fmt.Sprintf("_%d", i)
				trimmed := base
				if len(trimmed)+len(suffix) > 61 {
					trimmed = trimmed[:61-len(suffix)]
				}
				name = trimmed + suffix
			}
			if !toolNameOK(name) {
				continue
			}
			used[name] = true
			kind := ai.KindWrite
			if t.ReadOnly {
				kind = ai.KindRead
			}
			serverID := srv.ID
			serverName := srv.Name
			fullName := name
			toolName := t.ToolName
			desc := strings.TrimSpace(t.Description)
			if desc == "" {
				desc = "Tool from MCP server " + serverName
			}
			schema := json.RawMessage(t.InputSchema)
			if len(schema) == 0 || !json.Valid(schema) {
				schema = json.RawMessage(`{"type":"object","properties":{}}`)
			}
			out = append(out, ai.Tool{
				Name:        fullName,
				Module:      moduleName,
				Kind:        kind,
				Description: desc,
				InputSchema: schema,
				Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
					return s.callClientTool(ctx, serverID, serverName, fullName, toolName, raw)
				},
			})
		}
	}
	reg.ReplaceModule(moduleName, out)
	s.emitEvent("ai:tools", map[string]any{"count": len(out)})
}

func toolNameOK(name string) bool {
	if len(name) < 3 || len(name) > 61 {
		return false
	}
	for i, r := range name {
		if i == 0 {
			if r < 'a' || r > 'z' {
				return false
			}
			continue
		}
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_') {
			return false
		}
	}
	return true
}

// --- Server config for connections ---

type serverConfig struct {
	ID        int64
	Name      string
	Transport string
	Command   string
	Args      []string
	Env       map[string]string
	Cwd       string
	URL       string
	Headers   map[string]string
}

func (s *Service) serverConfig(id int64) (serverConfig, error) {
	cs, err := s.GetServer(id)
	if err != nil {
		return serverConfig{}, err
	}
	return serverConfig{
		ID: cs.ID, Name: cs.Name, Transport: cs.Transport, Command: cs.Command,
		Args: cs.Args, Env: cs.Env, Cwd: cs.Cwd, URL: cs.URL, Headers: cs.Headers,
	}, nil
}

func (s *Service) withConn(ctx context.Context, cfg serverConfig, fn func(mcpConn) error) error {
	conn, err := newConn(cfg, s.version)
	if err != nil {
		return err
	}
	defer conn.Close()
	return fn(conn)
}

// TestServer connects to an outside MCP server and lists its tools.
func (s *Service) TestServer(id int64) (string, error) {
	cfg, err := s.serverConfig(id)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	count := 0
	err = s.withConn(ctx, cfg, func(conn mcpConn) error {
		if err := conn.Initialize(ctx); err != nil {
			return err
		}
		tools, err := conn.ListTools(ctx)
		if err != nil {
			return err
		}
		count = len(tools)
		return nil
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Connected. %d tools available.", count), nil
}

// DiscoverTools connects to an outside MCP server and stores its tool list.
func (s *Service) DiscoverTools(id int64) ([]ClientTool, error) {
	cfg, err := s.serverConfig(id)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	var tools []remoteTool
	err = s.withConn(ctx, cfg, func(conn mcpConn) error {
		if err := conn.Initialize(ctx); err != nil {
			return err
		}
		list, err := conn.ListTools(ctx)
		if err != nil {
			return err
		}
		tools = list
		return nil
	})
	if err != nil {
		return nil, err
	}
	now := nowRFC()
	keep := map[string]bool{}
	for _, t := range tools {
		name := strings.TrimSpace(t.Name)
		if name == "" {
			continue
		}
		keep[name] = true
		schema := strings.TrimSpace(string(t.InputSchema))
		if schema == "" || !json.Valid([]byte(schema)) {
			schema = `{"type":"object","properties":{}}`
		}
		if _, err := s.db.DB().Exec(
			`INSERT INTO mcp_server_tools(server_id, tool_name, description, input_schema, read_only, enabled, discovered_at)
			 VALUES(?, ?, ?, ?, ?, 1, ?)
			 ON CONFLICT(server_id, tool_name) DO UPDATE SET description = excluded.description,
			 input_schema = excluded.input_schema, read_only = excluded.read_only, discovered_at = excluded.discovered_at`,
			id, name, strings.TrimSpace(t.Description), schema, boolInt(t.Annotations.ReadOnlyHint), now,
		); err != nil {
			return nil, err
		}
	}
	rows, err := s.db.DB().Query(`SELECT tool_name FROM mcp_server_tools WHERE server_id = ?`, id)
	if err != nil {
		return nil, err
	}
	stale := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if !keep[name] {
			stale = append(stale, name)
		}
	}
	_ = rows.Close()
	for _, name := range stale {
		_, _ = s.db.DB().Exec(`DELETE FROM mcp_server_tools WHERE server_id = ? AND tool_name = ?`, id, name)
	}
	s.SyncTools()
	s.emitEvent("mcp:servers", map[string]any{"action": "discovered", "id": id})
	return s.ListTools(id)
}

// callClientTool calls a tool on an outside server and logs the call.
func (s *Service) callClientTool(ctx context.Context, serverID int64, serverName, fullName, toolName string, raw json.RawMessage) (any, error) {
	start := time.Now()
	cfg, err := s.serverConfig(serverID)
	if err != nil {
		s.logCall("client", fullName, serverName, "error", time.Since(start), err.Error())
		return nil, err
	}
	if len(strings.TrimSpace(string(raw))) == 0 || strings.TrimSpace(string(raw)) == "null" {
		raw = json.RawMessage(`{}`)
	}
	var text string
	var isErr bool
	err = s.withConn(ctx, cfg, func(conn mcpConn) error {
		if err := conn.Initialize(ctx); err != nil {
			return err
		}
		out, ie, err := conn.CallTool(ctx, toolName, raw)
		text, isErr = out, ie
		return err
	})
	if err == nil && isErr {
		if strings.TrimSpace(text) == "" {
			text = "the MCP server reported an error"
		}
		err = errors.New(text)
	}
	if err != nil {
		s.logCall("client", fullName, serverName, "error", time.Since(start), err.Error())
		return nil, err
	}
	s.logCall("client", fullName, serverName, "ok", time.Since(start), "")
	var parsed any
	if json.Unmarshal([]byte(text), &parsed) == nil {
		return parsed, nil
	}
	return text, nil
}

// bearerFrom extracts a bearer token from an Authorization header value.
func bearerFrom(header string) string {
	h := strings.TrimSpace(header)
	if len(h) < 7 || !strings.EqualFold(h[:7], "bearer ") {
		return ""
	}
	return strings.TrimSpace(h[7:])
}

func tokenEqual(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
