package dto

import "time"

// BalanceThresholds 是低额度阈值。
type BalanceThresholds struct {
	Warn              *int64 `json:"warn"`
	CriticalEstimated *int64 `json:"critical_estimated"`
}

// BalanceResponse 是 GET /credits/balance 的响应。
type BalanceResponse struct {
	Balance                 int64             `json:"balance"`
	LowLevel                string            `json:"low_level"`
	EstimatedRemainingTasks int               `json:"estimated_remaining_tasks"`
	Thresholds              BalanceThresholds `json:"thresholds"`
	ComputedAt              time.Time         `json:"computed_at"`
}

// LedgerItem 是流水项。
type LedgerItem struct {
	ID           int64     `json:"id"`
	Type         string    `json:"type"`
	Delta        int64     `json:"delta"`
	BalanceAfter int64     `json:"balance_after"`
	RefType      string    `json:"ref_type"`
	RefID        string    `json:"ref_id"`
	BatchID      string    `json:"batch_id,omitempty"`
	Rigor        string    `json:"rigor,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// ConsumeItem 是消费明细项。
type ConsumeItem struct {
	ID        int64     `json:"id"`
	TaskID    string    `json:"task_id"`
	BatchID   string    `json:"batch_id"`
	FactID    string    `json:"fact_id"`
	Rigor     string    `json:"rigor"`
	Units     int       `json:"units"`
	Attempt   int       `json:"attempt"`
	APIKeyID  *string   `json:"api_key_id"`
	CreatedAt time.Time `json:"created_at"`
}

// ConsumeSummary 是筛选范围内的合计。
type ConsumeSummary struct {
	Units           int64 `json:"units"`
	AnnotationTasks int64 `json:"annotation_tasks"`
}

// ConsumePage 是消费明细分页响应（比通用 Page 多 summary）。
type ConsumePage struct {
	Items      []ConsumeItem  `json:"items"`
	NextCursor *string        `json:"next_cursor"`
	Total      *int64         `json:"total"`
	Summary    ConsumeSummary `json:"summary"`
}

// RechargeRequest 是 POST /credits/recharge 的入参。
type RechargeRequest struct {
	AmountYuan int    `json:"amount_yuan" binding:"required"`
	Channel    string `json:"channel"`
}

// OrderResponse 是 GET /orders/{order_id} 的响应。
type OrderResponse struct {
	OrderID    string     `json:"order_id"`
	Status     string     `json:"status"`
	AmountYuan int        `json:"amount_yuan"`
	Credits    int        `json:"credits"`
	PaidAt     *time.Time `json:"paid_at"`
}
