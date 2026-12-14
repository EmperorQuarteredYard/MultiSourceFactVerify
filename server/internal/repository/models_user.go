package repository

import (
	"time"

	"gorm.io/datatypes"
)

// User 对应 users 表（00 §4）。
type User struct {
	ID                    int64      `gorm:"column:id;primaryKey;autoIncrement"`
	PublicID              string     `gorm:"column:public_id"`
	Email                 string     `gorm:"column:email"`
	PasswordHash          string     `gorm:"column:password_hash"`
	Authority             string     `gorm:"column:authority"`
	Role                  string     `gorm:"column:role"`
	Status                string     `gorm:"column:status"`
	CreditBalance         int64      `gorm:"column:credit_balance"`
	RegisteredVia         string     `gorm:"column:registered_via"`
	DefaultRigor          string     `gorm:"column:default_rigor"`
	LowCreditWarnAbsolute *int       `gorm:"column:low_credit_warn_absolute"`
	LowCreditAlertEnabled bool       `gorm:"column:low_credit_alert_enabled"`
	UpgradedAt            *time.Time `gorm:"column:upgraded_at"`
	DeletedAt             *time.Time `gorm:"column:deleted_at"`
	CreatedAt             time.Time  `gorm:"column:created_at"`
	UpdatedAt             time.Time  `gorm:"column:updated_at"`
}

func (User) TableName() string { return "users" }

// RefreshToken 是可撤销的刷新令牌族成员（02 §5.2）。
type RefreshToken struct {
	ID            int64      `gorm:"column:id;primaryKey;autoIncrement"`
	UserID        int64      `gorm:"column:user_id"`
	JTIHash       string     `gorm:"column:jti_hash"`
	FamilyID      string     `gorm:"column:family_id"`
	IssuedAt      time.Time  `gorm:"column:issued_at"`
	ExpiresAt     time.Time  `gorm:"column:expires_at"`
	RevokedAt     *time.Time `gorm:"column:revoked_at"`
	ReplacedBy    *string    `gorm:"column:replaced_by"`
	UserAgentHash *string    `gorm:"column:user_agent_hash"`
	IPHash        *string    `gorm:"column:ip_hash"`
}

func (RefreshToken) TableName() string { return "refresh_tokens" }

// PasswordResetToken 是一次性重置令牌（06/01 §7）。
type PasswordResetToken struct {
	ID        int64      `gorm:"column:id;primaryKey;autoIncrement"`
	UserID    int64      `gorm:"column:user_id"`
	TokenHash string     `gorm:"column:token_hash"`
	ExpiresAt time.Time  `gorm:"column:expires_at"`
	UsedAt    *time.Time `gorm:"column:used_at"`
	CreatedAt time.Time  `gorm:"column:created_at"`
}

func (PasswordResetToken) TableName() string { return "password_reset_tokens" }

// APIKey 只存哈希；完整 key 仅在创建时返回一次（06/01 §11）。
type APIKey struct {
	ID         int64      `gorm:"column:id;primaryKey;autoIncrement"`
	UserID     int64      `gorm:"column:user_id"`
	PublicID   string     `gorm:"column:public_id"`
	KeyPrefix  string     `gorm:"column:key_prefix"`
	KeyHash    string     `gorm:"column:key_hash"`
	Note       string     `gorm:"column:note"`
	Status     string     `gorm:"column:status"`
	LastUsedAt *time.Time `gorm:"column:last_used_at"`
	CreatedAt  time.Time  `gorm:"column:created_at"`
}

func (APIKey) TableName() string { return "api_keys" }

// InviteCode 是冷启动准入码。
type InviteCode struct {
	ID        int64      `gorm:"column:id;primaryKey;autoIncrement"`
	Code      string     `gorm:"column:code"`
	Status    string     `gorm:"column:status"`
	MaxUses   int        `gorm:"column:max_uses"`
	UsedCount int        `gorm:"column:used_count"`
	ExpiresAt *time.Time `gorm:"column:expires_at"`
	Note      string     `gorm:"column:note"`
	CreatedBy *int64     `gorm:"column:created_by"`
	CreatedAt time.Time  `gorm:"column:created_at"`
}

func (InviteCode) TableName() string { return "invite_codes" }

