package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"msfv/internal/domain/enum"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
)

func evidenceViews(rows []repository.EvidenceLink) []dto.EvidenceView {
	out := make([]dto.EvidenceView, 0, len(rows))
	for _, r := range rows {
		if r.Feedback == enum.FeedbackUnrelated {
			continue // 无关证据从用户可见视图剔除（00 §1.4）
		}
		var keys []string
		if len(r.RawKeyTextJSON) > 0 {
			_ = json.Unmarshal(r.RawKeyTextJSON, &keys)
		}
		if keys == nil {
			keys = []string{}
		}
		out = append(out, dto.EvidenceView{
			ContentID: r.ContentID, Link: r.URL, RawKeyText: keys,
			Authority: r.Authority, Feedback: r.Feedback,
		})
	}
	return out
}

func (s *Service) taskView(t *repository.AnnotationTask, r *repository.VerifyResult, ev []repository.EvidenceLink) dto.TaskView {
	v := dto.TaskView{
		TaskID: t.PublicID, BatchID: t.BatchID, FactID: t.FactID, RowSeq: t.RowSeq,
		TaskText: t.TaskText, Stage: t.Stage, Status: t.Status,
		EvidenceLinks: evidenceViews(ev), CreatedAt: t.CreatedAt.UTC(), UpdatedAt: t.UpdatedAt.UTC(),
	}
	if r != nil {
		v.AdoptionStatus = r.AdoptionStatus
		v.RewrittenClaim = r.RewrittenClaim
		v.Explanation = r.Explanation
		v.Attempt = r.Attempt
		v.Version = r.Version
	}
	if v.EvidenceLinks == nil {
		v.EvidenceLinks = []dto.EvidenceView{}
	}
	return v
}

