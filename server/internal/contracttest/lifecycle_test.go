// Task lifecycle and review state (Q14 / A8, Q15 / A9).
//
// Two rules that the REST fixtures cannot reach because they are driven by the
// orchestrator and the WebSocket gateway:
//
//   - a page-mode task never completes: the user can keep submitting facts into
//     the same task id (02 §1.6);
//   - `item.review` with `confirm` is what produces the `submitted` state that
//     the progress formula counts (02 §2.2).
package contracttest

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/budget"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/model"
	"github.com/coder/websocket"
)

func TestPageTaskNeverCompletes(t *testing.T) {
	env := Start(t)
	it := seedOneItem(t, env, 100)
	orch := newOrch(env, model.NewStubClient(""), budget.DefaultLimits())
	if err := orch.ProcessItem(context.Background(), it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}

	// Accept the result; that is the last thing a page-mode flow does.
	if err := env.DB.UpdateItemState(context.Background(), it.ID, enum.ItemSubmitted, "", ""); err != nil {
		t.Fatalf("mark submitted: %v", err)
	}
	orch.PublishTaskState(context.Background(), it.TaskID)

	task, err := env.DB.TaskByID(context.Background(), it.TaskID)
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if task.Status == enum.TaskCompleted {
		t.Fatal("page-mode task was marked completed; it must stay running (02 §1.6)")
	}
}

func TestXlsxTaskCompletesWhenEveryItemIsTerminal(t *testing.T) {
	env := Start(t)
	it := seedOneItem(t, env, 100)
	ctx := context.Background()
	// Turn the seeded page task into an xlsx batch: that is the only source
	// with a fixed row set and therefore an end.
	if _, err := env.DB.ExecContext(ctx, `UPDATE tasks SET source = ? WHERE id = ?`,
		enum.SourceXlsx, it.TaskID); err != nil {
		t.Fatalf("switch source: %v", err)
	}
	orch := newOrch(env, model.NewStubClient(""), budget.DefaultLimits())
	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}
	if err := env.DB.UpdateItemState(ctx, it.ID, enum.ItemSubmitted, "", ""); err != nil {
		t.Fatalf("mark submitted: %v", err)
	}
	orch.PublishTaskState(ctx, it.TaskID)

	task, err := env.DB.TaskByID(ctx, it.TaskID)
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if task.Status != enum.TaskCompleted {
		t.Errorf("xlsx task status = %q, want completed", task.Status)
	}
}

func TestReviewConfirmProducesSubmitted(t *testing.T) {
	env := Start(t)
	seed := seedVersionTask(t, env)
	principal := env.seedUserWithKey(t, 100)
	ctx := context.Background()
	it := seed.Items["N0021"]
	if _, err := env.DB.ExecContext(ctx, `UPDATE items SET user_id = ? WHERE id = ?`,
		principal.User.ID, it.ID); err != nil {
		t.Fatalf("reassign item: %v", err)
	}
	if _, err := env.DB.ExecContext(ctx, `UPDATE tasks SET user_id = ? WHERE id = ?`,
		principal.User.ID, it.TaskID); err != nil {
		t.Fatalf("reassign task: %v", err)
	}

	env.sendReview(t, principal, it.PublicID, "confirm", "")

	fresh, err := env.DB.ItemByID(ctx, it.ID)
	if err != nil {
		t.Fatalf("reload item: %v", err)
	}
	if fresh.Status != enum.ItemSubmitted {
		t.Errorf("status after confirm = %q, want submitted (Q15: nothing else writes it)", fresh.Status)
	}
}

func TestReviewConfirmWithFailedPlatformWriteStaysConfirmed(t *testing.T) {
	env := Start(t)
	seed := seedVersionTask(t, env)
	principal := env.seedUserWithKey(t, 100)
	ctx := context.Background()
	it := seed.Items["N0021"]
	if _, err := env.DB.ExecContext(ctx, `UPDATE items SET user_id = ? WHERE id = ?`,
		principal.User.ID, it.ID); err != nil {
		t.Fatalf("reassign item: %v", err)
	}
	if _, err := env.DB.ExecContext(ctx, `UPDATE tasks SET user_id = ? WHERE id = ?`,
		principal.User.ID, it.TaskID); err != nil {
		t.Fatalf("reassign task: %v", err)
	}

	env.sendReview(t, principal, it.PublicID, "confirm", "failed")

	fresh, err := env.DB.ItemByID(ctx, it.ID)
	if err != nil {
		t.Fatalf("reload item: %v", err)
	}
	if fresh.Status != enum.ItemConfirmed {
		t.Errorf("status = %q, want confirmed when the platform write failed", fresh.Status)
	}
}

// sendReview drives item.review through the real WebSocket gateway, which is
// the only writer of the reviewed states.
func (e *Env) sendReview(t *testing.T, principal *acceptanceSeed, itemID, action, externalAction string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, wsURL(e.BaseURL)+"/ws", nil)
	if err != nil {
		t.Fatalf("dial ws: %v", err)
	}
	defer conn.CloseNow()

	write := func(v any) {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal ws frame: %v", err)
		}
		if err := conn.Write(ctx, websocket.MessageText, b); err != nil {
			t.Fatalf("write ws frame: %v", err)
		}
	}
	write(map[string]any{"v": 1, "type": "hello", "payload": map[string]any{
		"app_key": principal.Key, "client_version": "lifecycle", "last_event_id": 0,
	}})
	if _, _, err := conn.Read(ctx); err != nil {
		t.Fatalf("read hello_ack: %v", err)
	}
	write(map[string]any{"v": 1, "type": "item.review", "payload": map[string]any{
		"item_id": itemID, "action": action, "external_action": externalAction,
	}})
	// The gateway answers with item.updated; reading it proves the review was
	// handled before the test checks the database.
	if _, _, err := conn.Read(ctx); err != nil {
		t.Fatalf("read item.updated: %v", err)
	}
}
