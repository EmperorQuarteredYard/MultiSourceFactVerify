// Delayed-retry queue tests. They run against the same dedicated Redis database
// as the contract suite and skip when it is not configured.
package contracttest

import (
	"context"
	"testing"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/queue"
)

func TestDelayedRetryPromotion(t *testing.T) {
	env := Start(t)
	q := queue.New(env.Redis)
	ctx := context.Background()

	// A retry whose backoff has elapsed must be promoted exactly once.
	if err := q.PushDelayed(ctx, 101, -time.Second); err != nil {
		t.Fatalf("PushDelayed: %v", err)
	}
	// A retry still in its backoff window must stay scheduled.
	if err := q.PushDelayed(ctx, 202, time.Hour); err != nil {
		t.Fatalf("PushDelayed: %v", err)
	}

	n, err := q.PromoteDue(ctx, time.Now(), 100)
	if err != nil {
		t.Fatalf("PromoteDue: %v", err)
	}
	if n != 1 {
		t.Fatalf("promoted %d items, want 1", n)
	}
	if left, err := q.DelayedDepth(ctx); err != nil || left != 1 {
		t.Fatalf("delayed depth = %d (err %v), want 1", left, err)
	}

	id, err := q.Pop(ctx, time.Second)
	if err != nil {
		t.Fatalf("Pop: %v", err)
	}
	if id != 101 {
		t.Fatalf("popped %d, want 101", id)
	}
	// Promoting again must not duplicate the item.
	if n, err := q.PromoteDue(ctx, time.Now(), 100); err != nil || n != 0 {
		t.Fatalf("second PromoteDue = %d (err %v), want 0", n, err)
	}
	if err := q.Ack(ctx, 101); err != nil {
		t.Fatalf("Ack: %v", err)
	}
}

// TestRequeueProcessingRecoversInFlight mirrors a worker crash: an item left in
// the processing list is returned to pending on the next start.
func TestRequeueProcessingRecoversInFlight(t *testing.T) {
	env := Start(t)
	q := queue.New(env.Redis)
	ctx := context.Background()

	if err := q.Push(ctx, 303); err != nil {
		t.Fatalf("Push: %v", err)
	}
	if _, err := q.Pop(ctx, time.Second); err != nil {
		t.Fatalf("Pop: %v", err)
	}
	moved, err := q.RequeueProcessing(ctx)
	if err != nil {
		t.Fatalf("RequeueProcessing: %v", err)
	}
	if moved != 1 {
		t.Fatalf("requeued %d, want 1", moved)
	}
	id, err := q.Pop(ctx, time.Second)
	if err != nil || id != 303 {
		t.Fatalf("Pop = %d (err %v), want 303", id, err)
	}
	_ = q.Ack(ctx, 303)
}
