package service

import (
	"context"
	"math"
	"strings"
	"time"

	"msfv/internal/domain/enum"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
)

func (s *Service) requireAdmin(actor Actor) error {
	if !actor.IsAdmin() {
		return msvcErrors.New(msvcErrors.EForbidden)
	}
	return nil
}

// AdminMetrics 返回数据驾驶舱指标（06/06 §2）。
func (s *Service) AdminMetrics(ctx context.Context, actor Actor, since time.Time) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	tp, err := s.Repo.Admin().Throughput(ctx, since)
	if err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	st, err := s.Repo.Admin().Streaming(ctx, since)
	if err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	cost, err := s.Repo.Admin().Cost(ctx, since)
	if err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	parseRate := 0.0
	if tp.TasksFinished+tp.TasksFailed > 0 {
		parseRate = float64(tp.TasksFinished) / float64(tp.TasksFinished+tp.TasksFailed)
	}
	sampleRatio := 0.0
	if st.Calls > 0 {
		sampleRatio = float64(st.Samples) / float64(st.Calls)
	}
	exhaustedRatio := 0.0
	if cost.Results > 0 {
		exhaustedRatio = float64(cost.Exhausted) / float64(cost.Results)
	}
	val := func(p *float64) any {
		if p == nil {
			return nil
		}
		return *p
	}
	return map[string]any{
		"since": since,
		"throughput": map[string]any{
			"tasks_total": tp.TasksTotal, "tasks_finished": tp.TasksFinished,
			"tasks_failed": tp.TasksFailed, "tasks_blocked": tp.TasksBlocked,
			"retry_manual": tp.RetryManual, "retry_auto": tp.RetryAuto,
		},
		"streaming": map[string]any{
			"ttft_ms":        map[string]any{"p50": val(st.TTFTP50), "p95": val(st.TTFTP95)},
			"ttaft_ms":       map[string]any{"p50": val(st.TTAFTP50), "p95": val(st.TTAFTP95), "samples": st.TTaftN},
			"tokens_per_sec": map[string]any{"p50": val(st.TP50), "p95": val(st.TP95)},
			"sample_ratio":   sampleRatio,
		},
		"success": map[string]any{"model_response_rate": parseRate, "parse_rate": parseRate},
		"budget":  map[string]any{"exhausted_ratio": exhaustedRatio},
		"cost":    map[string]any{"tool_micros": cost.ToolMicros, "model_micros": cost.ModelMicros, "currency": "CNY"},
	}, nil
}

// AdminToolUsage 聚合工具调用与成本。
func (s *Service) AdminToolUsage(ctx context.Context, actor Actor, since time.Time) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	rows, err := s.Repo.Admin().ToolUsage(ctx, since)
	if err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	var calls, hits, failures, chars int64
	byKind := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		calls += r.Calls
		hits += r.CacheHits
		failures += r.Failures
		chars += r.CharsOut
		byKind = append(byKind, map[string]any{"kind": r.Kind, "calls": r.Calls, "cache_hits": r.CacheHits, "failures": r.Failures})
	}
	hitRate := 0.0
	if calls > 0 {
		hitRate = float64(hits) / float64(calls)
	}
	domains, _ := s.Repo.Admin().TopDomains(ctx, since, 10)
	top := make([]map[string]any, 0, len(domains))
	for _, d := range domains {
		top = append(top, map[string]any{"domain": d.Domain, "calls": d.Calls, "cache_hits": d.CacheHits})
	}
	rag, _ := s.Repo.Admin().RAGLevels(ctx, since)
	cost, _ := s.Repo.Admin().Cost(ctx, since)
	return map[string]any{
		"since":   since,
		"totals":  map[string]any{"calls": calls, "cache_hits": hits, "cache_hit_rate": hitRate, "failures": failures, "chars_out": chars},
		"by_kind": byKind, "top_domains": top, "rag": rag,
		"cost": map[string]any{
			"tool_micros": cost.ToolMicros, "model_micros": cost.ModelMicros,
			"total_micros": cost.ToolMicros + cost.ModelMicros, "currency": "CNY",
		},
		"rates": map[string]any{"web_search_per_call": s.Cfg.ToolSearchPrice, "web_fetch_per_call": s.Cfg.ToolFetchPrice},
	}, nil
}

// AdminToolCalls 返回工具调用明细。
func (s *Service) AdminToolCalls(ctx context.Context, actor Actor, taskID, kind, domain string, cursor int64, limit int) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.Repo.Admin().ToolCalls(ctx, taskID, kind, domain, cursor, limit+1)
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
			"id": r.ID, "kind": r.Kind, "target": r.Target, "domain": r.Domain,
			"from_cache": r.FromCache, "result_count": r.ResultCount, "chars_out": r.CharsOut,
			"latency_ms": r.LatencyMs, "rag_level": r.RAGLevel, "error_code": r.ErrorCode,
			"created_at": r.CreatedAt.UTC(),
		})
	}
	return map[string]any{"items": items, "next_cursor": cursorOrNil(next), "total": nil}, nil
}

// AdminModelCalls 返回流式调用明细。
func (s *Service) AdminModelCalls(ctx context.Context, actor Actor, taskID, provider, model, pv string, turn *int, cursor int64, limit int) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.Repo.Admin().ModelCalls(ctx, taskID, provider, model, pv, turn, cursor, limit+1)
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
			"id": r.ID, "turn_index": r.TurnIndex, "provider": r.Provider, "model": r.Model,
			"protocol": r.Protocol, "prompt_version": r.PromptVersion, "server_version": r.ServerVersion,
			"status_code": r.StatusCode, "ttft_ms": r.TTFTMs, "ttaft_ms": r.TTAFTMs,
			"tokens_per_sec": r.TokensPerSec, "latency_ms": r.LatencyMs, "tokens_in": r.TokensIn,
			"tokens_cached": r.TokensCached, "tokens_out": r.TokensOut, "error_code": r.ErrorCode,
			"response_digest": r.ResponseDigest, "created_at": r.CreatedAt.UTC(),
		})
	}
	return map[string]any{"items": items, "next_cursor": cursorOrNil(next), "total": nil}, nil
}

// AdminCostSummary 按归因维度聚合成本。
func (s *Service) AdminCostSummary(ctx context.Context, actor Actor, since time.Time) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	groups, err := s.Repo.Admin().CostGroups(ctx, since)
	if err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	out := make([]map[string]any, 0, len(groups))
	for _, g := range groups {
		out = append(out, map[string]any{
			"provider": g.Provider, "model": g.Model, "prompt_version": g.PromptVersion,
			"server_version": g.ServerVersion, "annotation_tasks": g.AnnotationTasks,
			"tool_micros": g.ToolMicros, "model_micros": g.ModelMicros,
			"p50_cost_micros": g.P50Cost, "p90_cost_micros": g.P90Cost, "p99_cost_micros": g.P99Cost,
		})
	}
	return map[string]any{"since": since, "groups": out}, nil
}

func cursorOrNil(v int64) any {
	if v <= 0 {
		return nil
	}
	return v
}

var _ = strings.TrimSpace
var _ = math.Floor
var _ = enum.RoleAdmin
var _ = repository.User{}
