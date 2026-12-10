package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Tasks 是标注任务的数据访问。
type Tasks struct{ db *gorm.DB }

func (r *Repository) Tasks() *Tasks { return &Tasks{db: r.DB} }
func (t *Tx) Tasks() *Tasks         { return &Tasks{db: t.db} }

func (t *Tasks) Create(ctx context.Context, m *AnnotationTask) error {
	return t.db.WithContext(ctx).Create(m).Error
}

func (t *Tasks) CreateMany(ctx context.Context, rows []AnnotationTask) error {
	if len(rows) == 0 {
		return nil
	}
	return t.db.WithContext(ctx).CreateInBatches(rows, 200).Error
}

// ExistingFactIDs 返回请求中已存在的 fact_id（幂等键 owner+batch+fact）。
func (t *Tasks) ExistingFactIDs(ctx context.Context, ownerID int64, batchID string, factIDs []string) ([]string, error) {
	if len(factIDs) == 0 {
		return nil, nil
	}
	var out []string
	err := t.db.WithContext(ctx).Model(&AnnotationTask{}).
		Where("owner_id = ? AND batch_id = ? AND fact_id IN ? AND deleted_at IS NULL", ownerID, batchID, factIDs).
		Pluck("fact_id", &out).Error
	return out, err
}

func (t *Tasks) ByOwnerBatchFact(ctx context.Context, ownerID int64, batchID, factID string) (*AnnotationTask, error) {
	var m AnnotationTask
	if err := t.db.WithContext(ctx).
		Where("owner_id = ? AND batch_id = ? AND fact_id = ? AND deleted_at IS NULL", ownerID, batchID, factID).
		First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (t *Tasks) ByPublicID(ctx context.Context, pid string) (*AnnotationTask, error) {
	var m AnnotationTask
	if err := t.db.WithContext(ctx).Where("public_id = ? AND deleted_at IS NULL", pid).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (t *Tasks) LockByPublicID(ctx context.Context, ownerID int64, pid string) (*AnnotationTask, error) {
	var m AnnotationTask
	if err := t.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("owner_id = ? AND public_id = ? AND deleted_at IS NULL", ownerID, pid).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (t *Tasks) Update(ctx context.Context, id int64, fields map[string]any) error {
	fields["updated_at"] = time.Now().UTC()
	return t.db.WithContext(ctx).Model(&AnnotationTask{}).Where("id = ?", id).Updates(fields).Error
}

// TaskFilter 是标注任务列表筛选。
type TaskFilter struct {
	State        string
	Statuses     []string
	RowSeq       *int
	UpdatedSince *time.Time
	Cursor       string
	Limit        int
}

// TaskRow 是列表读模型（当前版本）。
type TaskRow struct {
	AnnotationTask
	ResultID       int64   `gorm:"column:result_id"`
	ResultPublicID string  `gorm:"column:result_public_id"`
	AdoptionStatus *string `gorm:"column:adoption_status"`
	RewrittenClaim string  `gorm:"column:rewritten_claim"`
	Explanation    string  `gorm:"column:explanation"`
	Version        int     `gorm:"column:version"`
}

// ListCurrent 按 row_seq 升序返回当前版本标注任务。
func (t *Tasks) ListCurrent(ctx context.Context, ownerID int64, batchID string, f TaskFilter) ([]TaskRow, error) {
	q := t.db.WithContext(ctx).Table("annotation_tasks t").
		Select(`t.*, r.id AS result_id, r.public_id AS result_public_id, r.adoption_status,
		        r.rewritten_claim, r.explanation, r.version`).
		Joins("LEFT JOIN verify_results r ON r.annotation_task_id = t.id AND r.attempt = 0 AND r.deleted_at IS NULL").
		Where("t.owner_id = ? AND t.batch_id = ? AND t.deleted_at IS NULL", ownerID, batchID).
		Order("COALESCE(t.row_seq, 2147483647) ASC, t.id ASC").Limit(f.Limit)
	if f.State != "" {
		q = q.Where("t.status IN ?", statusList(f))
	}
	if len(f.Statuses) > 0 {
		q = q.Where("t.status IN ?", f.Statuses)
	}
	if f.RowSeq != nil {
		q = q.Where("t.row_seq = ?", *f.RowSeq)
	}
	if f.UpdatedSince != nil {
		q = q.Where("t.updated_at >= ?", *f.UpdatedSince)
	}
	if f.Cursor != "" {
		cur, err := t.ByPublicID(ctx, f.Cursor)
		if err != nil || cur.OwnerID != ownerID || cur.BatchID != batchID {
			return nil, gorm.ErrRecordNotFound
		}
		if cur.RowSeq != nil {
			q = q.Where("(COALESCE(t.row_seq, 2147483647), t.id) > (?, ?)", *cur.RowSeq, cur.ID)
		} else {
			q = q.Where("(COALESCE(t.row_seq, 2147483647), t.id) > (?, ?)", 2147483647, cur.ID)
		}
	}
	var out []TaskRow
	err := q.Scan(&out).Error
	return out, err
}

func statusList(f TaskFilter) []string {
	return f.Statuses
}

// SetStatus 状态迁移（带 stage 一致性）。
func (t *Tasks) SetStatus(ctx context.Context, id int64, stage, status string) error {
	return t.db.WithContext(ctx).Model(&AnnotationTask{}).Where("id = ?", id).
		Updates(map[string]any{"stage": stage, "status": status, "updated_at": time.Now().UTC()}).Error
}

// RequeueBlocked 把批次下 verify_blocked 的任务重新置 verify_queued（resume 用）。
func (t *Tasks) RequeueBlocked(ctx context.Context, ownerID int64, batchID string) (int64, error) {
	res := t.db.WithContext(ctx).Model(&AnnotationTask{}).
		Where("owner_id = ? AND batch_id = ? AND status = ? AND deleted_at IS NULL", ownerID, batchID, "verify_blocked").
		Updates(map[string]any{"status": "verify_queued", "stage": "verify", "last_error_code": nil, "updated_at": time.Now().UTC()})
	return res.RowsAffected, res.Error
}

// RefreshBatchTotal 重算批次当前版本总数。
func (t *Tasks) RefreshBatchTotal(ctx context.Context, ownerID int64, batchID string) error {
	return t.db.WithContext(ctx).Exec(`UPDATE annotation_batches b SET total_tasks = (
		SELECT COUNT(*) FROM annotation_tasks t WHERE t.owner_id = b.owner_id AND t.batch_id = b.batch_id AND t.deleted_at IS NULL
	) WHERE b.owner_id = ? AND b.batch_id = ?`, ownerID, batchID).Error
}

var _ = errors.Is

// SoftDelete 软删标注任务（无历史版本时整体删除）。
func (t *Tasks) SoftDelete(ctx context.Context, id int64, at time.Time) error {
	return t.db.WithContext(ctx).Model(&AnnotationTask{}).Where("id = ?", id).
		Updates(map[string]any{"deleted_at": at, "updated_at": at}).Error
}

// ByID 按内部主键读取未删除任务（worker 用）。
func (t *Tasks) ByID(ctx context.Context, id int64) (*AnnotationTask, error) {
	var m AnnotationTask
	if err := t.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", id).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// IDsByStatus 返回批次下指定状态的当前版本任务 id。
func (t *Tasks) IDsByStatus(ctx context.Context, ownerID int64, batchID, status string) ([]int64, error) {
	var ids []int64
	err := t.db.WithContext(ctx).Model(&AnnotationTask{}).
		Where("owner_id = ? AND batch_id = ? AND status = ? AND deleted_at IS NULL", ownerID, batchID, status).
		Pluck("id", &ids).Error
	return ids, err
}
