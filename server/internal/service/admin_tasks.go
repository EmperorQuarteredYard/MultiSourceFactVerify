package service

import (
	"context"
	"encoding/json"
	"fmt"

	"gorm.io/datatypes"

	"msfv/internal/domain/enum"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
)

// AdminProviderQuota 返回通道额度（读最近快照；无数据时为空状态）。
func (s *Service) AdminProviderQuota(ctx context.Context, actor Actor) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	snaps, _ := s.Repo.ProviderQuotas(ctx)
	windows := map[string]any{"rolling": nil, "weekly": nil, "monthly": nil}
	worst := 0.0
	for _, snap := range snaps {
		var resetsAt any
		if snap.ResetsAt != nil {
			resetsAt = snap.ResetsAt.UTC()
		}
		windows[snap.WindowKind] = map[string]any{
			"kind": snap.WindowKind, "percent": snap.Percent, "status": snap.Status, "resets_at": resetsAt,
		}
		if snap.Percent > worst {
			worst = snap.Percent
		}
	}
	fallback := s.configBool(ctx, "fallback_active")
	return map[string]any{
		"provider": "opencode-go", "model": s.Cfg.OpenCodeModel, "worst_percent": worst,
		"windows": windows, "source": "api", "stale": len(snaps) == 0,
		"concurrency_policy": "normal",
		"fallback":           map[string]any{"active": fallback, "manual_override": fallback},
	}, nil
}

// AdminSetFallback 手动切换备用通道。
func (s *Service) AdminSetFallback(ctx context.Context, actor Actor, enable bool, reason string) error {
	if err := s.requireAdmin(actor); err != nil {
		return err
	}
	raw, _ := json.Marshal(enable)
	if err := s.Repo.Configs().Set(ctx, "fallback_active", datatypes.JSON(raw), &actor.UserID); err != nil {
		return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return s.Repo.AddAudit(ctx, &repository.AuditLog{
		ActorType: "admin", ActorID: actor.PublicID, Action: "provider_fallback",
		Target: fmt.Sprintf("enable:%t", enable), DetailJSON: jsonBytes(map[string]any{"reason": reason}),
		CreatedAt: s.now(),
	})
}

// AdminBatches 跨用户批次列表。
func (s *Service) AdminBatches(ctx context.Context, actor Actor, userID int64, stage string, cursor int64, limit int) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.Repo.Admin().ListAllBatches(ctx, userID, stage, cursor, limit+1)
	if err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	next := int64(0)
	if len(rows) > limit {
		rows = rows[:limit]
		next = rows[len(rows)-1].ID
	}
	items := make([]map[string]any, 0, len(rows))
	for _, b := range rows {
		ownerID := fmt.Sprint(b.OwnerID)
		if u, err := s.Repo.Users().ByID(ctx, b.OwnerID); err == nil {
			ownerID = u.PublicID
		}
		items = append(items, map[string]any{
			"batch_id": b.BatchID, "batch_name": b.BatchName, "stage": b.Stage, "rigor": b.Rigor,
			"owner_id": ownerID, "total_tasks": b.TotalTasks, "created_at": b.CreatedAt.UTC(),
		})
	}
	return map[string]any{"items": items, "next_cursor": cursorOrNil(next), "total": nil}, nil
}

// AdminTasks 管理端任务列表（支持域名与预算触顶筛选）。
func (s *Service) AdminTasks(ctx context.Context, actor Actor, batchID, status, adoption string, budgetExhausted *bool, domain string, cursor int64, limit int) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.Repo.Admin().ListAllTasks(ctx, batchID, status, adoption, budgetExhausted, domain, cursor, limit+1)
	if err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	next := int64(0)
	if len(rows) > limit {
		rows = rows[:limit]
		next = rows[len(rows)-1].ID
	}
	items := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		items = append(items, map[string]any{
			"task_id": r.PublicID, "batch_id": r.BatchID, "fact_id": r.FactID, "owner_id": r.OwnerPublicID,
			"status": r.Status, "stage": r.Stage, "adoption_status": r.AdoptionStatus,
			"budget_exhausted": r.BudgetExhausted, "updated_at": r.UpdatedAt.UTC(),
		})
	}
	return map[string]any{"items": items, "next_cursor": cursorOrNil(next), "total": nil}, nil
}

