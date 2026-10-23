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
type Usage struct {
	InputTokens  int
	OutputTokens int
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
func (r *Router) Complete(ctx context.Context, req *Request) (*Response, error) {
	resp, err := r.primary.Complete(ctx, req)
	if err == nil {
		return resp, nil
	}
	if r.fallback == nil || !IsTransportFailure(err) {
		return nil, err
	}
	return r.fallback.Complete(ctx, req)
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
