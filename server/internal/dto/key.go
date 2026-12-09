package dto

import "time"

// CreateKeyRequest 是 POST /keys 的入参。
type CreateKeyRequest struct {
	Note string `json:"note"`
}

// UpdateKeyRequest 是 PATCH /keys/{key_id} 的入参。
type UpdateKeyRequest struct {
	Status string `json:"status" binding:"required"`
}

// KeyView 是 Key 列表项；不含完整 key。
type KeyView struct {
	KeyID      string     `json:"key_id"`
	KeyPrefix  string     `json:"key_prefix"`
	Masked     string     `json:"masked"`
	Note       string     `json:"note"`
	Status     string     `json:"status"`
	LastUsedAt *time.Time `json:"last_used_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// KeyCreated 是创建 Key 的响应；完整 key 仅此一次。
type KeyCreated struct {
	KeyID     string    `json:"key_id"`
	Key       string    `json:"key"`
	KeyPrefix string    `json:"key_prefix"`
	Masked    string    `json:"masked"`
	Note      string    `json:"note"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}