// AdminTaskDetail 管理端全量视图：含 argument、provider、prompt_version、流式指标与成本。
func (s *Service) AdminTaskDetail(ctx context.Context, actor Actor, taskID string) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	task, err := s.Repo.Tasks().ByPublicID(ctx, taskID)
	if err != nil {
		return nil, msvcErrors.New(msvcErrors.ENotFound)
	}
	res, err := s.Repo.Results().Current(ctx, task.ID)
	if err != nil {
		return nil, msvcErrors.New(msvcErrors.ENotFound)
	}
	evidence, _ := s.Repo.Evidence().ByResult(ctx, res.ID)
	evItems := make([]map[string]any, 0, len(evidence))
	for _, e := range evidence {
		evItems = append(evItems, map[string]any{
			"content_id": e.ContentID, "link": e.URL, "argument": e.Argument,
			"raw_key_text": e.RawKeyTextJSON, "authority": e.Authority, "authority_basis": e.AuthorityBasis,
			"feedback": e.Feedback, "feedback_source": e.FeedbackSource,
			"page_state": e.PageState, "hit_result": e.HitResult,
		})
	}
	versions, _ := s.Repo.Results().ListByTask(ctx, task.ID)
	verItems := make([]map[string]any, 0, len(versions))
	for _, v := range versions {
		pid := v.PublicID
		if v.Attempt == 0 {
			pid = task.PublicID // 当前版本对外用任务 id（与用户端版本列表一致）
		}
		verItems = append(verItems, map[string]any{"task_id": pid, "attempt": v.Attempt, "current": v.Attempt == 0})
	}
	calls, _ := s.Repo.Admin().ModelCalls(ctx, task.PublicID, "", "", "", nil, 0, 50)
	toolCalls, _ := s.Repo.Admin().ToolCalls(ctx, fmt.Sprint(task.ID), "", "", 0, 50)
	cost, _ := s.Repo.Admin().CostForTask(ctx, task.ID)
	costView := map[string]any{"tool_cost_micros": int64(0), "model_cost_micros": int64(0), "total_micros": int64(0)}
	if cost != nil {
		costView = map[string]any{
			"tool_cost_micros": cost.ToolCostMicros, "model_cost_micros": cost.ModelCostMicros,
			"total_micros": cost.EstCostMicros,
		}
	}
	return map[string]any{
		"task_id": task.PublicID, "batch_id": task.BatchID, "fact_id": task.FactID,
		"row_seq": task.RowSeq, "task_text": task.TaskText, "stage": task.Stage, "status": task.Status,
		"attempt": res.Attempt, "version": res.Version, "adoption_status": res.AdoptionStatus,
		"rewritten_claim": res.RewrittenClaim, "explanation": res.Explanation,
		"provider": res.Provider, "model": res.Model, "prompt_version": res.PromptVersion,
		"rigor": res.Rigor, "raw_response": res.RawResponse,
		"resources": map[string]any{
			"search_calls": res.SearchCalls, "fetch_calls": res.FetchCalls,
			"tokens_total": res.TokensTotal, "budget_exhausted": res.BudgetExhausted,
		},
		"stream_metrics": map[string]any{
			"ttft_ms": res.TTFTMs, "ttaft_ms": res.TTAFTMs, "tokens_per_sec": res.TokensPerSec,
			"duration_ms": res.DurationMs,
		},
		"evidence_links": evItems, "versions": verItems,
		"model_calls": len(calls), "tool_calls": len(toolCalls),
		"cost": costView,
	}, nil
}

var _ = enum.RoleAdmin
