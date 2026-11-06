// WS-level coverage for `task.resume` (gap 41). The service behaviour is tested
// in resume_test.go; this checks the message is routed and answered in the
// documented envelope, since a typo in the switch case would silently fall
// through to "未知消息类型" and never be noticed by the REST path.
package contracttest

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/idgen"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
	"github.com/coder/websocket"
)

// createPausedTaskWithBlockedItem seeds the state the orchestrator leaves after
// a quota refusal, without going through the model: a paused task holding one
// blocked current-version item.
func createPausedTaskWithBlockedItem(t *testing.T, env *Env, user *store.User, externalTaskID, factID string) *store.Task {
	t.Helper()
	ctx := context.Background()
	task := &store.Task{
		PublicID: idgen.TaskID(), UserID: user.ID, Source: enum.SourcePage,
		ExternalTaskID: externalTaskID, Status: enum.TaskPaused,
		Rigor: enum.RigorFull, PromptVersion: "pv_test",
	}
	if err := env.DB.CreateTask(ctx, task); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	it := &store.Item{
		PublicID: idgen.ItemID(user.PublicID, externalTaskID, factID, 0), UserID: user.ID, TaskID: task.ID,
		FactID: factID, Attempt: 0, RowSeq: 1, ClaimText: "公司于 1999 年成立于深圳",
		Workflow: "pending", Status: enum.ItemBlocked, LastErrorCode: "E_QUOTA_EXCEEDED",
		LastErrorClass: "user_action", PromptVersion: "pv_test", Rigor: enum.RigorFull, Version: 1,
	}
	if err := env.DB.CreateItem(ctx, it); err != nil {
		t.Fatalf("seed item: %v", err)
	}
	return task
}

func TestTaskResumeOverWebSocket(t *testing.T) {
	env := Start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	seed := env.seedUserWithKey(t, 100)
	// A paused task with one blocked current-version item is what the orchestrator
	// leaves behind after a quota refusal (09 §4).
	task := createPausedTaskWithBlockedItem(t, env, seed.User, "208272", "N0021")

	conn, _, err := websocket.Dial(ctx, wsURL(env.BaseURL)+"/ws", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.CloseNow()

	hello, _ := json.Marshal(map[string]any{
		"v": 1, "type": "hello",
		"payload": map[string]any{"app_key": seed.Key, "client_version": "contracttest", "last_event_id": 0},
	})
	if err := conn.Write(ctx, websocket.MessageText, hello); err != nil {
		t.Fatalf("hello: %v", err)
	}
	if ack := readEvent(t, ctx, conn); ack["type"] != "hello_ack" {
		t.Fatalf("handshake failed: %v", ack)
	}

	// The workbench sends the platform's id, not the internal one (B1).
	msg, _ := json.Marshal(map[string]any{
		"v": 1, "type": "task.resume", "payload": map[string]any{"task_id": task.ExternalTaskID},
	})
	if err := conn.Write(ctx, websocket.MessageText, msg); err != nil {
		t.Fatalf("task.resume: %v", err)
	}

	// task.state (from the bus) and the direct task.resumed reply race on two
	// channels, so read until the direct reply shows up.
	deadline := time.Now().Add(5 * time.Second)
	sawResumed := false
	for time.Now().Before(deadline) && !sawResumed {
		readCtx, stop := context.WithDeadline(ctx, deadline)
		_, data, err := conn.Read(readCtx)
		stop()
		if err != nil {
			break
		}
		var frame map[string]any
		if json.Unmarshal(data, &frame) != nil {
			continue
		}
		switch frame["type"] {
		case "error":
			t.Fatalf("task.resume returned an error: %v", frame)
		case "task.resumed":
			payload, _ := frame["payload"].(map[string]any)
			if n, _ := payload["requeued"].(float64); n != 1 {
				t.Fatalf("requeued = %v, want 1", payload["requeued"])
			}
			sawResumed = true
		}
	}
	if !sawResumed {
		t.Fatal("no task.resumed reply within 5s")
	}

	fresh, _ := env.DB.TaskByID(context.Background(), task.ID)
	if fresh.Status != "running" {
		t.Errorf("task status = %q, want running", fresh.Status)
	}
}

// TestTaskResumeUnknownTaskIsAnError: a typo or a foreign id must answer with an
// error frame, not silence — a silent no-op looks like a successful resume in
// the panel and hides the real cause.
func TestTaskResumeUnknownTaskIsAnError(t *testing.T) {
	env := Start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	seed := env.seedUserWithKey(t, 100)
	conn, _, err := websocket.Dial(ctx, wsURL(env.BaseURL)+"/ws", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.CloseNow()
	hello, _ := json.Marshal(map[string]any{
		"v": 1, "type": "hello",
		"payload": map[string]any{"app_key": seed.Key, "client_version": "contracttest", "last_event_id": 0},
	})
	if err := conn.Write(ctx, websocket.MessageText, hello); err != nil {
		t.Fatalf("hello: %v", err)
	}
	if ack := readEvent(t, ctx, conn); ack["type"] != "hello_ack" {
		t.Fatalf("handshake failed: %v", ack)
	}

	msg, _ := json.Marshal(map[string]any{
		"v": 1, "type": "task.resume", "payload": map[string]any{"task_id": "208272"},
	})
	if err := conn.Write(ctx, websocket.MessageText, msg); err != nil {
		t.Fatalf("task.resume: %v", err)
	}
	frame := readEvent(t, ctx, conn)
	if frame["type"] != "error" {
		t.Fatalf("frame = %v, want an error", frame)
	}
}
