// Admin console tests (ADR-039, D3).
//
// The admin side reuses the ordinary JWT and only checks `role = admin`, so the
// security property to pin is: a valid ordinary token gets 403, not data. The
// second property is that admin responses carry the internals the user DTO
// strips — that is the whole reason the console exists.
package contracttest

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// seedUserWithRole creates a user with an API key and the given role.
func (e *Env) seedUserWithRole(t *testing.T, email, role string) *acceptanceSeed {
	t.Helper()
	seed := e.seedUserWithKey(t, 100)
	if _, err := e.DB.ExecContext(context.Background(),
		`UPDATE users SET email = ?, role = ? WHERE id = ?`, email, role, seed.User.ID); err != nil {
		t.Fatalf("set role: %v", err)
	}
	seed.User.Email = email
	seed.User.Role = role
	return seed
}

func TestAdminRequiresAdminRole(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	admin := env.seedUserWithRole(t, "admin@example.com", "admin")
	user := env.seedUserWithRole(t, "user@example.com", "user")
	it := seedItemFor(t, env, user.User)

	paths := []string{
		"/admin/v1/stats",
		"/admin/v1/items/" + it.PublicID,
		"/admin/v1/users/" + user.User.PublicID,
	}
	for _, p := range paths {
		var body map[string]any
		if code := env.getJSON(t, user, p, &body); code != http.StatusForbidden {
			t.Errorf("ordinary user GET %s = %d, want 403 (%v)", p, code, body)
		} else if body["code"] != "E_FORBIDDEN" {
			t.Errorf("ordinary user GET %s: code = %v, want E_FORBIDDEN", p, body["code"])
		}
		if code := env.getJSON(t, admin, p, &body); code != http.StatusOK {
			t.Errorf("admin GET %s = %d, want 200 (%v)", p, code, body)
		}
	}
}

func TestAdminSeesInternalsUserDoesNot(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	admin := env.seedUserWithRole(t, "admin@example.com", "admin")
	user := env.seedUserWithRole(t, "user@example.com", "user")
	it := seedItemFor(t, env, user.User)

	var adminView map[string]any
	if code := env.getJSON(t, admin, "/admin/v1/items/"+it.PublicID, &adminView); code != http.StatusOK {
		t.Fatalf("admin status = %d", code)
	}
	for _, k := range []string{"argument", "provider", "prompt_version", "detail"} {
		if _, ok := adminView[k]; !ok {
			t.Errorf("admin response missing %q", k)
		}
	}
	if adminView["provider"] != "stub" {
		t.Errorf("provider = %v, want stub", adminView["provider"])
	}

	// The owner, on the user endpoint, must not see them.
	var userView map[string]any
	if code := env.getJSON(t, user, "/api/v1/items/"+it.PublicID, &userView); code != http.StatusOK {
		t.Fatalf("user status = %d", code)
	}
	for _, k := range []string{"argument", "provider", "prompt_version", "detail"} {
		if _, ok := userView[k]; ok {
			t.Errorf("user response leaked %q", k)
		}
	}
}

func TestAdminCannotBeReachedWithoutAuth(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	env.seedUserWithRole(t, "admin@example.com", "admin")

	req, _ := http.NewRequest(http.MethodGet, env.BaseURL+"/admin/v1/stats", nil)
	resp, err := env.Client.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401 for an unauthenticated admin call", resp.StatusCode)
	}
}

func TestAdminStatsCountsWhatTheConsoleShows(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	admin := env.seedUserWithRole(t, "admin@example.com", "admin")
	user := env.seedUserWithRole(t, "user@example.com", "user")
	seedItemFor(t, env, user.User)

	var stats struct {
		Counts map[string]int `json:"counts"`
	}
	if code := env.getJSON(t, admin, "/admin/v1/stats", &stats); code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	if stats.Counts["users"] != 2 {
		t.Errorf("users = %d, want 2", stats.Counts["users"])
	}
	if stats.Counts["items"] != 1 {
		t.Errorf("items = %d, want 1", stats.Counts["items"])
	}
	if stats.Counts["ready"] != 1 {
		t.Errorf("ready = %d, want 1", stats.Counts["ready"])
	}
}

// seedItemFor creates one ready item under the given user.
func seedItemFor(t *testing.T, env *Env, u *store.User) *store.Item {
	t.Helper()
	ctx := context.Background()
	task := &store.Task{
		PublicID: "t_admin_1", UserID: u.ID, Source: enum.SourcePage,
		ExternalTaskID: "208272", Status: enum.TaskRunning, Rigor: enum.RigorFull,
		PromptVersion: "pv_contract", TotalItems: 1,
	}
	if err := env.DB.CreateTask(ctx, task); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	it := &store.Item{
		PublicID: "it_admin_N0001", UserID: u.ID, TaskID: task.ID, FactID: "N0001",
		Attempt: 1, RowSeq: 1, ClaimText: "公司于 1999 年成立于深圳。", Workflow: "pending",
		Status: enum.ItemReady, AdoptionStatus: enum.Adopt, PromptVersion: "pv_contract",
		Rigor: enum.RigorFull, Provider: "stub", Version: 1,
	}
	if err := env.DB.CreateItem(ctx, it); err != nil {
		t.Fatalf("seed item: %v", err)
	}
	return it
}

var _ = json.Marshal
