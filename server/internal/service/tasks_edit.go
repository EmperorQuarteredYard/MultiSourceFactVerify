package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"msfv/internal/domain/enum"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
	"msfv/internal/utils"
)

// PatchTask 人工编辑：新建一条 source=manual 的 verify_results，不调模型、不计费（D10）。
func (s *Service) PatchTask(ctx context.Context, actor Actor, taskID string, in dto.PatchTaskRequest) (dto.TaskView, error) {
	if in.AdoptionStatus == nil && in.RewrittenClaim == nil && in.Explanation == nil && in.EvidenceLinks == nil && in.Confirm == nil {
		return dto.TaskView{}, msvcErrors.New(msvcErrors.EValidation).WithField("body", "至少提供一个可修改字段")
	}
	if in.AdoptionStatus != nil && !enum.IsValidAdoption(*in.AdoptionStatus) {
		return dto.TaskView{}, msvcErrors.New(msvcErrors.EValidation).WithField("adoption_status", "必须为五值之一")
	}
	err := s.Repo.Tx(ctx, func(tx *repository.Tx) error {
		task, err := tx.Tasks().LockByPublicID(ctx, actor.UserID, taskID)
		if err != nil {
			return msvcErrors.New(msvcErrors.ENotFound)
		}
		if task.Stage == enum.StageFinish && (in.Confirm == nil || !*in.Confirm) {
			return msvcErrors.New(msvcErrors.EConflict).WithMessage("已完成的标注任务需二次确认")
		}
		cur, err := tx.Results().Current(ctx, task.ID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return msvcErrors.New(msvcErrors.EConflict).WithMessage("尚无核验结果可编辑")
			}
			return err
		}
		oldEv, err := tx.Evidence().ByResult(ctx, cur.ID)
		if err != nil {
			return err
		}

		adoption := cur.AdoptionStatus
		if in.AdoptionStatus != nil {
			v := *in.AdoptionStatus
			adoption = &v
		}
		rewritten := cur.RewrittenClaim
		if in.RewrittenClaim != nil {
			rewritten = *in.RewrittenClaim
		}
		isRewrite := adoption != nil && *adoption == enum.Rewrite
		if isRewrite && strings.TrimSpace(rewritten) == "" {
			return msvcErrors.New(msvcErrors.EValidation).WithField("rewritten_claim", "改写时必填")
		}
		if !isRewrite && strings.TrimSpace(rewritten) != "" {
			return msvcErrors.New(msvcErrors.EValidation).WithField("rewritten_claim", "非改写时必须为空")
		}

		kept, created, removed, err := planEvidence(in.EvidenceLinks, oldEv)
		if err != nil {
			return err
		}
		explanation, source := cur.Explanation, cur.ExplanationSource
		if in.Explanation != nil {
			explanation, source = *in.Explanation, "manual"
		} else if in.EvidenceLinks != nil {
			explanation, source = rebuildExplanation(cur.BodyJSON, oldEv, kept, len(created)), "model"
		}

		max, err := tx.Results().LockAttempts(ctx, task.ID)
		if err != nil {
			return err
		}
		if err := tx.Results().UpdateAttempt(ctx, cur.ID, max+1); err != nil {
			return err
		}
		result := &repository.VerifyResult{
			AnnotationTaskID: task.ID, Attempt: 0, PublicID: utils.PublicID("av", 8),
			Source: "manual", StatusSnapshot: "confirm_queued", AdoptionStatus: adoption,
			RewrittenClaim: rewritten, BodyJSON: cur.BodyJSON, ExplanationRaw: explanation,
			Explanation: explanation, ExplanationSource: source, PromptVersion: cur.PromptVersion,
			Rigor: cur.Rigor, Version: 1, CreatedAt: s.now(),
		}
		if err := tx.Results().Create(ctx, result); err != nil {
			return err
		}
		if err := s.insertEditedEvidence(ctx, tx, result.ID, oldEv, kept, created); err != nil {
			return err
		}
		for _, old := range removed {
			if err := tx.Evidence().AddFeedbackHistory(ctx, &repository.FeedbackHistory{
				EvidenceLinkID: old.ID, FromValue: old.Feedback, ToValue: "removed",
				Source: "human", Reason: "edit", Operator: actor.PublicID, CreatedAt: s.now(),
			}); err != nil {
				return err
			}
		}
		if err := tx.Tasks().SetStatus(ctx, task.ID, enum.StageConfirm, "confirm_queued"); err != nil {
			return err
		}
		return s.Repo.AddAudit(ctx, &repository.AuditLog{
			ActorType: "user", ActorID: actor.PublicID, Action: "task_edit",
			Target: "task:" + task.PublicID, CreatedAt: s.now(),
		})
	})
	if err != nil {
		return dto.TaskView{}, err
	}
	return s.GetTask(ctx, actor, taskID)
}

func (s *Service) insertEditedEvidence(ctx context.Context, tx *repository.Tx, resultID int64, old []repository.EvidenceLink, kept []string, created []newEvidence) error {
	rows := make([]repository.EvidenceLink, 0, len(kept)+len(created))
	for _, id := range kept {
		o := findEvidence(old, id)
		rows = append(rows, repository.EvidenceLink{
			ResultID: resultID, FactPointSeq: o.FactPointSeq, ContentSeq: o.ContentSeq,
			ContentID: o.ContentID, URL: o.URL, URLHash: o.URLHash, URLNorm: o.URLNorm,
			Domain: o.Domain, Argument: o.Argument, RawKeyTextJSON: o.RawKeyTextJSON,
			Authority: o.Authority, AuthorityBasis: o.AuthorityBasis,
			Feedback: o.Feedback, FeedbackSource: o.FeedbackSource,
			PageState: o.PageState, HitResult: o.HitResult,
		})
	}
	for _, e := range created {
		raw, _ := json.Marshal(e.RawKeyText)
		rows = append(rows, repository.EvidenceLink{
			ResultID: resultID, FactPointSeq: 1, ContentSeq: e.Seq, ContentID: e.ContentID,
			URL: e.URL, URLHash: utils.URLHash(e.URLNorm), URLNorm: e.URLNorm, Domain: utils.DomainOf(e.URL),
			RawKeyTextJSON: datatypes.JSON(raw), Authority: e.Authority, AuthorityBasis: "model",
			Feedback: enum.FeedbackUnreviewed, FeedbackSource: enum.SourceHuman,
			PageState: "unchecked", HitResult: "n/a",
		})
	}
	return tx.Evidence().CreateMany(ctx, rows)
}
