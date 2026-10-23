// Manual edit tests (D8).
//
// A saved edit must be visible on every read path, not just the PATCH response.
// The model never runs here: the test env has no rewriter configured, so the
// explanation is stored as the user wrote it.
package contracttest

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
)

func TestManualEditVisibleOnEveryReadPath(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	seed := env.seedUserWithKey(t, 100)
	it := seedItemFor(t, env, seed.User)

	const newExplanation = "这是人工修改后的查证说明。"
	patch := map[string]any{
		"adoption_status": "rewrite",
		"rewritten_claim": "改写后的事实点。",
		"explanation":     newExplanation,
		"evidence_links":  []string{"https://example.gov.cn/edited"},
	}
	var patched map[string]any
	if code := env.doJSON(t, seed, http.MethodPatch, "/api/v1/items/"+it.PublicID, "", patch, &patched); code != http.StatusOK {
		t.Fatalf("PATCH status = %d (%v)", code, patched)
	}

	// 1. The PATCH response itself.
	checkEdit := func(where string, v map[string]any) {
		t.Helper()
		if v["explanation"] != newExplanation {
			t.Errorf("%s: explanation = %v, want the edited text", where, v["explanation"])
		}
		if v["rewritten_claim"] != "改写后的事实点。" {
			t.Errorf("%s: rewritten_claim = %v", where, v["rewritten_claim"])
		}
		links, _ := v["evidence_links"].([]any)
		if len(links) != 1 {
			t.Fatalf("%s: evidence_links = %v, want the one edited link", where, v["evidence_links"])
		}
		first, _ := links[0].(map[string]any)
		if first["url"] != "https://example.gov.cn/edited" {
			t.Errorf("%s: link = %v", where, first["url"])
		}
	}
	checkEdit("PATCH response", patched)

	// 2. GET /items/{id}.
	var got map[string]any
	if code := env.getJSON(t, seed, "/api/v1/items/"+it.PublicID, &got); code != http.StatusOK {
		t.Fatalf("GET item status = %d", code)
	}
	checkEdit("GET /items/{id}", got)

	// 3. GET /tasks/{id}/items (list).
	var list struct {
		Items []map[string]any `json:"items"`
	}
	if code := env.getJSON(t, seed, "/api/v1/tasks/"+mustTaskPublic(t, env, it.TaskID)+"/items", &list); code != http.StatusOK {
		t.Fatalf("GET task items status = %d", code)
	}
	if len(list.Items) != 1 {
		t.Fatalf("task items = %d, want 1", len(list.Items))
	}
	checkEdit("GET /tasks/{id}/items", list.Items[0])
}

// A rewrite without rewritten_claim is rejected before anything is stored.
func TestManualEditValidation(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	seed := env.seedUserWithKey(t, 100)
	it := seedItemFor(t, env, seed.User)

	var body map[string]any
	code := env.doJSON(t, seed, http.MethodPatch, "/api/v1/items/"+it.PublicID, "",
		map[string]any{"adoption_status": "rewrite"}, &body)
	if code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 for rewrite without rewritten_claim", code)
	}

	code = env.doJSON(t, seed, http.MethodPatch, "/api/v1/items/"+it.PublicID, "",
		map[string]any{"adoption_status": "not-a-state"}, &body)
	if code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 for an invalid adoption_status", code)
	}
}

// The stored override keeps the model's original output intact for audit.
func TestManualEditPreservesModelResult(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	seed := env.seedUserWithKey(t, 100)
	it := seedItemFor(t, env, seed.User)
	before := it.IllusionJSON

	var body map[string]any
	if code := env.doJSON(t, seed, http.MethodPatch, "/api/v1/items/"+it.PublicID, "",
		map[string]any{"explanation": "人工改写"}, &body); code != http.StatusOK {
		t.Fatalf("PATCH status = %d", code)
	}

	fresh, err := env.DB.ItemByID(context.Background(), it.ID)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if fresh.IllusionJSON != before {
		t.Error("manual edit overwrote illusion_json; the model output must stay for audit")
	}
	if fresh.ManualOverrideJSON == "" {
		t.Error("manual_override_json was not stored")
	}
	if fresh.Status != enum.ItemReady {
		t.Errorf("status = %q, want the item to stay ready", fresh.Status)
	}
}

func mustTaskPublic(t *testing.T, env *Env, taskID int64) string {
	t.Helper()
	task, err := env.DB.TaskByID(context.Background(), taskID)
	if err != nil {
		t.Fatalf("load task: %v", err)
	}
	return task.PublicID
}

var _ = json.Marshal
