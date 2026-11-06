// tasks.total_items and the live item count are two encodings of the same fact.
// They disagreed after a recheck (a new current version appears) and after a
// delete (a history version is restored), because the counter was only bumped in
// submitOne (gap 44). A trigger now derives it from the items table, so the two
// can never drift.
package contracttest

import (
	"context"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/idgen"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// assertCountersAgree fails when the stored counter and the live aggregate differ.
func assertCountersAgree(t *testing.T, env *Env, taskID int64) int {
	t.Helper()
	ctx := context.Background()
	counts, err := env.DB.CountItems(ctx, taskID)
	if err != nil {
		t.Fatalf("CountItems: %v", err)
	}
	task, err := env.DB.TaskByID(ctx, taskID)
	if err != nil {
		t.Fatalf("TaskByID: %v", err)
	}
	if task.TotalItems != counts.Total {
		t.Fatalf("tasks.total_items = %d, live count = %d (gap 44)", task.TotalItems, counts.Total)
	}
	return counts.Total
}

func seedCountingTask(t *testing.T, env *Env, user *store.User, externalID string, facts int) *store.Task {
	t.Helper()
	ctx := context.Background()
	task := &store.Task{
		PublicID: idgen.TaskID(), UserID: user.ID, Source: enum.SourcePage,
		ExternalTaskID: externalID, Status: enum.TaskRunning,
		Rigor: enum.RigorFull, PromptVersion: "pv_test",
	}
	if err := env.DB.CreateTask(ctx, task); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	for i := 0; i < facts; i++ {
		it := &store.Item{
			PublicID: idgen.ItemID(user.PublicID, externalID, factName(i), 0), UserID: user.ID, TaskID: task.ID,
			FactID: factName(i), Attempt: 0, RowSeq: i + 1, ClaimText: "公司于 1999 年成立于深圳",
			Workflow: "pending", Status: enum.ItemReady, PromptVersion: "pv_test",
			Rigor: enum.RigorFull, Version: 1,
		}
		if err := env.DB.CreateItem(ctx, it); err != nil {
			t.Fatalf("seed item: %v", err)
		}
	}
	return task
}

func factName(i int) string {
	return "N" + string(rune('A'+i%26)) + string(rune('0'+i/26))
}

// TestTotalItemsFollowsRecheckAndDelete: the two counters stay equal across the
// version churn that used to desynchronise them.
func TestTotalItemsFollowsRecheckAndDelete(t *testing.T) {
	env := Start(t)
	ctx := context.Background()
	seed := env.seedUserWithKey(t, 100)
	task := seedCountingTask(t, env, seed.User, "208272", 2)
	if got := assertCountersAgree(t, env, task.ID); got != 2 {
		t.Fatalf("total = %d, want 2", got)
	}

	// A recheck turns the old row into history and adds a new current version:
	// the live count stays 2, and so must the stored counter.
	items, err := env.DB.ListItems(ctx, seed.User.ID, task.ID, nil, nil, 0, 0, 10)
	if err != nil || len(items) != 2 {
		t.Fatalf("list items: %v (%d)", err, len(items))
	}
	if _, err := env.Svc.RecheckItem(ctx, seed.User.ID, 0, items[0].PublicID); err != nil {
		t.Fatalf("RecheckItem: %v", err)
	}
	if got := assertCountersAgree(t, env, task.ID); got != 2 {
		t.Fatalf("total after recheck = %d, want 2", got)
	}

	// Deleting the current version of the rechecked fact restores its history
	// version: still one live row for that fact.
	current, err := env.DB.ItemByUserFact(ctx, seed.User.ID, task.ID, items[0].FactID)
	if err != nil {
		t.Fatalf("load current: %v", err)
	}
	if _, err := env.Svc.DeleteItem(ctx, seed.User.ID, current.PublicID); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	if got := assertCountersAgree(t, env, task.ID); got != 2 {
		t.Fatalf("total after delete/restore = %d, want 2", got)
	}

	// Deleting the last remaining version of a fact removes it from the task.
	last, err := env.DB.ItemByUserFact(ctx, seed.User.ID, task.ID, items[1].FactID)
	if err != nil {
		t.Fatalf("load second fact: %v", err)
	}
	if _, err := env.Svc.DeleteItem(ctx, seed.User.ID, last.PublicID); err != nil {
		t.Fatalf("DeleteItem(no history): %v", err)
	}
	if got := assertCountersAgree(t, env, task.ID); got != 1 {
		t.Fatalf("total after deleting the only version = %d, want 1", got)
	}
}
