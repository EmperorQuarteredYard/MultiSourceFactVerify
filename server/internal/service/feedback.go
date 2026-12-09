package service

import (
	"context"
	"encoding/json"

	"msfv/internal/domain/enum"
	"msfv/internal/domain/explain"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
)

// SubmitFeedback 批量提交证据反馈；逐条返回结果，不整批失败（06/03 §14）。
func (s *Service) SubmitFeedback(ctx context.Context, actor Actor, in dto.FeedbackRequest) (dto.FeedbackResponse, error) {
	if len(in.Items) == 0 || len(in.Items) > 200 {
		return dto.FeedbackResponse{}, msvcErrors.New(msvcErrors.EValidation).WithField("items", "条数必须为 1–200")
	}
	out := dto.FeedbackResponse{Results: make([]dto.FeedbackResult, 0, len(in.Items))}
	for _, item := range in.Items {
		res := dto.FeedbackResult{TaskID: item.TaskID, ContentID: item.ContentID}
		if err := s.submitOne(ctx, actor, item); err != nil {
			res.OK = false
			if e, ok := msvcErrors.As(err); ok {
				res.Code = string(e.Code)
			} else {
				res.Code = string(msvcErrors.EInternal)
			}
			out.Skipped++
		} else {
			res.OK = true
			out.Updated++
		}
		out.Results = append(out.Results, res)
	}
	return out, nil
}

func (s *Service) submitOne(ctx context.Context, actor Actor, item dto.FeedbackItem) error {
	if item.Feedback != enum.FeedbackRelated && item.Feedback != enum.FeedbackUnrelated {
		return msvcErrors.New(msvcErrors.EValidation).WithField("feedback", "必须为 related / unrelated")
	}
	source := item.Source
	if source == "" {
		source = enum.SourceHuman
	}
	if source != enum.SourceHuman && source != enum.SourceCopilot {
		return msvcErrors.New(msvcErrors.EValidation).WithField("source", "必须为 human / copilot")
	}
	reason := item.Reason
	if reason == "" {
		reason = "manual"
	}
	return s.Repo.Tx(ctx, func(tx *repository.Tx) error {
		task, err := tx.Tasks().LockByPublicID(ctx, actor.UserID, item.TaskID)
		if err != nil {
			return msvcErrors.New(msvcErrors.ENotFound)
		}
		cur, err := tx.Results().Current(ctx, task.ID)
		if err != nil {
			return msvcErrors.New(msvcErrors.ENotFound)
		}
		ev, err := tx.Evidence().ByContentID(ctx, cur.ID, item.ContentID)
		if err != nil {
			return msvcErrors.New(msvcErrors.ENotFound)
		}
		if source == enum.SourceCopilot && ev.FeedbackSource == enum.SourceHuman {
			return msvcErrors.New(msvcErrors.EConflict).WithMessage("人工反馈优先，copilot 不得覆盖")
		}
		if ev.Feedback == item.Feedback && ev.FeedbackSource == source {
			return nil
		}
		from := ev.Feedback
		if err := tx.Evidence().Update(ctx, ev.ID, map[string]any{
			"feedback": item.Feedback, "feedback_source": source,
		}); err != nil {
			return err
		}
		if err := tx.Evidence().AddFeedbackHistory(ctx, &repository.FeedbackHistory{
			EvidenceLinkID: ev.ID, FromValue: from, ToValue: item.Feedback,
			Source: source, Reason: reason, Operator: actor.PublicID, CreatedAt: s.now(),
		}); err != nil {
			return err
		}
		if cur.ExplanationSource == "manual" {
			return tx.Results().TouchVersion(ctx, cur.ID, cur.Version+1)
		}
		rows, err := tx.Evidence().ByResult(ctx, cur.ID)
		if err != nil {
			return err
		}
		explanation := rebuildFromFeedback(cur.BodyJSON, rows)
		return tx.Results().UpdateExplanation(ctx, cur.ID, explanation, cur.Version+1)
	})
}

// rebuildFromFeedback 按当前反馈重拼 explanation（不调模型、不检索、幂等）。
func rebuildFromFeedback(body []byte, rows []repository.EvidenceLink) string {
	var parsed dto.ResultBody
	if len(body) > 0 {
		_ = json.Unmarshal(body, &parsed)
	}
	feedbackByLink := map[string]string{}
	for _, r := range rows {
		feedbackByLink[r.URL] = r.Feedback
	}
	b := explain.Body{Head: parsed.Head, Tail: parsed.Tail}
	for _, sf := range parsed.SubFacts {
		item := explain.SubFact{FactPoint: sf.FactPoint, Head: sf.Head, Tail: sf.Tail}
		for _, ev := range sf.Evidences {
			item.Evidences = append(item.Evidences, explain.Evidence{
				Argument:  ev.Argument,
				Unrelated: feedbackByLink[ev.Link] == enum.FeedbackUnrelated,
			})
		}
		b.SubFacts = append(b.SubFacts, item)
	}
	return explain.Build(b)
}
