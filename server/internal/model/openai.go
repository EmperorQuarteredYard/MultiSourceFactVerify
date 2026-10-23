// Package model — OpenAI Chat Completions adapter.
//
// Used for OpenCode Go's /v1/chat/completions endpoint, which authenticates with
// `Authorization: Bearer`. The header is chosen by ENDPOINT, never by vendor
// (04 §4.1).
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

// OpenAIClient speaks the OpenAI Chat Completions wire format.
type OpenAIClient struct {
	baseURL string
	apiKey  string
	model   string
	ua      string
	http    *http.Client
}

func NewOpenAIClient(baseURL, apiKey, modelName, userAgent string) *OpenAIClient {
	return &OpenAIClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		model:   modelName,
		ua:      userAgent,
		http:    &http.Client{Timeout: 180 * time.Second},
	}
}

func (c *OpenAIClient) Name() string     { return "opencode" }
func (c *OpenAIClient) Model() string    { return c.model }
func (c *OpenAIClient) Protocol() string { return "openai" }

type oaMessage struct {
	Role       string       `json:"role"`
	Content    string       `json:"content,omitempty"`
	ToolCalls  []oaToolCall `json:"tool_calls,omitempty"`
	ToolCallID string       `json:"tool_call_id,omitempty"`
}

type oaToolCall struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Function oaFunctionCall `json:"function"`
}

type oaFunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type oaTool struct {
	Type     string     `json:"type"`
	Function oaFunction `json:"function"`
}

type oaFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type oaRequest struct {
	Model     string      `json:"model"`
	Messages  []oaMessage `json:"messages"`
	Tools     []oaTool    `json:"tools,omitempty"`
	MaxTokens int         `json:"max_tokens,omitempty"`
}

type oaResponse struct {
	Choices []struct {
		Message struct {
			Content   string       `json:"content"`
			ToolCalls []oaToolCall `json:"tool_calls"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		// DeepSeek reports cache accounting as flat top-level fields, not the
		// OpenAI nested prompt_tokens_details.cached_tokens shape. Both are
		// read so a proxy in between does not hide the hit count.
		PromptCacheHitTokens  int `json:"prompt_cache_hit_tokens"`
		PromptCacheMissTokens int `json:"prompt_cache_miss_tokens"`
		PromptTokensDetails   *struct {
			CachedTokens int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

func (c *OpenAIClient) Complete(ctx context.Context, req *Request) (*Response, error) {
	started := time.Now()

	msgs := make([]oaMessage, 0, len(req.Messages)+1)
	if req.System != "" {
		msgs = append(msgs, oaMessage{Role: "system", Content: req.System})
	}
	for _, m := range req.Messages {
		om := oaMessage{Role: m.Role, ToolCallID: m.ToolCallID}
		switch m.Role {
		case RoleTool:
			om.Role = "tool"
			om.Content = m.Content
		case RoleAssistant:
			om.Content = m.Content
			for _, tc := range m.ToolCalls {
				om.ToolCalls = append(om.ToolCalls, oaToolCall{
					ID: tc.ID, Type: "function",
					Function: oaFunctionCall{Name: tc.Name, Arguments: tc.Arguments},
				})
			}
		default:
			om.Content = m.Content
		}
		msgs = append(msgs, om)
	}

	body := oaRequest{Model: c.model, Messages: msgs, MaxTokens: req.MaxTokens}
	for _, t := range req.Tools {
		body.Tools = append(body.Tools, oaTool{
			Type:     "function",
			Function: oaFunction{Name: t.Name, Description: t.Description, Parameters: t.InputSchema},
		})
	}
	buf, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	// /chat/completions → Bearer. Do not reuse the /messages rule here.
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	if c.ua != "" {
		httpReq.Header.Set("User-Agent", c.ua)
	}
	if req.SessionID != "" {
		// Stable per-item session id improves prompt-cache hits (01 §5.1).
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
		// OpenCode Go routes by session: a request without x-opencode-session is
		// rejected with 400 MissingSessionID (verified 2026-10-23). Surface it as
		// its own code so an operator does not read it as "model unavailable".
		if strings.Contains(string(raw), "MissingSessionID") {
			return nil, &TransportError{
				Code:   "E_SESSION_ID_MISSING",
				Status: resp.StatusCode,
				Err:    fmt.Errorf("x-opencode-session header was not sent; body: %s", truncate(string(raw), 300)),
			}
		}
		return nil, fmt.Errorf("openai adapter: status %d: %s", resp.StatusCode, truncate(string(raw), 300))
	}

	var out oaResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("openai adapter: decode: %w", err)
	}
	if out.Error != nil {
		return nil, fmt.Errorf("openai adapter: %s", out.Error.Message)
	}
	if len(out.Choices) == 0 {
		return nil, fmt.Errorf("openai adapter: no choices")
	}
	choice := out.Choices[0]
	res := &Response{
		Text: choice.Message.Content,
		Usage: Usage{
			InputTokens:     out.Usage.PromptTokens,
			OutputTokens:    out.Usage.CompletionTokens,
			CacheHitTokens:  cacheHit(out.Usage.PromptCacheHitTokens, out.Usage.PromptTokensDetails),
			CacheMissTokens: cacheMiss(out.Usage.PromptCacheMissTokens, out.Usage.PromptTokens, out.Usage.PromptCacheHitTokens, out.Usage.PromptTokensDetails),
		},
		Provider:  c.Name(),
		Model:     c.model,
		Protocol:  "openai",
		LatencyMS: int(time.Since(started).Milliseconds()),
	}
	for _, tc := range choice.Message.ToolCalls {
		res.ToolCalls = append(res.ToolCalls, ToolCall{ID: tc.ID, Name: tc.Function.Name, Arguments: tc.Function.Arguments})
	}
	return res, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
