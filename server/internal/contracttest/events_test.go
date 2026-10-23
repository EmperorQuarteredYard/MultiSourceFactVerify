// Cross-process event fan-out tests (D4).
//
// The API and worker run as separate processes, so an event published by one
// must reach a WebSocket session held by the other. These tests build two Bus
// instances against the same Redis database — each with its own local hub,
// exactly like two processes — and assert delivery in both directions.
package contracttest

import (
	"context"
	"testing"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/events"
)

// waitEvent reads one event from ch or fails after the deadline.
func waitEvent(t *testing.T, ch chan *events.Envelope, what string) *events.Envelope {
	t.Helper()
	select {
	case env, ok := <-ch:
		if !ok {
			t.Fatalf("%s: channel closed", what)
		}
		return env
	case <-time.After(3 * time.Second):
		t.Fatalf("%s: no event within 3s", what)
		return nil
	}
}

// expectNoEvent asserts nothing arrives within a short window.
func expectNoEvent(t *testing.T, ch chan *events.Envelope, what string) {
	t.Helper()
	select {
	case env := <-ch:
		t.Fatalf("%s: unexpected event %s (id %d)", what, env.Type, env.EventID)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestEventFanoutReachesOtherProcess(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	ctx := context.Background()

	// Two Buses against the same Redis = two processes with separate local hubs.
	apiBus := events.NewBus(env.Redis, 1000, time.Hour)
	defer apiBus.Close()
	workerBus := events.NewBus(env.Redis, 1000, time.Hour)
	defer workerBus.Close()

	const userID = int64(4242)

	// The API process holds the WebSocket session.
	apiCh := apiBus.Local().Subscribe(userID)
	defer apiBus.Local().Unsubscribe(userID, apiCh)

	// Give the subscriber goroutines a moment to attach to the pattern.
	time.Sleep(150 * time.Millisecond)

	// The worker publishes; the API's local hub must receive it.
	if _, err := workerBus.Publish(ctx, userID, "item.updated", map[string]any{"item_id": "it_1"}); err != nil {
		t.Fatalf("worker publish: %v", err)
	}

	got := waitEvent(t, apiCh, "cross-process fan-out")
	if got.Type != "item.updated" {
		t.Errorf("type = %q, want item.updated", got.Type)
	}
	if got.EventID == 0 {
		t.Errorf("event_id = 0, want a user-scoped id")
	}
}

func TestEventFanoutDoesNotDuplicateLocally(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	ctx := context.Background()

	bus := events.NewBus(env.Redis, 1000, time.Hour)
	defer bus.Close()

	const userID = int64(4343)
	ch := bus.Local().Subscribe(userID)
	defer bus.Local().Unsubscribe(userID, ch)
	time.Sleep(150 * time.Millisecond)

	// Pub/Sub echoes a message back to the publisher. The Bus must not deliver
	// its own event twice (once locally, once via the subscription).
	if _, err := bus.Publish(ctx, userID, "task.state", map[string]any{"task_id": "t_1"}); err != nil {
		t.Fatalf("publish: %v", err)
	}

	first := waitEvent(t, ch, "local delivery")
	if first.Type != "task.state" {
		t.Errorf("type = %q, want task.state", first.Type)
	}
	expectNoEvent(t, ch, "duplicate delivery")
}

func TestEventFanoutScopesByUser(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	ctx := context.Background()

	publisher := events.NewBus(env.Redis, 1000, time.Hour)
	defer publisher.Close()
	listener := events.NewBus(env.Redis, 1000, time.Hour)
	defer listener.Close()

	const (
		alice = int64(1001)
		bob   = int64(1002)
	)
	bobCh := listener.Local().Subscribe(bob)
	defer listener.Local().Unsubscribe(bob, bobCh)
	time.Sleep(150 * time.Millisecond)

	if _, err := publisher.Publish(ctx, alice, "item.created", map[string]any{"item_id": "it_a"}); err != nil {
		t.Fatalf("publish: %v", err)
	}
	// Bob's session must not see Alice's event.
	expectNoEvent(t, bobCh, "cross-user leak")
}

func TestEventFanoutKeepsReplayWorking(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	ctx := context.Background()

	publisher := events.NewBus(env.Redis, 1000, time.Hour)
	defer publisher.Close()
	reader := events.NewBus(env.Redis, 1000, time.Hour)
	defer reader.Close()

	const userID = int64(5151)
	for i := 0; i < 3; i++ {
		if _, err := publisher.Publish(ctx, userID, "task.state", map[string]any{"n": i}); err != nil {
			t.Fatalf("publish %d: %v", i, err)
		}
	}

	// A reconnecting client (possibly a different process) asks for everything
	// after its cursor; the replay window is shared through Redis.
	replayed, truncated := reader.Replay(ctx, userID, 1)
	if truncated {
		t.Errorf("replay unexpectedly truncated")
	}
	if len(replayed) != 2 {
		t.Fatalf("replayed %d events, want 2 (ids 2 and 3)", len(replayed))
	}
	if replayed[0].EventID != 2 || replayed[1].EventID != 3 {
		t.Errorf("replayed ids = %d,%d, want 2,3", replayed[0].EventID, replayed[1].EventID)
	}
}

func TestEventFanoutSurvivesProcessRestart(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	ctx := context.Background()

	// The worker publishes and exits (e.g. a deploy). A client that was
	// connected up to event 1 reconnects against a fresh API process: its
	// cursor must still resolve because the replay window lives in Redis, not
	// in a process-local buffer.
	worker := events.NewBus(env.Redis, 1000, time.Hour)
	const userID = int64(6161)
	if _, err := worker.Publish(ctx, userID, "item.updated", map[string]any{"item_id": "it_1"}); err != nil {
		t.Fatalf("publish 1: %v", err)
	}
	if _, err := worker.Publish(ctx, userID, "item.result", map[string]any{"item_id": "it_x"}); err != nil {
		t.Fatalf("publish 2: %v", err)
	}
	_ = worker.Close()

	api := events.NewBus(env.Redis, 1000, time.Hour)
	defer api.Close()
	replayed, truncated := api.Replay(ctx, userID, 1)
	if truncated {
		t.Errorf("replay unexpectedly truncated")
	}
	if len(replayed) != 1 {
		t.Fatalf("replayed %d events, want 1 (id 2)", len(replayed))
	}
	if replayed[0].Type != "item.result" {
		t.Errorf("type = %q, want item.result", replayed[0].Type)
	}
}

// A fresh connection (last_event_id = 0) is not a replay request: it must get
// nothing and load state through REST instead (06 §3.2).
func TestReplayFromZeroReturnsNothing(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	ctx := context.Background()

	bus := events.NewBus(env.Redis, 1000, time.Hour)
	defer bus.Close()
	const userID = int64(6262)
	if _, err := bus.Publish(ctx, userID, "item.created", map[string]any{"item_id": "it_1"}); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if replayed, truncated := bus.Replay(ctx, userID, 0); len(replayed) != 0 || truncated {
		t.Fatalf("replay from 0 = %d events (truncated %v), want none", len(replayed), truncated)
	}
}
