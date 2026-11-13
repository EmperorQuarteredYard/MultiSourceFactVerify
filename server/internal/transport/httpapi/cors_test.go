package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// okHandler is the wrapped handler; the tests only care about headers and
// whether it ran at all.
func okHandler(ran *bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		*ran = true
		c.Status(http.StatusOK)
		_, _ = c.Writer.Write([]byte(`{"ok":true}`))
	}
}

// serveGin runs req through the given middleware chain and a catch-all route.
func serveGin(rec *httptest.ResponseRecorder, req *http.Request, mw ...gin.HandlerFunc) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	for _, m := range mw {
		r.Use(m)
	}
	r.Any("/*path", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.ServeHTTP(rec, req)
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
		serveGin(rec, req, srv.withCORS, okHandler(&ran))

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
	serveGin(rec, req, srv.withCORS, okHandler(&ran))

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
	serveGin(rec, req, srv.withCORS, okHandler(&allowed))
	if rec.Header().Get("Access-Control-Allow-Origin") == "" {
		t.Fatal("listed origin should get a CORS header")
	}

	rejected := false
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req2.Header.Set("Origin", "https://evil.example")
	serveGin(rec2, req2, srv.withCORS, okHandler(&rejected))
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
	serveGin(rec3, req3, srv.withCORS, okHandler(&rejected))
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
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	serveGin(rec, req, srv.withCORS, okHandler(&ran))
	if !ran {
		t.Fatal("handler did not run without an Origin header")
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("no CORS header should be set for same-origin requests")
	}
}
