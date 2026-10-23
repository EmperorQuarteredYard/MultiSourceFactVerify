package model

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenAIAdapterSendsBearerAndSession(t *testing.T) {
	var auth, session, ua string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		session = r.Header.Get("x-opencode-session")
		ua = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`))
	}))
	defer srv.Close()

	c := NewOpenAIClient(srv.URL, "k", "m", "msfv-server/0.1")
	resp, err := c.Complete(context.Background(), &Request{
		Messages:  []Message{{Role: RoleUser, Content: "hi"}},
		SessionID: "it_1",
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if auth != "Bearer k" {
		t.Errorf("Authorization = %q, want Bearer", auth)
	}
	if session != "it_1" {
		t.Errorf("x-opencode-session = %q, want it_1", session)
	}
	if ua != "msfv-server/0.1" {
		t.Errorf("User-Agent = %q", ua)
	}
	if resp.Usage.InputTokens != 3 || resp.Usage.OutputTokens != 2 {
		t.Errorf("usage = %+v", resp.Usage)
	}
}

// TestOpenAIMissingSessionIsDiagnosable pins the verified 400 behavior: the
// gateway rejects requests without a session id, and callers must be able to
// tell that apart from an upstream outage.
func TestOpenAIMissingSessionIsDiagnosable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"type":"error","error":{"type":"MissingSessionID","message":"Request is missing x-opencode-session"}}`))
	}))
	defer srv.Close()

	c := NewOpenAIClient(srv.URL, "k", "m", "")
	_, err := c.Complete(context.Background(), &Request{Messages: []Message{{Role: RoleUser, Content: "hi"}}})
	te, ok := err.(*TransportError)
	if !ok {
		t.Fatalf("error type = %T (%v), want *TransportError", err, err)
	}
	if te.Code != "E_SESSION_ID_MISSING" {
		t.Errorf("code = %q, want E_SESSION_ID_MISSING", te.Code)
	}
	if !strings.Contains(te.Error(), "x-opencode-session") {
		t.Errorf("error %q should name the missing header", te.Error())
	}
}

func TestOpenAIOther4xxIsNotATransportError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"bad model"}}`))
	}))
	defer srv.Close()
	c := NewOpenAIClient(srv.URL, "k", "m", "")
	_, err := c.Complete(context.Background(), &Request{Messages: []Message{{Role: RoleUser, Content: "hi"}}, SessionID: "s"})
	if err == nil {
		t.Fatal("expected an error")
	}
	if _, ok := err.(*TransportError); ok {
		t.Errorf("a plain 400 should not be a transport error: %v", err)
	}
}

// A fallback with a different protocol must not receive another provider's
// tool-call ids: an OpenAI `call_01_…` id is rejected by the Anthropic API as a
// `tool_use` without a matching `tool_result` (observed on 2026-10-23).
func TestRouterStripsToolHistoryForFallback(t *testing.T) {
	primary := &failingClient{}
	var seen *Request
	fallback := &capturingClient{record: func(r *Request) { seen = r }}

	router := NewRouter(primary, fallback)
	_, err := router.Complete(context.Background(), &Request{
		System: "sys",
		Messages: []Message{
			{Role: RoleUser, Content: "q"},
			{Role: RoleAssistant, Content: "", ToolCalls: []ToolCall{{ID: "call_01_x", Name: "search", Arguments: "{}"}}},
			{Role: RoleTool, ToolCallID: "call_01_x", ToolName: "search", Content: "result"},
		},
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if seen == nil {
		t.Fatal("fallback was not called")
	}
	for _, m := range seen.Messages {
		if len(m.ToolCalls) > 0 || m.Role == RoleTool {
			t.Errorf("fallback received a tool turn: %+v", m)
		}
	}
	if len(seen.Messages) != 1 || seen.Messages[0].Content != "q" {
		t.Errorf("fallback messages = %+v, want just the user question", seen.Messages)
	}
}

// A fallback gets the request unchanged when there is no tool history.
func TestRouterKeepsPlainHistory(t *testing.T) {
	var seen *Request
	router := NewRouter(&failingClient{}, &capturingClient{record: func(r *Request) { seen = r }})
	if _, err := router.Complete(context.Background(), &Request{
		Messages: []Message{{Role: RoleUser, Content: "q"}},
	}); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if seen == nil || len(seen.Messages) != 1 {
		t.Fatalf("fallback messages = %+v", seen)
	}
}

type failingClient struct{}

func (failingClient) Complete(context.Context, *Request) (*Response, error) {
	return nil, &TransportError{Code: "E_UPSTREAM_5XX", Status: 502}
}
func (failingClient) Name() string     { return "primary" }
func (failingClient) Model() string    { return "primary" }
func (failingClient) Protocol() string { return "openai" }

type capturingClient struct{ record func(*Request) }

func (c *capturingClient) Complete(_ context.Context, r *Request) (*Response, error) {
	if c.record != nil {
		c.record(r)
	}
	return &Response{Text: `{}`, Provider: "fallback"}, nil
}
func (c *capturingClient) Name() string     { return "fallback" }
func (c *capturingClient) Model() string    { return "fallback" }
func (c *capturingClient) Protocol() string { return "anthropic" }
