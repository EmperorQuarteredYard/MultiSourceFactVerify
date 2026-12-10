package repository

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Billing 是积分流水与消费明细的数据访问。
type Billing struct{ db *gorm.DB }

func (r *Repository) Billing() *Billing { return &Billing{db: r.DB} }
func (t *Tx) Billing() *Billing         { return &Billing{db: t.db} }

// LedgerFilter 是流水筛选条件。
type LedgerFilter struct {
	Types []string
	From  *time.Time
	To    *time.Time
}

// LedgerRow 是流水 + 关联消费记录的批次与档位（用于展示）。
type LedgerRow struct {
	CreditLedger
	BatchID string `gorm:"column:batch_id"`
	Rigor   string `gorm:"column:rigor"`
}

// Ledger 按 id 倒序游标分页；cursor 为上一页最后一条 id。
func (b *Billing) Ledger(ctx context.Context, userID, cursor int64, limit int, f LedgerFilter) ([]LedgerRow, error) {
	q := b.db.WithContext(ctx).Table("credit_ledger l").
		Select("l.*, COALESCE(c.batch_id,'') AS batch_id, COALESCE(c.rigor,'') AS rigor").
		Joins("LEFT JOIN annotation_tasks t ON t.public_id = l.ref_id AND l.ref_type = 'task'").
		Joins("LEFT JOIN consume_records c ON c.annotation_task_id = t.id AND c.attempt = t.current_attempt").
		Where("l.user_id = ?", userID).Order("l.id DESC").Limit(limit)
	if cursor > 0 {
		q = q.Where("l.id < ?", cursor)
	}
	if len(f.Types) > 0 {
		q = q.Where("l.type IN ?", f.Types)
	}
	if f.From != nil {
		q = q.Where("l.created_at >= ?", *f.From)
	}
	if f.To != nil {
		q = q.Where("l.created_at < ?", f.To.Add(24*time.Hour))
	}
	var out []LedgerRow
	err := q.Scan(&out).Error
	return out, err
}

// ConsumeFilter 是消费明细筛选条件。
type ConsumeFilter struct {
	APIKeyID *int64
	BatchID  string
	From     *time.Time
	To       *time.Time
}

// ConsumeRow 是消费明细 + 标注任务的 fact_id。
type ConsumeRow struct {
	ConsumeRecord
	FactID string `gorm:"column:fact_id"`
	TaskID string `gorm:"column:task_public_id"`
}

func (b *Billing) consumeQuery(ctx context.Context, userID int64, f ConsumeFilter) *gorm.DB {
	q := b.db.WithContext(ctx).Table("consume_records c").
		Joins("LEFT JOIN annotation_tasks t ON t.id = c.annotation_task_id").
		Where("c.user_id = ?", userID)
	if f.APIKeyID != nil {
		q = q.Where("c.api_key_id = ?", *f.APIKeyID)
	}
	if f.BatchID != "" {
		q = q.Where("c.batch_id = ?", f.BatchID)
	}
	if f.From != nil {
		q = q.Where("c.created_at >= ?", *f.From)
	}
	if f.To != nil {
		q = q.Where("c.created_at < ?", f.To.Add(24*time.Hour))
	}
	return q
}

// Consume 按 id 倒序游标分页。
func (b *Billing) Consume(ctx context.Context, userID, cursor int64, limit int, f ConsumeFilter) ([]ConsumeRow, error) {
	q := b.consumeQuery(ctx, userID, f).
		Select("c.id, c.api_key_id, c.user_id, c.batch_id, c.annotation_task_id, c.attempt, c.rigor, c.units, c.created_at, t.fact_id, t.public_id AS task_public_id").
		Order("c.id DESC").Limit(limit)
	if cursor > 0 {
		q = q.Where("c.id < ?", cursor)
	}
	var out []ConsumeRow
	err := q.Scan(&out).Error
	return out, err
}

// ConsumeSummary 返回当前筛选范围的合计。
func (b *Billing) ConsumeSummary(ctx context.Context, userID int64, f ConsumeFilter) (units, count int64, err error) {
	row := struct {
		Units int64
		Count int64
	}{}
	err = b.consumeQuery(ctx, userID, f).
		Select("COALESCE(SUM(c.units),0) AS units, COUNT(*) AS count").Scan(&row).Error
	return row.Units, row.Count, err
}

// DailyConsumeAvg 返回最近 days 天的日均消费（正数积分）。
func (b *Billing) DailyConsumeAvg(ctx context.Context, userID int64, days int) (float64, error) {
	row := struct{ Sum int64 }{}
	err := b.db.WithContext(ctx).Model(&CreditLedger{}).
		Select("COALESCE(SUM(-delta),0) AS sum").
		Where("user_id = ? AND type = 'consume' AND created_at >= ?", userID, time.Now().UTC().AddDate(0, 0, -days)).
		Scan(&row).Error
	if err != nil {
		return 0, err
	}
	return float64(row.Sum) / float64(days), nil
}

// CriticalRemainingValue 返回进行中批次里「剩余任务数 × 档位单价」的最大值。
// 无进行中批次时 ok=false（thresholds.critical_estimated 为 null）。
func (b *Billing) CriticalRemainingValue(ctx context.Context, userID int64) (int64, bool, error) {
	row := struct {
		Value int64
		N     int64
	}{}
	err := b.db.WithContext(ctx).Raw(`
SELECT COALESCE(MAX(remaining * price), 0) AS value, COUNT(*) AS n FROM (
  SELECT
    COUNT(*) FILTER (WHERE t.status NOT IN ('finish','ignore')) AS remaining,
    CASE b.rigor WHEN 'lite' THEN 2 WHEN 'norm' THEN 4 ELSE 5 END AS price
  FROM annotation_batches b
  JOIN annotation_tasks t ON t.owner_id = b.owner_id AND t.batch_id = b.batch_id
  WHERE b.owner_id = ? AND b.stage IN ('running','paused','cancelling') AND t.deleted_at IS NULL
  GROUP BY b.id, b.rigor
) s`, userID).Scan(&row).Error
	if err != nil {
		return 0, false, err
	}
	return row.Value, row.N > 0, nil
}

// AppendLedger 写一条流水。
func (b *Billing) AppendLedger(ctx context.Context, m *CreditLedger) error {
	return b.db.WithContext(ctx).Create(m).Error
}

// CreateConsumeIfAbsent 幂等写扣费记录；已存在返回 inserted=false。
func (b *Billing) CreateConsumeIfAbsent(ctx context.Context, m *ConsumeRecord) (bool, error) {
	res := b.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(m)
	if res.Error != nil {
		// GORM 的 Create 在冲突且 DoNothing 时 RowsAffected=0。
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// AppendCostLog 写任务成本汇总。
func (b *Billing) AppendCostLog(ctx context.Context, m *TaskCostLog) error {
	return b.db.WithContext(ctx).Create(m).Error
}
