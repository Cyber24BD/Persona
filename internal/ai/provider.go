package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// --- OpenAI-compatible wire types ---

type toolFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type toolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function toolFunction `json:"function"`
}

type requestMessage struct {
	Role       string     `json:"role"`
	Content    string     `json:"content,omitempty"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type chatToolFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type chatTool struct {
	Type     string           `json:"type"`
	Function chatToolFunction `json:"function"`
}

type chatRequest struct {
	Model      string           `json:"model"`
	Messages   []requestMessage `json:"messages"`
	Tools      []chatTool       `json:"tools,omitempty"`
	ToolChoice any              `json:"tool_choice,omitempty"`
	Stream     bool             `json:"stream"`
}

// ModelInfo is one model returned by GET /models.
type ModelInfo struct {
	ID            string
	ContextLength int
}

func normalizeBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("base URL is required")
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return "", errors.New("base URL must start with http:// or https://")
	}
	return strings.TrimRight(raw, "/"), nil
}

func httpClient() *http.Client {
	return &http.Client{Timeout: 0}
}

// FetchModelsHTTP calls GET {base}/models with an optional bearer key.
func FetchModelsHTTP(ctx context.Context, baseURL, apiKey string) ([]ModelInfo, error) {
	base, err := normalizeBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return nil, err
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach provider: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("provider returned HTTP %d: %s", resp.StatusCode, shortBody(body))
	}
	var parsed struct {
		Data []struct {
			ID            string `json:"id"`
			ContextLength int    `json:"context_length"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, errors.New("provider model list is not valid JSON")
	}
	seen := map[string]bool{}
	out := []ModelInfo{}
	for _, m := range parsed.Data {
		id := strings.TrimSpace(m.ID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, ModelInfo{ID: id, ContextLength: m.ContextLength})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func shortBody(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	if s == "" {
		return "(empty response)"
	}
	return s
}

// --- Streaming chat completion ---

type streamChunk struct {
	Choices []struct {
		Delta struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
			ToolCalls        []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		Message struct {
			Content   string     `json:"content"`
			ToolCalls []toolCall `json:"tool_calls"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type partialCall struct {
	id   string
	name string
	args strings.Builder
}

// streamChat sends one chat completion request and streams text deltas. It
// returns the full text and any tool calls the model asked for.
func streamChat(ctx context.Context, baseURL, apiKey string, req chatRequest, onDelta func(kind, text string)) (string, []toolCall, error) {
	base, err := normalizeBaseURL(baseURL)
	if err != nil {
		return "", nil, err
	}
	req.Stream = true
	payload, err := json.Marshal(req)
	if err != nil {
		return "", nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return "", nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream, application/json")
	if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := httpClient().Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return "", nil, ctx.Err()
		}
		return "", nil, fmt.Errorf("could not reach provider: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", nil, fmt.Errorf("provider returned HTTP %d: %s", resp.StatusCode, shortBody(body))
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if !strings.Contains(ct, "text/event-stream") {
		body, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
		if err != nil {
			return "", nil, err
		}
		return parseNonStream(body, onDelta)
	}

	var content strings.Builder
	calls := map[int]*partialCall{}
	order := []int{}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		if ctx.Err() != nil {
			return content.String(), finalizeCalls(calls, order), ctx.Err()
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") || !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var chunk streamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return content.String(), finalizeCalls(calls, order), errors.New(chunk.Error.Message)
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		delta := chunk.Choices[0].Delta
		if delta.Content != "" {
			content.WriteString(delta.Content)
			if onDelta != nil {
				onDelta("text", delta.Content)
			}
		}
		if delta.ReasoningContent != "" && onDelta != nil {
			onDelta("reasoning", delta.ReasoningContent)
		}
		for _, tc := range delta.ToolCalls {
			pc, ok := calls[tc.Index]
			if !ok {
				pc = &partialCall{}
				calls[tc.Index] = pc
				order = append(order, tc.Index)
			}
			if tc.ID != "" {
				pc.id = tc.ID
			}
			if tc.Function.Name != "" {
				pc.name += tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				pc.args.WriteString(tc.Function.Arguments)
			}
		}
	}
	if err := scanner.Err(); err != nil && ctx.Err() == nil {
		return content.String(), finalizeCalls(calls, order), err
	}
	if ctx.Err() != nil {
		return content.String(), finalizeCalls(calls, order), ctx.Err()
	}
	return content.String(), finalizeCalls(calls, order), nil
}

func parseNonStream(body []byte, onDelta func(kind, text string)) (string, []toolCall, error) {
	var parsed streamChunk
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", nil, errors.New("provider response is not valid JSON")
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return "", nil, errors.New(parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return "", nil, errors.New("provider returned no choices")
	}
	choice := parsed.Choices[0]
	content := choice.Message.Content
	if content != "" && onDelta != nil {
		onDelta("text", content)
	}
	out := []toolCall{}
	for i, tc := range choice.Message.ToolCalls {
		if tc.ID == "" {
			tc.ID = fmt.Sprintf("call_%d", i+1)
		}
		if tc.Type == "" {
			tc.Type = "function"
		}
		out = append(out, tc)
	}
	return content, out, nil
}

// --- Live model tests ---

const probeToolName = "persona_probe"

func probeTool() chatTool {
	return chatTool{
		Type: "function",
		Function: chatToolFunction{
			Name:        probeToolName,
			Description: `Connectivity probe. Always call this tool when asked to test tool calling, with ping set to "pong".`,
			Parameters:  json.RawMessage(`{"type":"object","properties":{"ping":{"type":"string","description":"Set to pong"}},"required":["ping"],"additionalProperties":false}`),
		},
	}
}

// completeOnce sends one non-streaming chat completion and returns the reply
// and any tool calls the model asked for.
func completeOnce(ctx context.Context, base, apiKey string, req chatRequest) (string, []toolCall, error) {
	req.Stream = false
	payload, err := json.Marshal(req)
	if err != nil {
		return "", nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return "", nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := httpClient().Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return "", nil, errors.New("the model did not answer in time")
		}
		return "", nil, fmt.Errorf("could not reach provider: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", nil, fmt.Errorf("provider returned HTTP %d: %s", resp.StatusCode, shortBody(body))
	}
	return parseNonStream(body, nil)
}

func findProbeCall(calls []toolCall) (toolCall, bool) {
	for _, c := range calls {
		if c.Function.Name == probeToolName {
			return c, true
		}
	}
	return toolCall{}, false
}

// TestModelHTTP checks one model live. mode "text" asks for a short reply;
// mode "tool" asks the model to call a probe tool and verifies it does.
func TestModelHTTP(ctx context.Context, baseURL, apiKey, model, mode string) (res ModelTestResult) {
	res = ModelTestResult{Mode: mode, Model: model}
	start := time.Now()
	defer func() { res.LatencyMs = time.Since(start).Milliseconds() }()

	base, err := normalizeBaseURL(baseURL)
	if err != nil {
		res.Detail = err.Error()
		return res
	}
	if mode == "tool" {
		req := chatRequest{
			Model: model,
			Messages: []requestMessage{
				{Role: "system", Content: `You are a tool-calling connectivity test. You must answer by calling the persona_probe tool with ping set to "pong". Never answer with plain text.`},
				{Role: "user", Content: "Call the persona_probe tool now."},
			},
			Tools: []chatTool{probeTool()},
		}
		content, calls, err := completeOnce(ctx, base, apiKey, req)
		if err != nil {
			res.Detail = err.Error()
			return res
		}
		call, found := findProbeCall(calls)
		forcedErr := ""
		if !found {
			// Some models only call tools when the choice is forced; retry once.
			forced := req
			forced.ToolChoice = map[string]any{"type": "function", "function": map[string]any{"name": probeToolName}}
			c2, calls2, err2 := completeOnce(ctx, base, apiKey, forced)
			if err2 != nil {
				forcedErr = err2.Error()
			} else if call, found = findProbeCall(calls2); found {
				content = c2
			}
		}
		res.Reply = strings.TrimSpace(content)
		if found {
			res.OK = true
			res.ToolName = call.Function.Name
			res.ToolArgs = strings.TrimSpace(call.Function.Arguments)
			args := res.ToolArgs
			if len(args) > 120 {
				args = args[:120] + "…"
			}
			res.Detail = fmt.Sprintf("Model called %s with %s.", call.Function.Name, args)
			return res
		}
		res.Detail = "The model answered without calling the test tool. It may not support tool calling."
		if forcedErr != "" {
			res.Detail += " Forcing a tool call failed: " + forcedErr
		}
		return res
	}

	req := chatRequest{
		Model: model,
		Messages: []requestMessage{
			{Role: "system", Content: "You are a connection test. Answer in one short sentence."},
			{Role: "user", Content: "Reply with: Persona connection OK"},
		},
	}
	content, _, err := completeOnce(ctx, base, apiKey, req)
	if err != nil {
		res.Detail = err.Error()
		return res
	}
	res.Reply = strings.TrimSpace(content)
	if res.Reply != "" {
		res.OK = true
		res.Detail = "The model replied successfully."
	} else {
		res.Detail = "The provider returned an empty reply."
	}
	return res
}

func finalizeCalls(calls map[int]*partialCall, order []int) []toolCall {
	out := []toolCall{}
	for i, idx := range order {
		pc := calls[idx]
		if pc == nil || strings.TrimSpace(pc.name) == "" {
			continue
		}
		id := pc.id
		if id == "" {
			id = fmt.Sprintf("call_%d", i+1)
		}
		out = append(out, toolCall{
			ID:       id,
			Type:     "function",
			Function: toolFunction{Name: pc.name, Arguments: pc.args.String()},
		})
	}
	return out
}
