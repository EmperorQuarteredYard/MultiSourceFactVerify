package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// TestRouteTableIsComplete guards the property the router rewrite can silently
// break: every path 06 §2 documents is registered. A 404 means "no route"; any
// other answer (401 / 400 / 400-shaped error) proves the route exists.
func TestRouteTableIsComplete(t *testing.T) {
	s := &Server{Store: &routeProbeStore{}, Logger: testLogger()}
	h := s.Routes()
	want := []struct{ method, path string }{
		{http.MethodGet, "/healthz"},
		{http.MethodGet, "/readyz"},
		{http.MethodPost, "/api/v1/auth/register"},
		{http.MethodPost, "/api/v1/auth/login"},
		{http.MethodPost, "/api/v1/auth/refresh"},
		{http.MethodGet, "/api/v1/auth/signup-policy"},
		{http.MethodGet, "/api/v1/me"},
		{http.MethodPost, "/api/v1/me/invite-upgrade"},
		{http.MethodPatch, "/api/v1/me/preferences"},
		{http.MethodGet, "/api/v1/keys"},
		{http.MethodPost, "/api/v1/keys"},
		{http.MethodPatch, "/api/v1/keys/k_1"},
		{http.MethodDelete, "/api/v1/keys/k_1"},
		{http.MethodGet, "/api/v1/credits/balance"},
		{http.MethodGet, "/api/v1/credits/ledger"},
		{http.MethodPost, "/api/v1/credits/recharge"},
		{http.MethodPost, "/api/v1/tasks"},
		{http.MethodGet, "/api/v1/tasks"},
		{http.MethodGet, "/api/v1/tasks/tk_1"},
		{http.MethodGet, "/api/v1/tasks/tk_1/items"},
		{http.MethodGet, "/api/v1/tasks/tk_1/stats"},
		{http.MethodPost, "/api/v1/tasks/tk_1/resume"},
		{http.MethodGet, "/api/v1/tasks/tk_1/export-data"},
		{http.MethodPost, "/api/v1/upload/xlsx"},
		{http.MethodGet, "/api/v1/items/it_1"},
		{http.MethodPatch, "/api/v1/items/it_1"},
		{http.MethodDelete, "/api/v1/items/it_1"},
		{http.MethodPost, "/api/v1/items/it_1/retry"},
		{http.MethodPost, "/api/v1/items/it_1/recheck"},
		{http.MethodPost, "/api/v1/feedback"},
		{http.MethodGet, "/admin/v1/stats"},
		{http.MethodGet, "/admin/v1/items/it_1"},
		{http.MethodGet, "/admin/v1/users/u_1"},
		{http.MethodGet, "/admin/v1/tool-calls"},
		{http.MethodGet, "/admin/v1/tool-usage"},
		{http.MethodGet, "/admin/v1/users"},
		{http.MethodGet, "/admin/v1/items"},
		{http.MethodGet, "/admin/v1/audit"},
		{http.MethodGet, "/admin/v1/billing"},
		{http.MethodGet, "/admin/v1/providers"},
		{http.MethodGet, "/admin/v1/quota"},
		{http.MethodGet, "/admin/v1/prompts"},
		{http.MethodPost, "/admin/v1/credits/grant"},
		{http.MethodPatch, "/admin/v1/users/u_1/role"},
	}
	for _, w := range want {
		req := httptest.NewRequest(w.method, w.path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusNotFound {
			t.Errorf("%s %s: not registered (404)", w.method, w.path)
			continue
		}
		if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
			t.Errorf("%s %s: content-type = %q, want json", w.method, w.path, rec.Header().Get("Content-Type"))
		}
	}
}

// TestUnknownPathUsesErrorEnvelope keeps the framework from answering with its
// own plain-text 404 body, which would break clients that only parse the
// envelope.
func TestUnknownPathUsesErrorEnvelope(t *testing.T) {
	s := &Server{Store: &routeProbeStore{}, Logger: testLogger()}
	rec := httptest.NewRecorder()
	s.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not json: %q", rec.Body.String())
	}
	if _, ok := body["code"]; !ok {
		t.Errorf("no code field: %v", body)
	}
}

// TestTraceIDHeaderIsEchoed checks the per-request trace seam survived the
// router rewrite: middleware, not handlers, owns this.
func TestTraceIDHeaderIsEchoed(t *testing.T) {
	s := &Server{Store: &routeProbeStore{}, Logger: testLogger()}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("X-Trace-Id", "tr_fixed")
	s.Routes().ServeHTTP(rec, req)
	if got := rec.Header().Get("X-Trace-Id"); got != "tr_fixed" {
		t.Errorf("X-Trace-Id = %q, want the inbound id", got)
	}
}

// routeProbeStore answers only what the route probe touches; unauthenticated
// requests never reach the rest.
type routeProbeStore struct {
	Store
}

func (s *routeProbeStore) PingContext(ctx context.Context) error { return nil }

func TestSignupPolicyIsPublic(t *testing.T) {
	s := &Server{Store: &routeProbeStore{}, Logger: testLogger()}
	rec := httptest.NewRecorder()
	s.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/signup-policy", nil))
	if rec.Code == http.StatusUnauthorized {
		t.Errorf("signup-policy must not require auth (05 §1.2)")
	}
}

// TestUserRouteRejectsAnonymous makes sure the group middleware is applied to
// every /api/v1 route, not only to the ones that look sensitive. A nil auth
// facade would panic, so a minimal one stands in; the point is that the
// middleware runs before any handler.
func TestUserRouteRejectsAnonymous(t *testing.T) {
	s := &Server{Store: &routeProbeStore{}, Logger: testLogger(), Auth: &AuthService{}}
	for _, path := range []string{"/api/v1/me", "/api/v1/keys", "/api/v1/tasks", "/admin/v1/stats"} {
		rec := httptest.NewRecorder()
		s.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: status = %d, want 401", path, rec.Code)
		}
		// A request with no credential at all resolves to E_KEY_INVALID
		// (06 §3.1, the WS hello path uses the same code); what matters here is
		// that the group middleware ran before the handler.
		switch body["code"] {
		case "E_KEY_INVALID", "E_UNAUTHORIZED":
		default:
			t.Errorf("%s: code = %v, want an auth error", path, body["code"])
		}
	}
}
