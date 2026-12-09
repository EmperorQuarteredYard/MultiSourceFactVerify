// Package contracttest 用 httptest 跑契约样本（docs/design/08 §3）。
// 契约样本是唯一事实来源：期望值只从 JSON 读取，测试里不内联。
package contracttest

import "time"

// Contract 是契约样本的结构。
type Contract struct {
	ID       string `json:"id"`
	Doc      string `json:"doc"`
	Seed     *Seed  `json:"seed,omitempty"`
	Setup    []Step `json:"setup,omitempty"`
	Request  Step   `json:"request"`
	Expected Expect `json:"expected"`
}

// Seed 是独立声明的种子数据（禁止从期望响应体反推）。
type Seed struct {
	SystemConfig map[string]any `json:"system_config,omitempty"`
	InviteCodes  []SeedInvite   `json:"invite_codes,omitempty"`
	Users        []SeedUser     `json:"users,omitempty"`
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
