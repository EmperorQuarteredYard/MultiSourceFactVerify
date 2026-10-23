// Package model defines the provider-agnostic chat interface and its adapters.
// Authority: manual/design/04 §4.1.
package model

import (
	"context"
	"errors"
)

// Role values.
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
)

// Message is one conversation turn. ToolCalls is set on assistant turns that
// request tools; ToolCallID/Name identify the result on tool turns.
type Message struct {
	Role       string
	Content    string
	ToolCalls  []ToolCall
	ToolCallID string
	ToolName   string
}

// ToolCall is a model-requested tool invocation.
type ToolCall struct {
	ID        string
	Name      string
	Arguments string // raw JSON
}

// ToolDef declares a tool to the model.
type ToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
}

// Request is one model completion request.
type Request struct {
	System    string
	Messages  []Message
	Tools     []ToolDef
	MaxTokens int
	SessionID string // stable per item; used as x-opencode-session
	TraceID   string
}

// Usage reports token consumption for budget accounting.
//
// CacheHitTokens is the part of the input the provider served from its prompt
// cache. Providers bill it at a much lower rate (DeepSeek: 0.02 vs 1 yuan per
// million, idle tier), so cost can only be computed when it is separated from
// CacheMissTokens. InputTokens is the total (hit + miss) and stays the value
// the budget meter consumes.
type Usage struct {
	InputTokens     int
	OutputTokens    int
	CacheHitTokens  int
	CacheMissTokens int
}

// Response is a completed model turn.
type Response struct {
	Text      string
	ToolCalls []ToolCall
	Usage     Usage
	Provider  string
	Model     string
	Protocol  string
	LatencyMS int
}

// Client is implemented by every channel adapter.
type Client interface {
	Complete(ctx context.Context, req *Request) (*Response, error)
	Name() string
	Model() string
	Protocol() string
}

// Router picks the primary channel and falls back on circuit-break conditions.
// Fallback is only for availability failures, never for quota pressure (04 §9.3).
type Router struct {
	primary  Client
	fallback Client
}

func NewRouter(primary, fallback Client) *Router {
	return &Router{primary: primary, fallback: fallback}
}

// Complete tries the primary channel, falling back when it fails with a
// transient/fatal transport error. Business errors from a successful HTTP
// exchange are not retried on the fallback here; the orchestrator classifies them.
//
// The fallback gets a sanitized conversation. Tool-call ids are protocol
// artefacts: an OpenAI-style id (call_01_…) is not accepted by the Anthropic
// API, which rejects a message stream whose `tool_use` blocks do not line up
// with `tool_result` blocks. Since the fallback cannot continue another
// provider's tool loop, tool turns are dropped and the request is sent as a
// fresh single-turn question instead.
func (r *Router) Complete(ctx context.Context, req *Request) (*Response, error) {
	resp, err := r.primary.Complete(ctx, req)
	if err == nil {
		return resp, nil
	}
	if r.fallback == nil || !IsTransportFailure(err) {
		return nil, err
	}
	return r.fallback.Complete(ctx, withoutToolHistory(req))
}

// withoutToolHistory returns a copy of req with all tool-call and tool-result
// turns removed, so a different protocol can consume it.
func withoutToolHistory(req *Request) *Request {
	needs := false
	for _, m := range req.Messages {
		if len(m.ToolCalls) > 0 || m.Role == RoleTool {
			needs = true
			break
		}
	}
	if !needs {
		return req
	}
	out := *req
	out.Messages = make([]Message, 0, len(req.Messages))
	for _, m := range req.Messages {
		if len(m.ToolCalls) > 0 || m.Role == RoleTool {
			continue
		}
		out.Messages = append(out.Messages, m)
	}
	return &out
}

// TransportError marks failures that justify fallback (timeout, network, 5xx).
type TransportError struct {
	Code   string
	Status int
	Err    error
}

func (e *TransportError) Error() string {
	if e.Err != nil {
		return e.Code + ": " + e.Err.Error()
	}
	return e.Code
}

func (e *TransportError) Unwrap() error { return e.Err }

// IsTransportFailure reports whether an error warrants switching channels.
func IsTransportFailure(err error) bool {
	var te *TransportError
	if errors.As(err, &te) {
		return true
	}
	return false
}

// cacheHit resolves the cache-hit token count across the two shapes providers
// use: DeepSeek's flat `prompt_cache_hit_tokens` and OpenAI's nested
// `prompt_tokens_details.cached_tokens`. The nested value wins when both are
// present, because a proxy may pass one through and synthesise the other.
func cacheHit(flat int, details *struct {
	CachedTokens int `json:"cached_tokens"`
}) int {
	if details != nil && details.CachedTokens > 0 {
		return details.CachedTokens
	}
	return flat
}

// cacheMiss resolves the miss count, deriving it from the total when the
// provider only reports hits (prompt_tokens == hit + miss).
func cacheMiss(flatMiss, total, flatHit int, details *struct {
	CachedTokens int `json:"cached_tokens"`
}) int {
	if flatMiss > 0 {
		return flatMiss
	}
	hit := cacheHit(flatHit, details)
	if hit > 0 && total >= hit {
		return total - hit
	}
	return 0
}
