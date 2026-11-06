// Admin console read models (D-5…D-11) and the two write actions (D-12, D-13).
//
// Each test seeds the minimum the endpoint aggregates over, then asserts the
// number the console shows. The point is that the console's figures come from
// the tables rather than from a client-side guess.
package contracttest

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// sendAs issues a request as `principal` and returns status + decoded body.
func sendAs(t *testing.T, env *Env, principal *acceptanceSeed, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var out map[string]any
	code := env.doJSON(t, principal, method, path, "", body, &out)
	return code, out
}

// getAdmin issues an authenticated GET as `admin` and returns the decoded body.
func getAdmin(t *testing.T, env *Env, admin *acceptanceSeed, path string) map[string]any {
	t.Helper()
	var out map[string]any
	if code := env.getJSON(t, admin, path, &out); code != http.StatusOK {
		t.Fatalf("GET %s = %d (%v)", path, code, out)
	}
	return out
}

func TestAdminUserListFiltersAndPages(t *testing.T) {
	env := Start(t)
	admin := env.seedUserWithRole(t, "admin@example.com", "admin")
	target := env.seedUserWithRole(t, "findme@example.com", "user")
	env.seedUserWithRole(t, "other@example.com", "user")

	out := getAdmin(t, env, admin, "/admin/v1/users?q=findme")
	users, _ := out["users"].([]any)
	if len(users) != 1 {
		t.Fatalf("q=findme returned %d users, want 1", len(users))
	}
	row, _ := users[0].(map[string]any)
	if row["user_id"] != target.User.PublicID {
		t.Errorf("matched %v, want %s", row["user_id"], target.User.PublicID)
	}
	// The console needs the role column to render the promote/demote button.
	if _, ok := row["role"]; !ok {
		t.Error("user row has no role field")
	}
	// Match by public id too, not just email.
	if got := getAdmin(t, env, admin, "/admin/v1/users?q="+target.User.PublicID); len(got["users"].([]any)) != 1 {
		t.Errorf("q=<public id> did not match")
	}
	// A filter that matches nothing returns an empty list, not an error.
	if got := getAdmin(t, env, admin, "/admin/v1/users?q=nobody-here"); len(got["users"].([]any)) != 0 {
		t.Errorf("q=nobody-here returned rows")
	}
	// Page size is honoured.
	page := getAdmin(t, env, admin, "/admin/v1/users?limit=1")
	if len(page["users"].([]any)) != 1 || page["next_cursor"] == nil {
		t.Errorf("limit=1 page = %v", page)
	}
}

func TestAdminItemListJoinsTaskAndUser(t *testing.T) {
	env := Start(t)
	admin := env.seedUserWithRole(t, "admin@example.com", "admin")
	user := env.seedUserWithRole(t, "owner@example.com", "user")
	it := seedItemFor(t, env, user.User)

	out := getAdmin(t, env, admin, "/admin/v1/items?q="+it.FactID)
	items, _ := out["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("q=%s returned %d items, want 1", it.FactID, len(items))
	}
	row, _ := items[0].(map[string]any)
	for _, k := range []string{"item_id", "task_id", "fact_id", "status", "claim_text", "user_id"} {
		if _, ok := row[k]; !ok {
			t.Errorf("item row missing %s", k)
		}
	}
	// task_id is the external id the console links on, user_id the public one.
	if row["task_id"] != "208272" {
		t.Errorf("task_id = %v, want 208272", row["task_id"])
	}
	if row["user_id"] != user.User.PublicID {
		t.Errorf("user_id = %v, want %s", row["user_id"], user.User.PublicID)
	}
	// Filtering by status and by user both work.
	if got := getAdmin(t, env, admin, "/admin/v1/items?status=failed"); len(got["items"].([]any)) != 0 {
		t.Errorf("status=failed returned rows")
	}
	if got := getAdmin(t, env, admin, "/admin/v1/items?user_id="+user.User.PublicID); len(got["items"].([]any)) != 1 {
		t.Errorf("user filter returned %d rows, want 1", len(got["items"].([]any)))
	}
}

