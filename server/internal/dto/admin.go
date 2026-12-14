package dto

import "time"

// AdminUserView 是管理端用户列表项。
type AdminUserView struct {
	UserID        string    `json:"user_id"`
	Email         string    `json:"email"`
	Authority     string    `json:"authority"`
	Role          string    `json:"role"`
	Status        string    `json:"status"`
	CreditBalance int64     `json:"credit_balance"`
	RegisteredVia string    `json:"registered_via"`
	Keys          int64     `json:"keys"`
	CreatedAt     time.Time `json:"created_at"`
}

// AdminUserDetail 是用户详情。
type AdminUserDetail struct {
	AdminUserView
	DefaultRigor  string           `json:"default_rigor"`
	Consume30d    int64            `json:"consume_30d"`
	RecentBatches []map[string]any `json:"recent_batches"`
	UpgradedAt    *time.Time       `json:"upgraded_at"`
	LastActiveAt  *time.Time       `json:"last_active_at"`
}

// GrantCreditsRequest 是 POST /admin/v1/credits/grant 的入参。
type GrantCreditsRequest struct {
	UserID  string `json:"user_id" binding:"required"`
	Credits int64  `json:"credits" binding:"required"`
	Reason  string `json:"reason" binding:"required"`
}

// GrantCreditsResponse 是赠送结果。
// AdminResetPasswordResponse 是管理员重置密码的响应（D31）。
type AdminResetPasswordResponse struct {
	UserID string `json:"user_id"`
	Reset  bool   `json:"reset"`
}

type GrantCreditsResponse struct {
	UserID       string `json:"user_id"`
	Credits      int64  `json:"credits"`
	BalanceAfter int64  `json:"balance_after"`
	LedgerID     int64  `json:"ledger_id"`
}

// PromptVersionView 是提示词版本列表项。
type PromptVersionView struct {
	ID        int64          `json:"id"`
	Version   string         `json:"version"`
	Status    string         `json:"status"`
	GrayRatio float64        `json:"gray_ratio"`
	Note      string         `json:"note"`
	Blocks    map[string]any `json:"blocks,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
}

// CreatePromptRequest 是创建提示词版本入参。
type CreatePromptRequest struct {
	Blocks map[string]any `json:"blocks" binding:"required"`
	Note   string         `json:"note"`
}

// UpdatePromptRequest 是编辑草稿入参。
type UpdatePromptRequest struct {
	Blocks    map[string]any `json:"blocks"`
	Note      *string        `json:"note"`
	GrayRatio *float64       `json:"gray_ratio"`
}

// BudgetView 是单任务预算配置。
type BudgetView struct {
	Rigor             string `json:"rigor"`
	MaxSearchPerTask  int    `json:"max_search_per_task"`
	MaxFetchPerTask   int    `json:"max_fetch_per_task"`
	FetchTextMaxChars int    `json:"fetch_text_max_chars"`
	MaxTokensPerTask  int    `json:"max_tokens_per_task"`
}

// UpdateBudgetRequest 是 PATCH /admin/v1/task-budget 入参。
type UpdateBudgetRequest struct {
	Rigor             string `json:"rigor"`
	MaxSearchPerTask  int    `json:"max_search_per_task"`
	MaxFetchPerTask   int    `json:"max_fetch_per_task"`
	FetchTextMaxChars int    `json:"fetch_text_max_chars"`
	MaxTokensPerTask  int    `json:"max_tokens_per_task"`
	Reason            string `json:"reason"`
}
