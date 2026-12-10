package repository

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// APIKeys 是 API Key 表句柄。
type APIKeys struct{ db *gorm.DB }

func (r *Repository) APIKeys() *APIKeys { return &APIKeys{db: r.DB} }
func (t *Tx) APIKeys() *APIKeys         { return &APIKeys{db: t.db} }

func (a *APIKeys) Create(ctx context.Context, m *APIKey) error {
	return a.db.WithContext(ctx).Create(m).Error
}

func (a *APIKeys) ByHash(ctx context.Context, hash string) (*APIKey, error) {
	var m APIKey
	if err := a.db.WithContext(ctx).Where("key_hash = ?", hash).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (a *APIKeys) ByPublicID(ctx context.Context, userID int64, pid string) (*APIKey, error) {
	var m APIKey
	if err := a.db.WithContext(ctx).Where("user_id = ? AND public_id = ?", userID, pid).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// ListByUser 按 id 倒序游标分页。
func (a *APIKeys) ListByUser(ctx context.Context, userID int64, cursor string, limit int) ([]APIKey, error) {
	q := a.db.WithContext(ctx).Where("user_id = ?", userID).Order("id DESC").Limit(limit)
	if cursor != "" {
		// cursor 是 key_id（public_id），转换为内部 id 之上界。
		var cur APIKey
		if err := a.db.WithContext(ctx).Where("user_id = ? AND public_id = ?", userID, cursor).First(&cur).Error; err != nil {
			return nil, err
		}
		q = q.Where("id < ?", cur.ID)
	}
	var out []APIKey
	err := q.Find(&out).Error
	return out, err
}

func (a *APIKeys) CountByUser(ctx context.Context, userID int64) (int64, error) {
	var n int64
	err := a.db.WithContext(ctx).Model(&APIKey{}).Where("user_id = ?", userID).Count(&n).Error
	return n, err
}

func (a *APIKeys) UpdateStatus(ctx context.Context, userID int64, pid, status string) (int64, error) {
	res := a.db.WithContext(ctx).Model(&APIKey{}).Where("user_id = ? AND public_id = ?", userID, pid).
		Update("status", status)
	return res.RowsAffected, res.Error
}

func (a *APIKeys) Delete(ctx context.Context, userID int64, pid string) (int64, error) {
	res := a.db.WithContext(ctx).Where("user_id = ? AND public_id = ?", userID, pid).Delete(&APIKey{})
	return res.RowsAffected, res.Error
}

func (a *APIKeys) TouchLastUsed(ctx context.Context, id int64, at time.Time) error {
	return a.db.WithContext(ctx).Model(&APIKey{}).Where("id = ?", id).Update("last_used_at", at).Error
}

func (a *APIKeys) ByID(ctx context.Context, id int64) (*APIKey, error) {
	var m APIKey
	if err := a.db.WithContext(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// DisableAllForUser 封禁用户时禁用全部 Key。
func (a *APIKeys) DisableAllForUser(ctx context.Context, userID int64) error {
	return a.db.WithContext(ctx).Model(&APIKey{}).Where("user_id = ?", userID).Update("status", "disabled").Error
}
