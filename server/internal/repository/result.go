package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Results 是核验版本的数据访问。
type Results struct{ db *gorm.DB }

func (r *Repository) Results() *Results { return &Results{db: r.DB} }
func (t *Tx) Results() *Results         { return &Results{db: t.db} }

func (r *Results) Current(ctx context.Context, taskID int64) (*VerifyResult, error) {
	var m VerifyResult
	if err := r.db.WithContext(ctx).
		Where("annotation_task_id = ? AND attempt = 0 AND deleted_at IS NULL", taskID).
		First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *Results) ByPublicID(ctx context.Context, pid string) (*VerifyResult, error) {
	var m VerifyResult
	if err := r.db.WithContext(ctx).Where("public_id = ? AND deleted_at IS NULL", pid).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *Results) ListByTask(ctx context.Context, taskID int64) ([]VerifyResult, error) {
	var out []VerifyResult
	err := r.db.WithContext(ctx).
		Where("annotation_task_id = ? AND deleted_at IS NULL", taskID).
		Order("attempt ASC").Find(&out).Error
	return out, err
}

func (r *Results) Create(ctx context.Context, m *VerifyResult) error {
	return r.db.WithContext(ctx).Create(m).Error
}

// LockAttempts 锁住任务下全部版本行并返回最大 attempt（00 §2.3）。
func (r *Results) LockAttempts(ctx context.Context, taskID int64) (int, error) {
	var rows []struct{ Attempt int }
	if err := r.db.WithContext(ctx).Raw(
		`SELECT attempt FROM verify_results WHERE annotation_task_id = ? FOR UPDATE`, taskID).
		Scan(&rows).Error; err != nil {
		return 0, err
	}
	max := -1
	for _, row := range rows {
		if row.Attempt > max {
			max = row.Attempt
		}
	}
	return max, nil
}

// UpdateAttempt 把单个版本改为指定版本号（旧当前行转历史用）。
func (r *Results) UpdateAttempt(ctx context.Context, id int64, attempt int) error {
	return r.db.WithContext(ctx).Model(&VerifyResult{}).Where("id = ?", id).Update("attempt", attempt).Error
}

// Promote 把指定版本提升为当前版本。
func (r *Results) Promote(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Model(&VerifyResult{}).Where("id = ?", id).Update("attempt", 0).Error
}

// SoftDelete 软删版本。
func (r *Results) SoftDelete(ctx context.Context, id int64, at time.Time) error {
	return r.db.WithContext(ctx).Model(&VerifyResult{}).Where("id = ?", id).Update("deleted_at", at).Error
}

// LatestNonDeleted 返回当前没被删除的最小 attempt（删除后回退用）。
func (r *Results) LatestNonDeleted(ctx context.Context, taskID int64) (*VerifyResult, error) {
	var m VerifyResult
	if err := r.db.WithContext(ctx).
		Where("annotation_task_id = ? AND deleted_at IS NULL", taskID).
		Order("attempt ASC").First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// ReplaceCurrent 删除当前版本及其证据（重试成功后的覆盖）。
func (r *Results) ReplaceCurrent(ctx context.Context, taskID int64) error {
	var ids []int64
	if err := r.db.WithContext(ctx).Model(&VerifyResult{}).
		Where("annotation_task_id = ? AND attempt = 0", taskID).Pluck("id", &ids).Error; err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	if err := r.db.WithContext(ctx).Where("result_id IN ?", ids).Delete(&EvidenceLink{}).Error; err != nil {
		return err
	}
	return r.db.WithContext(ctx).Where("id IN ?", ids).Delete(&VerifyResult{}).Error
}

// UpdateExplanation 反馈重排后更新说明与版本号。
func (r *Results) UpdateExplanation(ctx context.Context, id int64, explanation string, version int) error {
	return r.db.WithContext(ctx).Model(&VerifyResult{}).Where("id = ?", id).
		Updates(map[string]any{"explanation": explanation, "version": version}).Error
}

// TouchVersion 只递增版本号（人工说明保持不变）。
func (r *Results) TouchVersion(ctx context.Context, id int64, version int) error {
	return r.db.WithContext(ctx).Model(&VerifyResult{}).Where("id = ?", id).Update("version", version).Error
}

// Evidence 是证据链的数据访问。
type Evidence struct{ db *gorm.DB }

func (r *Repository) Evidence() *Evidence { return &Evidence{db: r.DB} }
func (t *Tx) Evidence() *Evidence         { return &Evidence{db: t.db} }

func (e *Evidence) ByResult(ctx context.Context, resultID int64) ([]EvidenceLink, error) {
	var out []EvidenceLink
	err := e.db.WithContext(ctx).Where("result_id = ?", resultID).
		Order("fact_point_seq ASC, content_seq ASC").Find(&out).Error
	return out, err
}

func (e *Evidence) ByResults(ctx context.Context, resultIDs []int64) (map[int64][]EvidenceLink, error) {
	out := map[int64][]EvidenceLink{}
	if len(resultIDs) == 0 {
		return out, nil
	}
	var rows []EvidenceLink
	if err := e.db.WithContext(ctx).Where("result_id IN ?", resultIDs).
		Order("result_id, fact_point_seq ASC, content_seq ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ResultID] = append(out[r.ResultID], r)
	}
	return out, nil
}

func (e *Evidence) CreateMany(ctx context.Context, rows []EvidenceLink) error {
	if len(rows) == 0 {
		return nil
	}
	return e.db.WithContext(ctx).CreateInBatches(rows, 200).Error
}

func (e *Evidence) DeleteByResult(ctx context.Context, resultID int64) error {
	return e.db.WithContext(ctx).Where("result_id = ?", resultID).Delete(&EvidenceLink{}).Error
}

func (e *Evidence) ByContentID(ctx context.Context, resultID int64, contentID string) (*EvidenceLink, error) {
	var m EvidenceLink
	if err := e.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("result_id = ? AND content_id = ?", resultID, contentID).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (e *Evidence) Update(ctx context.Context, id int64, fields map[string]any) error {
	return e.db.WithContext(ctx).Model(&EvidenceLink{}).Where("id = ?", id).Updates(fields).Error
}

func (e *Evidence) AddFeedbackHistory(ctx context.Context, m *FeedbackHistory) error {
	return e.db.WithContext(ctx).Create(m).Error
}

var _ = errors.Is
var _ = gorm.ErrRecordNotFound
