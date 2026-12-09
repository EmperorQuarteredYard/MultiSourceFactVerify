package repository

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// ExportRowRecord 是导出查询的原始行（当前版本）。
type ExportRowRecord struct {
	RowSeq         *int   `gorm:"column:row_seq"`
	FactID         string `gorm:"column:fact_id"`
	AdoptionStatus *string
	Explanation    string
	RewrittenClaim string
	Workflow       string
	ResultID       int64 `gorm:"column:result_id"`
}

// ExportRows 按 row_seq 升序取一页（无 row_seq 的排末尾）。
func (t *Tasks) ExportRows(ctx context.Context, ownerID int64, batchID string, cursor, limit int) ([]ExportRowRecord, error) {
	q := t.db.WithContext(ctx).Table("annotation_tasks t").
		Select(`t.row_seq, t.fact_id, t.workflow, r.id AS result_id,
		        r.adoption_status, r.explanation, r.rewritten_claim`).
		Joins("LEFT JOIN verify_results r ON r.annotation_task_id = t.id AND r.attempt = 0 AND r.deleted_at IS NULL").
		Where("t.owner_id = ? AND t.batch_id = ? AND t.deleted_at IS NULL", ownerID, batchID).
		Order("COALESCE(t.row_seq, 2147483647) ASC, t.id ASC").Limit(limit)
	if cursor > 0 {
		q = q.Where("t.row_seq IS NOT NULL AND t.row_seq > ?", cursor)
	}
	var out []ExportRowRecord
	err := q.Scan(&out).Error
	return out, err
}

// RowSeqs 返回批次内全部非空 row_seq（用于连续性检查）。
func (t *Tasks) RowSeqs(ctx context.Context, ownerID int64, batchID string) ([]int, error) {
	var out []int
	err := t.db.WithContext(ctx).Model(&AnnotationTask{}).
		Where("owner_id = ? AND batch_id = ? AND deleted_at IS NULL AND row_seq IS NOT NULL", ownerID, batchID).
		Order("row_seq ASC").Pluck("row_seq", &out).Error
	return out, err
}

// StatsCounts 是当日统计。
type StatsCounts struct {
	Submitted int64
	Finished  int64
	Failed    int64
	Total     int64
}

// Stats 统计当日提交 / 完成 / 失败与当前总数。
// 「当日进入 finish / verify_failed」以 updated_at 的 UTC 日期近似（没有状态历史表）。
func (t *Tasks) Stats(ctx context.Context, ownerID int64, batchID string, day time.Time) (StatsCounts, error) {
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	var out StatsCounts
	err := t.db.WithContext(ctx).Model(&AnnotationTask{}).
		Select(`COUNT(*) FILTER (WHERE created_at >= ? AND created_at < ?) AS submitted,
		        COUNT(*) FILTER (WHERE status = 'finish' AND updated_at >= ? AND updated_at < ?) AS finished,
		        COUNT(*) FILTER (WHERE status = 'verify_failed' AND updated_at >= ? AND updated_at < ?) AS failed,
		        COUNT(*) AS total`, start, end, start, end, start, end).
		Where("owner_id = ? AND batch_id = ? AND deleted_at IS NULL", ownerID, batchID).
		Scan(&out).Error
	return out, err
}

var _ = gorm.ErrRecordNotFound
