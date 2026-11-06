// `paused` is the task state the orchestrator writes when the balance no longer
// covers the unit price (09 §4). Until 02 §2.1's "user resolves it → running"
// transition existed in code, nothing ever left it: a top-up could not unstick
// the task and every later ProcessItem returned early (gap 41).
package contracttest

import (
	"context"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/budget"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/pricing"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/model"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/queue"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/service"
)

// TestResumeTaskUnblocksAfterTopUp walks the whole loop: no balance → blocked +
// paused, top up, resume → running + queued, and the item then verifies.
func TestResumeTaskUnblocksAfterTopUp(t *testing.T) {
	env := Start(t)
	ctx := context.Background()
	// One point short of the full-rigor price, so the pre-check refuses.
	it := seedOneItem(t, env, pricing.Default().Full-1)
	orch := newOrch(env, model.NewStubClient(""), budget.DefaultLimits())

	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}
	blocked, _ := env.DB.ItemByID(ctx, it.ID)
	if blocked.Status != enum.ItemBlocked {
		t.Fatalf("item status = %q, want blocked", blocked.Status)
	}
	task, _ := env.DB.TaskByID(ctx, it.TaskID)
	if task.Status != enum.TaskPaused {
		t.Fatalf("task status = %q, want paused", task.Status)
	}

	// Before the fix the task stayed paused here and ProcessItem kept returning
	// early, so the item was both unprocessed and unbillable forever.
	if _, err := env.DB.GrantCredits(ctx, it.UserID, 100, "grant", "admin", "test", "top-up"); err != nil {
		t.Fatalf("grant: %v", err)
	}
	svc := service.New(env.DB, env.Bus, queue.New(env.Redis), nil)
	requeued, err := svc.ResumeTask(ctx, it.UserID, task.PublicID)
	if err != nil {
		t.Fatalf("ResumeTask: %v", err)
	}
	if requeued != 1 {
		t.Errorf("requeued = %d, want 1", requeued)
	}
	fresh, _ := env.DB.TaskByID(ctx, it.TaskID)
	if fresh.Status != enum.TaskRunning {
		t.Fatalf("task status after resume = %q, want running", fresh.Status)
	}
	queued, _ := env.DB.ItemByID(ctx, it.ID)
	if queued.Status != enum.ItemQueued {
		t.Fatalf("item status after resume = %q, want queued", queued.Status)
	}
	if queued.LastErrorCode != "" {
		t.Errorf("last_error_code = %q, want cleared", queued.LastErrorCode)
	}

	// The resumed item now goes through the normal chain and is billed once.
	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("ProcessItem after resume: %v", err)
	}
	done, _ := env.DB.ItemByID(ctx, it.ID)
	if done.Status != enum.ItemReady {
		t.Fatalf("item status = %q, want ready", done.Status)
	}
}

// TestResumeTaskRejectsForeignAndTerminalTasks: resuming must not reach another
// user's task (B1 scoping) and must not resurrect a stopped one — task.stop is a
// deliberate end state, and running it again would contradict D9.
func TestResumeTaskRejectsForeignAndTerminalTasks(t *testing.T) {
	env := Start(t)
	ctx := context.Background()
	it := seedOneItem(t, env, 0)
	orch := newOrch(env, model.NewStubClient(""), budget.DefaultLimits())
	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}
	task, _ := env.DB.TaskByID(ctx, it.TaskID)
	if task.Status != enum.TaskPaused {
		t.Fatalf("task status = %q, want paused", task.Status)
	}
	svc := service.New(env.DB, env.Bus, queue.New(env.Redis), nil)

	if _, err := svc.ResumeTask(ctx, it.UserID+1, task.PublicID); err == nil {
		t.Error("resuming another user's task must fail")
	}

	// A paused task holds a blocked item; the cancel path is what task.stop
	// writes, and resume must leave it alone.
	if err := env.DB.SetTaskStatus(ctx, task.ID, enum.TaskCancelled); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	requeued, err := svc.ResumeTask(ctx, it.UserID, task.PublicID)
	if err != nil {
		t.Fatalf("ResumeTask on cancelled task: %v", err)
	}
	if requeued != 0 {
		t.Errorf("requeued = %d, want 0 for a cancelled task", requeued)
	}
	after, _ := env.DB.TaskByID(ctx, task.ID)
	if after.Status != enum.TaskCancelled {
		t.Errorf("task status = %q, want cancelled left untouched", after.Status)
	}
}

// TestResumeTaskAcceptsExternalID: the workbench only holds the platform's id
// (B1), so the resume path has to resolve it the same way the REST handlers do.
func TestResumeTaskAcceptsExternalID(t *testing.T) {
	env := Start(t)
	ctx := context.Background()
	it := seedOneItem(t, env, 0)
	orch := newOrch(env, model.NewStubClient(""), budget.DefaultLimits())
	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}
	task, _ := env.DB.TaskByID(ctx, it.TaskID)
	if task.Status != enum.TaskPaused {
		t.Fatalf("task status = %q, want paused", task.Status)
	}
	svc := service.New(env.DB, env.Bus, queue.New(env.Redis), nil)
	if _, err := svc.ResumeTask(ctx, it.UserID, task.ExternalTaskID); err != nil {
		t.Fatalf("ResumeTask by external id: %v", err)
	}
	after, _ := env.DB.TaskByID(ctx, task.ID)
	if after.Status != enum.TaskRunning {
		t.Errorf("task status = %q, want running", after.Status)
	}
}
