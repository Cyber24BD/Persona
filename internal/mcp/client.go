package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const maxRemoteBody = 8 * 1024 * 1024

type remoteTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Annotations struct {
		ReadOnlyHint    bool `json:"readOnlyHint"`
		DestructiveHint bool `json:"destructiveHint"`
	} `json:"annotations"`
}

type remoteCallResult struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	IsError bool `json:"isError"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

// mcpConn is one connection to an outside MCP server.
type mcpConn interface {
	Initialize(ctx context.Context) error
	ListTools(ctx context.Context) ([]remoteTool, error)
	CallTool(ctx context.Context, name string, args json.RawMessage) (string, bool, error)
	Close()
}

func newConn(cfg serverConfig, version string) (mcpConn, error) {
	if cfg.Transport == "stdio" {
		return newStdioConn(cfg, version)
	}
	return newHTTPConn(cfg, version), nil
}

// --- HTTP transport (Streamable HTTP) ---

type httpConn struct {
	url     string
	headers map[string]string
	version string
	client  *http.Client

	sessionID string
}

func newHTTPConn(cfg serverConfig, version string) *httpConn {
	return &httpConn{
		url:     cfg.URL,
		headers: cfg.Headers,
		version: version,
		client:  &http.Client{Timeout: 0},
	}
}

func (c *httpConn) Close() {}

func (c *httpConn) request(ctx context.Context, method string, params any, notify bool, id int64) (json.RawMessage, error) {
	body := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		body["params"] = params
	}
	if !notify {
		body["id"] = id
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.url, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range c.headers {
		if strings.TrimSpace(k) != "" {
			req.Header.Set(k, v)
		}
	}
	if c.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", c.sessionID)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach MCP server: %w", err)
	}
	defer resp.Body.Close()
	if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" {
		c.sessionID = sid
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxRemoteBody))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("MCP server returned HTTP %d: %s", resp.StatusCode, shortText(data))
	}
	if notify {
		return nil, nil
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	var parsed rpcResponse
	if strings.Contains(ct, "text/event-stream") {
		msg, ok := parseSSEResponse(data)
		if !ok {
			return nil, errors.New("MCP server stream ended without a response")
		}
		parsed = msg
	} else if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, errors.New("MCP server response is not valid JSON")
	}
	if parsed.Error != nil {
		return nil, errors.New(parsed.Error.Message)
	}
	if len(bytes.TrimSpace(parsed.Result)) == 0 {
		return nil, errors.New("MCP server returned an empty result")
	}
	return parsed.Result, nil
}

func parseSSEResponse(data []byte) (rpcResponse, bool) {
	var out rpcResponse
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		var msg rpcResponse
		if err := json.Unmarshal([]byte(payload), &msg); err != nil {
			continue
		}
		if msg.Error != nil || len(bytes.TrimSpace(msg.Result)) > 0 {
			return msg, true
		}
	}
	return out, false
}

func shortText(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	if s == "" {
		return "(empty response)"
	}
	return s
}

func (c *httpConn) Initialize(ctx context.Context) error {
	_, err := c.request(ctx, "initialize", map[string]any{
		"protocolVersion": mcpProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "persona", "version": c.version},
	}, false, 1)
	if err != nil {
		return err
	}
	_, err = c.request(ctx, "notifications/initialized", map[string]any{}, true, 0)
	return err
}

func (c *httpConn) ListTools(ctx context.Context) ([]remoteTool, error) {
	raw, err := c.request(ctx, "tools/list", map[string]any{}, false, 2)
	if err != nil {
		return nil, err
	}
	var out struct {
		Tools []remoteTool `json:"tools"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("MCP tool list is not valid JSON")
	}
	if out.Tools == nil {
		out.Tools = []remoteTool{}
	}
	return out.Tools, nil
}

func (c *httpConn) CallTool(ctx context.Context, name string, args json.RawMessage) (string, bool, error) {
	if len(bytes.TrimSpace(args)) == 0 || string(bytes.TrimSpace(args)) == "null" {
		args = json.RawMessage(`{}`)
	}
	var argObj any
	if err := json.Unmarshal(args, &argObj); err != nil {
		return "", false, errors.New("tool arguments must be a JSON object")
	}
	raw, err := c.request(ctx, "tools/call", map[string]any{"name": name, "arguments": argObj}, false, 3)
	if err != nil {
		return "", false, err
	}
	return decodeCallResult(raw)
}

func decodeCallResult(raw json.RawMessage) (string, bool, error) {
	var res remoteCallResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", false, errors.New("MCP tool result is not valid JSON")
	}
	parts := []string{}
	for _, item := range res.Content {
		if item.Type == "text" || item.Type == "" {
			parts = append(parts, item.Text)
		}
	}
	text := strings.Join(parts, "\n")
	if text == "" && len(res.Content) > 0 {
		b, _ := json.Marshal(res.Content)
		text = string(b)
	}
	return text, res.IsError, nil
}

