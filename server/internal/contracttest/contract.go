// Package contracttest 用 httptest 跑契约样本（docs/design/08 §3）。
// 契约样本是唯一事实来源：期望值只从 JSON 读取，测试里不内联。
package contracttest

import "time"

// Contract 是契约样本的结构。
type Contract struct {
	ID        string `json:"id"`
	Doc       string `json:"doc"`
	Seed      *Seed  `json:"seed,omitempty"`
	Setup     []Step `json:"setup,omitempty"`
	AfterSeed []Step `json:"after_seed,omitempty"`
	Request   Step   `json:"request"`
	Expected  Expect `json:"expected"`
}

// Seed 是独立声明的种子数据（禁止从期望响应体反推）。
type Seed struct {
	SystemConfig map[string]any  `json:"system_config,omitempty"`
	InviteCodes  []SeedInvite    `json:"invite_codes,omitempty"`
	Users        []SeedUser      `json:"users,omitempty"`
	Results      []SeedResult    `json:"results,omitempty"`
	RetryUsage   []SeedRetry     `json:"retry_usage,omitempty"`
	APIKeys      []SeedAPIKey    `json:"api_keys,omitempty"`
	CreditLedger []SeedLedger    `json:"credit_ledger,omitempty"`
	ConsumeRows  []SeedConsume   `json:"consume_records,omitempty"`
	DomainRules  []SeedRule      `json:"domain_rules,omitempty"`
	Prompts      []SeedPrompt    `json:"prompts,omitempty"`
	Quotas       []SeedQuota     `json:"provider_quotas,omitempty"`
	RiskEvents   []SeedRisk      `json:"risk_events,omitempty"`
	ToolCalls    []SeedToolCall  `json:"tool_calls,omitempty"`
	ModelCalls   []SeedModelCall `json:"model_calls,omitempty"`
	CostLogs     []SeedCostLog   `json:"cost_logs,omitempty"`
}

// SeedQuota 声明一条通道额度快照（percent 为 0–1 小数）。
type SeedQuota struct {
	Provider   string     `json:"provider,omitempty"`
	Model      string     `json:"model,omitempty"`
	WindowKind string     `json:"window_kind"`
	Percent    float64    `json:"percent"`
	Status     string     `json:"status,omitempty"`
	ResetsAt   *time.Time `json:"resets_at,omitempty"`
}

// SeedPrompt 声明一个提示词版本（blocks 为 10 个区块的 JSON）。
type SeedPrompt struct {
	Version   string         `json:"version"`
	Status    string         `json:"status,omitempty"`
	Note      string         `json:"note,omitempty"`
	GrayRatio float64        `json:"gray_ratio,omitempty"`
	Blocks    map[string]any `json:"blocks,omitempty"`
}

// SeedRule 声明一条域名规则。
type SeedRule struct {
	Domain         string  `json:"domain"`
	Kind           string  `json:"kind,omitempty"`
	Source         string  `json:"source,omitempty"`
	Status         string  `json:"status,omitempty"`
	SampleCount    int     `json:"sample_count,omitempty"`
	UnrelatedRatio float64 `json:"unrelated_ratio,omitempty"`
}

// SeedRisk 声明一条注册风控事件。
type SeedRisk struct {
	EmailDomain string `json:"email_domain"`
	Result      string `json:"result"`
	Reason      string `json:"reason,omitempty"`
}

// SeedToolCall 给已入库标注任务声明一次工具调用。
type SeedToolCall struct {
	BatchID     string `json:"batch_id"`
	FactID      string `json:"fact_id"`
	Kind        string `json:"kind"`
	Target      string `json:"target"`
	Domain      string `json:"domain,omitempty"`
	FromCache   bool   `json:"from_cache,omitempty"`
	ResultCount int    `json:"result_count,omitempty"`
	CharsOut    int    `json:"chars_out,omitempty"`
	LatencyMs   int    `json:"latency_ms,omitempty"`
	RAGLevel    string `json:"rag_level,omitempty"`
	ErrorCode   string `json:"error_code,omitempty"`
}

// SeedModelCall 声明一次流式模型调用（TTFT 在 turn 0，TTAFT 在 turn ≥ 1）。
type SeedModelCall struct {
	BatchID        string   `json:"batch_id"`
	FactID         string   `json:"fact_id"`
	TurnIndex      int      `json:"turn_index"`
	Provider       string   `json:"provider"`
	Model          string   `json:"model"`
	Protocol       string   `json:"protocol,omitempty"`
	PromptVersion  string   `json:"prompt_version"`
	ServerVersion  string   `json:"server_version,omitempty"`
	TTFTMs         *int     `json:"ttft_ms,omitempty"`
	TTAFTMs        *int     `json:"ttaft_ms,omitempty"`
	TokensPerSec   *float64 `json:"tokens_per_sec,omitempty"`
	LatencyMs      int      `json:"latency_ms,omitempty"`
	TokensIn       int      `json:"tokens_in,omitempty"`
	TokensCached   int      `json:"tokens_cached,omitempty"`
	TokensOut      int      `json:"tokens_out,omitempty"`
	ErrorCode      string   `json:"error_code,omitempty"`
	ResponseDigest string   `json:"response_digest,omitempty"`
}

