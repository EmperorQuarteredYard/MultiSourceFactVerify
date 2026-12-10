package repository

import (
	"context"
	"time"
)

// ToolUsageRow 是工具使用聚合。
type ToolUsageRow struct {
	Kind      string
	Calls     int64
	CacheHits int64
	Failures  int64
	CharsOut  int64
}

// ToolUsage 按 kind 聚合工具调用。
func (a *Admin) ToolUsage(ctx context.Context, since time.Time) ([]ToolUsageRow, error) {
	var out []ToolUsageRow
	err := a.db.WithContext(ctx).Raw(`
SELECT kind, COUNT(*) AS calls,
       COUNT(*) FILTER (WHERE from_cache) AS cache_hits,
       COUNT(*) FILTER (WHERE error_code IS NOT NULL) AS failures,
       COALESCE(SUM(chars_out),0) AS chars_out
FROM tool_call_logs WHERE created_at >= ?
GROUP BY kind ORDER BY calls DESC`, since).Scan(&out).Error
	return out, err
}

// TopDomains 返回抓取域名分布。
func (a *Admin) TopDomains(ctx context.Context, since time.Time, limit int) ([]struct {
	Domain    string
	Calls     int64
	CacheHits int64
}, error) {
	var out []struct {
		Domain    string
		Calls     int64
		CacheHits int64
	}
	err := a.db.WithContext(ctx).Raw(`
SELECT domain, COUNT(*) AS calls, COUNT(*) FILTER (WHERE from_cache) AS cache_hits
FROM tool_call_logs WHERE created_at >= ? AND domain <> ''
GROUP BY domain ORDER BY calls DESC LIMIT ?`, since, limit).Scan(&out).Error
	return out, err
}

// RAGLevels 返回缓存层级分布。
func (a *Admin) RAGLevels(ctx context.Context, since time.Time) (map[string]int64, error) {
	var rows []struct {
		Level string
		N     int64
	}
	err := a.db.WithContext(ctx).Raw(`
SELECT COALESCE(rag_level,'miss') AS level, COUNT(*) AS n FROM tool_call_logs
WHERE created_at >= ? GROUP BY level`, since).Scan(&rows).Error
	out := map[string]int64{"l1": 0, "l2": 0, "l3": 0, "miss": 0}
	for _, r := range rows {
		out[r.Level] = r.N
	}
	return out, err
}

// ToolCalls 查询工具调用明细。
func (a *Admin) ToolCalls(ctx context.Context, taskID, kind, domain string, cursor int64, limit int) ([]ToolCallLog, error) {
	db := a.db.WithContext(ctx).Order("id DESC").Limit(limit)
	if cursor > 0 {
		db = db.Where("id < ?", cursor)
	}
	if taskID != "" {
		db = db.Where("annotation_task_id IN (SELECT id FROM annotation_tasks WHERE public_id = ?)", taskID)
	}
	if kind != "" {
		db = db.Where("kind = ?", kind)
	}
	if domain != "" {
		db = db.Where("domain = ?", domain)
	}
	var out []ToolCallLog
	return out, db.Find(&out).Error
}

// ModelCalls 查询模型调用明细。
func (a *Admin) ModelCalls(ctx context.Context, taskID, provider, model, promptVersion string, turn *int, cursor int64, limit int) ([]ModelCallLog, error) {
	db := a.db.WithContext(ctx).Order("id DESC").Limit(limit)
	if cursor > 0 {
		db = db.Where("id < ?", cursor)
	}
	if taskID != "" {
		db = db.Where("annotation_task_id IN (SELECT id FROM annotation_tasks WHERE public_id = ?)", taskID)
	}
	if provider != "" {
		db = db.Where("provider = ?", provider)
	}
	if model != "" {
		db = db.Where("model = ?", model)
	}
	if promptVersion != "" {
		db = db.Where("prompt_version = ?", promptVersion)
	}
	if turn != nil {
		db = db.Where("turn_index = ?", *turn)
	}
	var out []ModelCallLog
	return out, db.Find(&out).Error
}

// CostGroup 是按归因维度聚合的成本。
type CostGroup struct {
	Provider        string
	Model           string
	PromptVersion   string
	ServerVersion   string
	AnnotationTasks int64
	ToolMicros      int64
	ModelMicros     int64
	P50Cost         *float64
	P90Cost         *float64
	P99Cost         *float64
}

