package dto

import (
	"encoding/json"
	"time"
)

// RegisterRequest 是 POST /auth/register 的入参。
type RegisterRequest struct {
	Email      string `json:"email" binding:"required"`
	Password   string `json:"password" binding:"required"`
	InviteCode string `json:"invite_code"`
}

// LoginRequest 是 POST /auth/login 的入参。
type LoginRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// RefreshRequest 是 POST /auth/refresh 的入参。
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

// AuthResponse 是注册 / 登录 / 刷新的成功结构。
type AuthResponse struct {
	UserID        string   `json:"user_id"`
	Email         string   `json:"email"`
	Authority     string   `json:"authority"`
	RegisteredVia string   `json:"registered_via,omitempty"`
	Rigors        []string `json:"rigors"`
	AccessToken   string   `json:"access_token"`
	RefreshToken  string   `json:"refresh_token"`
	ExpiresIn     int      `json:"expires_in"`
}

// SignupPolicyResponse 是 GET /auth/signup-policy 的响应。
type SignupPolicyResponse struct {
	PublicSignupEnabled bool `json:"public_signup_enabled"`
	RequireInviteCode   bool `json:"require_invite_code"`
	InviteCodeOptional  bool `json:"invite_code_optional"`
}

// MeResponse 是 GET /me 的响应。
type MeResponse struct {
	UserID        string     `json:"user_id"`
	Email         string     `json:"email"`
	Authority     string     `json:"authority"`
	RegisteredVia string     `json:"registered_via"`
	Role          string     `json:"role"`
	Rigors        []string   `json:"rigors"`
	DefaultRigor  string     `json:"default_rigor"`
	CreditBalance int64      `json:"credit_balance"`
	CreatedAt     time.Time  `json:"created_at"`
	UpgradedAt    *time.Time `json:"upgraded_at"`
}

// PreferencesRequest 是 PATCH /me/preferences 的入参。
// low_credit_warn_absolute 用 RawMessage 区分「未提供」与显式 null（恢复默认）。
type PreferencesRequest struct {
	DefaultRigor          *string         `json:"default_rigor"`
	LowCreditWarnAbsolute json.RawMessage `json:"low_credit_warn_absolute"`
	LowCreditAlertEnabled *bool           `json:"low_credit_alert_enabled"`
}

// PreferencesResponse 是偏好对象。
type PreferencesResponse struct {
	DefaultRigor          string `json:"default_rigor"`
	LowCreditWarnAbsolute *int   `json:"low_credit_warn_absolute"`
	LowCreditAlertEnabled bool   `json:"low_credit_alert_enabled"`
}

// InviteUpgradeRequest 是 POST /me/invite-upgrade 的入参。
type InviteUpgradeRequest struct {
	InviteCode string `json:"invite_code" binding:"required"`
}

// InviteUpgradeResponse 是升级成功结构。
type InviteUpgradeResponse struct {
	Authority string   `json:"authority"`
	Rigors    []string `json:"rigors"`
}

// DeleteAccountResponse 是 DELETE /me 的响应（D34）。
type DeleteAccountResponse struct {
	Deleted bool `json:"deleted"`
}

// LogoutResponse 是登出结果。
type LogoutResponse struct {
	Revoked int64 `json:"revoked"`
}

// ForgotPasswordRequest / ResetPasswordRequest / ChangePasswordRequest。
type ForgotPasswordRequest struct {
	Email string `json:"email" binding:"required"`
}

type ResetPasswordRequest struct {
	Token       string `json:"token" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}

type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}
