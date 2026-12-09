package repository

import "time"

// CreditLedger 是积分流水（余额以 users.credit_balance 为权威，D17）。
type CreditLedger struct {
	ID           int64     `gorm:"column:id;primaryKey;autoIncrement"`
	UserID       int64     `gorm:"column:user_id"`
	Delta        int64     `gorm:"column:delta"`
	BalanceAfter int64     `gorm:"column:balance_after"`
	Type         string    `gorm:"column:type"`
	RefType      string    `gorm:"column:ref_type"`
	RefID        string    `gorm:"column:ref_id"`
	CreatedAt    time.Time `gorm:"column:created_at"`
}

func (CreditLedger) TableName() string { return "credit_ledger" }

// ConsumeRecord 按 (annotation_task_id, attempt) 保证扣费幂等。
type ConsumeRecord struct {
	ID               int64     `gorm:"column:id;primaryKey;autoIncrement"`
	APIKeyID         *int64    `gorm:"column:api_key_id"`
	UserID           int64     `gorm:"column:user_id"`
	BatchID          string    `gorm:"column:batch_id"`
	AnnotationTaskID int64     `gorm:"column:annotation_task_id"`
	Attempt          int       `gorm:"column:attempt"`
	Rigor            string    `gorm:"column:rigor"`
	Units            int       `gorm:"column:units"`
	CreatedAt        time.Time `gorm:"column:created_at"`
}

func (ConsumeRecord) TableName() string { return "consume_records" }

// Order 是充值订单（支付通道未接入，占位）。
type Order struct {
	ID         int64      `gorm:"column:id;primaryKey;autoIncrement"`
	PublicID   string     `gorm:"column:public_id"`
	UserID     int64      `gorm:"column:user_id"`
	AmountYuan int        `gorm:"column:amount_yuan"`
	Credits    int        `gorm:"column:credits"`
	Channel    string     `gorm:"column:channel"`
	Status     string     `gorm:"column:status"`
	PaidAt     *time.Time `gorm:"column:paid_at"`
	CreatedAt  time.Time  `gorm:"column:created_at"`
}

func (Order) TableName() string { return "orders" }

// RetryQuotaUsage 是用户级重试配额的当日累计（PG 为权威）。
type RetryQuotaUsage struct {
	ID        int64     `gorm:"column:id;primaryKey;autoIncrement"`
	UserID    int64     `gorm:"column:user_id"`
	UsageDate time.Time `gorm:"column:usage_date;type:date"`
	UsedCount int       `gorm:"column:used_count"`
}

func (RetryQuotaUsage) TableName() string { return "retry_quota_usage" }

// TaskCostLog 是单条任务的成本与流式指标汇总（只用于观测，不参与计费）。
type TaskCostLog struct {
	ID               int64     `gorm:"column:id;primaryKey;autoIncrement"`
	AnnotationTaskID int64     `gorm:"column:annotation_task_id"`
	Attempt          int       `gorm:"column:attempt"`
	PromptVersion    string    `gorm:"column:prompt_version"`
	Provider         string    `gorm:"column:provider"`
	Model            string    `gorm:"column:model"`
	SearchCalls      int       `gorm:"column:search_calls"`
	FetchCalls       int       `gorm:"column:fetch_calls"`
	ToolCostMicros   int64     `gorm:"column:tool_cost_micros"`
	ModelCostMicros  int64     `gorm:"column:model_cost_micros"`
	TokensIn         int       `gorm:"column:tokens_in"`
	TokensOut        int       `gorm:"column:tokens_out"`
	TTFTMs           *int      `gorm:"column:ttft_ms"`
	TTAFTMs          *int      `gorm:"column:ttaft_ms"`
	TokensPerSec     *float64  `gorm:"column:tokens_per_sec"`
	EstCostMicros    int64     `gorm:"column:est_cost_micros"`
	CreatedAt        time.Time `gorm:"column:created_at"`
}

func (TaskCostLog) TableName() string { return "task_cost_logs" }

// ToolCallLog 每次工具调用一行，缓存命中必记（07 §3.6）。
type ToolCallLog struct {
	ID               int64     `gorm:"column:id;primaryKey;autoIncrement"`
	AnnotationTaskID *int64    `gorm:"column:annotation_task_id"`
	UserID           *int64    `gorm:"column:user_id"`
	Kind             string    `gorm:"column:kind"`
	Target           string    `gorm:"column:target"`
	TargetHash       *string   `gorm:"column:target_hash"`
	Domain           string    `gorm:"column:domain"`
	FromCache        bool      `gorm:"column:from_cache"`
	ResultCount      int       `gorm:"column:result_count"`
	CharsOut         int       `gorm:"column:chars_out"`
	LatencyMs        int       `gorm:"column:latency_ms"`
	ErrorCode        *string   `gorm:"column:error_code"`
	RAGLevel         *string   `gorm:"column:rag_level"`
	PageID           *int64    `gorm:"column:page_id"`
	CreatedAt        time.Time `gorm:"column:created_at"`
}

func (ToolCallLog) TableName() string { return "tool_call_logs" }

// ModelCallLog 每次流式 LLM 请求一行，是 TTFT/TTAFT/token/s 的最小归因单元。
type ModelCallLog struct {
	ID               int64     `gorm:"column:id;primaryKey;autoIncrement"`
	TraceID          string    `gorm:"column:trace_id"`
	AnnotationTaskID *int64    `gorm:"column:annotation_task_id"`
	TurnIndex        int       `gorm:"column:turn_index"`
	Provider         string    `gorm:"column:provider"`
	Model            string    `gorm:"column:model"`
	Protocol         string    `gorm:"column:protocol"`
	PromptVersion    string    `gorm:"column:prompt_version"`
	ServerVersion    string    `gorm:"column:server_version"`
	StatusCode       int       `gorm:"column:status_code"`
	TTFTMs           *int      `gorm:"column:ttft_ms"`
	TTAFTMs          *int      `gorm:"column:ttaft_ms"`
	TokensPerSec     *float64  `gorm:"column:tokens_per_sec"`
	LatencyMs        int       `gorm:"column:latency_ms"`
	TokensIn         int       `gorm:"column:tokens_in"`
	TokensCached     int       `gorm:"column:tokens_cached"`
	TokensOut        int       `gorm:"column:tokens_out"`
	RetryCount       int       `gorm:"column:retry_count"`
	ErrorCode        *string   `gorm:"column:error_code"`
	ResponseDigest   string    `gorm:"column:response_digest"`
	CreatedAt        time.Time `gorm:"column:created_at"`
}

func (ModelCallLog) TableName() string { return "model_call_logs" }
