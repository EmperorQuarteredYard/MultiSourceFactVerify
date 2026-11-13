// Package livetest drives the static front-ends against a real `cmd/api`
// process (ALPHA-PLAN H-6).
//
// The user site, the admin console, and the extension side panel are plain
// scripts with no build step, so the most faithful way to test "do the pages
// talk to the real backend" is to run the page code itself, in a JavaScript
// runtime, with its `fetch` and `WebSocket` pointed at a live server. This
// package does exactly that:
//
//   - builds and starts `cmd/api` on a free port against the contract database,
//   - seeds a user + key with SQL (the same tables the handlers read),
//   - runs `web/test/live.test.ts` under vitest, passing the base URL,
//
// and the JS side reuses `web/shared/api/client.js` — the same request layer the
// pages use — rather than a separate hand-written client.
//
// It skips when the environment is missing, exactly like `internal/contracttest`:
//
//	MSFV_LIVE_DSN='postgres://msfv:msfv_pass@127.0.0.1:15432/msfv_contract?sslmode=disable'
//	MSFV_LIVE_REDIS_URL='redis://127.0.0.1:16379/15'
//	go test ./internal/livetest -count=1
package livetest

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/migrations"
)

// Env is a running API process plus the URLs the JS suite needs.
type Env struct {
	BaseURL string
	DSN     string
	Redis   string
	// Bin is the built `cmd/api`; the JS suite runs `promote-admin` from it so
	// role escalation stays on the CLI path (ADR-039) rather than SQL.
	Bin string
}

// Start builds and runs `cmd/api`. The database must already contain the
// migrations; the suite runs them itself so a fresh contract database works.
func Start(t *testing.T) *Env {
	t.Helper()
	dsn := os.Getenv("MSFV_LIVE_DSN")
	redisURL := os.Getenv("MSFV_LIVE_REDIS_URL")
	if dsn == "" || redisURL == "" {
		t.Skip("set MSFV_LIVE_DSN and MSFV_LIVE_REDIS_URL to run the live front-end tests")
	}
	if name := dbName(dsn); !strings.Contains(name, "contract") && !strings.Contains(name, "test") {
		t.Fatalf("refusing to use database %q: name must contain contract or test", name)
	}
	if idx := strings.TrimPrefix(mustPath(redisURL), "/"); idx == "" || idx == "0" {
		t.Fatalf("refusing to use Redis database %q: choose a non-zero index", idx)
	}

	ctx := context.Background()
	db, err := store.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	if _, err := db.Migrate(ctx, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	_ = db.Close()

	port := freePort(t)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	base := "http://" + addr

	bin := filepath.Join(t.TempDir(), "msfv-api")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	// Tests run with the package directory as the working directory.
	serverDir, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve server dir: %v", err)
	}
	build := exec.Command(goTool(), "build", "-o", bin, "./cmd/api")
	build.Dir = serverDir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build cmd/api: %v\n%s", err, out)
	}

	cmd := exec.Command(bin)
	cmd.Dir = serverDir
	cmd.Env = append(os.Environ(),
		"HTTP_ADDR="+addr,
		"DATABASE_URL="+dsn,
		"REDIS_URL="+redisURL,
		"PUBLIC_SIGNUP_ENABLED=true", // the suite registers a fresh account
		// Every scenario registers from 127.0.0.1, so the per-IP signup cap
		// (20/hour by default) would reject the suite on a shared contract
		// database. The risk gate itself is covered by its own tests.
		"SIGNUP_RISK_IP_LIMIT=100000",
		"CORS_ALLOWED_ORIGINS=*",
		"LOG_LEVEL=error",
		// Keep the suite off the network: item edits trigger a free polish call,
		// and a live provider would make an assertion depend on model output.
		// The verification path itself is covered by the contract suite, which
		// also runs on the stub. The `api` process reads `.env` from the working
		// directory but never overrides variables already set (see
		// config.loadDotEnv), so these win.
		"MODEL_PROVIDER=stub",
		"TOOL_PROVIDER=stub",
	)
	var logs strings.Builder
	cmd.Stdout = &logs
	cmd.Stderr = &logs
	if err := cmd.Start(); err != nil {
		t.Fatalf("start api: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		if t.Failed() {
			t.Logf("api log:\n%s", logs.String())
		}
	})

	waitReady(t, base+"/readyz", &logs)
	return &Env{BaseURL: base, DSN: dsn, Redis: redisURL, Bin: bin}
}

// SeedInviteCode inserts an invite code so the JS suite can exercise the
// registration + invite-upgrade paths. Codes live in the same tables the handler
// reads; upsert keeps reruns idempotent on a shared contract database.
func (e *Env) SeedInviteCode(t *testing.T, code string) {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, e.DSN)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx,
		`INSERT INTO invite_codes (code, max_uses, used_count, created_at)
		 VALUES ($1, 1000, 0, now())
		 ON CONFLICT (code) DO UPDATE SET max_uses = 1000`, code); err != nil {
		t.Fatalf("seed invite code %q: %v", code, err)
	}
}

// RunNodeTest executes one vitest file, forwarding output. The front-ends are
// TypeScript now (ADR-045), so the JS test runner is no longer enough.
func (e *Env) RunNodeTest(t *testing.T, relPath string) {
	t.Helper()
	repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	cmd := exec.Command("npx", "vitest", "run", relPath)
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(),
		"MSFV_LIVE_BASE_URL="+e.BaseURL,
		"MSFV_LIVE_BIN="+e.Bin,
		"MSFV_LIVE_DSN="+e.DSN,
		"MSFV_LIVE_SUITE=1",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node --test %s failed: %v\n%s", relPath, err, out)
	}
	t.Logf("%s", out)
}

func waitReady(t *testing.T, url string, logs *strings.Builder) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == 200 {
				return
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("api did not become ready at %s\n%s", url, logs.String())
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("pick port: %v", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// goTool finds the Go binary. An explicit GOROOT wins if the caller set it,
// which keeps the test working when GOROOT is not on PATH. (The dev machine
// used to have GOROOT pointing at GOPATH; that was fixed on 2026-11-09, so
// this is now a fallback rather than a workaround.)
func goTool() string {
	if _, err := exec.LookPath("go"); err == nil {
		return "go"
	}
	if g := os.Getenv("GOROOT"); g != "" {
		p := filepath.Join(g, "bin", "go")
		if runtime.GOOS == "windows" {
			p += ".exe"
		}
		return p
	}
	return "go"
}

func dbName(dsn string) string {
	i := strings.LastIndex(dsn, "/")
	if i < 0 {
		return ""
	}
	rest := dsn[i+1:]
	if j := strings.IndexByte(rest, '?'); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

func mustPath(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Path
}