// SeedCostLog 声明一条单任务成本记录。
type SeedCostLog struct {
	BatchID         string `json:"batch_id"`
	FactID          string `json:"fact_id"`
	Provider        string `json:"provider"`
	Model           string `json:"model"`
	PromptVersion   string `json:"prompt_version"`
	ToolCostMicros  int64  `json:"tool_cost_micros"`
	ModelCostMicros int64  `json:"model_cost_micros"`
	TokensIn        int    `json:"tokens_in,omitempty"`
	TokensOut       int    `json:"tokens_out,omitempty"`
}

// SeedLedger 声明一条积分流水（余额仍以 users.credit_balance 为权威）。
type SeedLedger struct {
	Email        string `json:"email"`
	Type         string `json:"type"`
	Delta        int64  `json:"delta"`
	BalanceAfter int64  `json:"balance_after"`
	RefType      string `json:"ref_type"`
	RefID        string `json:"ref_id"`
}

// SeedConsume 声明一条消费明细；按 (batch_id, fact_id) 找到已入库的标注任务。
type SeedConsume struct {
	Email   string `json:"email"`
	BatchID string `json:"batch_id"`
	FactID  string `json:"fact_id"`
	Rigor   string `json:"rigor,omitempty"`
	Units   int    `json:"units"`
	Attempt int    `json:"attempt,omitempty"`
}

// SeedAPIKey 给已存在用户挂一把 API Key（明文直接写在契约里，仅测试用）。
type SeedAPIKey struct {
	Email string `json:"email"`
	Key   string `json:"key"`
}

// SeedRetry 预设用户当日已用重试额度。
type SeedRetry struct {
	Email     string `json:"email"`
	UsedCount int    `json:"used_count"`
}

// SeedResult 给已入库的标注任务声明一条当前核验结果（供编辑 / 删除 / 反馈用例）。
type SeedResult struct {
	Email          string         `json:"email"`
	BatchID        string         `json:"batch_id"`
	FactID         string         `json:"fact_id"`
	AdoptionStatus string         `json:"adoption_status"`
	RewrittenClaim string         `json:"rewritten_claim"`
	Explanation    string         `json:"explanation"`
	Status         string         `json:"status,omitempty"`
	Attempt        int            `json:"attempt,omitempty"`
	ManualRetries  int            `json:"manual_retry_count,omitempty"`
	TTFTMs         *int           `json:"ttft_ms,omitempty"`
	TTAFTMs        *int           `json:"ttaft_ms,omitempty"`
	TokensPerSec   *float64       `json:"tokens_per_sec,omitempty"`
	DurationMs     *int           `json:"duration_ms,omitempty"`
	RawResponse    string         `json:"raw_response,omitempty"`
	SearchCalls    int            `json:"search_calls,omitempty"`
	FetchCalls     int            `json:"fetch_calls,omitempty"`
	TokensTotal    int            `json:"tokens_total,omitempty"`
	Evidences      []SeedEvidence `json:"evidences,omitempty"`
}

// SeedEvidence 是结果下的证据项（argument 在内部，不下发用户）。
type SeedEvidence struct {
	Link       string   `json:"link"`
	Argument   string   `json:"argument"`
	RawKeyText []string `json:"raw_key_text,omitempty"`
	Authority  bool     `json:"authority"`
	Feedback   string   `json:"feedback,omitempty"`
	Source     string   `json:"source,omitempty"`
}

// SeedInvite 声明一个邀请码。
type SeedInvite struct {
	Code      string     `json:"code"`
	MaxUses   int        `json:"max_uses"`
	Status    string     `json:"status,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// SeedUser 声明一个用户；密码由测试进程哈希后落库。
type SeedUser struct {
	Email        string `json:"email"`
	Password     string `json:"password"`
	Authority    string `json:"authority,omitempty"`
	Role         string `json:"role,omitempty"`
	DefaultRigor string `json:"default_rigor,omitempty"`
	Credits      int64  `json:"credits,omitempty"`
}

// Step 是一次 HTTP 调用；store 把响应里的 JSON 路径存成运行期变量。
type Step struct {
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    any               `json:"body,omitempty"`
	Store   map[string]string `json:"store,omitempty"`
}

// Expect 是期望的状态码与响应体（<name> 只校验格式）。
type Expect struct {
	Status int `json:"status"`
	Body   any `json:"body"`
}
