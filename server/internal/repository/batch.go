package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

// Batches 是标注批次的数据访问。
type Batches struct{ db *gorm.DB }

func (r *Repository) Batches() *Batches { return &Batches{db: r.DB} }
func (t *Tx) Batches() *Batches         { return &Batches{db: t.db} }

func (b *Batches) Create(ctx context.Context, m *AnnotationBatch) error {
	return b.db.WithContext(ctx).Create(m).Error
}

func (b *Batches) ByBatchID(ctx context.Context, ownerID int64, batchID string) (*AnnotationBatch, error) {
	var m AnnotationBatch
	if err := b.db.WithContext(ctx).Where("owner_id = ? AND batch_id = ?", ownerID, batchID).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (b *Batches) ByName(ctx context.Context, ownerID int64, name string) (*AnnotationBatch, error) {
	var m AnnotationBatch
	if err := b.db.WithContext(ctx).Where("owner_id = ? AND batch_name = ?", ownerID, name).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// Resolve 按路径参数定位批次：先 batch_id，失败再 batch_name（06/README §5.1）。
func (b *Batches) Resolve(ctx context.Context, ownerID int64, ref string) (*AnnotationBatch, error) {
	m, err := b.ByBatchID(ctx, ownerID, ref)
	if err == nil {
		return m, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	m, err = b.ByName(ctx, ownerID, ref)
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (b *Batches) List(ctx context.Context, ownerID int64, cursor string, limit int, stage string, from, to *time.Time) ([]AnnotationBatch, error) {
	q := b.db.WithContext(ctx).Where("owner_id = ?", ownerID).Order("created_at DESC, id DESC").Limit(limit)
	if cursor != "" {
		cur, err := b.Resolve(ctx, ownerID, cursor)
		if err != nil {
			return nil, err
		}
		q = q.Where("(created_at, id) < (?, ?)", cur.CreatedAt, cur.ID)
	}
	if stage != "" {
		q = q.Where("stage = ?", stage)
	}
	if from != nil {
		q = q.Where("created_at >= ?", *from)
	}
	if to != nil {
		q = q.Where("created_at < ?", to.Add(24*time.Hour))
	}
	var out []AnnotationBatch
	err := q.Find(&out).Error
	return out, err
}

func (b *Batches) Update(ctx context.Context, id int64, fields map[string]any) error {
	fields["updated_at"] = time.Now().UTC()
	return b.db.WithContext(ctx).Model(&AnnotationBatch{}).Where("id = ?", id).Updates(fields).Error
}

func (b *Batches) SetStage(ctx context.Context, id int64, stage string, pauseReason *string) error {
	fields := map[string]any{"stage": stage, "updated_at": time.Now().UTC()}
	if pauseReason != nil {
		fields["last_pause_reason"] = *pauseReason
	}
	return b.db.WithContext(ctx).Model(&AnnotationBatch{}).Where("id = ?", id).Updates(fields).Error
}

// Counts 是批次计数口径（00 §2.2：blocked / failed 单独列出且不计入进度）。
type BatchCounts struct {
	Total   int64
	Verify  int64
	Confirm int64
	Finish  int64
	Ignore  int64
	Blocked int64
	Failed  int64
}

const countsSelect = `COUNT(*) AS total,
	COUNT(*) FILTER (WHERE stage = 'verify')  AS verify,
	COUNT(*) FILTER (WHERE stage = 'confirm') AS confirm,
	COUNT(*) FILTER (WHERE stage = 'finish')  AS finish,
	COUNT(*) FILTER (WHERE stage = 'ignore')  AS ignore,
	COUNT(*) FILTER (WHERE status = 'verify_blocked') AS blocked,
	COUNT(*) FILTER (WHERE status = 'verify_failed')  AS failed`

func (b *Batches) Counts(ctx context.Context, ownerID int64, batchID string) (BatchCounts, error) {
	var out BatchCounts
	err := b.db.WithContext(ctx).Model(&AnnotationTask{}).
		Select(countsSelect).
		Where("owner_id = ? AND batch_id = ? AND deleted_at IS NULL", ownerID, batchID).
		Scan(&out).Error
	return out, err
}

type BatchCountRow struct {
	BatchID string
	BatchCounts
}

// CountsForBatches 一次聚合多个批次。
func (b *Batches) CountsForBatches(ctx context.Context, ownerID int64, batchIDs []string) (map[string]BatchCounts, error) {
	out := map[string]BatchCounts{}
	if len(batchIDs) == 0 {
		return out, nil
	}
	var rows []BatchCountRow
	err := b.db.WithContext(ctx).Model(&AnnotationTask{}).
		Select("batch_id, "+countsSelect).
		Where("owner_id = ? AND batch_id IN ? AND deleted_at IS NULL", ownerID, batchIDs).
		Group("batch_id").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.BatchID] = r.BatchCounts
	}
	return out, nil
}

// SubmittedToday 统计批次当日新提交的标注任务数。
func (b *Batches) SubmittedToday(ctx context.Context, ownerID int64, batchID string, day time.Time) (int64, error) {
	var n int64
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	err := b.db.WithContext(ctx).Model(&AnnotationTask{}).
		Where("owner_id = ? AND batch_id = ? AND deleted_at IS NULL AND created_at >= ? AND created_at < ?",
			ownerID, batchID, start, start.Add(24*time.Hour)).Count(&n).Error
	return n, err
}
