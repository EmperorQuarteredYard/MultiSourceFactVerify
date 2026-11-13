// TestMain owns the contract suite's database lifetime.
//
// Precedence, in order:
//
//  1. MSFV_CONTRACT_DSN / MSFV_CONTRACT_REDIS_URL are set → use them, start
//     nothing. This is how CI with a service container or a developer with an
//     already-running compose stack runs the suite.
//  2. Otherwise, start a throwaway PostgreSQL + Redis pair via `docker compose`
//     and export the two variables, so `Start(t)` needs no changes.
//  3. Docker unavailable → export nothing; Start(t) skips each test with the
//     message it always had. A closed Docker Desktop must not turn the unit
//     suites red.
//
// Step 2 exists because both this package and `internal/livetest` wipe their
// database (TRUNCATE + FLUSHDB), so they cannot share one. Each package gets its
// own project (`msfv-test-contracttest` vs `msfv-test-livetest`), containers,
// volume and network.
package contracttest

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/teststack"
)

func TestMain(m *testing.M) {
	if os.Getenv("MSFV_CONTRACT_DSN") != "" && os.Getenv("MSFV_CONTRACT_REDIS_URL") != "" {
		os.Exit(m.Run())
	}

	stack, err := teststack.Start("contracttest", teststack.Options{
		Logf: func(format string, args ...any) { fmt.Fprintf(os.Stderr, "[contracttest] "+format+"\n", args...) },
	})
	switch {
	case errors.Is(err, teststack.ErrNoDocker):
		// Leave the variables unset: Start(t) keeps its original skip message.
		fmt.Fprintln(os.Stderr, "[contracttest] docker is not running; contract tests will skip")
		os.Exit(m.Run())
	case errors.Is(err, teststack.ErrDisabled):
		fmt.Fprintln(os.Stderr, "[contracttest] MSFV_TEST_STACK=off; contract tests will skip")
		os.Exit(m.Run())
	case err != nil:
		// Docker is up but the stack failed to start: that is an environment
		// bug, not a reason to silently skip 88 tests.
		fmt.Fprintf(os.Stderr, "[contracttest] test stack failed: %v\n", err)
		os.Exit(1)
	}

	os.Setenv("MSFV_CONTRACT_DSN", stack.DSN)
	os.Setenv("MSFV_CONTRACT_REDIS_URL", stack.RedisURL)

	code := m.Run()

	if err := stack.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "[contracttest] test stack teardown: %v\n", err)
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}
