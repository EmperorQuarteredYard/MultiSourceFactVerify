package service

import (
	"context"
	"math"

	"msfv/internal/domain/enum"
	"msfv/internal/domain/pricing"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
)

// RetryTask 人工重试：同一版本原地覆盖、不计费，受单条级 + 用户级双层配额约束（B6）。
func (s *Service) RetryTask(ctx context.Context, actor Actor, taskID, reason string) (dto.RetryResponse, error) {
	var out dto.RetryResponse
	err := s.Repo.Tx(ctx, func(tx *repository.Tx) error {
		user, err := tx.Users().LockByID(ctx, actor.UserID)
		if err != nil {
			return msvcErrors.New(msvcErrors.EUnauthorized)
		}
		task, err := tx.Tasks().LockByPublicID(ctx, actor.UserID, taskID)
		if err != nil {
			return msvcErrors.New(msvcErrors.ENotFound)
		}
		immediate := false
		switch task.Status {
		case "verify_retry_wait":
			immediate = true
		case "verify_failed", "confirm_queued", "ignore":
		default:
			return msvcErrors.New(msvcErrors.EConflict).WithMessage("当前状态不可重试")
		}

		n, err := tx.Tasks().CountTasksSince(ctx, actor.UserID, s.now().AddDate(0, 0, -s.Cfg.RetryQuotaDays))
		if err != nil {
			return err
		}
		quota := userRetryQuota(n, s.Cfg.RetryQuotaRatio, s.Cfg.RetryQuotaBase)
		used, err := tx.RetryQuotas().LockUsed(ctx, actor.UserID, s.now())
		if err != nil {
			return err
		}
		manual := task.ManualRetryCount
		if !immediate {
			if manual >= s.Cfg.MaxManualRetry {
				return msvcErrors.New(msvcErrors.ERetryLimit).WithScope("task").WithMessage("该标注任务的重试次数已用完")
			}
			if int64(used) >= quota {
				return msvcErrors.New(msvcErrors.ERetryLimit).WithScope("user").WithMessage("今日重试额度已用完，可明日再试")
			}
		}
		if !immediate {
			if err := tx.Tasks().IncrementManualRetry(ctx, task.ID); err != nil {
				return err
			}
			if err := tx.RetryQuotas().Increment(ctx, user.ID, s.now()); err != nil {
				return err
			}
			manual++
			used++
		}
		if err := tx.Tasks().Update(ctx, task.ID, map[string]any{
			"stage": enum.StageVerify, "status": "verify_queued", "last_error_code": nil,
		}); err != nil {
			return err
		}
		taskRemaining := int64(s.Cfg.MaxManualRetry - manual)
		if taskRemaining < 0 {
			taskRemaining = 0
		}
		userRemaining := quota - int64(used)
		if userRemaining < 0 {
			userRemaining = 0
		}
		out = dto.RetryResponse{
			TaskID: task.PublicID, Status: "verify_queued",
			RetryCount: task.RetryCount, ManualRetryCount: manual,
			Quota: dto.RetryQuota{TaskRemaining: taskRemaining, UserRemaining: userRemaining},
		}
		_ = reason
		return s.Repo.AddAudit(ctx, &repository.AuditLog{
			ActorType: "user", ActorID: actor.PublicID, Action: "task_retry",
			Target: "task:" + task.PublicID, CreatedAt: s.now(),
		})
	})
	if err == nil && out.TaskID != "" {
		if t, e2 := s.Repo.Tasks().ByPublicID(ctx, out.TaskID); e2 == nil {
			s.enqueue(ctx, t.ID)
		}
	}
	return out, err
}

// userRetryQuota 是用户级滚动配额：floor(ratio × 近 N 天任务数) + base（B6 / D18）。
func userRetryQuota(n int64, ratio float64, base int) int64 {
	return int64(math.Floor(ratio*float64(n))) + int64(base)
}

// RecheckTask 重新核查：旧当前版本转历史、新建 attempt=0 待产出；按新版本计费（D23）。
func (s *Service) RecheckTask(ctx context.Context, actor Actor, taskID, rigor string) (dto.RecheckResponse, error) {
	var out dto.RecheckResponse
	err := s.Repo.Tx(ctx, func(tx *repository.Tx) error {
		user, err := tx.Users().LockByID(ctx, actor.UserID)
		if err != nil {
			return msvcErrors.New(msvcErrors.EUnauthorized)
		}
		task, err := tx.Tasks().LockByPublicID(ctx, actor.UserID, taskID)
		if err != nil {
			return msvcErrors.New(msvcErrors.ENotFound)
		}
		switch task.Status {
		case "verify_queued", "verify_processing", "verify_retry_wait", "verify_ready":
			return msvcErrors.New(msvcErrors.EConflict).WithMessage("已有进行中的核查")
		}
		batch, err := tx.Batches().ByBatchID(ctx, actor.UserID, task.BatchID)
		if err != nil {
			return msvcErrors.New(msvcErrors.ENotFound)
		}
		newRigor := batch.Rigor
		if rigor != "" {
			if err := validateRigor(actor, rigor); err != nil {
				return err
			}
			newRigor = rigor
		}
		price := int64(pricing.UnitPrice(newRigor))
		if user.CreditBalance < price {
			return msvcErrors.New(msvcErrors.EQuotaExceeded)
		}
		cur, err := tx.Results().Current(ctx, task.ID)
		if err != nil {
			return msvcErrors.New(msvcErrors.EConflict).WithMessage("尚无核验结果可重新核查")
		}
		max, err := tx.Results().LockAttempts(ctx, task.ID)
		if err != nil {
			return err
		}
		if err := tx.Results().UpdateAttempt(ctx, cur.ID, max+1); err != nil {
			return err
		}
		if err := tx.Tasks().Update(ctx, task.ID, map[string]any{
			"stage": enum.StageVerify, "status": "verify_queued", "current_attempt": 0,
			"last_error_code": nil,
		}); err != nil {
			return err
		}
		out = dto.RecheckResponse{
			TaskID: task.PublicID, Status: "verify_queued", Attempt: 0,
			PreviousAttempt: max + 1, ChargedUnitsEstimate: int(price),
		}
		return nil
	})
	return out, err
}
