package main

import (
	"persona/internal/app"
	"persona/internal/mcp"
)

// MCPService exposes the MCP server, client servers and call log to the UI.
type MCPService struct {
	rt *app.Runtime
}

func NewMCPService(rt *app.Runtime) *MCPService {
	return &MCPService{rt: rt}
}

// --- Local MCP server ---

func (s *MCPService) Status() (mcp.ServerStatus, error) {
	return s.rt.MCP.Status()
}

func (s *MCPService) SetEnabled(enabled bool) error {
	return s.rt.MCP.SetEnabled(enabled)
}

func (s *MCPService) SetReadOnly(readOnly bool) error {
	return s.rt.MCP.SetReadOnly(readOnly)
}

func (s *MCPService) RotateToken() (string, error) {
	return s.rt.MCP.RotateToken()
}

func (s *MCPService) ListCallLog(limit int) ([]mcp.CallLog, error) {
	return s.rt.MCP.ListCallLog(limit)
}

func (s *MCPService) ClearCallLog() error {
	return s.rt.MCP.ClearCallLog()
}

// --- MCP client servers ---

func (s *MCPService) ListServers() ([]mcp.ClientServer, error) {
	return s.rt.MCP.ListServers()
}

func (s *MCPService) CreateServer(in mcp.ServerInput) (mcp.ClientServer, error) {
	srv, err := s.rt.MCP.CreateServer(in)
	if err != nil {
		return mcp.ClientServer{}, err
	}
	s.rt.MCP.SyncTools()
	return srv, nil
}

func (s *MCPService) UpdateServer(in mcp.ServerInput) (mcp.ClientServer, error) {
	srv, err := s.rt.MCP.UpdateServer(in)
	if err != nil {
		return mcp.ClientServer{}, err
	}
	s.rt.MCP.SyncTools()
	return srv, nil
}

func (s *MCPService) DeleteServer(id int64) error {
	return s.rt.MCP.DeleteServer(id)
}

func (s *MCPService) SetServerEnabled(id int64, enabled bool) error {
	return s.rt.MCP.SetServerEnabled(id, enabled)
}

func (s *MCPService) TestServer(id int64) (string, error) {
	return s.rt.MCP.TestServer(id)
}

func (s *MCPService) DiscoverTools(id int64) ([]mcp.ClientTool, error) {
	return s.rt.MCP.DiscoverTools(id)
}

func (s *MCPService) ListTools(serverID int64) ([]mcp.ClientTool, error) {
	return s.rt.MCP.ListTools(serverID)
}

func (s *MCPService) SetToolEnabled(serverID int64, toolName string, enabled bool) error {
	return s.rt.MCP.SetToolEnabled(serverID, toolName, enabled)
}
