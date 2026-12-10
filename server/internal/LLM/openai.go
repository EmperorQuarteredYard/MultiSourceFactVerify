package LLM

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"msfv/internal/msvcErrors"
)

// OpenAIClient 对接 OpenAI Chat Completions 兼容端点（OpenCode Go 主通道）。
type OpenAIClient struct {
	BaseURL string
	APIKey  string
	Model   string
	HTTP    *http.Client
	Now     NowFunc
}

// Name 返回通道标识。
func (c *OpenAIClient) Name() string { return "opencode-go" }

// Protocol 返回协议名。
func (c *OpenAIClient) Protocol() string { return "openai" }

func (c *OpenAIClient) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *OpenAIClient) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 240 * time.Second}
}

// Stream 执行一次流式请求并拼装完整响应与指标。
func (c *OpenAIClient) Stream(ctx context.Context, req Request, turnIndex int) (Response, error) {
	type fn struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	}
	type tc struct {
		Index    int    `json:"index"`
		ID       string `json:"id"`
		Type     string `json:"type"`
		Function fn     `json:"function"`
	}
	type msg struct {
		Role       string `json:"role"`
		Content    string `json:"content,omitempty"`
		ToolCalls  []any  `json:"tool_calls,omitempty"`
		ToolCallID string `json:"tool_call_id,omitempty"`
	}
	messages := make([]msg, 0, len(req.Messages)+1)
	if req.System != "" {
		messages = append(messages, msg{Role: "system", Content: req.System})
	}
	for _, m := range req.Messages {
		item := msg{Role: m.Role, Content: m.Content, ToolCallID: m.ToolCallID}
		for _, t := range m.ToolCalls {
			item.ToolCalls = append(item.ToolCalls, map[string]any{
				"id": t.ID, "type": "function",
				"function": map[string]any{"name": t.Name, "arguments": string(t.Arguments)},
			})
		}
		messages = append(messages, item)
	}
	tools := make([]any, 0, len(req.Tools))
	for _, t := range req.Tools {
		tools = append(tools, map[string]any{
			"type":     "function",
			"function": map[string]any{"name": t.Name, "description": t.Description, "parameters": t.Schema},
		})
	}
	body := map[string]any{
		"model": c.Model, "messages": messages, "stream": true,
		"stream_options": map[string]any{"include_usage": true},
	}
	if len(tools) > 0 {
		body["tools"] = tools
	}
	if req.MaxTokens > 0 {
		body["max_tokens"] = req.MaxTokens
	}
	raw, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(c.BaseURL, "/")+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return Response{}, msvcErrors.Wrap(msvcErrors.ENetwork, err, "")
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	httpReq.Header.Set("User-Agent", "msfv-server/1.0")
	if req.SessionID != "" {
		httpReq.Header.Set("x-opencode-session", req.SessionID)
	}
	start := c.now()
	resp, err := c.client().Do(httpReq)
	if err != nil {
		return Response{}, msvcErrors.Wrap(msvcErrors.ENetwork, err, "")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return Response{}, classifyHTTP(resp.StatusCode, string(b))
	}

	var (
		content       strings.Builder
		firstToken    time.Time
		lastToken     time.Time
		usage         Usage
		finishReason  string
		toolFragments = map[int]*ToolCall{}
		toolOrder     []int
	)
	sc := newSSEScanner(resp.Body)
	for {
		payload, ok := sc.Next()
		if !ok {
			break
		}
		if payload == "[DONE]" {
			break
		}
		var chunk openAIChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}
		if chunk.Usage != nil {
			usage.In = chunk.Usage.PromptTokens
			usage.Out = chunk.Usage.CompletionTokens
			usage.Cached = chunk.Usage.PromptTokensDetails.CachedTokens
		}
		for _, choice := range chunk.Choices {
			if choice.FinishReason != "" {
				finishReason = choice.FinishReason
			}
			d := choice.Delta
			if d.Content != "" || d.ReasoningContent != "" {
				if firstToken.IsZero() {
					firstToken = c.now()
				}
				lastToken = c.now()
			}
			content.WriteString(d.Content)
			for _, t := range d.ToolCalls {
				item, exists := toolFragments[t.Index]
				if !exists {
					item = &ToolCall{}
					toolFragments[t.Index] = item
					toolOrder = append(toolOrder, t.Index)
				}
				if t.ID != "" {
					item.ID = t.ID
				}
				if t.Function.Name != "" {
					item.Name = t.Function.Name
				}
				item.Arguments = append(item.Arguments, []byte(t.Function.Arguments)...)
			}
		}
	}
	end := c.now()
	out := Response{Content: content.String(), FinishReason: finishReason}
	for _, idx := range toolOrder {
		out.ToolCalls = append(out.ToolCalls, *toolFragments[idx])
	}
	out.Metrics = buildMetrics(start, firstToken, lastToken, end, usage, turnIndex)
	out.RawDigest = marshal(map[string]any{"content": out.Content, "finish": finishReason})
	return out, nil
}

func buildMetrics(start, firstToken, lastToken, end time.Time, usage Usage, turnIndex int) Metrics {
	m := Metrics{DurationMs: int(end.Sub(start).Milliseconds()), Tokens: usage}
	if !firstToken.IsZero() {
		v := int(firstToken.Sub(start).Milliseconds())
		if turnIndex == 0 {
			m.TTFTMs = &v
		} else {
			m.TTAFTMs = &v
		}
		gen := lastToken.Sub(firstToken).Seconds()
		if gen > 0 && usage.Out > 0 {
			m.TokensPerSec = float64(usage.Out) / gen
		}
	}
	return m
}

func classifyHTTP(status int, body string) error {
	detail := fmt.Sprintf("upstream %d: %s", status, trim(body))
	switch {
	case status == http.StatusTooManyRequests, status >= 500:
		return msvcErrors.New(msvcErrors.EUpstream5xx).WithDetail(detail)
	default:
		return msvcErrors.New(msvcErrors.EUpstream5xx).WithDetail(detail)
	}
}

func trim(s string) string {
	if len(s) > 200 {
		return s[:200]
	}
	return s
}
