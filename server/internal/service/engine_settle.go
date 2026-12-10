package service

import (
	"context"
	"encoding/json"
	"time"

	"gorm.io/datatypes"

	"msfv/internal/domain/enum"
	"msfv/internal/domain/pricing"
	"msfv/internal/repository"
	"msfv/internal/service/verify"
	"msfv/internal/utils"
)

// settle 在核验成功后同一事务内：扣积分 + 写结果与证据 + 成本日志 + 状态迁移（07 §7.3）。
func (e *Engine) settle(ctx context.Context, task *repository.AnnotationTask, batch *repository.AnnotationBatch, out verify.LoopOutput, parsed *verify.Parsed, price int64) error {
	body, _ := json.Marshal(parsed.Body)
	toolCost := pricing.ToolCostMicros(out.SearchCalls, e.Svc.Cfg.ToolSearchPrice) +
		pricing.ToolCostMicros(out.FetchCalls, e.Svc.Cfg.ToolFetchPrice)
	now := time.Now().UTC()
	err := e.Svc.Repo.Tx(ctx, func(tx *repository.Tx) error {
		user, err := tx.Users().LockByID(ctx, task.OwnerID)
		if err != nil {
			return err
		}
		if user.CreditBalance < price {
			if err := tx.Tasks().SetStatus(ctx, task.ID, enum.StageVerify, "verify_blocked"); err != nil {
				return err
			}
			return tx.Batches().Update(ctx, batch.ID, map[string]any{
				"stage": enum.BatchPaused, "last_pause_reason": "E_QUOTA_EXCEEDED",
			})
		}
		inserted, err := tx.Billing().CreateConsumeIfAbsent(ctx, &repository.ConsumeRecord{
			UserID: task.OwnerID, BatchID: task.BatchID, AnnotationTaskID: task.ID,
			Attempt: 0, Rigor: batch.Rigor, Units: int(price), CreatedAt: now,
		})
		if err != nil {
			return err
		}
		if inserted {
			balance, err := tx.Users().AddBalance(ctx, task.OwnerID, -price)
			if err != nil {
				return err
			}
			if err := tx.Billing().AppendLedger(ctx, &repository.CreditLedger{
				UserID: task.OwnerID, Delta: -price, BalanceAfter: balance, Type: "consume",
				RefType: "task", RefID: task.PublicID, CreatedAt: now,
			}); err != nil {
				return err
			}
		}
		if err := tx.Results().ReplaceCurrent(ctx, task.ID); err != nil {
			return err
		}
		adoption := parsed.AdoptionStatus
		result := &repository.VerifyResult{
			AnnotationTaskID: task.ID, Attempt: 0, PublicID: utils.PublicID("av", 8), Source: "model",
			StatusSnapshot: "confirm_queued", AdoptionStatus: &adoption, RewrittenClaim: parsed.RewrittenClaim,
			BodyJSON: datatypes.JSON(body), ExplanationRaw: parsed.Explanation, Explanation: parsed.Explanation,
			ExplanationSource: "model", PromptVersion: e.Prompt.Version, Rigor: batch.Rigor,
			Provider: out.Provider, Model: out.Model, RawResponse: utils.Truncate(out.Content, 2000),
			TTFTMs: out.TTFTMs, TTAFTMs: out.TTAFTMs, TokensPerSec: ptrFloat(out.TokensPerSec),
			DurationMs: &out.DurationMs, SearchCalls: out.SearchCalls, FetchCalls: out.FetchCalls,
			TokensTotal: out.Usage.In + out.Usage.Out, BudgetExhausted: out.BudgetExhausted,
			Version: 1, CreatedAt: now,
		}
		if err := tx.Results().Create(ctx, result); err != nil {
			return err
		}
		rows := make([]repository.EvidenceLink, 0, len(parsed.Evidences))
		for _, pe := range parsed.Evidences {
			keys, _ := json.Marshal(pe.RawKeyText)
			hit := "n/a" // 待 copilot 上报后覆盖为 all/partial/none
			rows = append(rows, repository.EvidenceLink{
				ResultID: result.ID, FactPointSeq: pe.FactSeq, ContentSeq: pe.Seq, ContentID: pe.ContentID,
				URL: pe.Link, URLHash: pe.URLHash, URLNorm: pe.URLNorm, Domain: pe.Domain,
				Argument: pe.Argument, RawKeyTextJSON: datatypes.JSON(keys), Authority: pe.Authority,
				AuthorityBasis: pe.AuthorityBasis, Feedback: enum.FeedbackUnreviewed,
				FeedbackSource: enum.SourceModel, PageState: "unchecked", HitResult: hit,
			})
		}
		if err := tx.Evidence().CreateMany(ctx, rows); err != nil {
			return err
		}
		if err := tx.Billing().AppendCostLog(ctx, &repository.TaskCostLog{
			AnnotationTaskID: task.ID, Attempt: 0, PromptVersion: e.Prompt.Version,
			Provider: out.Provider, Model: out.Model, SearchCalls: out.SearchCalls, FetchCalls: out.FetchCalls,
			ToolCostMicros: toolCost, ModelCostMicros: 0, TokensIn: out.Usage.In, TokensOut: out.Usage.Out,
			TTFTMs: out.TTFTMs, TTAFTMs: out.TTAFTMs, TokensPerSec: ptrFloat(out.TokensPerSec),
			EstCostMicros: toolCost, CreatedAt: now,
		}); err != nil {
			return err
		}
		return tx.Tasks().SetStatus(ctx, task.ID, enum.StageConfirm, "confirm_queued")
	})
	if err != nil {
		return err
	}
	e.publish(task.OwnerID, "task.updated", map[string]any{"task_id": task.PublicID, "status": "confirm_queued"})
	return nil
}
