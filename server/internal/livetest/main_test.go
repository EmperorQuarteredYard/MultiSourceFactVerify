// TestMain owns the live suite's database lifetime.
//
// Same precedence as `internal/contracttest`, with one addition: this package's
// stack uses its own project and its own Redis index, because the live suite
// writes rows the contract suite would truncate underneath it.
//
//  1. MSFV_LIVE_DSN / MSFV_LIVE_REDIS_URL set → use them.
//  2. Otherwise start a throwaway stack (project `msfv-test-livetest`).
//  3. Docker unavailable → Start skips, as it always did.
package livetest

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/teststack"
)

func TestMain(m *testing.M) {
	if os.Getenv("MSFV_LIVE_DSN") != "" && os.Getenv("MSFV_LIVE_REDIS_URL") != "" {
		os.Exit(m.Run())
	}

	stack, err := teststack.Start("livetest", teststack.Options{
		// A separate logical Redis database from the contract suite's 15: the
		// two stacks are already separate containers, but keeping the index
		// distinct makes a mis-pointed URL obvious.
		RedisDB: 14,
		Logf:    func(format string, args ...any) { fmt.Fprintf(os.Stderr, "[livetest] "+format+"\n", args...) },
	})
	switch {
	case errors.Is(err, teststack.ErrNoDocker):
		fmt.Fprintln(os.Stderr, "[livetest] docker is not running; live tests will skip")
		os.Exit(m.Run())
	case errors.Is(err, teststack.ErrDisabled):
		fmt.Fprintln(os.Stderr, "[livetest] MSFV_TEST_STACK=off; live tests will skip")
		os.Exit(m.Run())
	case err != nil:
		fmt.Fprintf(os.Stderr, "[livetest] test stack failed: %v\n", err)
		os.Exit(1)
	}

	os.Setenv("MSFV_LIVE_DSN", stack.DSN)
	os.Setenv("MSFV_LIVE_REDIS_URL", stack.RedisURL)

	code := m.Run()

	if err := stack.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "[livetest] test stack teardown: %v\n", err)
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}
