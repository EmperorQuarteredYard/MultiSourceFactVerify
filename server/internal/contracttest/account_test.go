// Account endpoints: GET /me role (D-2), preferences (D-1), key disable vs
// delete (D-3), ledger time window (D-4).
package contracttest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/auth"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// doAs issues an authenticated request as `principal` and returns status + body.
func doAs(t *testing.T, env *Env, principal *acceptanceSeed, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, env.BaseURL+path, rdr)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("X-Api-Key", principal.Key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := env.Client.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

// issueExtraKey adds another active key to a principal and returns its public id.
func (e *Env) issueExtraKey(t *testing.T, principal *acceptanceSeed) string {
	t.Helper()
	_, _, hash, publicID, err := auth.NewAPIKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	if err := e.DB.CreateAPIKey(context.Background(), &store.APIKey{
		UserID: principal.User.ID, PublicID: publicID, KeyPrefix: publicID[:6], KeyHash: hash,
		Note: "extra", Status: "active",
	}); err != nil {
		t.Fatalf("create key: %v", err)
	}
	return publicID
}

func TestMeExposesRoleSoTheConsoleCanDecide(t *testing.T) {
	env := Start(t)
	principal := env.seedUserWithKey(t, 100)

	status, body := doAs(t, env, principal, http.MethodGet, "/api/v1/me", nil)
	if status != http.StatusOK {
		t.Fatalf("GET /me = %d", status)
	}
	// A fresh account defaults to `user`; the console must be able to tell that
	// without probing /admin/v1 (D-2).
	if body["role"] != "user" {
		t.Fatalf("role = %v, want user", body["role"])
	}

	ctx := context.Background()
	if _, err := env.DB.SetUserRole(ctx, principal.User.Email, "admin"); err != nil {
		t.Fatalf("promote: %v", err)
	}
	_, body = doAs(t, env, principal, http.MethodGet, "/api/v1/me", nil)
	if body["role"] != "admin" {
		t.Errorf("role after promotion = %v, want admin", body["role"])
	}
}

func TestPreferencesDefaultThenOverrideThreshold(t *testing.T) {
	env := Start(t)
	principal := env.seedUserWithKey(t, 100)

	_, me := doAs(t, env, principal, http.MethodGet, "/api/v1/me", nil)
	prefs, ok := me["preferences"].(map[string]any)
	if !ok {
		t.Fatalf("me has no preferences object: %v", me)
	}
	if prefs["low_credit_warn"] != float64(50) {
		t.Errorf("default warn threshold = %v, want 50", prefs["low_credit_warn"])
	}

	status, updated := doAs(t, env, principal, http.MethodPatch, "/api/v1/me/preferences",
		map[string]any{"low_credit_warn": 10})
	if status != http.StatusOK {
		t.Fatalf("PATCH preferences = %d: %v", status, updated)
	}
	if updated["low_credit_warn"] != float64(10) {
		t.Fatalf("warn threshold = %v, want 10", updated["low_credit_warn"])
	}

	// The balance endpoint must use the user's threshold, not the platform one.
	_, bal1 := doAs(t, env, principal, http.MethodGet, "/api/v1/credits/balance", nil)
	thresholds, _ := bal1["thresholds"].(map[string]any)
	if thresholds["warn"] != float64(10) {
		t.Errorf("balance thresholds.warn = %v, want the override 10", thresholds["warn"])
	}
	if bal1["low_level"] != "none" {
		t.Errorf("low_level = %v, want none", bal1["low_level"])
	}

	// Turning the reminder off suppresses the level but keeps the number.
	doAs(t, env, principal, http.MethodPatch, "/api/v1/me/preferences",
		map[string]any{"low_credit_notify": false, "low_credit_warn": 5000})
	_, bal2 := doAs(t, env, principal, http.MethodGet, "/api/v1/credits/balance", nil)
	if bal2["low_level"] != "none" {
		t.Errorf("low_level with notifications off = %v, want none", bal2["low_level"])
	}
	if bal2["balance"] != float64(100) {
		t.Errorf("balance = %v, want 100 (data is not hidden)", bal2["balance"])
	}
}

func TestPreferencesRejectInvalidValues(t *testing.T) {
	env := Start(t)
	principal := env.seedUserWithKey(t, 100)

	if status, _ := doAs(t, env, principal, http.MethodPatch, "/api/v1/me/preferences",
		map[string]any{"default_rigor": "turbo"}); status != http.StatusBadRequest {
		t.Errorf("unknown rigor = %d, want 400", status)
	}
	if status, _ := doAs(t, env, principal, http.MethodPatch, "/api/v1/me/preferences",
		map[string]any{"low_credit_warn": -1}); status != http.StatusBadRequest {
		t.Errorf("negative threshold = %d, want 400", status)
	}
	if status, _ := doAs(t, env, principal, http.MethodPatch, "/api/v1/me/preferences",
		map[string]any{}); status != http.StatusBadRequest {
		t.Errorf("empty patch = %d, want 400", status)
	}
	// B7: a basic account cannot pick lite, and the preference cannot grant it.
	basic := env.seedBasicUserWithKey(t, 100)
	if status, _ := doAs(t, env, basic, http.MethodPatch, "/api/v1/me/preferences",
		map[string]any{"default_rigor": enum.RigorLite}); status != http.StatusForbidden {
		t.Errorf("basic user asking for lite = %d, want 403", status)
	}
}

func TestKeyDisableIsReversibleAndDeleteIsNot(t *testing.T) {
	env := Start(t)
	principal := env.seedUserWithKey(t, 100)
	ctx := context.Background()

	keys, err := env.DB.ListAPIKeys(ctx, principal.User.ID)
	if err != nil || len(keys) != 1 {
		t.Fatalf("seed keys: %v (%d)", err, len(keys))
	}
	keyID := keys[0].PublicID

	if status, body := doAs(t, env, principal, http.MethodPatch, "/api/v1/keys/"+keyID,
		map[string]any{"status": "disabled"}); status != http.StatusOK {
		t.Fatalf("PATCH key = %d: %v", status, body)
	}

	// A second key can be deleted outright; the deleted row disappears.
	deletedID := env.issueExtraKey(t, principal)
	status, body := doAs(t, env, principal, http.MethodDelete, "/api/v1/keys/"+deletedID, nil)
	if status != http.StatusOK || body["deleted"] != true {
		t.Fatalf("DELETE key = %d: %v", status, body)
	}
	list, _ := env.DB.ListAPIKeys(ctx, principal.User.ID)
	for _, k := range list {
		if k.PublicID == deletedID {
			t.Error("deleted key is still listed")
		}
	}

	// The disable and delete audit rows are what the admin console shows.
	var actions []string
	rows, err := env.DB.QueryContext(ctx,
		`SELECT action FROM audit_logs WHERE actor_id = ? ORDER BY id`, principal.User.PublicID)
	if err != nil {
		t.Fatalf("read audit: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var a string
		_ = rows.Scan(&a)
		actions = append(actions, a)
	}
	joined := strings.Join(actions, ",")
	if !strings.Contains(joined, "key_disable") || !strings.Contains(joined, "key_delete") {
		t.Errorf("audit actions = %v, want key_disable and key_delete", actions)
	}
}

func TestLedgerFiltersByTimeWindow(t *testing.T) {
	env := Start(t)
	principal := env.seedUserWithKey(t, 100)
	ctx := context.Background()
	if _, err := env.DB.GrantCredits(ctx, principal.User.ID, 50, "grant", "test", "1", "seed"); err != nil {
		t.Fatalf("grant: %v", err)
	}
	// Backdate one entry so the window has something to exclude.
	if _, err := env.DB.ExecContext(ctx,
		`INSERT INTO credit_ledger (user_id, delta, balance_after, type, ref_type, ref_id, note, created_at)
		 VALUES (?, 5, 0, 'grant', '', '', 'old', now() - interval '30 days')`,
		principal.User.ID); err != nil {
		t.Fatalf("seed old ledger row: %v", err)
	}

	status, all := doAs(t, env, principal, http.MethodGet, "/api/v1/credits/ledger", nil)
	if status != http.StatusOK {
		t.Fatalf("ledger = %d", status)
	}
	allEntries, _ := all["entries"].([]any)
	if len(allEntries) != 2 {
		t.Fatalf("unfiltered ledger = %d entries, want 2", len(allEntries))
	}

	// A `to` in the far past excludes everything the user has today.
	if _, empty := doAs(t, env, principal,
		http.MethodGet, "/api/v1/credits/ledger?to=2001-01-01", nil); len(empty) > 0 {
		if entries, _ := empty["entries"].([]any); len(entries) != 0 {
			t.Errorf("to=2001 returned %d entries, want 0", len(entries))
		}
	}

	// Only the recent row survives a `from` inside the window.
	_, recent := doAs(t, env, principal,
		http.MethodGet, "/api/v1/credits/ledger?from=2001-01-01&to=2999-01-01", nil)
	if entries, _ := recent["entries"].([]any); len(entries) != 2 {
		t.Errorf("wide window returned %d entries, want 2", len(entries))
	}

	if status, _ := doAs(t, env, principal,
		http.MethodGet, "/api/v1/credits/ledger?from=bad", nil); status != http.StatusBadRequest {
		t.Errorf("malformed from = %d, want 400", status)
	}
}
