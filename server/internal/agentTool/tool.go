// Package agentTool 是核验工具的注册表与实现（02 §8）。
// 预算、缓存、审计、截断在 Registry.Invoke 统一施加，各工具不重复实现。
package agentTool

import (
	"context"
	"encoding/json"
	"time"

	"msfv/internal/domain/budget"
)

// Ref 是工具产出的结构化引用。
type Ref struct {
	URL    string
	PageID *int64
}

// Result 是统一出参。
type Result struct {
	Content     string
	Refs        []Ref
	FromCache   bool
	RAGLevel    string
	CharsOut    int
	ResultCount int
}

// Tool 是工具接口。
type Tool interface {
	Name() string
	Description() string
	Schema() json.RawMessage
	BudgetClass() budget.Class
	Call(ctx context.Context, in json.RawMessage) (Result, error)
}

// AuditEntry 是一次工具调用审计（由 service 落 tool_call_logs）。
type AuditEntry struct {
	Kind        string
	Target      string
	TargetHash  string
	Domain      string
	FromCache   bool
	ResultCount int
	CharsOut    int
	LatencyMs   int
	ErrorCode   string
	RAGLevel    string
	PageID      *int64
}

// Auditor 记录工具调用；为 nil 时不记录。
type Auditor interface {
	LogToolCall(ctx context.Context, entry AuditEntry)
}

// Cache 是最小缓存接口（L1）。
type Cache interface {
	Get(ctx context.Context, key string) (string, bool)
	Set(ctx context.Context, key, value string, ttl time.Duration)
}
