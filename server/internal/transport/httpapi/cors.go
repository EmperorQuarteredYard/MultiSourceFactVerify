// Package httpapi — CORS middleware for the static front-ends (ALPHA-PLAN H-2).
//
// The three front-ends are plain static pages and an MV3 side panel, so their
// origins are `file://` (sent as `Origin: null`), a local static server, or
// `chrome-extension://<id>`. None of them share an origin with the API, so
// every request is cross-origin and every write is preceded by a preflight.
//
// This is deliberately permissive by default: the API authenticates with a
// bearer token or an API key, never with cookies, so `Access-Control-Allow-Origin`
// grants no ambient authority the way it would for a cookie session. Deployments
// that want a closed list set CORS_ALLOWED_ORIGINS.
package httpapi

import (
	"net/http"
	"strings"
)

// CORSConfig is the resolved allow-list. `AllowAll` wins when the list is empty
// or contains "*".
type CORSConfig struct {
	Allowed []string
	AllowAll bool
}

// ParseCORSOrigins turns the comma-separated setting into a config. An empty
// value means "any origin", including the opaque `null` origin that `file://`
// pages send.
func ParseCORSOrigins(raw string) CORSConfig {
	var out CORSConfig
	for _, part := range strings.Split(raw, ",") {
		o := strings.TrimSpace(part)
		if o == "" {
			continue
		}
		if o == "*" {
			out.AllowAll = true
			continue
		}
		out.Allowed = append(out.Allowed, strings.TrimRight(o, "/"))
	}
	if len(out.Allowed) == 0 {
		out.AllowAll = true
	}
	return out
}

// originAllowed reports whether the request origin may read the response.
// `null` is the origin a `file://` page sends; it is allowed only under AllowAll
// because it cannot be listed explicitly in a meaningful way.
func (c CORSConfig) originAllowed(origin string) bool {
	if origin == "" {
		return false
	}
	if c.AllowAll {
		return true
	}
	want := strings.TrimRight(origin, "/")
	for _, o := range c.Allowed {
		if o == want {
			return true
		}
	}
	return false
}

// withCORS answers preflights and adds the response headers.
//
// It is a no-op for same-origin requests (those carry no Origin header), so the
// contract tests and curl keep working unchanged.
func (s *Server) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}
		if !s.CORS.originAllowed(origin) {
			// A disallowed origin gets no CORS headers; the browser then blocks
			// the read. Preflights fail fast so the client sees one clear error.
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
			return
		}

		h := w.Header()
		// Echo the origin rather than "*": `file://` pages send `Origin: null`
		// and an extension sends `chrome-extension://<id>`, both of which a
		// literal `*` handles for reads but which stay readable under an echo
		// even if a client later opts into credentials.
		h.Set("Access-Control-Allow-Origin", origin)
		h.Add("Vary", "Origin")
		h.Set("Access-Control-Expose-Headers", "X-Trace-Id, Idempotent-Replay, Retry-After")
		h.Set("Access-Control-Max-Age", "600")

		if r.Method == http.MethodOptions {
			h.Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			reqHeaders := r.Header.Get("Access-Control-Request-Headers")
			if reqHeaders == "" {
				reqHeaders = "Authorization, Content-Type, X-Api-Key, Idempotency-Key, X-Trace-Id"
			}
			h.Set("Access-Control-Allow-Headers", reqHeaders)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
