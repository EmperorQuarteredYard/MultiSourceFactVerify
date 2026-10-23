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