// CostGroups 按 provider/model/prompt_version/server_version 聚合。
func (a *Admin) CostGroups(ctx context.Context, since time.Time) ([]CostGroup, error) {
	var out []CostGroup
	err := a.db.WithContext(ctx).Raw(`
SELECT provider, model, prompt_version, '' AS server_version,
       COUNT(DISTINCT annotation_task_id) AS annotation_tasks,
       COALESCE(SUM(tool_cost_micros),0) AS tool_micros,
       COALESCE(SUM(model_cost_micros),0) AS model_micros,
       percentile_cont(0.5) WITHIN GROUP (ORDER BY est_cost_micros) AS p50_cost,
       percentile_cont(0.9) WITHIN GROUP (ORDER BY est_cost_micros) AS p90_cost,
       percentile_cont(0.99) WITHIN GROUP (ORDER BY est_cost_micros) AS p99_cost
FROM task_cost_logs WHERE created_at >= ?
GROUP BY provider, model, prompt_version
ORDER BY annotation_tasks DESC`, since).Scan(&out).Error
	return out, err
}

// PromptVersions 列出提示词版本。
func (a *Admin) PromptVersions(ctx context.Context, status string, cursor int64, limit int) ([]PromptVersion, error) {
	db := a.db.WithContext(ctx).Order("id DESC").Limit(limit)
	if cursor > 0 {
		db = db.Where("id < ?", cursor)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	var out []PromptVersion
	return out, db.Find(&out).Error
}

// PromptByID 按内部 id 读取。
func (a *Admin) PromptByID(ctx context.Context, id int64) (*PromptVersion, error) {
	var m PromptVersion
	if err := a.db.WithContext(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// UpdatePrompt 更新草稿字段。
func (a *Admin) UpdatePrompt(ctx context.Context, id int64, fields map[string]any) error {
	return a.db.WithContext(ctx).Model(&PromptVersion{}).Where("id = ?", id).Updates(fields).Error
}

// ActivatePrompt 激活版本：旧 active 转 archived。
func (a *Admin) ActivatePrompt(ctx context.Context, id int64) error {
	if err := a.db.WithContext(ctx).Model(&PromptVersion{}).Where("status = 'active'").Update("status", "archived").Error; err != nil {
		return err
	}
	return a.db.WithContext(ctx).Model(&PromptVersion{}).Where("id = ?", id).Update("status", "active").Error
}

// DomainRules 列出域名规则。
func (a *Admin) DomainRules(ctx context.Context, kind, status string, cursor int64, limit int) ([]DomainRule, error) {
	db := a.db.WithContext(ctx).Order("unrelated_ratio DESC").Limit(limit)
	if cursor > 0 {
		db = db.Where("id < ?", cursor)
	}
	if kind != "" {
		db = db.Where("kind = ?", kind)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	var out []DomainRule
	return out, db.Find(&out).Error
}

// UpsertDomainRule 创建或更新域名规则。
func (a *Admin) UpsertDomainRule(ctx context.Context, m *DomainRule) error {
	return a.db.WithContext(ctx).Save(m).Error
}

// InviteCodes 列出邀请码。
func (a *Admin) InviteCodes(ctx context.Context, status string, cursor int64, limit int) ([]InviteCode, error) {
	db := a.db.WithContext(ctx).Order("id DESC").Limit(limit)
	if cursor > 0 {
		db = db.Where("id < ?", cursor)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	var out []InviteCode
	return out, db.Find(&out).Error
}

// UpdateInviteStatus 更新邀请码状态。
func (a *Admin) UpdateInviteStatus(ctx context.Context, id int64, status string) (int64, error) {
	res := a.db.WithContext(ctx).Model(&InviteCode{}).Where("id = ?", id).Update("status", status)
	return res.RowsAffected, res.Error
}

// AuditLogs 查询审计。
func (a *Admin) AuditLogs(ctx context.Context, action, actorID string, cursor int64, limit int) ([]AuditLog, error) {
	db := a.db.WithContext(ctx).Order("id DESC").Limit(limit)
	if cursor > 0 {
		db = db.Where("id < ?", cursor)
	}
	if action != "" {
		db = db.Where("action = ?", action)
	}
	if actorID != "" {
		db = db.Where("actor_id = ?", actorID)
	}
	var out []AuditLog
	return out, db.Find(&out).Error
}

// RiskEvents 查询注册风控事件。
func (a *Admin) RiskEvents(ctx context.Context, result, domain string, limit int) ([]SignupRiskEvent, error) {
	db := a.db.WithContext(ctx).Order("id DESC").Limit(limit)
	if result != "" {
		db = db.Where("result = ?", result)
	}
	if domain != "" {
		db = db.Where("email_domain = ?", domain)
	}
	var out []SignupRiskEvent
	return out, db.Find(&out).Error
}

// SystemConfigGet 读取配置 JSON。
func (a *Admin) SystemConfigGet(ctx context.Context, key string) (string, error) {
	var m SystemConfig
	if err := a.db.WithContext(ctx).Where("key = ?", key).First(&m).Error; err != nil {
		return "", err
	}
	return string(m.ValueJSON), nil
}

// ListAllBatches 管理端跨用户批次列表。
func (a *Admin) ListAllBatches(ctx context.Context, userID int64, stage string, cursor int64, limit int) ([]AnnotationBatch, error) {
	db := a.db.WithContext(ctx).Order("id DESC").Limit(limit)
	if cursor > 0 {
		db = db.Where("id < ?", cursor)
	}
	if userID > 0 {
		db = db.Where("owner_id = ?", userID)
	}
	if stage != "" {
		db = db.Where("stage = ?", stage)
	}
	var out []AnnotationBatch
	return out, db.Find(&out).Error
}

// AdminTaskRow 是管理端任务列表行。
type AdminTaskRow struct {
	AnnotationTask
	OwnerPublicID   string  `gorm:"column:owner_public_id"`
	AdoptionStatus  *string `gorm:"column:adoption_status"`
	BudgetExhausted bool    `gorm:"column:budget_exhausted"`
}

// ListAllTasks 管理端任务筛选。
func (a *Admin) ListAllTasks(ctx context.Context, batchID, status, adoption string, budgetExhausted *bool, domain string, cursor int64, limit int) ([]AdminTaskRow, error) {
	db := a.db.WithContext(ctx).Table("annotation_tasks t").
		Select(`t.*, u.public_id AS owner_public_id, r.adoption_status, r.budget_exhausted`).
		Joins("LEFT JOIN users u ON u.id = t.owner_id").
		Joins("LEFT JOIN verify_results r ON r.annotation_task_id = t.id AND r.attempt = 0 AND r.deleted_at IS NULL").
		Where("t.deleted_at IS NULL").Order("t.id DESC").Limit(limit)
	if cursor > 0 {
		db = db.Where("t.id < ?", cursor)
	}
	if batchID != "" {
		db = db.Where("t.batch_id = ?", batchID)
	}
	if status != "" {
		db = db.Where("t.status = ?", status)
	}
	if adoption != "" {
		db = db.Where("r.adoption_status = ?", adoption)
	}
	if budgetExhausted != nil {
		db = db.Where("r.budget_exhausted = ?", *budgetExhausted)
	}
	if domain != "" {
		db = db.Where(`EXISTS (SELECT 1 FROM evidence_links e WHERE e.result_id = r.id AND e.domain = ?)`, domain)
	}
	var out []AdminTaskRow
	return out, db.Scan(&out).Error
}

// MissingCharge 返回指定日期产生了成本但没有扣费记录的任务 id。
func (a *Admin) MissingCharge(ctx context.Context, day time.Time) ([]int64, error) {
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	var ids []int64
	err := a.db.WithContext(ctx).Raw(`
SELECT DISTINCT c.annotation_task_id FROM task_cost_logs c
LEFT JOIN consume_records r ON r.annotation_task_id = c.annotation_task_id AND r.attempt = c.attempt
WHERE c.created_at >= ? AND c.created_at < ? AND r.id IS NULL`, start, start.Add(24*time.Hour)).Scan(&ids).Error
	return ids, err
}

// PromptByVersion 按版本串读取。
func (a *Admin) PromptByVersion(ctx context.Context, version string) (*PromptVersion, error) {
	var m PromptVersion
	if err := a.db.WithContext(ctx).Where("version = ?", version).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// CountPromptsToday 统计当日创建的提示词版本数（生成 pv_yyyymmdd_n）。
func (a *Admin) CountPromptsToday(ctx context.Context, prefix string) (int64, error) {
	var n int64
	err := a.db.WithContext(ctx).Model(&PromptVersion{}).Where("version LIKE ?", prefix+"%").Count(&n).Error
	return n, err
}

// DomainRuleByID 按 id 读取。
func (a *Admin) DomainRuleByID(ctx context.Context, id int64) (*DomainRule, error) {
	var m DomainRule
	if err := a.db.WithContext(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// CostForTask 读取任务最新成本日志。
func (a *Admin) CostForTask(ctx context.Context, taskID int64) (*TaskCostLog, error) {
	var m TaskCostLog
	if err := a.db.WithContext(ctx).Where("annotation_task_id = ?", taskID).Order("id DESC").First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}
