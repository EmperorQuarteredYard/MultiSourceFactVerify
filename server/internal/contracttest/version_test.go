// Version semantics (02 §2.3, Q18 / A11).
//
// `attempt = 0` is the current version; past versions keep 1, 2, 3…; a user
// delete marks `deleted_at` and promotes the newest surviving version back to
// attempt = 0. These tests pin the three rules the REST fixtures cannot reach:
// the read paths must filter, the delete must roll back to history, and the
// four charge/count paths must stop counting old versions.
package contracttest

import (
	"context"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// seedVersionTask builds the smallest fixture the version rules need: one
// cobuilder user, one page task, one current item.
func seedVersionTask(t *testing.T, env *Env) *Seed {
	t.Helper()
	env.Reset(t)
	ctx := context.Background()
	u := &store.User{
		PublicID: "u_version", Email: "version@example.com", PasswordHash: "x",
		Authority: enum.AuthorityCobuilder, Status: enum.UserActive,
		CreditBalance: 100, RegisteredVia: enum.ViaPublic,
	}
	if err := env.DB.CreateUser(ctx, u); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	task := &store.Task{
		PublicID: "t_version", UserID: u.ID, Source: enum.SourcePage, ExternalTaskID: "208272",
		Status: enum.TaskRunning, Rigor: enum.RigorFull, PromptVersion: "pv_test",
	}
	if err := env.DB.CreateTask(ctx, task); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	seed := &Seed{Users: []*store.User{u}, Tasks: map[string]*store.Task{"208272": task},
		Items: map[string]*store.Item{}, PrimaryTask: task}
	it := env.createItem(t, seed, task, itemSpec{
		FactID: "N0021", Attempt: 0, RowSeq: 1, Status: enum.ItemReady, Evidence: true,
	})
	seed.Items["N0021"] = it
	seed.PrimaryItem = it
	return seed
}

func TestItemRecheckMovesOldVersionToHistory(t *testing.T) {
	env := Start(t)
	seed := seedVersionTask(t, env)
	it := seed.Items["N0021"]

	newID, err := env.Server.Service.RecheckItem(context.Background(), it.UserID, 0, it.PublicID)
	if err != nil {
		t.Fatalf("recheck: %v", err)
	}
	if newID.Attempt != 0 {
		t.Errorf("new version attempt = %d, want 0", newID.Attempt)
	}

	old, err := env.DB.ItemByID(context.Background(), it.ID)
	if err != nil {
		t.Fatalf("reload old: %v", err)
	}
	if old.Attempt == 0 {
		t.Fatal("old version is still attempt = 0; both versions are current")
	}
	if old.Attempt != 1 {
		t.Errorf("old version attempt = %d, want 1 (max + 1)", old.Attempt)
	}

	// The list and the counts must see exactly one item for this fact.
	items, err := env.DB.ListItems(context.Background(), it.UserID, it.TaskID, nil, nil, 0, 0, 50)
	if err != nil {
		t.Fatalf("list items: %v", err)
	}
	if len(items) != 1 || items[0].PublicID != newID.PublicID {
		t.Fatalf("list returned %d items, want only the new version", len(items))
	}
	counts, err := env.DB.CountItems(context.Background(), it.TaskID)
	if err != nil {
		t.Fatalf("count items: %v", err)
	}
	if counts.Total != 1 {
		t.Errorf("counts.Total = %d, want 1", counts.Total)
	}

	// The comparison view sees the history version.
	history, err := env.DB.ListHistoryItems(context.Background(), it.UserID, it.TaskID, "N0021", 50)
	if err != nil {
		t.Fatalf("list history: %v", err)
	}
	if len(history) != 1 || history[0].ID != it.ID {
		t.Fatalf("history = %d rows, want the demoted version", len(history))
	}

	// Export must not repeat the row_seq of a superseded version.
	rows, err := env.DB.ExportRows(context.Background(), it.UserID, it.TaskID, 0, 100)
	if err != nil {
		t.Fatalf("export rows: %v", err)
	}
	if len(rows) != 1 {
		t.Errorf("export rows = %d, want 1", len(rows))
	}
}

func TestDeleteCurrentItemRestoresNewestHistory(t *testing.T) {
	env := Start(t)
	seed := seedVersionTask(t, env)
	original := seed.Items["N0021"]

	// Two re-checks leave two history versions behind the current one.
	second, err := env.Server.Service.RecheckItem(context.Background(), original.UserID, 0, original.PublicID)
	if err != nil {
		t.Fatalf("first recheck: %v", err)
	}
	third, err := env.Server.Service.RecheckItem(context.Background(), original.UserID, 0, second.PublicID)
	if err != nil {
		t.Fatalf("second recheck: %v", err)
	}

	restored, err := env.Server.Service.DeleteItem(context.Background(), original.UserID, third.PublicID)
	if err != nil {
		t.Fatalf("delete current: %v", err)
	}
	if restored == nil {
		t.Fatal("delete returned no restored item; history existed")
	}
	if restored.Attempt != 0 {
		t.Errorf("restored attempt = %d, want 0", restored.Attempt)
	}
	// The newest surviving version is the one the first re-check demoted.
	demoted, err := env.DB.ItemByID(context.Background(), second.ID)
	if err != nil {
		t.Fatalf("reload demoted version: %v", err)
	}
	if restored.ClaimText != demoted.ClaimText || restored.RowSeq != demoted.RowSeq {
		t.Errorf("restored copy does not match the newest history version")
	}

	// The deleted row is gone from every read path but stays in history for
	// audit, marked deleted.
	deleted, err := env.DB.ItemByID(context.Background(), third.ID)
	if err != nil {
		t.Fatalf("reload deleted: %v", err)
	}
	if deleted.DeletedAt == nil {
		t.Error("deleted row has no deleted_at")
	}
	// The row was renamed to its history form so the plain id stays free; the
	// deleted row is reachable only by primary key.
	if _, err := env.DB.ItemByPublicID(context.Background(), deleted.PublicID); err != store.ErrNotFound {
		t.Errorf("deleted item still resolves by its public id: %v", err)
	}

	items, err := env.DB.ListItems(context.Background(), original.UserID, original.TaskID, nil, nil, 0, 0, 50)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("list = %d items, want exactly the restored one", len(items))
	}
	if items[0].ID != restored.ID {
		t.Errorf("list shows %d, want restored %d", items[0].ID, restored.ID)
	}
}

