package repository

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// Admin 是管理端的聚合查询（复杂聚合允许原生 SQL，02 §4.3）。
type Admin struct{ db *gorm.DB }

// Admin 返回管理端数据访问。
func (r *Repository) Admin() *Admin { return &Admin{db: r.DB} }

// ThroughputRow 是窗口内任务吞吐。
type ThroughputRow struct {
	TasksTotal    int64 `gorm:"column:tasks_total"`
	TasksFinished int64 `gorm:"column:tasks_finished"`
	TasksFailed   int64 `gorm:"column:tasks_failed"`
	TasksBlocked  int64 `gorm:"column:tasks_blocked"`
	RetryManual   int64 `gorm:"column:retry_manual"`
	RetryAuto     int64 `gorm:"column:retry_auto"`
}

// Throughput 统计窗口内的任务吞吐。
func (a *Admin) Throughput(ctx context.Context, since time.Time) (ThroughputRow, error) {
	var row ThroughputRow
	err := a.db.WithContext(ctx).Raw(`
SELECT COUNT(*) AS tasks_total,
       COUNT(*) FILTER (WHERE status = 'finish') AS tasks_finished,
       COUNT(*) FILTER (WHERE status = 'verify_failed') AS tasks_failed,
       COUNT(*) FILTER (WHERE status = 'verify_blocked') AS tasks_blocked,
       COALESCE(SUM(manual_retry_count),0) AS retry_manual,
       COALESCE(SUM(retry_count),0) AS retry_auto
FROM annotation_tasks WHERE deleted_at IS NULL AND created_at >= ?`, since).Scan(&row).Error
	return row, err
}

// StreamRow 是流式性能分位数。
type StreamRow struct {
	TTFTP50  *float64 `gorm:"column:ttft_p50"`
	TTFTP95  *float64 `gorm:"column:ttft_p95"`
	TTAFTP50 *float64 `gorm:"column:ttaft_p50"`
	TTAFTP95 *float64 `gorm:"column:ttaft_p95"`
	TTaftN   int64    `gorm:"column:ttaft_samples"`
	TP50     *float64 `gorm:"column:tps_p50"`
	TP95     *float64 `gorm:"column:tps_p95"`
	Calls    int64    `gorm:"column:calls"`
	Samples  int64    `gorm:"column:samples"`
}

// Streaming 统计模型调用的 TTFT / TTAFT / token/s。
func (a *Admin) Streaming(ctx context.Context, since time.Time) (StreamRow, error) {
	var row StreamRow
	err := a.db.WithContext(ctx).Raw(`
SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY ttft_ms) AS ttft_p50,
       percentile_cont(0.95) WITHIN GROUP (ORDER BY ttft_ms) AS ttft_p95,
       percentile_cont(0.5) WITHIN GROUP (ORDER BY ttaft_ms) AS ttaft_p50,
       percentile_cont(0.95) WITHIN GROUP (ORDER BY ttaft_ms) AS ttaft_p95,
       COUNT(ttaft_ms) AS ttaft_samples,
       percentile_cont(0.5) WITHIN GROUP (ORDER BY tokens_per_sec) AS tps_p50,
       percentile_cont(0.95) WITHIN GROUP (ORDER BY tokens_per_sec) AS tps_p95,
       COUNT(*) AS calls,
       COUNT(ttft_ms) AS samples
FROM model_call_logs WHERE created_at >= ?`, since).Scan(&row).Error
	return row, err
}

// CostRow 是工具 / 模型成本合计。
type CostRow struct {
	ToolMicros  int64 `gorm:"column:tool_micros"`
	ModelMicros int64 `gorm:"column:model_micros"`
	Exhausted   int64 `gorm:"column:exhausted"`
	Results     int64 `gorm:"column:results"`
}