// ListTasks 返回批次下当前版本标注任务；筛选在 SQL 完成（04 §7.2）。
func (s *Service) ListTasks(ctx context.Context, actor Actor, batchRef, state, statusesRaw string, rowSeq *int, updatedSince *time.Time, cursor string, limit int) (dto.Page[dto.TaskView], error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	b, err := s.ResolveBatch(ctx, actor.UserID, batchRef)
	if err != nil {
		return dto.Page[dto.TaskView]{}, err
	}
	f := repository.TaskFilter{RowSeq: rowSeq, UpdatedSince: updatedSince, Cursor: cursor, Limit: limit + 1}
	if state != "" {
		st := enum.StatusesForState(state)
		if len(st) == 0 {
			return dto.Page[dto.TaskView]{}, msvcErrors.New(msvcErrors.EValidation).WithField("state", "必须为 processing / pending / done / archived")
		}
		f.State = state
		f.Statuses = st
	}
	if f.State == "" && strings.TrimSpace(statusesRaw) != "" {
		for _, st := range strings.Split(statusesRaw, ",") {
			st = strings.TrimSpace(st)
			if enum.StageForStatus(st) == "" {
				return dto.Page[dto.TaskView]{}, msvcErrors.New(msvcErrors.EValidation).WithField("status", "未知状态")
			}
			f.Statuses = append(f.Statuses, st)
		}
	}
	rows, err := s.Repo.Tasks().ListCurrent(ctx, actor.UserID, b.BatchID, f)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.Page[dto.TaskView]{}, msvcErrors.New(msvcErrors.EValidation).WithField("cursor", "游标非法")
		}
		return dto.Page[dto.TaskView]{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		v := rows[len(rows)-1].PublicID
		next = &v
	}
	resultIDs := make([]int64, 0, len(rows))
	for _, r := range rows {
		if r.ResultID > 0 {
			resultIDs = append(resultIDs, r.ResultID)
		}
	}
	evMap, err := s.Repo.Evidence().ByResults(ctx, resultIDs)
	if err != nil {
		return dto.Page[dto.TaskView]{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	items := make([]dto.TaskView, 0, len(rows))
	for i := range rows {
		r := rows[i]
		var vr *repository.VerifyResult
		if r.ResultID > 0 {
			vr = &repository.VerifyResult{
				ID: r.ResultID, AnnotationTaskID: r.ID, Attempt: 0, PublicID: r.ResultPublicID,
				AdoptionStatus: r.AdoptionStatus, RewrittenClaim: r.RewrittenClaim,
				Explanation: r.Explanation, Version: r.Version,
			}
		}
		items = append(items, s.taskView(&r.AnnotationTask, vr, evMap[r.ResultID]))
	}
	return dto.NewPage(items, next, nil), nil
}

func (s *Service) taskByID(ctx context.Context, id int64) (*repository.AnnotationTask, error) {
	var m repository.AnnotationTask
	if err := s.Repo.DB.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", id).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// GetTask 支持当前任务 id 与历史版本 id（D15）。
func (s *Service) GetTask(ctx context.Context, actor Actor, taskID string) (dto.TaskView, error) {
	task, err := s.Repo.Tasks().ByPublicID(ctx, taskID)
	if err == nil {
		if task.OwnerID != actor.UserID {
			return dto.TaskView{}, msvcErrors.New(msvcErrors.ENotFound)
		}
		res, err := s.Repo.Results().Current(ctx, task.ID)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.TaskView{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
		}
		var ev []repository.EvidenceLink
		if res != nil {
			ev, err = s.Repo.Evidence().ByResult(ctx, res.ID)
			if err != nil {
				return dto.TaskView{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
			}
		}
		return s.taskView(task, res, ev), nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return dto.TaskView{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	res, err := s.Repo.Results().ByPublicID(ctx, taskID)
	if err != nil {
		return dto.TaskView{}, msvcErrors.New(msvcErrors.ENotFound)
	}
	task, err = s.taskByID(ctx, res.AnnotationTaskID)
	if err != nil || task.OwnerID != actor.UserID {
		return dto.TaskView{}, msvcErrors.New(msvcErrors.ENotFound)
	}
	ev, err := s.Repo.Evidence().ByResult(ctx, res.ID)
	if err != nil {
		return dto.TaskView{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	v := s.taskView(task, res, ev)
	v.TaskID = res.PublicID
	v.Status = res.StatusSnapshot
	v.Stage = enum.StageForStatus(res.StatusSnapshot)
	return v, nil
}

// GetTaskByFact 按 (batch_id, fact_id) 定位（D09）。
func (s *Service) GetTaskByFact(ctx context.Context, actor Actor, batchRef, factID string) (dto.TaskView, error) {
	b, err := s.ResolveBatch(ctx, actor.UserID, batchRef)
	if err != nil {
		return dto.TaskView{}, err
	}
	t, err := s.Repo.Tasks().ByOwnerBatchFact(ctx, actor.UserID, b.BatchID, factID)
	if err != nil {
		return dto.TaskView{}, msvcErrors.New(msvcErrors.ENotFound)
	}
	return s.GetTask(ctx, actor, t.PublicID)
}

// ListVersions 返回历史版本（attempt 升序，0 在最前）。
func (s *Service) ListVersions(ctx context.Context, actor Actor, taskID string, limit int) (dto.Page[dto.VersionItem], error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}
	task, err := s.Repo.Tasks().ByPublicID(ctx, taskID)
	if err != nil || task.OwnerID != actor.UserID {
		return dto.Page[dto.VersionItem]{}, msvcErrors.New(msvcErrors.ENotFound)
	}
	rows, err := s.Repo.Results().ListByTask(ctx, task.ID)
	if err != nil {
		return dto.Page[dto.VersionItem]{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	items := make([]dto.VersionItem, 0, len(rows))
	for _, r := range rows {
		outID := task.PublicID
		current := r.Attempt == 0
		if !current {
			outID = r.PublicID
		}
		items = append(items, dto.VersionItem{
			TaskID: outID, Attempt: r.Attempt, Current: current,
			AdoptionStatus: r.AdoptionStatus, StatusSnapshot: r.StatusSnapshot,
			Provider: nil, CreatedAt: r.CreatedAt.UTC(),
		})
	}
	return dto.NewPage(items, nil, nil), nil
}
