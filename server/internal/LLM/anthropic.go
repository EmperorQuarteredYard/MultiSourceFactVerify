package LLM

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"msfv/internal/msvcErrors"
)

// AnthropicClient 对接 Anthropic Messages 兼容端点（DeepSeek 备用通道）。
type AnthropicClient struct {
	BaseURL string
	APIKey  string
	Model   string
	HTTP    *http.Client
	Now     NowFunc
}

// Name 返回通道标识。
func (c *AnthropicClient) Name() string { return "deepseek" }

// Protocol 返回协议名。
func (c *AnthropicClient) Protocol() string { return "anthropic" }

func (c *AnthropicClient) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *AnthropicClient) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 240 * time.Second}
}

// Stream 执行一次 Anthropic 流式请求。
func (c *AnthropicClient) Stream(ctx context.Context, req Request, turnIndex int) (Response, error) {
	blocks := func(m Message) []any {
		out := []any{}
		if m.Content != "" {
			out = append(out, map[string]any{"type": "text", "text": m.Content})
		}
		for _, t := range m.ToolCalls {
			var input any = map[string]any{}
			if len(t.Arguments) > 0 {
				_ = json.Unmarshal(t.Arguments, &input)
			}
			out = append(out, map[string]any{"type": "tool_use", "id": t.ID, "name": t.Name, "input": input})
		}
		return out
	}
	messages := make([]any, 0, len(req.Messages))
	for _, m := range req.Messages {
		switch m.Role {
		case "tool":
			messages = append(messages, map[string]any{"role": "user", "content": []any{
				map[string]any{"type": "tool_result", "tool_use_id": m.ToolCallID, "content": m.Content},
			}})
		case "assistant":
			messages = append(messages, map[string]any{"role": "assistant", "content": blocks(m)})
		default:
			messages = append(messages, map[string]any{"role": "user", "content": blocks(m)})
		}
	}
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	body := map[string]any{"model": c.Model, "max_tokens": maxTokens, "stream": true, "messages": messages}
	if req.System != "" {
		body["system"] = req.System
	}
	if len(req.Tools) > 0 {
		tools := make([]any, 0, len(req.Tools))
		for _, t := range req.Tools {
			tools = append(tools, map[string]any{"name": t.Name, "description": t.Description, "input_schema": t.Schema})
		}
		body["tools"] = tools
	}
	raw, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(c.BaseURL, "/")+"/v1/messages", bytes.NewReader(raw))
	if err != nil {
		return Response{}, msvcErrors.Wrap(msvcErrors.ENetwork, err, "")
	}
	httpReq.Header.Set("x-api-key", c.APIKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	httpReq.Header.Set("User-Agent", "msfv-server/1.0")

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
		content    strings.Builder
		firstToken time.Time
		lastToken  time.Time
		usage      Usage
		stopReason string
		toolBlocks = map[int]*ToolCall{}
		toolOrder  []int
	)
	sc := newSSEScanner(resp.Body)
	for {
		payload, ok := sc.Next()
		if !ok {
			break
		}
		var ev anthropicEvent
		if err := json.Unmarshal([]byte(payload), &ev); err != nil {
			continue
		}
		switch ev.Type {
		case "message_start":
			if ev.Message != nil {
				usage.In = ev.Message.Usage.InputTokens
				usage.Cached = ev.Message.Usage.CacheRead
			}
		case "content_block_start":
			if ev.ContentBlock != nil && ev.ContentBlock.Type == "tool_use" {
				toolBlocks[ev.Index] = &ToolCall{ID: ev.ContentBlock.ID, Name: ev.ContentBlock.Name}
				toolOrder = append(toolOrder, ev.Index)
			}
		case "content_block_delta":
			if ev.Delta == nil {
				continue
			}
			if ev.Delta.Type == "text_delta" && ev.Delta.Text != "" {
				if firstToken.IsZero() {
					firstToken = c.now()
				}
				lastToken = c.now()
				content.WriteString(ev.Delta.Text)
			}
			if ev.Delta.Type == "input_json_delta" {
				if t, ok := toolBlocks[ev.Index]; ok {
					t.Arguments = append(t.Arguments, []byte(ev.Delta.PartialJSON)...)
				}
			}
		case "message_delta":
			if ev.Delta != nil && ev.Delta.StopReason != "" {
				stopReason = ev.Delta.StopReason
			}
			if ev.Usage != nil && ev.Usage.OutputTokens > 0 {
				usage.Out = ev.Usage.OutputTokens
			}
		}
	}
	end := c.now()
	out := Response{Content: content.String(), FinishReason: stopReason}
	for _, idx := range toolOrder {
		out.ToolCalls = append(out.ToolCalls, *toolBlocks[idx])
	}
	out.Metrics = buildMetrics(start, firstToken, lastToken, end, usage, turnIndex)
	out.RawDigest = marshal(map[string]any{"content": out.Content, "stop": stopReason})
	return out, nil
}
