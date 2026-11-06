// 02 §4 defines consume_records.api_key_id as the per-key consumption
// breakdown. Until the key was carried from the submitting request onto the item
// row, the charge transaction had nothing to write and the column stayed NULL on
// every row, so that dimension of the table did not exist (gap 42).
package contracttest

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/budget"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/model"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// consumeKeyOf returns the api_key_id stored for the item's charge.
func consumeKeyOf(t *testing.T, env *Env, itemID int64) sql.NullInt64 {
	t.Helper()
	var got sql.NullInt64
	if err := env.DB.QueryRowContext(context.Background(),
		`SELECT api_key_id FROM consume_records WHERE item_id = ?`, itemID).Scan(&got); err != nil {
		t.Fatalf("read consume_records: %v", err)
	}
	return got
}

// TestChargeRecordsSubmittingKey: an item submitted over WS (key auth) is
// charged against that key.
func TestChargeRecordsSubmittingKey(t *testing.T) {
	env := Start(t)
	ctx := context.Background()
	seed := env.seedUserWithKey(t, 100)
	key := seedKeyOf(t, env, seed.User.ID)
	it := env.createKeyedItem(t, seed.User.ID, key.ID)
	orch := newOrch(env, model.NewStubClient(""), budget.DefaultLimits())
	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}
	got := consumeKeyOf(t, env, it.ID)
	if !got.Valid || got.Int64 != key.ID {
		t.Fatalf("consume_records.api_key_id = %+v, want %d", got, key.ID)
	}
}

// TestChargeWithoutKeyStaysNull: a user-site submission (Bearer token) has no
// key, and the column must stay NULL rather than gaining a fake value.
func TestChargeWithoutKeyStaysNull(t *testing.T) {
	env := Start(t)
	ctx := context.Background()
	seed := env.seedUserWithKey(t, 100)
	it := env.createKeyedItem(t, seed.User.ID, 0)
	orch := newOrch(env, model.NewStubClient(""), budget.DefaultLimits())
	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}
	if got := consumeKeyOf(t, env, it.ID); got.Valid {
		t.Fatalf("consume_records.api_key_id = %v, want NULL for a key-less submission", got.Int64)
	}
}

// TestRecheckKeepsTheOriginalKey: a recheck from the user site has no key in the
// request, so it inherits the key the fact was originally submitted with; the
// new version is billed as its own attempt and must stay attributable.
func TestRecheckKeepsTheOriginalKey(t *testing.T) {
	env := Start(t)
	ctx := context.Background()
	seed := env.seedUserWithKey(t, 100)
	key := seedKeyOf(t, env, seed.User.ID)
	it := env.createKeyedItem(t, seed.User.ID, key.ID)
	orch := newOrch(env, model.NewStubClient(""), budget.DefaultLimits())
	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}
	fresh, err := env.Svc.RecheckItem(ctx, it.UserID, 0, it.PublicID)
	if err != nil {
		t.Fatalf("RecheckItem: %v", err)
	}
	if fresh.APIKeyID != key.ID {
		t.Fatalf("recheck item api_key_id = %d, want %d", fresh.APIKeyID, key.ID)
	}
	if err := orch.ProcessItem(ctx, fresh.ID); err != nil {
		t.Fatalf("ProcessItem(recheck): %v", err)
	}
	if got := consumeKeyOf(t, env, fresh.ID); !got.Valid || got.Int64 != key.ID {
		t.Fatalf("rechecked consume_records.api_key_id = %+v, want %d", got, key.ID)
	}
}

// createKeyedItem seeds a queued item owned by an existing user. The task id is
// unique per call so several items can coexist in one test database.
func (e *Env) createKeyedItem(t *testing.T, userID, apiKeyID int64) *store.Item {
	t.Helper()
	ctx := context.Background()
	task := &store.Task{
		PublicID: "t_key" + time.Now().Format("150405.000000000"), UserID: userID, Source: enum.SourcePage,
		ExternalTaskID: "208272" + time.Now().Format("150405.000000000"), Status: enum.TaskRunning,
		Rigor: enum.RigorFull, PromptVersion: "pv_test",
	}
	if err := e.DB.CreateTask(ctx, task); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	it := &store.Item{
		PublicID: "it_key" + time.Now().Format("150405.000000000"), UserID: userID, TaskID: task.ID, FactID: "N0021",
		Attempt: 0, RowSeq: 1, ClaimText: "公司于 1999 年成立于深圳", Workflow: "pending",
		Status: enum.ItemQueued, PromptVersion: "pv_test", Rigor: enum.RigorFull, Version: 1,
		APIKeyID: apiKeyID,
	}
	if err := e.DB.CreateItem(ctx, it); err != nil {
		t.Fatalf("seed item: %v", err)
	}
	return it
}

// seedKeyOf returns the single API key the seed helper created for a user.
func seedKeyOf(t *testing.T, env *Env, userID int64) *store.APIKey {
	t.Helper()
	keys, err := env.DB.ListAPIKeys(context.Background(), userID)
	if err != nil {
		t.Fatalf("list keys: %v", err)
	}
	if len(keys) != 1 {
		t.Fatalf("keys = %d, want 1", len(keys))
	}
	return &keys[0]
}
