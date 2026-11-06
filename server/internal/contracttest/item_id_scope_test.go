// uk_items_public_item_id is globally unique, while the platform's task_id is
// shared across accounts — that is why item uniqueness is scoped by user
// (uk_items_user_task_fact). Without a user segment in public_item_id, two users
// working the same platform task collided on the global key and the second
// submit failed with E_INTERNAL (Q17 / gap A10).
package contracttest

import (
	"context"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/service"
)

// TestSamePlatformTaskTwoUsers is the scenario the user prefix exists for.
func TestSamePlatformTaskTwoUsers(t *testing.T) {
	env := Start(t)
	ctx := context.Background()
	first := env.seedUserWithKey(t, 100)
	second := env.seedUserWithKey(t, 100)

	// Same platform task and same fact, two different accounts.
	for _, seed := range []*acceptanceSeed{first, second} {
		out := env.Svc.SubmitClaims(ctx, seed.User.ID, enum.SourcePage, "", 0, []service.ClaimInput{
			{TaskID: "208272", FactID: "N0021", Text: "公司于 1999 年成立于深圳"},
		})
		if len(out) != 1 || out[0].Error != nil {
			t.Fatalf("submit for %s failed: %+v", seed.Email, out)
		}
		if !out[0].Created {
			t.Fatalf("submit for %s did not create a new item", seed.Email)
		}
	}

	// Both rows exist, with ids that are equal in their business parts and
	// different in the user segment.
	a, err := env.DB.ItemByUserFact(ctx, first.User.ID, mustTaskID(t, env, first.User.ID), "N0021")
	if err != nil {
		t.Fatalf("load first item: %v", err)
	}
	b, err := env.DB.ItemByUserFact(ctx, second.User.ID, mustTaskID(t, env, second.User.ID), "N0021")
	if err != nil {
		t.Fatalf("load second item: %v", err)
	}
	if a.PublicID == b.PublicID {
		t.Fatalf("both users got the same item id %q", a.PublicID)
	}
	if a.ID == b.ID {
		t.Fatal("both users resolved to the same row")
	}
}

// mustTaskID returns the internal id of the page task the user submitted into.
func mustTaskID(t *testing.T, env *Env, userID int64) int64 {
	t.Helper()
	task, err := env.DB.TaskByExternal(context.Background(), userID, enum.SourcePage, "208272")
	if err != nil {
		t.Fatalf("load task: %v", err)
	}
	return task.ID
}
