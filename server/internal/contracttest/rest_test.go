// REST conformance tests: every request-bearing fixture in testdata/contracts
// is replayed against the API and its expected body is compared with the real
// response. Expectations are read from the fixtures, never inlined here.
package contracttest

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/contracts"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/contracts/match"
)

// forbiddenInUserResponses implements the information boundary from 06 §5: these
// keys must not appear anywhere in a user-facing response (B5).
var forbiddenInUserResponses = []string{"argument", "provider", "prompt_version", "detail"}

func TestRESTContracts(t *testing.T) {
	env := Start(t)
	for _, c := range RestContracts(t) {
		c := c
		t.Run(c.ID, func(t *testing.T) {
			if c.IsPending() {
				t.Skip("fixture marked pending")
			}
			var shape contractShape
			if err := c.Decode(&shape); err != nil {
				t.Fatalf("decode fixture: %v", err)
			}
			// `simulate_error` fixtures are filtered out by RestContracts; they
			// are driven through real paths in folding_test.go (D2).
			reqDef, err := c.ParseRequest()
			if err != nil {
				t.Fatalf("parse request: %v", err)
			}
			if reqDef.Type == "ws" {
				t.Skip("WebSocket fixtures need the WS runner")
			}
			if reqDef.Method == "" || reqDef.Path == "" {
				t.Skip("fixture has no HTTP request")
			}

			env.Reset(t)
			seed := env.SeedData(t, c, &shape)
			resp, actual := send(t, env, seed, reqDef)

			if resp.StatusCode != shape.Expected.Status {
				t.Errorf("status = %d, want %d (body: %s)", resp.StatusCode, shape.Expected.Status, rawBody(actual))
			}
			if len(shape.Expected.Body) > 0 {
				var expected any
				if err := json.Unmarshal(shape.Expected.Body, &expected); err != nil {
					t.Fatalf("unmarshal expected body: %v", err)
				}
				var failures []string
				match.Compare("body", expected, actual, &failures)
				for _, f := range failures {
					t.Errorf("body mismatch: %s", f)
				}
			}
			var boundary []string
			// The information boundary applies to user-facing responses only.
			// Admin endpoints are expected to expose argument/provider/
			// prompt_version/detail (ADR-039, 05 §2.9).
			if !strings.HasPrefix(reqDef.Path, "/admin/") {
				match.ForbiddenKeys(actual, forbiddenInUserResponses, "body", &boundary)
				for _, f := range boundary {
					t.Errorf("information boundary: %s", f)
				}
			}
			for _, a := range shape.Expected.Assertions {
				// Assertions are human-readable by design (12 §3.1); surface them
				// in verbose output so the manual reviewer sees the intent.
				t.Logf("contract assertion (manual): %s", a)
			}
		})
	}
}

func send(t *testing.T, env *Env, seed *Seed, reqDef *contracts.Request) (*http.Response, any) {
	t.Helper()

	path, err := seed.resolveString(reqDef.Path)
	if err != nil {
		t.Fatalf("resolve path: %v", err)
	}
	var body io.Reader
	if len(reqDef.Body) > 0 {
		var decoded any
		if err := json.Unmarshal(reqDef.Body, &decoded); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		resolved, err := seed.Resolve(decoded)
		if err != nil {
			t.Fatalf("resolve body: %v", err)
		}
		b, err := json.Marshal(resolved)
		if err != nil {
			t.Fatalf("encode request body: %v", err)
		}
		body = bytes.NewReader(b)
	}

	req, err := http.NewRequest(reqDef.Method, env.BaseURL+path, body)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	for k, v := range reqDef.Headers {
		rv, err := seed.resolveString(v)
		if err != nil {
			t.Fatalf("resolve header %s: %v", k, err)
		}
		req.Header.Set(k, rv)
	}
	if body != nil && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := env.Client.Do(req)
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if strings.TrimSpace(string(raw)) == "" {
		return resp, nil
	}
	var actual any
	if err := json.Unmarshal(raw, &actual); err != nil {
		t.Fatalf("response is not JSON: %v (%s)", err, raw)
	}
	return resp, actual
}

func rawBody(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
