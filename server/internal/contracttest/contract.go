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
	SystemConfig map[string]any `json:"system_config,omitempty"`
	InviteCodes  []SeedInvite   `json:"invite_codes,omitempty"`
	Users        []SeedUser     `json:"users,omitempty"`
	Results      []SeedResult   `json:"results,omitempty"`
	RetryUsage   []SeedRetry    `json:"retry_usage,omitempty"`
	APIKeys      []SeedAPIKey   `json:"api_keys,omitempty"`
	CreditLedger []SeedLedger   `json:"credit_ledger,omitempty"`
	ConsumeRows  []SeedConsume  `json:"consume_records,omitempty"`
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