// --- Stdio transport ---

type stdioConn struct {
	cfg     serverConfig
	version string

	mu     sync.Mutex
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	reader *bufio.Reader
	stderr bytes.Buffer
	nextID int64
	closed bool
}

func newStdioConn(cfg serverConfig, version string) (*stdioConn, error) {
	cmd := exec.Command(cfg.Command, cfg.Args...)
	if cfg.Cwd != "" {
		cmd.Dir = cfg.Cwd
	}
	env := os.Environ()
	for k, v := range cfg.Env {
		if strings.TrimSpace(k) != "" {
			env = append(env, k+"="+v)
		}
	}
	cmd.Env = env
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	c := &stdioConn{cfg: cfg, version: version, cmd: cmd, stdin: stdin, reader: bufio.NewReaderSize(stdout, 64*1024)}
	cmd.Stderr = &c.stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("could not start MCP server %q: %w", cfg.Command, err)
	}
	return c, nil
}

func (c *stdioConn) Close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	cmd := c.cmd
	_ = c.stdin.Close()
	c.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		done := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(500 * time.Millisecond):
			_ = cmd.Process.Kill()
			<-done
		}
	}
}

func (c *stdioConn) request(ctx context.Context, method string, params any, notify bool) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, errors.New("MCP server connection is closed")
	}
	c.nextID++
	id := c.nextID
	body := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		body["params"] = params
	}
	if !notify {
		body["id"] = id
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	raw = append(raw, '\n')
	if _, err := c.stdin.Write(raw); err != nil {
		return nil, fmt.Errorf("could not write to MCP server: %w", err)
	}
	if notify {
		return nil, nil
	}

	type lineResult struct {
		line []byte
		err  error
	}
	ch := make(chan lineResult, 1)
	go func() {
		for {
			line, err := c.reader.ReadBytes('\n')
			if len(bytes.TrimSpace(line)) == 0 && err != nil {
				ch <- lineResult{err: err}
				return
			}
			ch <- lineResult{line: line, err: err}
			return
		}
	}()
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			return nil, errors.New("MCP server timed out")
		case res := <-ch:
			if res.err != nil && len(bytes.TrimSpace(res.line)) == 0 {
				msg := strings.TrimSpace(c.stderr.String())
				if msg != "" {
					return nil, fmt.Errorf("MCP server stopped: %s", msg)
				}
				return nil, errors.New("MCP server closed its output")
			}
			var msg rpcResponse
			if err := json.Unmarshal(bytes.TrimSpace(res.line), &msg); err != nil {
				// Ignore non-JSON lines and keep reading.
				ch = make(chan lineResult, 1)
				go func() {
					line, err := c.reader.ReadBytes('\n')
					ch <- lineResult{line: line, err: err}
				}()
				continue
			}
			if len(bytes.TrimSpace(msg.ID)) == 0 || string(bytes.TrimSpace(msg.ID)) != fmt.Sprintf("%d", id) {
				ch = make(chan lineResult, 1)
				go func() {
					line, err := c.reader.ReadBytes('\n')
					ch <- lineResult{line: line, err: err}
				}()
				continue
			}
			if msg.Error != nil {
				return nil, errors.New(msg.Error.Message)
			}
			return msg.Result, nil
		}
	}
}

func (c *stdioConn) Initialize(ctx context.Context) error {
	_, err := c.request(ctx, "initialize", map[string]any{
		"protocolVersion": mcpProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "persona", "version": c.version},
	}, false)
	if err != nil {
		return err
	}
	_, err = c.request(ctx, "notifications/initialized", map[string]any{}, true)
	return err
}

func (c *stdioConn) ListTools(ctx context.Context) ([]remoteTool, error) {
	raw, err := c.request(ctx, "tools/list", map[string]any{}, false)
	if err != nil {
		return nil, err
	}
	var out struct {
		Tools []remoteTool `json:"tools"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("MCP tool list is not valid JSON")
	}
	if out.Tools == nil {
		out.Tools = []remoteTool{}
	}
	return out.Tools, nil
}

func (c *stdioConn) CallTool(ctx context.Context, name string, args json.RawMessage) (string, bool, error) {
	if len(bytes.TrimSpace(args)) == 0 || string(bytes.TrimSpace(args)) == "null" {
		args = json.RawMessage(`{}`)
	}
	var argObj any
	if err := json.Unmarshal(args, &argObj); err != nil {
		return "", false, errors.New("tool arguments must be a JSON object")
	}
	raw, err := c.request(ctx, "tools/call", map[string]any{"name": name, "arguments": argObj}, false)
	if err != nil {
		return "", false, err
	}
	return decodeCallResult(raw)
}
