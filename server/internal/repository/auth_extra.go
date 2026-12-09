package repository

import (
	"context"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Invites 是邀请码表句柄。
type Invites struct{ db *gorm.DB }

func (r *Repository) Invites() *Invites { return &Invites{db: r.DB} }
func (t *Tx) Invites() *Invites         { return &Invites{db: t.db} }

func (i *Invites) ByCode(ctx context.Context, code string, forUpdate bool) (*InviteCode, error) {
	q := i.db.WithContext(ctx).Where("code = ?", code)
	if forUpdate {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var m InviteCode
	if err := q.First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (i *Invites) Create(ctx context.Context, m *InviteCode) error {
	return i.db.WithContext(ctx).Create(m).Error
}

func (i *Invites) IncrementUsed(ctx context.Context, id int64) error {
	return i.db.WithContext(ctx).Model(&InviteCode{}).Where("id = ?", id).
		UpdateColumn("used_count", gorm.Expr("used_count + 1")).Error
}

func (i *Invites) CreateUsage(ctx context.Context, inviteID, userID int64) error {
	return i.db.WithContext(ctx).Create(&InviteCodeUsage{InviteCodeID: inviteID, UserID: userID, CreatedAt: time.Now().UTC()}).Error
}

// PasswordResets 是重置令牌表句柄。
type PasswordResets struct{ db *gorm.DB }

func (r *Repository) PasswordResets() *PasswordResets { return &PasswordResets{db: r.DB} }
func (t *Tx) PasswordResets() *PasswordResets         { return &PasswordResets{db: t.db} }

func (p *PasswordResets) Create(ctx context.Context, m *PasswordResetToken) error {
	return p.db.WithContext(ctx).Create(m).Error
}

func (p *PasswordResets) LockByHash(ctx context.Context, hash string) (*PasswordResetToken, error) {
	var m PasswordResetToken
	if err := p.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("token_hash = ?", hash).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (p *PasswordResets) MarkUsed(ctx context.Context, id int64, at time.Time) error {
	return p.db.WithContext(ctx).Model(&PasswordResetToken{}).Where("id = ?", id).Update("used_at", at).Error
}

// Configs 是 system_config 表句柄。
type Configs struct{ db *gorm.DB }

func (r *Repository) Configs() *Configs { return &Configs{db: r.DB} }
func (t *Tx) Configs() *Configs         { return &Configs{db: t.db} }

func (c *Configs) Get(ctx context.Context, key string) (datatypes.JSON, error) {
	var m SystemConfig
	if err := c.db.WithContext(ctx).Where("key = ?", key).First(&m).Error; err != nil {
		return nil, err
	}
	return m.ValueJSON, nil
}

func (c *Configs) Set(ctx context.Context, key string, value datatypes.JSON, by *int64) error {
	return c.db.WithContext(ctx).Model(&SystemConfig{}).Where("key = ?", key).Updates(map[string]any{
		"value_json": value, "updated_by": by, "updated_at": time.Now().UTC(),
	}).Error
}

// Audit 写入审计。
func (r *Repository) AddAudit(ctx context.Context, m *AuditLog) error {
	return r.DB.WithContext(ctx).Create(m).Error
}

// AddSignupRiskEvent 写入注册风控事件。
func (r *Repository) AddSignupRiskEvent(ctx context.Context, m *SignupRiskEvent) error {
	return r.DB.WithContext(ctx).Create(m).Error
}
