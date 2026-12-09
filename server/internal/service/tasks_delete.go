package service

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"msfv/internal/domain/enum"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
)

// DeleteTask 删除当前版本；有历史版本则回退（任务 id 不变，D15），否则整体软删。
func (s *Service) DeleteTask(ctx context.Context, actor Actor, taskID string) (dto.DeleteTaskResponse, error) {
	out := dto.DeleteTaskResponse{TaskID: taskID, Deleted: true, Restored: false}
	err := s.Repo.Tx(ctx, func(tx *repository.Tx) error {
		task, err := tx.Tasks().LockByPublicID(ctx, actor.UserID, taskID)
		if err != nil {
			return msvcErrors.New(msvcErrors.ENotFound)
		}
		cur, err := tx.Results().Current(ctx, task.ID)
		if err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			return tx.Tasks().SoftDelete(ctx, task.ID, s.now())
		}
		max, err := tx.Results().LockAttempts(ctx, task.ID)
		if err != nil {
			return err
		}
		if err := tx.Results().SoftDelete(ctx, cur.ID, s.now()); err != nil {
			return err
		}
		if err := tx.Results().UpdateAttempt(ctx, cur.ID, max+1); err != nil {
			return err
		}
		prev, err := tx.Results().LatestNonDeleted(ctx, task.ID)
		if err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			// 无历史版本：标注任务整体消失，fact_id 可重新提交
			return tx.Tasks().SoftDelete(ctx, task.ID, s.now())
		}
		if err := tx.Results().Promote(ctx, prev.ID); err != nil {
			return err
		}
		status := prev.StatusSnapshot
		if err := tx.Tasks().Update(ctx, task.ID, map[string]any{
			"status": status, "stage": enum.StageForStatus(status), "current_attempt": 0,
		}); err != nil {
			return err
		}
		out.Restored = true
		out.Status = &status
		return s.Repo.AddAudit(ctx, &repository.AuditLog{
			ActorType: "user", ActorID: actor.PublicID, Action: "task_delete",
			Target: "task:" + task.PublicID, CreatedAt: s.now(),
		})
	})
	if err != nil {
		return dto.DeleteTaskResponse{}, err
	}
	return out, nil
}
