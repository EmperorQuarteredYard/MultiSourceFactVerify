// Package model — Anthropic Messages adapter.
//
// Used for OpenCode Go's /v1/messages and DeepSeek's /anthropic/v1/messages.
// Both authenticate with `x-api-key`; sending Bearer to /messages returns 401
// (04 §4.1, external/opencode-go-api.md §4). Header choice is by endpoint.
package model

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// AnthropicClient speaks the Anthropic Messages wire format.
type AnthropicClient struct {
	name         string
	baseURL      string
	apiKey       string
	model        string
	ua           string
	openCodePath bool // true when the endpoint is OpenCode's /messages
	http         *http.Client
}

// NewAnthropicClient builds an adapter. provider is "opencode" or "deepseek";
// openCodePath selects the x-opencode-session header and OpenCode UA.
func NewAnthropicClient(provider, baseURL, apiKey, modelName, userAgent string, openCodePath bool) *AnthropicClient {
	return &AnthropicClient{
		name:         provider,
		baseURL:      strings.TrimRight(baseURL, "/"),
		apiKey:       apiKey,
		model:        modelName,
		ua:           userAgent,
		openCodePath: openCodePath,
		http:         &http.Client{Timeout: 180 * time.Second},
	}
}

func (c *AnthropicClient) Name() string     { return c.name }
func (c *AnthropicClient) Model() string    { return c.model }
func (c *AnthropicClient) Protocol() string { return "anthropic" }

type anBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   string          `json:"content,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
}

type anMessage struct {
	Role    string    `json:"role"`
	Content []anBlock `json:"content"`
}

type anTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
}

type anRequest struct {
	Model     string      `json:"model"`
	System    string      `json:"system,omitempty"`
	Messages  []anMessage `json:"messages"`
	Tools     []anTool    `json:"tools,omitempty"`
	MaxTokens int         `json:"max_tokens"`
}

type anResponse struct {
	Content []anBlock `json:"content"`
	Usage   struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
		// Anthropic-protocol cache accounting.
		CacheReadInputTokens     int `json:"cache_read_input_tokens"`
		CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	} `json:"usage"`
	Error *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

// mappedModel maps a configured model name to what the DeepSeek compatibility
// layer accepts. Untranslated names outside the claude-* prefix are rejected
// upstream with 400, so the adapter must never pass them through (04 §4.1).
func mappedModel(provider, modelName string) string {
	if provider != "deepseek" {
		return modelName
	}
	lower := strings.ToLower(modelName)
	switch {
	case strings.HasPrefix(lower, "claude-opus"):
		return "deepseek-v4-pro"
	case strings.HasPrefix(lower, "claude-sonnet"), strings.HasPrefix(lower, "claude-haiku"):
		return "deepseek-flash"
	}
	return modelName // configured value is expected to be a DeepSeek model id
}

func (c *AnthropicClient) Complete(ctx context.Context, req *Request) (*Response, error) {
	started := time.Now()

	var msgs []anMessage
	for _, m := range req.Messages {
		switch m.Role {
		case RoleAssistant:
			var blocks []anBlock
			if strings.TrimSpace(m.Content) != "" {
				blocks = append(blocks, anBlock{Type: "text", Text: m.Content})
			}
			for _, tc := range m.ToolCalls {
				blocks = append(blocks, anBlock{
					Type: "tool_use", ID: tc.ID, Name: tc.Name, Input: json.RawMessage(orEmptyJSON(tc.Arguments)),
				})
			}
			if len(blocks) > 0 {
				msgs = append(msgs, anMessage{Role: "assistant", Content: blocks})
			}
		case RoleTool:
			msgs = append(msgs, anMessage{Role: "user", Content: []anBlock{{
				Type: "tool_result", ToolUseID: m.ToolCallID, Content: m.Content,
			}}})
		default:
			msgs = append(msgs, anMessage{Role: "user", Content: []anBlock{{Type: "text", Text: m.Content}}})
		}
	}

	body := anRequest{
		Model:     mappedModel(c.name, c.model),
		System:    req.System,
		Messages:  msgs,
		MaxTokens: req.MaxTokens,
	}
	for _, t := range req.Tools {
		body.Tools = append(body.Tools, anTool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema})
	}
	buf, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/messages", bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("anthropic-version", "2023-06-01")
	// /messages → x-api-key. Never Bearer on this path.
	httpReq.Header.Set("x-api-key", c.apiKey)
	if c.ua != "" {
		httpReq.Header.Set("User-Agent", c.ua)
	}
	if c.openCodePath && req.SessionID != "" {
		httpReq.Header.Set("x-opencode-session", req.SessionID)
	}

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, &TransportError{Code: "E_NETWORK", Err: err}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, &TransportError{Code: "E_NETWORK", Err: err}
	}
	if resp.StatusCode >= 500 {
		return nil, &TransportError{Code: "E_UPSTREAM_5XX", Status: resp.StatusCode, Err: fmt.Errorf("body: %s", truncate(string(raw), 300))}
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, &TransportError{Code: "E_RATE_LIMIT", Status: resp.StatusCode, Err: fmt.Errorf("body: %s", truncate(string(raw), 300))}
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("anthropic adapter(%s): status %d: %s", c.name, resp.StatusCode, truncate(string(raw), 300))
	}

	var out anResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("anthropic adapter: decode: %w", err)
	}
	if out.Error != nil {
		return nil, fmt.Errorf("anthropic adapter: %s: %s", out.Error.Type, out.Error.Message)
	}

	res := &Response{
		Usage: Usage{
			// input_tokens excludes cached reads on this protocol, so the
			// billable total is the sum of the three.
			InputTokens:    out.Usage.InputTokens + out.Usage.CacheReadInputTokens + out.Usage.CacheCreationInputTokens,
			OutputTokens:   out.Usage.OutputTokens,
			CacheHitTokens: out.Usage.CacheReadInputTokens,
		},
		Provider:  c.Name(),
		Model:     body.Model,
		Protocol:  "anthropic",
		LatencyMS: int(time.Since(started).Milliseconds()),
	}
	var text strings.Builder
	for _, b := range out.Content {
		switch b.Type {
		case "text":
			text.WriteString(b.Text)
		case "tool_use":
			args := string(b.Input)
			if args == "" {
				args = "{}"
			}
			res.ToolCalls = append(res.ToolCalls, ToolCall{ID: b.ID, Name: b.Name, Arguments: args})
		}
	}
	res.Text = text.String()
	return res, nil
}

func orEmptyJSON(s string) string {
	if strings.TrimSpace(s) == "" {
		return "{}"
	}
	return s
}