func TestDeleteHistoryItemLeavesCurrentUntouched(t *testing.T) {
	env := Start(t)
	seed := seedVersionTask(t, env)
	original := seed.Items["N0021"]

	current, err := env.Server.Service.RecheckItem(context.Background(), original.UserID, 0, original.PublicID)
	if err != nil {
		t.Fatalf("recheck: %v", err)
	}
	// Deleting through the demoted row's *new* id, which is what a client that
	// reloaded the comparison view would hold.
	demoted, err := env.DB.ItemByID(context.Background(), original.ID)
	if err != nil {
		t.Fatalf("reload demoted: %v", err)
	}
	if _, err := env.Server.Service.DeleteItem(context.Background(), original.UserID, demoted.PublicID); err != nil {
		t.Fatalf("delete history: %v", err)
	}

	stillCurrent, err := env.DB.ItemByID(context.Background(), current.ID)
	if err != nil {
		t.Fatalf("reload current: %v", err)
	}
	if stillCurrent.Attempt != 0 || stillCurrent.DeletedAt != nil {
		t.Errorf("current row changed by a history delete: attempt=%d deleted=%v",
			stillCurrent.Attempt, stillCurrent.DeletedAt != nil)
	}
	history, err := env.DB.ListHistoryItems(context.Background(), original.UserID, original.TaskID, "N0021", 50)
	if err != nil {
		t.Fatalf("list history: %v", err)
	}
	if len(history) != 0 {
		t.Errorf("history = %d rows, want 0 after deleting the only past version", len(history))
	}
}

func TestOnlyCurrentVersionCountsTowardProgressAndRetryQuota(t *testing.T) {
	env := Start(t)
	seed := seedVersionTask(t, env)
	original := seed.Items["N0021"]

	if _, err := env.Server.Service.RecheckItem(context.Background(), original.UserID, 0, original.PublicID); err != nil {
		t.Fatalf("recheck: %v", err)
	}
	recent, err := env.DB.CountRecentItems(context.Background(), original.UserID, original.CreatedAt.Add(-1e9))
	if err != nil {
		t.Fatalf("count recent: %v", err)
	}
	if recent != 1 {
		t.Errorf("CountRecentItems = %d, want 1 (the history version must not inflate the retry quota)", recent)
	}
}

func TestItemStatusValuesAreKnown(t *testing.T) {
	// A guard so a rename in enum breaks here rather than in a silent count.
	for _, s := range []string{enum.ItemQueued, enum.ItemReady, enum.ItemArchived, enum.ItemSubmitted} {
		if s == "" {
			t.Fatal("empty item status constant")
		}
	}
}
