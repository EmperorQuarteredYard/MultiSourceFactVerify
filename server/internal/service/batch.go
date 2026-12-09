package service

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"msfv/internal/domain/enum"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
	"msfv/internal/utils"
)

var batchIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// ResolveBatch 按 batch_id 或 batch_name 定位本人批次。
func (s *Service) ResolveBatch(ctx context.Context, ownerID int64, ref string) (*repository.AnnotationBatch, error) {
	if strings.TrimSpace(ref) == "" {
		return nil, msvcErrors.New(msvcErrors.EValidation).WithField("batch", "必须提供 batch_id 或 batch_name")
	}
	b, err := s.Repo.Batches().Resolve(ctx, ownerID, ref)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, msvcErrors.New(msvcErrors.ENotFound)
		}
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return b, nil
}

func validateRigor(actor Actor, rigor string) error {
	if !enum.ValidRigor(rigor) {
		return msvcErrors.New(msvcErrors.EValidation).WithField("rigor", "未知档位")
	}
	if !enum.CanUseRigor(actor.Authority, rigor) {
		return msvcErrors.New(msvcErrors.EForbidden).WithMessage("当前等级不可使用该档位")
	}
	return nil
}

func validateQueueParams(queue, preload *int) error {
	if queue != nil && (*queue < 1 || *queue > 200) {
		return msvcErrors.New(msvcErrors.EValidation).WithField("queue_length", "范围 1–200")
	}
	if preload != nil && (*preload < 1 || *preload > 20) {
		return msvcErrors.New(msvcErrors.EValidation).WithField("preload_size", "范围 1–20")
	}
	return nil
}

// CreateBatch 创建批次；已存在 (owner, batch_id) 时返回既有批次且 created=false。
func (s *Service) CreateBatch(ctx context.Context, actor Actor, in dto.CreateBatchRequest) (dto.CreateBatchResponse, error) {
	batchID := strings.TrimSpace(in.BatchID)
	batchName := strings.TrimSpace(in.BatchName)
	if batchID == "" && batchName == "" {
		return dto.CreateBatchResponse{}, msvcErrors.New(msvcErrors.EValidation).WithField("batch_id", "batch_id 与 batch_name 至少提供一个")
	}
	if batchID != "" && !batchIDRe.MatchString(batchID) {
		return dto.CreateBatchResponse{}, msvcErrors.New(msvcErrors.EValidation).WithField("batch_id", "1–64 字符，仅字母数字下划线与连字符")
	}
	if batchName != "" && len([]rune(batchName)) > 64 {
		return dto.CreateBatchResponse{}, msvcErrors.New(msvcErrors.EValidation).WithField("batch_name", "不得超过 64 字符")
	}
	if err := validateQueueParams(in.QueueLength, in.PreloadSize); err != nil {
		return dto.CreateBatchResponse{}, err
	}
	user, err := s.Repo.Users().ByID(ctx, actor.UserID)
	if err != nil {
		return dto.CreateBatchResponse{}, msvcErrors.New(msvcErrors.EUnauthorized)
	}
	rigor := strings.TrimSpace(in.Rigor)
	if rigor == "" {
		rigor = user.DefaultRigor
	}
	if err := validateRigor(actor, rigor); err != nil {
		return dto.CreateBatchResponse{}, err
	}
	if batchID == "" {
		batchID = utils.RandomString(12)
	}
	if batchName == "" {
		batchName = batchID
	}

	if existing, err := s.Repo.Batches().ByBatchID(ctx, actor.UserID, batchID); err == nil {
		return createResponse(existing, false), nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return dto.CreateBatchResponse{}, err
	}
	if other, err := s.Repo.Batches().ByName(ctx, actor.UserID, batchName); err == nil {
		if other.BatchID != batchID {
			return dto.CreateBatchResponse{}, msvcErrors.New(msvcErrors.EConflict).WithMessage("批次名已被占用")
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return dto.CreateBatchResponse{}, err
	}

	queue, preload := 20, 3
	if in.QueueLength != nil {
		queue = *in.QueueLength
	}
	if in.PreloadSize != nil {
		preload = *in.PreloadSize
	}
	row := &repository.AnnotationBatch{
		OwnerID: actor.UserID, PublicID: utils.PublicID("b", 8), BatchID: batchID, BatchName: batchName,
		Stage: enum.BatchRunning, Rigor: rigor, QueueLength: queue, PreloadSize: preload,
		CreatedAt: s.now(), UpdatedAt: s.now(),
	}
	if in.Metadata != nil {
		raw, err := json.Marshal(in.Metadata)
		if err != nil {
			return dto.CreateBatchResponse{}, msvcErrors.New(msvcErrors.EValidation).WithField("metadata", "必须是合法 JSON 对象")
		}
		row.MetadataJSON = datatypes.JSON(raw)
	}
	if err := s.Repo.Batches().Create(ctx, row); err != nil {
		if isUniqueViolation(err) {
			return dto.CreateBatchResponse{}, msvcErrors.New(msvcErrors.EConflict).WithMessage("批次已存在")
		}
		return dto.CreateBatchResponse{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return createResponse(row, true), nil
}

func createResponse(b *repository.AnnotationBatch, created bool) dto.CreateBatchResponse {
	return dto.CreateBatchResponse{
		BatchID: b.BatchID, BatchName: b.BatchName, Stage: b.Stage, Rigor: b.Rigor,
		Created: created, TotalTasks: b.TotalTasks, CreatedAt: b.CreatedAt.UTC(),
	}
}
