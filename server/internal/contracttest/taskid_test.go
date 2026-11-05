// Task id resolution (Q13 / A7).
//
// Two ids refer to the same task: the internal `public_id` (`t_…`, returned by
// POST /tasks) and the external `external_task_id` (the work platform's
// `208272`, which the item DTO exposes as `task_id`). Both must work on every
// `/tasks/{id}/…` route, and neither may reach another user's task.
package contracttest

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// getTask issues GET /tasks/{id} and returns the status plus the decoded body.
func getTask(t *testing.T, env *Env, key, id string) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, env.BaseURL+"/api/v1/tasks/"+id, nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("X-Api-Key", key)
	resp, err := env.Client.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(body, &out)
	return resp.StatusCode, out
}

func TestTaskResolvesByBothInternalAndExternalID(t *testing.T) {
	env := Start(t)
	seed := seedVersionTask(t, env)
	task := seed.PrimaryTask
	principal := env.seedUserWithKey(t, 100)
	// Point the seeded task at the principal that owns the key, so ownership
	// passes and the test measures id resolution only.
	if _, err := env.DB.ExecContext(context.Background(),
		`UPDATE tasks SET user_id = ? WHERE id = ?`, principal.User.ID, task.ID); err != nil {
		t.Fatalf("reassign task: %v", err)
	}

	internal, detailA := getTask(t, env, principal.Key, task.PublicID)
	if internal != http.StatusOK {
		t.Fatalf("GET /tasks/<public_id> = %d", internal)
	}
	external, detailB := getTask(t, env, principal.Key, task.ExternalTaskID)
	if external != http.StatusOK {
		t.Fatalf("GET /tasks/<external_task_id> = %d (A7: both id forms must resolve)", external)
	}
	if detailA["task_id"] != detailB["task_id"] {
		t.Errorf("two id forms resolved to different tasks: %v vs %v", detailA["task_id"], detailB["task_id"])
	}
}

func TestTaskLookupByExternalIDDoesNotCrossUsers(t *testing.T) {
	env := Start(t)
	seed := seedVersionTask(t, env)
	owner := env.seedUserWithKey(t, 100)
	stranger := env.seedUserWithKey(t, 100)
	if _, err := env.DB.ExecContext(context.Background(),
		`UPDATE tasks SET user_id = ? WHERE id = ?`, owner.User.ID, seed.PrimaryTask.ID); err != nil {
		t.Fatalf("reassign task: %v", err)
	}

	// `208272` belongs to the owner; another user must not reach it by guessing
	// the external id.
	status, _ := getTask(t, env, stranger.Key, seed.PrimaryTask.ExternalTaskID)
	if status != http.StatusNotFound {
		t.Errorf("cross-user external id lookup = %d, want 404", status)
	}
}

func TestTaskLookupFindsXlsxTasksByExternalIDToo(t *testing.T) {
	env := Start(t)
	seed := seedVersionTask(t, env)
	principal := env.seedUserWithKey(t, 100)
	// The same external id can exist once per source, so resolution has to try
	// both before giving up.
	ctx := context.Background()
	if _, err := env.DB.ExecContext(ctx, `UPDATE tasks SET user_id = ? WHERE id = ?`,
		principal.User.ID, seed.PrimaryTask.ID); err != nil {
		t.Fatalf("reassign page task: %v", err)
	}
	xlsx := &store.Task{
		PublicID: "t_version_xlsx", UserID: principal.User.ID, Source: enum.SourceXlsx,
		ExternalTaskID: "Q-1", Status: enum.TaskRunning, Rigor: enum.RigorFull,
	}
	if err := env.DB.CreateTask(ctx, xlsx); err != nil {
		t.Fatalf("seed xlsx task: %v", err)
	}
	if status, _ := getTask(t, env, principal.Key, "Q-1"); status != http.StatusOK {
		t.Errorf("GET /tasks/Q-1 = %d, want 200", status)
	}
}
