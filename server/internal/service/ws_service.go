package service

import (
	"context"
	"fmt"
	"strings"

	"msfv/internal/domain/enum"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
	"msfv/internal/utils"
)

// VerifyAPIKey 对外暴露 Key 鉴权（WS hello 用）。
func (s *Service) VerifyAPIKey(ctx context.Context, raw string) (Actor, error) {
	if !strings.HasPrefix(raw, "ak_") && !strings.HasPrefix(raw, "ak_live_") {
		return Actor{}, msvcErrors.New(msvcErrors.EKeyInvalid)
	}
	return s.verifyAPIKey(ctx, raw)
}

// SubmitWSTasks 处理 task.submit：逐条处理、部分失败不整批回滚，并在失败前不隐式建批次。
func (s *Service) SubmitWSTasks(ctx context.Context, actor Actor, items []dto.WSTaskInput) []dto.WSTaskResult {
	out := make([]dto.WSTaskResult, 0, len(items))
	user, err := s.Repo.Users().ByID(ctx, actor.UserID)
	if err != nil {
		return append(out, dto.WSTaskResult{Code: string(msvcErrors.EUnauthorized)})
	}
	for _, item := range items {
		res := dto.WSTaskResult{FactID: item.FactID}
		rigor := strings.TrimSpace(item.Rigor)
		if rigor == "" {
			rigor = user.DefaultRigor
		}
		if !enum.ValidRigor(rigor) {
			res.Code = string(msvcErrors.EValidation)
			out = append(out, res)
			continue
		}
		if !enum.CanUseRigor(actor.Authority, rigor) {
			res.Code = string(msvcErrors.EForbidden)
			out = append(out, res)
			continue
		}
		factID := strings.TrimSpace(item.FactID)
		text := strings.TrimSpace(item.TaskText)
		if factID == "" || text == "" || len([]rune(text)) > 2000 {
			res.Code = string(msvcErrors.EValidation)
			out = append(out, res)
			continue
		}
		batch, err := s.ensureImplicitBatch(ctx, actor, item.BatchID, item.BatchName, rigor)
		if err != nil {
			if e, ok := msvcErrors.As(err); ok {
				res.Code = string(e.Code)
			} else {
				res.Code = string(msvcErrors.EInternal)
			}
			out = append(out, res)
			continue
		}
		existing, err := s.Repo.Tasks().ByOwnerBatchFact(ctx, actor.UserID, batch.BatchID, factID)
		if err == nil {
			view, _ := s.GetTask(ctx, actor, existing.PublicID)
			res.Task = &view
			res.Created = false
			out = append(out, res)
			continue
		}
		task := &repository.AnnotationTask{
			PublicID: utils.PublicID("at", 10), OwnerID: actor.UserID, BatchID: batch.BatchID,
			FactID: factID, TaskText: text, Workflow: "pending", Stage: enum.StageVerify,
			Status: "verify_queued", PromptVersion: s.PromptVersionPlaceholder(), CreatedAt: s.now(), UpdatedAt: s.now(),
		}
		if err := s.Repo.Tasks().Create(ctx, task); err != nil {
			res.Code = string(msvcErrors.EInternal)
			out = append(out, res)
			continue
		}
		_ = s.Repo.Tasks().RefreshBatchTotal(ctx, actor.UserID, batch.BatchID)
		s.enqueue(ctx, task.ID)
		view, err := s.GetTask(ctx, actor, task.PublicID)
		if err != nil {
			res.Code = string(msvcErrors.EInternal)
			out = append(out, res)
			continue
		}
		res.Task = &view
		res.Created = true
		out = append(out, res)
	}
	return out
}

// PromptVersionPlaceholder 返回当前提示词版本（F17 接入 prompt_versions 前使用默认值）。
func (s *Service) PromptVersionPlaceholder() string { return "pv_default" }

