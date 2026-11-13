// Package teststack starts a throwaway PostgreSQL + Redis pair for one test
// package and tears it down when the run ends.
//
// Why a package rather than a `_test.go` helper: Go does not share `_test.go`
// files across packages, and both `contracttest` and `livetest` need the same
// thing. Nothing under `cmd/` imports it, so it never reaches a shipped binary.
//
// Shape of the contract:
//
//	teststack.Start(name, opts) (Stack, error)
//
// The compose file is generated into a temp directory, the project name is
// derived from the package (`msfv-test-contracttest`), so two packages running
// under `go test ./...` get disjoint containers, volumes and networks. That
// matters because both suites wipe their database (TRUNCATE + FLUSHDB); sharing
// one stack made `go test ./...` fail even with all env vars set.
//
// Explicit environment variables always win: a caller who sets
// `MSFV_CONTRACT_DSN` gets their own database and no container is started.
package teststack

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ErrNoDocker means the Docker daemon is unreachable. Callers keep their
// existing behaviour: skip the suite rather than fail it.
var ErrNoDocker = errors.New("teststack: docker daemon is not running")

// ErrDisabled means MSFV_TEST_STACK=off was set. Useful when the daemon is up
// but the operator wants the integration suites to skip for another reason.
var ErrDisabled = errors.New("teststack: disabled by MSFV_TEST_STACK=off")

// Options controls what the stack creates.
type Options struct {
	// Database is created by the postgres image on first start. Default
	// msfv_contract: the suites' guard requires a name containing "contract"
	// or "test" before they will TRUNCATE anything.
	Database string
	// RedisDB is the logical database index the suites use. It must be
	// non-zero: both guards reject index 0 so a stray client cannot flush the
	// default database.
	RedisDB int
	// PostgresImage defaults to pgvector/pgvector:pg17 — the same image the dev
	// compose uses, so migrations that need pgvector keep working.
	PostgresImage string
	// RedisImage defaults to redis:7.
	RedisImage string
	// WaitTimeout bounds `compose up --wait`. Default 180s.
	WaitTimeout time.Duration
	// Logf receives progress lines. Defaults to a no-op.
	Logf func(format string, args ...any)
}

func (o Options) withDefaults() Options {
	if o.Database == "" {
		o.Database = "msfv_contract"
	}
	if o.RedisDB == 0 {
		o.RedisDB = 15
	}
	if o.PostgresImage == "" {
		o.PostgresImage = "pgvector/pgvector:pg17"
	}
	if o.RedisImage == "" {
		o.RedisImage = "redis:7"
	}
	if o.WaitTimeout == 0 {
		o.WaitTimeout = 180 * time.Second
	}
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	return o
}

// Stack is one running pair plus the connection strings the suites consume.
type Stack struct {
	DSN      string
	RedisURL string
	Project  string
	// Dir holds the generated compose file. It is removed by Close.
	Dir string

	opts Options
}

// Start brings up the pair. It returns ErrNoDocker (or ErrDisabled) when the
// caller should fall back to skipping; any other error is a real failure of an
// available environment, and callers should surface it.
func Start(name string, opts Options) (*Stack, error) {
	opts = opts.withDefaults()
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("MSFV_TEST_STACK"))); v == "off" || v == "false" || v == "0" {
		return nil, ErrDisabled
	}
	if !dockerReady() {
		return nil, ErrNoDocker
	}

	project := "msfv-test-" + sanitize(name)
	dir, err := os.MkdirTemp("", "msfv-teststack-")
	if err != nil {
		return nil, fmt.Errorf("teststack: temp dir: %w", err)
	}
	file := filepath.Join(dir, "compose.yml")
	if err := os.WriteFile(file, []byte(render(project, opts)), 0o644); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("teststack: write compose file: %w", err)
	}

	s := &Stack{Project: project, Dir: dir, opts: opts}

	// A previous run that was killed leaves the project behind with data in its
	// volume. Remove it first so every run starts from an empty database.
	_, _, _ = runCompose(file, project, "down", "--volumes", "--timeout", "2")

	opts.Logf("teststack: starting %s (%s + %s)", project, opts.PostgresImage, opts.RedisImage)
	started := time.Now()
	wait := strconv.Itoa(int(opts.WaitTimeout.Seconds()))
	if _, stderr, err := runCompose(file, project, "up", "-d", "--wait", "--wait-timeout", wait); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("teststack: compose up: %w\n%s", err, stderr)
	}

	pgPort, err := composePort(file, project, "postgres", 5432)
	if err != nil {
		_ = s.Close()
		return nil, err
	}
	redisPort, err := composePort(file, project, "redis", 6379)
	if err != nil {
		_ = s.Close()
		return nil, err
	}

	s.DSN = fmt.Sprintf("postgres://msfv:msfv_pass@127.0.0.1:%d/%s?sslmode=disable", pgPort, opts.Database)
	s.RedisURL = fmt.Sprintf("redis://127.0.0.1:%d/%d", redisPort, opts.RedisDB)
	opts.Logf("teststack: %s ready in %s (pg :%d, redis :%d)", project, time.Since(started).Round(time.Millisecond), pgPort, redisPort)
	return s, nil
}