// InviteCodeUsage 记录邀请码使用。
type InviteCodeUsage struct {
	ID           int64     `gorm:"column:id;primaryKey;autoIncrement"`
	InviteCodeID int64     `gorm:"column:invite_code_id"`
	UserID       int64     `gorm:"column:user_id"`
	CreatedAt    time.Time `gorm:"column:created_at"`
}

func (InviteCodeUsage) TableName() string { return "invite_code_usages" }

// AuditLog 是运营与人工操作审计。
type AuditLog struct {
	ID         int64          `gorm:"column:id;primaryKey;autoIncrement"`
	ActorType  string         `gorm:"column:actor_type"`
	ActorID    string         `gorm:"column:actor_id"`
	Action     string         `gorm:"column:action"`
	Target     string         `gorm:"column:target"`
	DetailJSON datatypes.JSON `gorm:"column:detail_json"`
	IPHash     *string        `gorm:"column:ip_hash"`
	CreatedAt  time.Time      `gorm:"column:created_at"`
}

func (AuditLog) TableName() string { return "audit_logs" }

// SignupRiskEvent 记录注册风控结果（不存明文 IP）。
type SignupRiskEvent struct {
	ID          int64     `gorm:"column:id;primaryKey;autoIncrement"`
	EmailDomain string    `gorm:"column:email_domain"`
	IPHash      *string   `gorm:"column:ip_hash"`
	Result      string    `gorm:"column:result"`
	Reason      string    `gorm:"column:reason"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

func (SignupRiskEvent) TableName() string { return "signup_risk_events" }

// SystemConfig 存运行期开关与阈值。
type SystemConfig struct {
	ID        int64          `gorm:"column:id;primaryKey;autoIncrement"`
	Key       string         `gorm:"column:key"`
	ValueJSON datatypes.JSON `gorm:"column:value_json"`
	UpdatedBy *int64         `gorm:"column:updated_by"`
	UpdatedAt time.Time      `gorm:"column:updated_at"`
}

func (SystemConfig) TableName() string { return "system_config" }

// DomainRule 既存规则也存统计（kind: black / white / observe）。
type DomainRule struct {
	ID             int64     `gorm:"column:id;primaryKey;autoIncrement"`
	Domain         string    `gorm:"column:domain"`
	Kind           string    `gorm:"column:kind"`
	Source         string    `gorm:"column:source"`
	SampleCount    int       `gorm:"column:sample_count"`
	UnrelatedRatio float64   `gorm:"column:unrelated_ratio"`
	Status         string    `gorm:"column:status"`
	UpdatedBy      *int64    `gorm:"column:updated_by"`
	UpdatedAt      time.Time `gorm:"column:updated_at"`
}

func (DomainRule) TableName() string { return "domain_rules" }

// PromptVersion 是提示词版本（draft → gray → active → archived）。
type PromptVersion struct {
	ID         int64          `gorm:"column:id;primaryKey;autoIncrement"`
	Version    string         `gorm:"column:version"`
	Status     string         `gorm:"column:status"`
	BlocksJSON datatypes.JSON `gorm:"column:blocks_json"`
	GrayRatio  float64        `gorm:"column:gray_ratio"`
	Note       string         `gorm:"column:note"`
	CreatedBy  *int64         `gorm:"column:created_by"`
	CreatedAt  time.Time      `gorm:"column:created_at"`
}

func (PromptVersion) TableName() string { return "prompt_versions" }

// ProviderQuotaSnapshot 是上游通道三窗口额度快照（percent 为 0–1 小数）。
type ProviderQuotaSnapshot struct {
	ID         int64          `gorm:"column:id;primaryKey;autoIncrement"`
	Provider   string         `gorm:"column:provider"`
	Model      string         `gorm:"column:model"`
	WindowKind string         `gorm:"column:window_kind"`
	Percent    float64        `gorm:"column:percent"`
	Status     string         `gorm:"column:status"`
	ResetsAt   *time.Time     `gorm:"column:resets_at"`
	Source     string         `gorm:"column:source"`
	CheckedAt  time.Time      `gorm:"column:checked_at"`
	RawJSON    datatypes.JSON `gorm:"column:raw_json"`
}

func (ProviderQuotaSnapshot) TableName() string { return "provider_quota_snapshots" }