// ensureImplicitBatch 首次提交时隐式建批次；名字冲突时追加序号而不是报错。
func (s *Service) ensureImplicitBatch(ctx context.Context, actor Actor, batchID, batchName, rigor string) (*repository.AnnotationBatch, error) {
	batchID = strings.TrimSpace(batchID)
	batchName = strings.TrimSpace(batchName)
	if batchID == "" {
		batchID = utils.RandomString(12)
	}
	if batch, err := s.Repo.Batches().ByBatchID(ctx, actor.UserID, batchID); err == nil {
		return batch, nil
	}
	if batchName == "" {
		batchName = batchID
	}
	name := batchName
	for i := 2; i < 100; i++ {
		b, err := s.CreateBatch(ctx, actor, dto.CreateBatchRequest{BatchID: batchID, BatchName: name, Rigor: rigor})
		if err == nil {
			return s.Repo.Batches().ByBatchID(ctx, actor.UserID, b.BatchID)
		}
		if e, ok := msvcErrors.As(err); !ok || e.Code != msvcErrors.EConflict {
			return nil, err
		}
		name = fmt.Sprintf("%s-%d", batchName, i)
	}
	return nil, msvcErrors.New(msvcErrors.EConflict).WithMessage("批次名冲突无法自动解决")
}

// ReviewTask 处理 task.review 的处置落点（06/05 §6）。
func (s *Service) ReviewTask(ctx context.Context, actor Actor, in dto.ReviewInput) (string, error) {
	task, err := s.Repo.Tasks().LockByPublicID(ctx, actor.UserID, in.TaskID)
	if err != nil {
		return "", msvcErrors.New(msvcErrors.ENotFound)
	}
	status := ""
	switch in.Action {
	case "confirm":
		switch in.ExternalAction {
		case "continue", "stop":
			status = "finish"
		case "failed":
			status = "confirm_retry"
		default:
			return "", msvcErrors.New(msvcErrors.EValidation).WithField("external_action", "必须为 continue / stop / failed")
		}
	case "skip":
		status = "ignore"
	case "manual":
		status = "confirm_processing"
	default:
		return "", msvcErrors.New(msvcErrors.EValidation).WithField("action", "必须为 confirm / skip / manual")
	}
	if err := s.Repo.Tasks().SetStatus(ctx, task.ID, enum.StageForStatus(status), status); err != nil {
		return "", msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return status, nil
}

// ProbeReport 写入 copilot 的可达性与命中结果；空串保留原值，非法值逐条跳过。
func (s *Service) ProbeReport(ctx context.Context, actor Actor, taskID string, results []dto.ProbeResult) (stored, skipped int, err error) {
	task, err := s.Repo.Tasks().LockByPublicID(ctx, actor.UserID, taskID)
	if err != nil {
		return 0, 0, msvcErrors.New(msvcErrors.ENotFound)
	}
	cur, err := s.Repo.Results().Current(ctx, task.ID)
	if err != nil {
		return 0, 0, msvcErrors.New(msvcErrors.ENotFound)
	}
	for _, r := range results {
		fields := map[string]any{}
		if r.PageState != "" {
			if !validPageState(r.PageState) {
				skipped++
				continue
			}
			fields["page_state"] = r.PageState
		}
		if r.HitResult != "" {
			if !validHitResult(r.HitResult) {
				skipped++
				continue
			}
			fields["hit_result"] = r.HitResult
		}
		if len(fields) == 0 {
			skipped++
			continue
		}
		ev, err := s.Repo.Evidence().ByContentID(ctx, cur.ID, r.ContentID)
		if err != nil {
			skipped++
			continue
		}
		if err := s.Repo.Evidence().Update(ctx, ev.ID, fields); err != nil {
			skipped++
			continue
		}
		stored++
	}
	return stored, skipped, nil
}

func validPageState(v string) bool {
	switch v {
	case "unchecked", "opening", "ok", "error", "error_custom", "redirect_home", "download", "login_required", "n/a":
		return true
	}
	return false
}

func validHitResult(v string) bool {
	switch v {
	case "all", "partial", "none", "n/a":
		return true
	}
	return false
}
