package livetest

import (
	"testing"
)

// TestFrontEndsAgainstRealAPI runs the TS suite in `web/test/live.test.ts`
// against a freshly started `cmd/api`. The JS side drives the same
// `web/shared/api/client.js` the three pages use, so a failure here is a real
// "page ↔ server" mismatch, not a mock drift.
func TestFrontEndsAgainstRealAPI(t *testing.T) {
	env := Start(t)
	env.SeedInviteCode(t, "INV-LIVE")
	env.RunNodeTest(t, "web/test/live.test.ts")
}
