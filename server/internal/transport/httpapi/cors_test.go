package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// okHandler is the wrapped handler; the tests only care about headers and
// whether it ran at all.
func okHandler(ran *bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*ran = true
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
}

func TestCORSAllowsAnyOriginByDefault(t *testing.T) {
	for _, raw := range []string{"", "*", " , "} {
		cfg := ParseCORSOrigins(raw)
		if !cfg.AllowAll {
			t.Fatalf("ParseCORSOrigins(%q) should allow any origin", raw)
		}
	}

	// `file://` pages send the opaque origin `null`; it must be echoed verbatim
	// (an allow-list can never spell it out, so it only works under AllowAll).
	for _, origin := range []string{"null", "chrome-extension://abcdefghijklmnop"} {
		ran := false
		srv := &Server{CORS: ParseCORSOrigins("*")}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		req.Header.Set("Origin", origin)
		srv.withCORS(okHandler(&ran)).ServeHTTP(rec, req)

		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != origin {
			t.Fatalf("origin %q: allow-origin = %q", origin, got)
		}
		if !ran {
			t.Fatalf("origin %q: handler did not run", origin)
		}
	}
}

func TestCORSPreflight(t *testing.T) {
	ran := false
	srv := &Server{CORS: ParseCORSOrigins("")}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodOptions, "/api/v1/items/it_1", nil)
	req.Header.Set("Origin", "http://127.0.0.1:8080")
	req.Header.Set("Access-Control-Request-Method", "PATCH")
	req.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
	srv.withCORS(okHandler(&ran)).ServeHTTP(rec, req)

	if ran {
		t.Fatal("preflight must not reach the handler")
	}
	if rec.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Methods"); got == "" {
		t.Fatal("missing Access-Control-Allow-Methods")
	}
	// The browser only sends the headers it needs; echoing them keeps
	// Idempotency-Key and X-Api-Key working without a hardcoded list going stale.
	if got := rec.Header().Get("Access-Control-Allow-Headers"); got != "authorization,content-type" {
		t.Fatalf("allow-headers = %q", got)
	}
}

func TestCORSAllowListRejectsOtherOrigins(t *testing.T) {
	cfg := ParseCORSOrigins("http://127.0.0.1:8080, null")
	if cfg.AllowAll {
		t.Fatal("an explicit list must not allow every origin")
	}

	allowed := false
	srv := &Server{CORS: cfg}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Origin", "http://127.0.0.1:8080")
	srv.withCORS(okHandler(&allowed)).ServeHTTP(rec, req)
	if rec.Header().Get("Access-Control-Allow-Origin") == "" {
		t.Fatal("listed origin should get a CORS header")
	}

	rejected := false
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req2.Header.Set("Origin", "https://evil.example")
	srv.withCORS(okHandler(&rejected)).ServeHTTP(rec2, req2)
	if rec2.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("unlisted origin must not get a CORS header")
	}
	if !rejected {
		t.Fatal("a non-preflight request still reaches the handler; the browser blocks the read")
	}

	// A preflight from an unlisted origin fails immediately.
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodOptions, "/api/v1/me", nil)
	req3.Header.Set("Origin", "https://evil.example")
	srv.withCORS(okHandler(&rejected)).ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusForbidden {
		t.Fatalf("disallowed preflight status = %d, want 403", rec3.Code)
	}
}

// Same-origin and non-browser traffic carries no Origin header; the middleware
// must stay out of the way so contract tests and curl are unaffected.
func TestCORSNoOriginPassesThrough(t *testing.T) {
	ran := false
	srv := &Server{CORS: ParseCORSOrigins("http://127.0.0.1:8080")}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	srv.withCORS(okHandler(&ran)).ServeHTTP(rec, req)

	if !ran || rec.Code != http.StatusOK {
		t.Fatalf("handler did not pass through: ran=%v status=%d", ran, rec.Code)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("no Origin means no CORS headers")
	}
}