// Cost 统计窗口内成本与预算触顶。
func (a *Admin) Cost(ctx context.Context, since time.Time) (CostRow, error) {
	var row CostRow
	if err := a.db.WithContext(ctx).Raw(`
SELECT COALESCE(SUM(tool_cost_micros),0) AS tool_micros,
       COALESCE(SUM(model_cost_micros),0) AS model_micros
FROM task_cost_logs WHERE created_at >= ?`, since).Scan(&row).Error; err != nil {
		return row, err
	}
	return row, a.db.WithContext(ctx).Raw(`
SELECT COUNT(*) FILTER (WHERE budget_exhausted) AS exhausted, COUNT(*) AS results
FROM verify_results WHERE deleted_at IS NULL AND created_at >= ?`, since).Scan(&row).Error
}

// ListUsers 分页搜索用户。
func (a *Admin) ListUsers(ctx context.Context, q, authority, role, status string, cursor int64, limit int) ([]User, error) {
	db := a.db.WithContext(ctx).Model(&User{}).Order("id DESC").Limit(limit)
	if cursor > 0 {
		db = db.Where("id < ?", cursor)
	}
	if q != "" {
		db = db.Where("email ILIKE ? OR public_id = ?", "%"+q+"%", q)
	}
	if authority != "" {
		db = db.Where("authority = ?", authority)
	}
	if role != "" {
		db = db.Where("role = ?", role)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	var out []User
	return out, db.Find(&out).Error
}

// UserConsumeSum 返回近 N 天消费积分。
func (a *Admin) UserConsumeSum(ctx context.Context, userID int64, days int) (int64, error) {
	var row struct{ Sum int64 }
	err := a.db.WithContext(ctx).Model(&CreditLedger{}).
		Select("COALESCE(SUM(-delta),0) AS sum").
		Where("user_id = ? AND type = 'consume' AND created_at >= ?", userID, time.Now().UTC().AddDate(0, 0, -days)).
		Scan(&row).Error
	return row.Sum, err
}

// UserKeyCount 统计用户 Key 数。
func (a *Admin) UserKeyCount(ctx context.Context, userID int64) (int64, error) {
	var n int64
	err := a.db.WithContext(ctx).Model(&APIKey{}).Where("user_id = ?", userID).Count(&n).Error
	return n, err
}

// RecentBatches 返回用户最近的批次。
func (a *Admin) RecentBatches(ctx context.Context, userID int64, limit int) ([]AnnotationBatch, error) {
	var out []AnnotationBatch
	err := a.db.WithContext(ctx).Where("owner_id = ?", userID).Order("created_at DESC").Limit(limit).Find(&out).Error
	return out, err
}

// UpdateUser 更新用户治理字段。
func (a *Admin) UpdateUser(ctx context.Context, id int64, fields map[string]any) error {
	fields["updated_at"] = time.Now().UTC()
	return a.db.WithContext(ctx).Model(&User{}).Where("id = ?", id).Updates(fields).Error
}

// LedgerSum 返回全部流水 delta 之和。
func (a *Admin) LedgerSum(ctx context.Context, until time.Time) (int64, error) {
	var row struct{ Sum int64 }
	err := a.db.WithContext(ctx).Model(&CreditLedger{}).
		Select("COALESCE(SUM(delta),0) AS sum").Where("created_at < ?", until).Scan(&row).Error
	return row.Sum, err
}

// UsersBalanceSum 返回用户余额之和。
func (a *Admin) UsersBalanceSum(ctx context.Context) (int64, error) {
	var row struct{ Sum int64 }
	err := a.db.WithContext(ctx).Model(&User{}).Select("COALESCE(SUM(credit_balance),0) AS sum").Scan(&row).Error
	return row.Sum, err
}

// ConsumeCount 返回指定日期消费记录数。
func (a *Admin) ConsumeCount(ctx context.Context, day time.Time) (int64, error) {
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	var n int64
	err := a.db.WithContext(ctx).Model(&ConsumeRecord{}).
		Where("created_at >= ? AND created_at < ?", start, start.Add(24*time.Hour)).Count(&n).Error
	return n, err
}