func TestAdminAuditListsAndOffersActions(t *testing.T) {
	env := Start(t)
	admin := env.seedUserWithRole(t, "admin@example.com", "admin")
	ctx := context.Background()
	env.DB.Audit(ctx, "user", "u_1", "item_edit", "it_1", "{}")
	env.DB.Audit(ctx, "admin", admin.User.PublicID, "credit_grant", "u_2", `{"delta":30}`)

	out := getAdmin(t, env, admin, "/admin/v1/audit")
	entries, _ := out["entries"].([]any)
	if len(entries) < 2 {
		t.Fatalf("audit returned %d rows, want at least 2", len(entries))
	}
	actions, _ := out["actions"].([]any)
	found := false
	for _, a := range actions {
		if a == "item_edit" {
			found = true
		}
	}
	if !found {
		t.Errorf("actions %v does not include item_edit", actions)
	}

	filtered := getAdmin(t, env, admin, "/admin/v1/audit?action=credit_grant")
	for _, e := range filtered["entries"].([]any) {
		row, _ := e.(map[string]any)
		if row["action"] != "credit_grant" {
			t.Errorf("action filter leaked %v", row["action"])
		}
	}
	byActor := getAdmin(t, env, admin, "/admin/v1/audit?actor="+admin.User.PublicID)
	if len(byActor["entries"].([]any)) != 1 {
		t.Errorf("actor filter returned %d rows, want 1", len(byActor["entries"].([]any)))
	}
}

func TestAdminBillingBucketsAndToday(t *testing.T) {
	env := Start(t)
	admin := env.seedUserWithRole(t, "admin@example.com", "admin")
	poor := env.seedUserWithKey(t, 0)
	rich := env.seedUserWithKey(t, 500)
	ctx := context.Background()
	_ = poor
	if _, err := env.DB.GrantCredits(ctx, rich.User.ID, 100, "grant", "admin", "op", "test"); err != nil {
		t.Fatalf("grant: %v", err)
	}

	out := getAdmin(t, env, admin, "/admin/v1/billing")
	buckets, _ := out["balance_buckets"].([]any)
	if len(buckets) != 4 {
		t.Fatalf("buckets = %d, want the four fixed bands", len(buckets))
	}
	var richBand float64
	for _, b := range buckets {
		row, _ := b.(map[string]any)
		if row["label"] == "200+" {
			richBand, _ = row["count"].(float64)
		}
	}
	if richBand < 1 {
		t.Errorf("200+ band = %v, want at least the 600-credit user", richBand)
	}
	today, _ := out["today"].(map[string]any)
	if today["granted"] == float64(0) {
		t.Errorf("today.granted = %v, want the grant just made", today["granted"])
	}
}

func TestAdminProvidersAggregatesModelCalls(t *testing.T) {
	env := Start(t)
	admin := env.seedUserWithRole(t, "admin@example.com", "admin")
	ctx := context.Background()
	for _, lat := range []int{100, 200, 900} {
		env.DB.LogModelCall(ctx, "tr_1", 0, "opencode", "deepseek-v4-flash", "pv_1", "0.1",
			200, lat, store.TokenCounts{In: 10, Out: 5}, 0, "", "")
	}
	env.DB.LogModelCall(ctx, "tr_2", 0, "opencode", "deepseek-v4-flash", "pv_1", "0.1",
		500, 50, store.TokenCounts{In: 10, Out: 5}, 0, "E_TIMEOUT", "")

	out := getAdmin(t, env, admin, "/admin/v1/providers")
	groups, _ := out["groups"].([]any)
	if len(groups) != 1 {
		t.Fatalf("groups = %d, want 1", len(groups))
	}
	g, _ := groups[0].(map[string]any)
	if g["calls"] != float64(4) {
		t.Errorf("calls = %v, want 4", g["calls"])
	}
	if g["failures"] != float64(1) {
		t.Errorf("failures = %v, want 1", g["failures"])
	}
	// Median of 50,100,200,900 is 150 (percentile_cont interpolates).
	if g["p50_latency_ms"] != float64(150) {
		t.Errorf("p50 = %v, want 150", g["p50_latency_ms"])
	}
	if g["tokens"] != float64(60) {
		t.Errorf("tokens = %v, want 60", g["tokens"])
	}
}

func TestAdminQuotaShowsLatestPerWindowAndFlagsStale(t *testing.T) {
	env := Start(t)
	admin := env.seedUserWithRole(t, "admin@example.com", "admin")
	ctx := context.Background()
	now := time.Now().UTC()
	old := now.Add(-24 * time.Hour)
	rows := []struct {
		window string
		pct    int
		at     time.Time
	}{
		{"rolling", 10, old}, {"rolling", 40, now},
		{"weekly", 55, now}, {"monthly", 90, now},
	}
	for _, r := range rows {
		if err := env.DB.InsertQuotaSnapshot(ctx, &store.QuotaSnapshot{
			Provider: "opencode", Model: "deepseek-v4-flash", WindowKind: r.window,
			Percent: r.pct, Status: "ok", Source: "api", RawJSON: "{}", CheckedAt: r.at,
		}); err != nil {
			t.Fatalf("seed quota: %v", err)
		}
	}

	out := getAdmin(t, env, admin, "/admin/v1/quota")
	snaps, _ := out["snapshots"].([]any)
	if len(snaps) != 3 {
		t.Fatalf("snapshots = %d, want one per window", len(snaps))
	}
	var rolling map[string]any
	for _, s := range snaps {
		row, _ := s.(map[string]any)
		if row["window_kind"] == "rolling" {
			rolling = row
		}
	}
	if rolling["percent"] != float64(40) {
		t.Errorf("rolling percent = %v, want the newest reading 40", rolling["percent"])
	}
	if out["tightest"] != "monthly" {
		t.Errorf("tightest = %v, want monthly (90%%)", out["tightest"])
	}
}

