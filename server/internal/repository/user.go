package repository

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"msfv/internal/domain/enum"
)

// Users 是用户表的读写封装。
type Users struct{ db *gorm.DB }

// Users 返回用户表句柄。
func (r *Repository) Users() *Users { return &Users{db: r.DB} }
func (t *Tx) Users() *Users         { return &Users{db: t.db} }
func (u *Users) Create(ctx context.Context, m *User) error {
	return u.db.WithContext(ctx).Create(m).Error
}

func (u *Users) ByEmail(ctx context.Context, email string) (*User, error) {
	var m User
	if err := u.db.WithContext(ctx).Where("email = ?", email).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (u *Users) ByPublicID(ctx context.Context, pid string) (*User, error) {
	var m User
	if err := u.db.WithContext(ctx).Where("public_id = ?", pid).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (u *Users) ByID(ctx context.Context, id int64) (*User, error) {
	var m User
	if err := u.db.WithContext(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// LockByID 对用户行加锁（扣费与偏好修改串行化）。
func (u *Users) LockByID(ctx context.Context, id int64) (*User, error) {
	var m User
	if err := u.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (u *Users) UpdatePasswordHash(ctx context.Context, id int64, hash string) error {
	return u.db.WithContext(ctx).Model(&User{}).Where("id = ?", id).
		Updates(map[string]any{"password_hash": hash, "updated_at": time.Now().UTC()}).Error
}

func (u *Users) UpdatePreferences(ctx context.Context, id int64, rigor string, warn *int, alert bool) error {
	return u.db.WithContext(ctx).Model(&User{}).Where("id = ?", id).Updates(map[string]any{
		"default_rigor":            rigor,
		"low_credit_warn_absolute": warn,
		"low_credit_alert_enabled": alert,
		"updated_at":               time.Now().UTC(),
	}).Error
}

func (u *Users) UpgradeAuthority(ctx context.Context, id int64, authority string, at time.Time) error {
	return u.db.WithContext(ctx).Model(&User{}).Where("id = ?", id).Updates(map[string]any{
		"authority": authority, "upgraded_at": at, "updated_at": at,
	}).Error
}

// SoftDelete 标记账号注销：status = deleted，deleted_at 置为当前时间（D34）。
func (u *Users) SoftDelete(ctx context.Context, id int64, at time.Time) error {
	return u.db.WithContext(ctx).Model(&User{}).Where("id = ?", id).Updates(map[string]any{
		"status": enum.StatusDeleted, "deleted_at": at, "updated_at": at,
	}).Error
}

// AddBalance 原子增减余额并返回新余额（不允许为负由 CHECK 约束兜底）。
func (u *Users) AddBalance(ctx context.Context, id, delta int64) (int64, error) {
	if err := u.db.WithContext(ctx).Model(&User{}).Where("id = ?", id).
		UpdateColumn("credit_balance", gorm.Expr("credit_balance + ?", delta)).Error; err != nil {
		return 0, err
	}
	var m User
	if err := u.db.WithContext(ctx).Select("credit_balance").Where("id = ?", id).First(&m).Error; err != nil {
		return 0, err
	}
	return m.CreditBalance, nil
}

// Tokens 是刷新令牌表句柄。
type Tokens struct{ db *gorm.DB }

func (r *Repository) Tokens() *Tokens { return &Tokens{db: r.DB} }
func (t *Tx) Tokens() *Tokens         { return &Tokens{db: t.db} }

func (t *Tokens) Create(ctx context.Context, m *RefreshToken) error {
	return t.db.WithContext(ctx).Create(m).Error
}

func (t *Tokens) ByHash(ctx context.Context, hash string) (*RefreshToken, error) {
	var m RefreshToken
	if err := t.db.WithContext(ctx).Where("jti_hash = ?", hash).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (t *Tokens) LockByHash(ctx context.Context, hash string) (*RefreshToken, error) {
	var m RefreshToken
	if err := t.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("jti_hash = ?", hash).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (t *Tokens) Revoke(ctx context.Context, id int64, replacedBy string, at time.Time) error {
	return t.db.WithContext(ctx).Model(&RefreshToken{}).Where("id = ?", id).Updates(map[string]any{
		"revoked_at": at, "replaced_by": replacedBy,
	}).Error
}

// RevokeFamily 撤销整族；返回受影响行数。
func (t *Tokens) RevokeFamily(ctx context.Context, familyID string, at time.Time) (int64, error) {
	res := t.db.WithContext(ctx).Model(&RefreshToken{}).
		Where("family_id = ? AND revoked_at IS NULL", familyID).
		Update("revoked_at", at)
	return res.RowsAffected, res.Error
}

// RevokeAllForUser 撤销该用户全部家族（改密 / 重置 / 封禁）。
func (t *Tokens) RevokeAllForUser(ctx context.Context, userID int64, at time.Time) (int64, error) {
	res := t.db.WithContext(ctx).Model(&RefreshToken{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Update("revoked_at", at)
	return res.RowsAffected, res.Error
}
