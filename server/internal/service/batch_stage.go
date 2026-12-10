package service

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"msfv/internal/domain/enum"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
)

// PatchBatch 改批次名 / 档位 / 队列参数；改名不影响 batch_id 与已有任务归属。
func (s *Service) PatchBatch(ctx context.Context, actor Actor, ref string, in dto.PatchBatchRequest) (dto.BatchDetail, error) {
	b, err := s.ResolveBatch(ctx, actor.UserID, ref)
	if err != nil {
		return dto.BatchDetail{}, err
	}
	fields := map[string]any{}
	if in.BatchName != nil {
		name := strings.TrimSpace(*in.BatchName)
		if name == "" || len([]rune(name)) > 64 {
			return dto.BatchDetail{}, msvcErrors.New(msvcErrors.EValidation).WithField("batch_name", "必须为 1–64 字符")
		}
		if name != b.BatchName {
			other, err := s.Repo.Batches().ByName(ctx, actor.UserID, name)
			if err == nil && other.ID != b.ID {
				return dto.BatchDetail{}, msvcErrors.New(msvcErrors.EConflict).WithMessage("批次名已被占用")
			}
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return dto.BatchDetail{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
			}
			fields["batch_name"] = name
		}
	}
	if in.Rigor != nil {
		if err := validateRigor(actor, *in.Rigor); err != nil {
			return dto.BatchDetail{}, err
		}
		fields["rigor"] = *in.Rigor
	}
	if err := validateQueueParams(in.QueueLength, in.PreloadSize); err != nil {
		return dto.BatchDetail{}, err
	}
	if in.QueueLength != nil {
		fields["queue_length"] = *in.QueueLength
	}
	if in.PreloadSize != nil {
		fields["preload_size"] = *in.PreloadSize
	}
	if len(fields) == 0 {
		return dto.BatchDetail{}, msvcErrors.New(msvcErrors.EValidation).WithField("body", "至少提供一个可修改字段")
	}
	if err := s.Repo.Batches().Update(ctx, b.ID, fields); err != nil {
		if isUniqueViolation(err) {
			return dto.BatchDetail{}, msvcErrors.New(msvcErrors.EConflict).WithMessage("批次名已被占用")
		}
		return dto.BatchDetail{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return s.BatchDetail(ctx, actor, b.BatchID)
}

// PauseBatch 只允许 running → paused。
func (s *Service) PauseBatch(ctx context.Context, actor Actor, ref string) (dto.StageResponse, error) {
	b, err := s.ResolveBatch(ctx, actor.UserID, ref)
	if err != nil {
		return dto.StageResponse{}, err
	}
	if b.Stage != enum.BatchRunning {
		return dto.StageResponse{}, msvcErrors.New(msvcErrors.EConflict).WithMessage("当前阶段不可暂停")
	}
	reason := "user"
	if err := s.Repo.Batches().SetStage(ctx, b.ID, enum.BatchPaused, &reason); err != nil {
		return dto.StageResponse{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return dto.StageResponse{BatchID: b.BatchID, Stage: enum.BatchPaused}, nil
}

// ResumeBatch 只对 paused 生效；其余阶段原样返回，不报错。
func (s *Service) ResumeBatch(ctx context.Context, actor Actor, ref string) (dto.StageResponse, error) {
	b, err := s.ResolveBatch(ctx, actor.UserID, ref)
	if err != nil {
		return dto.StageResponse{}, err
	}
	if b.Stage != enum.BatchPaused {
		return dto.StageResponse{BatchID: b.BatchID, Stage: b.Stage}, nil
	}
	var requeued int64
	err = s.Repo.Tx(ctx, func(tx *repository.Tx) error {
		if err := tx.Batches().Update(ctx, b.ID, map[string]any{"stage": enum.BatchRunning, "last_pause_reason": nil}); err != nil {
			return err
		}
		n, err := tx.Tasks().RequeueBlocked(ctx, actor.UserID, b.BatchID)
		if err != nil {
			return err
		}
		requeued = n
		return nil
	})
	if err != nil {
		return dto.StageResponse{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	if requeued > 0 {
		if ids, e2 := s.Repo.Tasks().IDsByStatus(ctx, actor.UserID, b.BatchID, "verify_queued"); e2 == nil {
			s.enqueue(ctx, ids...)
		}
	}
	return dto.StageResponse{BatchID: b.BatchID, Stage: enum.BatchRunning, Requeued: requeued}, nil
}

// StopBatch 请求停止：running / paused → cancelling；已停止或已结束返回冲突。
func (s *Service) StopBatch(ctx context.Context, actor Actor, ref string) (dto.StageResponse, error) {
	b, err := s.ResolveBatch(ctx, actor.UserID, ref)
	if err != nil {
		return dto.StageResponse{}, err
	}
	switch b.Stage {
	case enum.BatchCancelling:
		return dto.StageResponse{BatchID: b.BatchID, Stage: enum.BatchCancelling}, nil
	case enum.BatchRunning, enum.BatchPaused:
		if err := s.Repo.Batches().SetStage(ctx, b.ID, enum.BatchCancelling, nil); err != nil {
			return dto.StageResponse{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
		}
		return dto.StageResponse{BatchID: b.BatchID, Stage: enum.BatchCancelling}, nil
	default:
		return dto.StageResponse{}, msvcErrors.New(msvcErrors.EConflict).WithMessage("当前阶段不可停止")
	}
}