// Close removes the containers and their volumes. Safe to call twice.
func (s *Stack) Close() error {
	if s == nil || s.Dir == "" {
		return nil
	}
	file := filepath.Join(s.Dir, "compose.yml")
	_, stderr, err := runCompose(file, s.Project, "down", "--volumes", "--timeout", "5")
	_ = os.RemoveAll(s.Dir)
	s.Dir = ""
	if err != nil {
		return fmt.Errorf("teststack: compose down: %w\n%s", err, stderr)
	}
	return nil
}

// composePort reads the host port compose assigned to `service:containerPort`.
// The compose file asks for an ephemeral host port (`"5432"`), so the port is
// different on every run and must be read back.
func composePort(file, project, service string, containerPort int) (int, error) {
	stdout, stderr, err := runCompose(file, project, "port", service, strconv.Itoa(containerPort))
	if err != nil {
		return 0, fmt.Errorf("teststack: compose port %s: %w\n%s", service, err, stderr)
	}
	port, err := parseHostPort(stdout)
	if err != nil {
		return 0, fmt.Errorf("teststack: compose port %s: %w (output %q)", service, err, stdout)
	}
	return port, nil
}

// parseHostPort turns "0.0.0.0:14530", "127.0.0.1:14530" or "[::]:14530" into
// the port. Compose prints one line per mapping; the first is the TCP one the
// suites connect to.
func parseHostPort(out string) (int, error) {
	line := strings.TrimSpace(out)
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	if line == "" {
		return 0, errors.New("empty output")
	}
	i := strings.LastIndexByte(line, ':')
	if i < 0 || i == len(line)-1 {
		return 0, errors.New("no port separator")
	}
	port, err := strconv.Atoi(line[i+1:])
	if err != nil || port <= 0 || port > 65535 {
		return 0, fmt.Errorf("bad port %q", line[i+1:])
	}
	return port, nil
}

func dockerReady() bool {
	out, err := exec.Command("docker", "info", "--format", "{{.ServerVersion}}").Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) != ""
}

func runCompose(file, project string, args ...string) (string, string, error) {
	full := append([]string{"compose", "-f", file, "-p", project}, args...)
	cmd := exec.Command("docker", full...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

// sanitize keeps the project name to characters docker accepts.
func sanitize(name string) string {
	name = strings.ToLower(name)
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "stack"
	}
	return b.String()
}

func render(project string, opts Options) string {
	return fmt.Sprintf(`# Generated by internal/teststack for project %s. Not a source file:
# it is written into a temp directory on every run and removed on teardown.
services:
  postgres:
    image: %s
    environment:
      POSTGRES_DB: %s
      POSTGRES_USER: msfv
      POSTGRES_PASSWORD: msfv_pass
      TZ: UTC
    ports: ["5432"]
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U msfv -d %s"]
      interval: 2s
      timeout: 3s
      retries: 30

  redis:
    image: %s
    command: ["redis-server", "--appendonly", "no"]
    ports: ["6379"]
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 2s
      timeout: 3s
      retries: 30
`, project, opts.PostgresImage, opts.Database, opts.Database, opts.RedisImage)
}

// Addr is a helper for callers that want "host:port" rather than a URL.
func Addr(url string) (string, error) {
	i := strings.LastIndex(url, "@")
	j := strings.Index(url[i+1:], "/")
	if i < 0 || j < 0 {
		return "", fmt.Errorf("teststack: unexpected url %q", url)
	}
	hostport := url[i+1 : i+1+j]
	if _, _, err := net.SplitHostPort(hostport); err != nil {
		return "", err
	}
	return hostport, nil
}
