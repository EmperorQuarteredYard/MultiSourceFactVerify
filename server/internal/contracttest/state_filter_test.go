// `state=` is the user-facing filter (05 §1.6): one state spans several internal
// statuses, so it has to be translated server-side. Before this, the endpoint only
// accepted the single internal `status=`, so the user site sent `state=` and got
// every item back — the filter silently did nothing (gap 36 / A3).
package contracttest

import (
	"context"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/idgen"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// seedStateTask creates one task with one item per internal status.
func seedStateTask(t *testing.T, env *Env, userID int64, userPublicID string) *store.Task {
	t.Helper()
	ctx := context.Background()
	external := fmt.Sprintf("208272_%d", time.Now().UnixNano())
	task := &store.Task{
		PublicID: idgen.TaskID(), UserID: userID, Source: enum.SourcePage,
		ExternalTaskID: external, Status: enum.TaskRunning,
		Rigor: enum.RigorFull, PromptVersion: "pv_test",
	}
	if err := env.DB.CreateTask(ctx, task); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	statuses := []string{
		enum.ItemQueued, enum.ItemVerifying, enum.ItemRetryWait,
		enum.ItemBlocked, enum.ItemFailed, enum.ItemEditing,
		enum.ItemReady, enum.ItemConfirmed, enum.ItemSubmitted,
		enum.ItemArchived,
	}
	for i, st := range statuses {
		it := &store.Item{
			PublicID: idgen.ItemID(userPublicID, external, fmt.Sprintf("N%04d", i), 0), UserID: userID, TaskID: task.ID,
			FactID: fmt.Sprintf("N%04d", i), Attempt: 0, RowSeq: i + 1,
			ClaimText: "公司于 1999 年成立于深圳", Workflow: "pending", Status: st,
			PromptVersion: "pv_test", Rigor: enum.RigorFull, Version: 1,
		}
		if err := env.DB.CreateItem(ctx, it); err != nil {
			t.Fatalf("seed item %s: %v", st, err)
		}
	}
	return task
}

// TestItemListFiltersByUserState covers all four states plus the invalid value.
// `editing` sits in 「待处理」 (Q8): it is waiting on a human, not running.
func TestItemListFiltersByUserState(t *testing.T) {
	env := Start(t)
	seed := env.seedUserWithKey(t, 100)
	task := seedStateTask(t, env, seed.User.ID, seed.User.PublicID)

	want := map[string]int{
		enum.UserItemProcessing: 3, // queued / verifying / retry_wait
		enum.UserItemPending:    3, // blocked / failed / editing
		enum.UserItemDone:       3, // ready / confirmed / submitted
		enum.UserItemArchived:   1,
	}
	for state, n := range want {
		var body struct {
			Items []map[string]any `json:"items"`
		}
		code := env.doJSON(t, seed, "GET", "/api/v1/tasks/"+task.PublicID+"/items?limit=50&state="+state, "", nil, &body)
		if code != 200 {
			t.Fatalf("state=%s: status %d", state, code)
		}
		if len(body.Items) != n {
			t.Errorf("state=%s returned %d items, want %d", state, len(body.Items), n)
		}
	}

	// No filter: everything.
	var all struct {
		Items []map[string]any `json:"items"`
	}
	if code := env.doJSON(t, seed, "GET", "/api/v1/tasks/"+task.PublicID+"/items?limit=50", "", nil, &all); code != 200 {
		t.Fatalf("unfiltered status %d", code)
	}
	if len(all.Items) != 10 {
		t.Errorf("unfiltered returned %d items, want 10", len(all.Items))
	}
}

// TestItemListRejectsUnknownState: an unknown value must be a 400, not a silent
// pass-through — silently returning everything is exactly the bug being fixed.
func TestItemListRejectsUnknownState(t *testing.T) {
	env := Start(t)
	seed := env.seedUserWithKey(t, 100)
	task := seedStateTask(t, env, seed.User.ID, seed.User.PublicID)
	var body map[string]any
	code := env.doJSON(t, seed, "GET", "/api/v1/tasks/"+task.PublicID+"/items?state=running", "", nil, &body)
	if code != 400 {
		t.Fatalf("status = %d, want 400", code)
	}
	if code, _ := body["code"].(string); code != "E_VALIDATION" {
		t.Errorf("code = %q, want E_VALIDATION", code)
	}
}

// TestItemListFiltersAcrossPages: the filter is applied in SQL, so a cursor page
// only ever contains matching rows. Filtering in the client could not promise
// that: page 1 might return 200 rows of which none match.
func TestItemListFiltersAcrossPages(t *testing.T) {
	env := Start(t)
	seed := env.seedUserWithKey(t, 100)
	task := seedStateTask(t, env, seed.User.ID, seed.User.PublicID)

	// Done has 3 items (rows 7, 8, 9). Page them two at a time.
	seen := []string{}
	path := "/api/v1/tasks/" + task.PublicID + "/items?limit=2&state=" + enum.UserItemDone
	for i := 0; i < 5; i++ {
		var body struct {
			Items      []map[string]any `json:"items"`
			NextCursor *string          `json:"next_cursor"`
		}
		if code := env.doJSON(t, seed, "GET", path, "", nil, &body); code != 200 {
			t.Fatalf("page %d: status %d", i, code)
		}
		for _, it := range body.Items {
			st, _ := it["status"].(string)
			if enum.UserStateOf(st) != enum.UserItemDone {
				t.Fatalf("page %d contains %q, which is not a done item", i, st)
			}
			seen = append(seen, st)
		}
		if body.NextCursor == nil {
			break
		}
		path = "/api/v1/tasks/" + task.PublicID + "/items?limit=2&state=" + enum.UserItemDone +
			"&cursor=" + url.QueryEscape(*body.NextCursor)
	}
	if len(seen) != 3 {
		t.Fatalf("paged over %d done items, want 3 (%v)", len(seen), seen)
	}
}

// TestUserStateMappingIsComplete locks the mapping down: a new internal status
// added to 02 §5.1 without a home here would silently fall into 「待处理」.
func TestUserStateMappingIsComplete(t *testing.T) {
	all := []string{
		enum.ItemQueued, enum.ItemVerifying, enum.ItemRetryWait, enum.ItemBlocked, enum.ItemFailed,
		enum.ItemReady, enum.ItemEditing, enum.ItemConfirmed, enum.ItemSubmitted, enum.ItemArchived,
	}
	covered := map[string]bool{}
	for _, st := range all {
		state := enum.UserStateOf(st)
		if !enum.IsUserItemState(state) {
			t.Errorf("%s maps to unknown user state %q", st, state)
		}
		covered[st] = true
	}
	for _, state := range enum.UserItemStates() {
		for _, st := range enum.InternalStatusesOf(state) {
			if !covered[st] {
				t.Errorf("state %q lists %q, which is not a known internal status", state, st)
			}
			// Each status must live in exactly one user state.
			if enum.UserStateOf(st) != state {
				t.Errorf("status %q is listed under %q but maps to %q", st, state, enum.UserStateOf(st))
			}
		}
	}
}