func TestAdminPromptsExposeMetadataNotText(t *testing.T) {
	env := Start(t)
	admin := env.seedUserWithRole(t, "admin@example.com", "admin")

	out := getAdmin(t, env, admin, "/admin/v1/prompts")
	blocks, _ := out["blocks"].([]any)
	if len(blocks) != 8 {
		t.Fatalf("blocks = %d, want the 8 editable sections", len(blocks))
	}
	for _, b := range blocks {
		row, _ := b.(map[string]any)
		if _, ok := row["chars"]; !ok {
			t.Errorf("block %v has no char count", row["key"])
		}
		// 06 §5: the text itself must never reach a client.
		if _, leaked := row["body"]; leaked {
			t.Error("prompt block body was returned to the client")
		}
	}
	assemblies, _ := out["assemblies"].(map[string]any)
	if len(assemblies) != 3 {
		t.Errorf("assemblies = %d, want one per rigor", len(assemblies))
	}
}

func TestAdminGrantCreditsWritesLedgerAndAudit(t *testing.T) {
	env := Start(t)
	admin := env.seedUserWithRole(t, "admin@example.com", "admin")
	target := env.seedUserWithKey(t, 10)
	ctx := context.Background()

	status, body := sendAs(t, env, admin, http.MethodPost, "/admin/v1/credits/grant",
		map[string]any{"user_id": target.User.PublicID, "delta": 40, "reason": "内测赠送"})
	if status != http.StatusOK {
		t.Fatalf("grant = %d", status)
	}
	if body["credit_balance"] != float64(50) {
		t.Errorf("balance = %v, want 50", body["credit_balance"])
	}
	var ledger int
	if err := env.DB.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM credit_ledger WHERE user_id = ? AND type = 'grant' AND delta = 40`,
		target.User.ID).Scan(&ledger); err != nil {
		t.Fatalf("count ledger: %v", err)
	}
	if ledger != 1 {
		t.Errorf("grant ledger rows = %d, want 1", ledger)
	}
	var audited int
	if err := env.DB.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM audit_logs WHERE action = 'credit_grant' AND target = ?`,
		target.User.PublicID).Scan(&audited); err != nil {
		t.Fatalf("count audit: %v", err)
	}
	if audited != 1 {
		t.Errorf("grant audit rows = %d, want 1", audited)
	}

	// Bad input is rejected before touching the balance.
	if status, _ := sendAs(t, env, admin, http.MethodPost, "/admin/v1/credits/grant",
		map[string]any{"user_id": target.User.PublicID, "delta": 0}); status != http.StatusBadRequest {
		t.Errorf("delta=0 = %d, want 400", status)
	}
}

func TestAdminRoleChangeIsAuditedAndSelfDemotionBlocked(t *testing.T) {
	env := Start(t)
	admin := env.seedUserWithRole(t, "admin@example.com", "admin")
	target := env.seedUserWithRole(t, "target@example.com", "user")
	ctx := context.Background()

	status, body := sendAs(t, env, admin, http.MethodPatch,
		"/admin/v1/users/"+target.User.PublicID+"/role", map[string]any{"role": "admin"})
	if status != http.StatusOK || body["role"] != "admin" {
		t.Fatalf("promote = %d: %v", status, body)
	}
	u, err := env.DB.UserByPublicID(ctx, target.User.PublicID)
	if err != nil || u.Role != "admin" {
		t.Fatalf("role in db = %v (%v)", u, err)
	}
	var audited int
	if err := env.DB.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM audit_logs WHERE action = 'role_change' AND target = ?`,
		target.User.PublicID).Scan(&audited); err != nil {
		t.Fatalf("count audit: %v", err)
	}
	if audited != 1 {
		t.Errorf("role_change audit rows = %d, want 1", audited)
	}

	// An admin cannot demote themselves; otherwise the last admin can lock the
	// console out for good.
	if status, _ := sendAs(t, env, admin, http.MethodPatch,
		"/admin/v1/users/"+admin.User.PublicID+"/role", map[string]any{"role": "user"}); status != http.StatusConflict {
		t.Errorf("self demotion = %d, want 409", status)
	}
	if status, _ := sendAs(t, env, admin, http.MethodPatch,
		"/admin/v1/users/"+target.User.PublicID+"/role", map[string]any{"role": "root"}); status != http.StatusBadRequest {
		t.Errorf("unknown role = %d, want 400", status)
	}
}

