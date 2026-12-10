package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gorm.io/datatypes"

	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
)

func jsonBytes(v any) datatypes.JSON { raw, _ := json.Marshal(v); return datatypes.JSON(raw) }

// AdminDomainRules 列出域名规则。
func (s *Service) AdminDomainRules(ctx context.Context, actor Actor, kind, status string, cursor int64, limit int) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.Repo.Admin().DomainRules(ctx, kind, status, cursor, limit)
	if err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	items := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		items = append(items, map[string]any{
			"id": r.ID, "domain": r.Domain, "kind": r.Kind, "source": r.Source,
			"sample_count": r.SampleCount, "unrelated_ratio": r.UnrelatedRatio,
			"status": r.Status, "updated_at": r.UpdatedAt.UTC(),
		})
	}
	return map[string]any{"items": items, "next_cursor": nil, "total": nil}, nil
}

// AdminPatchDomainRule 修改域名规则。
func (s *Service) AdminPatchDomainRule(ctx context.Context, actor Actor, id int64, kind, reason string) error {
	if err := s.requireAdmin(actor); err != nil {
		return err
	}
	switch kind {
	case "black", "white", "observe":
	default:
		return msvcErrors.New(msvcErrors.EValidation).WithField("kind", "必须为 black / white / observe")
	}
	row, err := s.Repo.Admin().DomainRuleByID(ctx, id)
	if err != nil {
		return msvcErrors.New(msvcErrors.ENotFound)
	}
	row.Kind = kind
	row.UpdatedBy = &actor.UserID
	if err := s.Repo.Admin().UpsertDomainRule(ctx, row); err != nil {
		return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return s.Repo.AddAudit(ctx, &repository.AuditLog{
		ActorType: "admin", ActorID: actor.PublicID, Action: "domain_rule_patch",
		Target: "domain:" + row.Domain, DetailJSON: jsonBytes(map[string]any{"kind": kind, "reason": reason}),
		CreatedAt: s.now(),
	})
}

// AdminFetchCache 返回 L1 缓存统计。
func (s *Service) AdminFetchCache(ctx context.Context, actor Actor) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	return map[string]any{
		"fetch":  map[string]any{"entries": countKeys(ctx, s, "fetch:*")},
		"search": map[string]any{"entries": countKeys(ctx, s, "search:*")},
	}, nil
}

func countKeys(ctx context.Context, s *Service, pattern string) int64 {
	var n int64
	iter := s.Repo.Redis.Scan(ctx, 0, pattern, 500).Iterator()
	for iter.Next(ctx) {
		n++
		if n >= 10000 {
			break
		}
	}
	return n
}

// AdminDeleteFetchCache 删除指定 URL 的 L1 缓存。
func (s *Service) AdminDeleteFetchCache(ctx context.Context, actor Actor, urlHash string) error {
	if err := s.requireAdmin(actor); err != nil {
		return err
	}
	if err := s.Repo.Redis.Del(ctx, "fetch:"+urlHash).Err(); err != nil {
		return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return s.Repo.AddAudit(ctx, &repository.AuditLog{
		ActorType: "admin", ActorID: actor.PublicID, Action: "fetch_cache_delete",
		Target: "url_hash:" + urlHash, CreatedAt: s.now(),
	})
}

var budgetDefaults = map[string]int{"max_search_per_task": 3, "max_fetch_per_task": 12, "fetch_text_max_chars": 8000, "max_tokens_per_task": 32768}

// AdminBudget 读取单任务预算配置。
func (s *Service) AdminBudget(ctx context.Context, actor Actor) (dto.BudgetView, error) {
	if err := s.requireAdmin(actor); err != nil {
		return dto.BudgetView{}, err
	}
	get := func(key string) int {
		raw, err := s.Repo.Configs().Get(ctx, key)
		if err != nil {
			return budgetDefaults[key]
		}
		var n int
		if json.Unmarshal(raw, &n) != nil {
			return budgetDefaults[key]
		}
		return n
	}
	return dto.BudgetView{
		Rigor: "full", MaxSearchPerTask: get("max_search_per_task"), MaxFetchPerTask: get("max_fetch_per_task"),
		FetchTextMaxChars: get("fetch_text_max_chars"), MaxTokensPerTask: get("max_tokens_per_task"),
	}, nil
}

// AdminPatchBudget 修改预算（带上下限）。
func (s *Service) AdminPatchBudget(ctx context.Context, actor Actor, in dto.UpdateBudgetRequest) (dto.BudgetView, error) {
	if err := s.requireAdmin(actor); err != nil {
		return dto.BudgetView{}, err
	}
	checks := []struct {
		key      string
		val      int
		min, max int
	}{
		{"max_search_per_task", in.MaxSearchPerTask, 1, 10},
		{"max_fetch_per_task", in.MaxFetchPerTask, 1, 20},
		{"fetch_text_max_chars", in.FetchTextMaxChars, 2000, 20000},
		{"max_tokens_per_task", in.MaxTokensPerTask, 8192, 131072},
	}
	for _, c := range checks {
		if c.val < c.min || c.val > c.max {
			return dto.BudgetView{}, msvcErrors.New(msvcErrors.EValidation).WithField(c.key, fmt.Sprintf("范围 %d–%d", c.min, c.max))
		}
	}
	for _, c := range checks {
		raw, _ := json.Marshal(c.val)
		if err := s.Repo.Configs().Set(ctx, c.key, datatypes.JSON(raw), &actor.UserID); err != nil {
			return dto.BudgetView{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
		}
	}
	_ = s.Repo.AddAudit(ctx, &repository.AuditLog{
		ActorType: "admin", ActorID: actor.PublicID, Action: "task_budget_patch",
		Target: "task_budget", DetailJSON: jsonBytes(in), CreatedAt: s.now(),
	})
	return dto.BudgetView{Rigor: in.Rigor, MaxSearchPerTask: in.MaxSearchPerTask, MaxFetchPerTask: in.MaxFetchPerTask,
		FetchTextMaxChars: in.FetchTextMaxChars, MaxTokensPerTask: in.MaxTokensPerTask}, nil
}

// AdminAudit 查询审计。
func (s *Service) AdminAudit(ctx context.Context, actor Actor, action, actorID string, cursor int64, limit int) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.Repo.Admin().AuditLogs(ctx, action, actorID, cursor, limit+1)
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
			"id": r.ID, "actor_type": r.ActorType, "actor_id": r.ActorID, "action": r.Action,
			"target": r.Target, "detail": r.DetailJSON, "ip_hash": maskHash(r.IPHash), "created_at": r.CreatedAt.UTC(),
		})
	}
	return map[string]any{"items": items, "next_cursor": cursorOrNil(next), "total": nil}, nil
}

func (s *Service) configBool(ctx context.Context, key string) bool {
	raw, err := s.Repo.Configs().Get(ctx, key)
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(raw)) == "true"
}
