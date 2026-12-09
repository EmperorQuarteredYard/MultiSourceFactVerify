package repository

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// RetryQuotas 是用户级重试配额（PG 为权威）。
type RetryQuotas struct{ db *gorm.DB }

func (r *Repository) RetryQuotas() *RetryQuotas { return &RetryQuotas{db: r.DB} }
func (t *Tx) RetryQuotas() *RetryQuotas         { return &RetryQuotas{db: t.db} }

// LockUsed 锁定并返回当日已用次数（不存在则创建 0）。
func (q *RetryQuotas) LockUsed(ctx context.Context, userID int64, day time.Time) (int, error) {
	date := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	row := &RetryQuotaUsage{UserID: userID, UsageDate: date}
	if err := q.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(row).Error; err != nil {
		return 0, err
	}
	var out RetryQuotaUsage
	if err := q.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND usage_date = ?", userID, date).First(&out).Error; err != nil {
		return 0, err
	}
	return out.UsedCount, nil
}

// Increment 当日已用 +1。
func (q *RetryQuotas) Increment(ctx context.Context, userID int64, day time.Time) error {
	date := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	return q.db.WithContext(ctx).Model(&RetryQuotaUsage{}).
		Where("user_id = ? AND usage_date = ?", userID, date).
		UpdateColumn("used_count", gorm.Expr("used_count + 1")).Error
}

// SeedUsed 设置当日已用次数（测试种子用）。
func (q *RetryQuotas) SeedUsed(ctx context.Context, userID int64, day time.Time, used int) error {
	date := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	row := &RetryQuotaUsage{UserID: userID, UsageDate: date, UsedCount: used}
	return q.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "usage_date"}},
		DoUpdates: clause.AssignmentColumns([]string{"used_count"}),
	}).Create(row).Error
}

// CountTasksSince 统计用户最近窗口内提交的标注任务数（D18：按行数）。
func (t *Tasks) CountTasksSince(ctx context.Context, ownerID int64, since time.Time) (int64, error) {
	var n int64
	err := t.db.WithContext(ctx).Model(&AnnotationTask{}).
		Where("owner_id = ? AND created_at >= ? AND deleted_at IS NULL", ownerID, since).Count(&n).Error
	return n, err
}

// IncrementManualRetry 单条级人工重试计数 +1。
func (t *Tasks) IncrementManualRetry(ctx context.Context, id int64) error {
	return t.db.WithContext(ctx).Model(&AnnotationTask{}).Where("id = ?", id).
		UpdateColumn("manual_retry_count", gorm.Expr("manual_retry_count + 1")).Error
}
