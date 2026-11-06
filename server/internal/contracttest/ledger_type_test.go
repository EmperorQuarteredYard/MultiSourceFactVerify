// credit_ledger.type is a four-value enum (02 §5.1, Q10). The column had no
// constraint, so a typo or a hand-written script could insert a fifth value that
// the admin billing roll-up (which matches on literals) then silently missed
// (gap 37).
package contracttest

import (
	"context"
	"strings"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// TestLedgerTypeIsConstrained: the database rejects anything outside the enum,
// not just the Go layer.
func TestLedgerTypeIsConstrained(t *testing.T) {
	env := Start(t)
	seed := env.seedUserWithKey(t, 100)
	ctx := context.Background()
	_, err := env.DB.ExecContext(ctx,
		`INSERT INTO credit_ledger (user_id, delta, balance_after, type, ref_type, ref_id)
		 VALUES (?, 10, 10, 'bonus', 'manual', 'x')`, seed.User.ID)
	if err == nil {
		t.Fatal("credit_ledger accepted type 'bonus'; the CHECK constraint is missing")
	}
	if !strings.Contains(err.Error(), "ck_credit_ledger_type") {
		t.Fatalf("rejected for the wrong reason: %v", err)
	}
}

// TestGrantCreditsRejectsUnknownType: the Go layer refuses before reaching the
// database, so a caller gets a usable error rather than a constraint violation.
func TestGrantCreditsRejectsUnknownType(t *testing.T) {
	env := Start(t)
	seed := env.seedUserWithKey(t, 100)
	if _, err := env.DB.GrantCredits(context.Background(), seed.User.ID, 10, "bonus", "manual", "x", ""); err == nil {
		t.Fatal("GrantCredits accepted an unknown type")
	}
	// The four real types still work.
	for _, kind := range store.LedgerTypes {
		if kind == store.LedgerConsume {
			continue // consume is written by ChargeAndReady with a negative delta
		}
		if _, err := env.DB.GrantCredits(context.Background(), seed.User.ID, 1, kind, "test", "x", ""); err != nil {
			t.Errorf("GrantCredits(%q): %v", kind, err)
		}
	}
}

// TestLedgerFilterRejectsUnknownType: `GET /credits/ledger?type=` used to pass an
// unknown value straight into SQL, which returned an empty page — indistinguishable
// from "this user has no such entries".
func TestLedgerFilterRejectsUnknownType(t *testing.T) {
	env := Start(t)
	seed := env.seedUserWithKey(t, 100)
	var body map[string]any
	if code := env.doJSON(t, seed, "GET", "/api/v1/credits/ledger?type=bonus", "", nil, &body); code != 400 {
		t.Fatalf("status = %d, want 400", code)
	}
	if code, _ := body["code"].(string); code != "E_VALIDATION" {
		t.Errorf("code = %q, want E_VALIDATION", code)
	}

	// A valid filter still works and returns only that type.
	if _, err := env.DB.GrantCredits(context.Background(), seed.User.ID, 5, store.LedgerGrant, "test", "x", ""); err != nil {
		t.Fatalf("seed grant: %v", err)
	}
	var page struct {
		Entries []map[string]any `json:"entries"`
	}
	if code := env.doJSON(t, seed, "GET", "/api/v1/credits/ledger?type=grant", "", nil, &page); code != 200 {
		t.Fatalf("status = %d, want 200", code)
	}
	if len(page.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(page.Entries))
	}
	if got, _ := page.Entries[0]["type"].(string); got != store.LedgerGrant {
		t.Errorf("type = %q, want grant", got)
	}
}
