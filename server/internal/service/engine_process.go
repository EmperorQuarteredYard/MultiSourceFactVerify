package service

import (
	"context"
	"log/slog"
	"time"

	"msfv/internal/domain/budget"
	"msfv/internal/domain/enum"
	"msfv/internal/domain/pricing"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
	"msfv/internal/service/verify"
	"msfv/internal/utils"
)

func (e *Engine) process(ctx context.Context, taskID int64) {
	repo := e.Svc.Repo
	task, err := repo.Tasks().ByID(ctx, taskID)
	if err != nil || task.Status != "verify_queued" {
		return
	}
	batch, err := repo.Batches().ByBatchID(ctx, task.OwnerID, task.BatchID)
	if err != nil {
		return
	}
	price := int64(pricing.UnitPrice(batch.Rigor))

	blocked := false
	if err := repo.Tx(ctx, func(tx *repository.Tx) error {
		user, err := tx.Users().LockByID(ctx, task.OwnerID)
		if err != nil {
			blocked = true
			return nil
		}
		if user.CreditBalance < price {
			if err := tx.Tasks().SetStatus(ctx, task.ID, enum.StageVerify, "verify_blocked"); err != nil {
				return err
			}
			if err := tx.Batches().Update(ctx, batch.ID, map[string]any{
				"stage": enum.BatchPaused, "last_pause_reason": "E_QUOTA_EXCEEDED",
			}); err != nil {
				return err
			}
			blocked = true
			return nil
		}
		return tx.Tasks().SetStatus(ctx, task.ID, enum.StageVerify, "verify_processing")
	}); err != nil {
		slog.Error("核验预检失败", "task", task.PublicID, "err", err)
		return
	}
	if blocked {
		e.publish(task.OwnerID, "error", map[string]any{"code": "E_QUOTA_EXCEEDED", "task_id": task.PublicID})
		e.publish(task.OwnerID, "batch.state", map[string]any{"batch_id": batch.BatchID, "stage": enum.BatchPaused})
		return
	}

	ctx = context.WithValue(ctx, ctxTaskID, task.ID)
	ctx = context.WithValue(ctx, ctxUserID, task.OwnerID)

	rules, _ := repo.DomainRules(ctx, []string{"black", "white"})
	parseRules := make([]verify.DomainRule, 0, len(rules))
	blacklist := make([]string, 0, len(rules))
	for _, r := range rules {
		parseRules = append(parseRules, verify.DomainRule{Domain: r.Domain, Kind: r.Kind})
		if r.Kind == "black" {
			blacklist = append(blacklist, r.Domain)
		}
	}

	out, err := e.Loop.Run(ctx, verify.LoopInput{
		TaskID: task.ID, Text: task.TaskText, Rigor: batch.Rigor, Blacklist: blacklist,
		Budget: budget.New(), SessionID: task.PublicID,
	})
	if err != nil {
		e.handleFailure(ctx, task, batch, err)
		return
	}
	parsed, err := verify.Parse(out.Content, batch.Rigor, task.TaskText, parseRules)
	if err != nil {
		e.handleFailure(ctx, task, batch, err)
		return
	}
	verify.AssignContentIDs(parsed, batch.Rigor)
	if err := e.settle(ctx, task, batch, out, parsed, price); err != nil {
		slog.Error("核验结算失败", "task", task.PublicID, "err", err)
	}
}

func (e *Engine) handleFailure(ctx context.Context, task *repository.AnnotationTask, batch *repository.AnnotationBatch, err error) {
	code, class := msvcErrors.EInternal, msvcErrors.ClassInternal
	if ce, ok := msvcErrors.As(err); ok {
		code, class = ce.Code, ce.Class
	}
	_ = e.Svc.Repo.AddErrorEvent(ctx, &repository.ErrorEvent{
		Code: string(code), Class: string(class), BatchID: &batch.BatchID,
		AnnotationTaskID: &task.ID, Cause: utils.Truncate(err.Error(), 500), CreatedAt: time.Now().UTC(),
	})
	switch class {
	case msvcErrors.ClassUserAction:
		_ = e.Svc.Repo.Tasks().SetStatus(ctx, task.ID, enum.StageVerify, "verify_blocked")
		reason := string(code)
		_ = e.Svc.Repo.Batches().Update(ctx, batch.ID, map[string]any{
			"stage": enum.BatchPaused, "last_pause_reason": reason,
		})
		e.publish(task.OwnerID, "error", map[string]any{"code": string(code), "task_id": task.PublicID})
	case msvcErrors.ClassTransient:
		if task.RetryCount < 3 {
			next := task.RetryCount + 1
			_ = e.Svc.Repo.Tasks().Update(ctx, task.ID, map[string]any{"retry_count": next, "last_error_code": string(code)})
			e.schedule(ctx, task.ID, next, time.Duration([]int{2, 8, 30}[next-1])*time.Second)
			return
		}
		e.markFailed(ctx, task, code)
	case msvcErrors.ClassModel:
		if task.RetryCount < 1 {
			_ = e.Svc.Repo.Tasks().Update(ctx, task.ID, map[string]any{"retry_count": 1, "last_error_code": string(code)})
			e.schedule(ctx, task.ID, 1, 500*time.Millisecond)
			return
		}
		e.markFailed(ctx, task, code)
	default:
		e.markFailed(ctx, task, code)
	}
}

func (e *Engine) schedule(ctx context.Context, taskID int64, retry int, d time.Duration) {
	_ = e.Svc.Repo.Tasks().SetStatus(ctx, taskID, enum.StageVerify, "verify_retry_wait")
	time.AfterFunc(d, func() {
		bg := context.Background()
		_ = e.Svc.Repo.Tasks().SetStatus(bg, taskID, enum.StageVerify, "verify_queued")
		if err := e.EnqueueVerify(bg, taskID); err != nil {
			slog.Warn("重试入队失败", "task_id", taskID, "err", err)
		}
	})
}

func (e *Engine) markFailed(ctx context.Context, task *repository.AnnotationTask, code msvcErrors.Code) {
	_ = e.Svc.Repo.Tasks().Update(ctx, task.ID, map[string]any{
		"stage": enum.StageVerify, "status": "verify_failed", "last_error_code": string(code),
	})
	e.publish(task.OwnerID, "task.updated", map[string]any{"task_id": task.PublicID, "status": "verify_failed"})
}

func (e *Engine) publish(userID int64, eventType string, payload any) {
	if e.Publisher != nil {
		e.Publisher.Publish(userID, eventType, payload)
	}
}
