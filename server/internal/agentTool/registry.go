package agentTool

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"msfv/internal/LLM"
	"msfv/internal/domain/budget"
	"msfv/internal/msvcErrors"
	"msfv/internal/utils"
)

// Registry 是工具注册表。
type Registry struct {
	Tools    map[string]Tool
	Auditor  Auditor
	MaxChars int
	Now      func() time.Time
}

// NewRegistry 构造注册表并注册工具。
func NewRegistry(tools ...Tool) *Registry {
	r := &Registry{Tools: map[string]Tool{}, MaxChars: budget.DefaultMaxChars}
	for _, t := range tools {
		r.Register(t)
	}
	if r.Now == nil {
		r.Now = func() time.Time { return time.Now().UTC() }
	}
	return r
}

// Register 注册工具（同名覆盖）。
func (r *Registry) Register(t Tool) {
	if r.Tools == nil {
		r.Tools = map[string]Tool{}
	}
	r.Tools[t.Name()] = t
}

// Schemas 导出工具定义给 LLM。
func (r *Registry) Schemas() []LLM.ToolSchema {
	out := make([]LLM.ToolSchema, 0, len(r.Tools))
	for _, t := range r.Tools {
		out = append(out, LLM.ToolSchema{Name: t.Name(), Description: t.Description(), Schema: t.Schema()})
	}
	return out
}

// Invoke 执行工具，统一施加预算、截断与审计。
// 预算触顶返回结构化提示而不是异常（07 §3.1）。
func (r *Registry) Invoke(ctx context.Context, name string, args json.RawMessage, b *budget.Budget) (Result, error) {
	t, ok := r.Tools[name]
	if !ok {
		return Result{}, msvcErrors.New(msvcErrors.EValidation).WithMessage("未知工具：" + name)
	}
	class := t.BudgetClass()
	if b != nil && !b.Allow(class) {
		res := Result{Content: budget.ExhaustedMessage(class), RAGLevel: "miss"}
		r.audit(ctx, name, args, res, nil, 0)
		return res, nil
	}
	start := r.Now()
	res, err := t.Call(ctx, args)
	res.CharsOut = len([]rune(res.Content))
	max := r.MaxChars
	if max <= 0 {
		max = budget.DefaultMaxChars
	}
	if res.CharsOut > max {
		res.Content = utils.Truncate(res.Content, max)
		res.CharsOut = len([]rune(res.Content))
	}
	latency := int(r.Now().Sub(start).Milliseconds())
	r.audit(ctx, name, args, res, err, latency)
	if err != nil {
		return res, err
	}
	if b != nil {
		b.Charge(class)
		if res.FromCache && class != budget.ClassOther {
			// 缓存命中不消耗上游调用费，但仍计入预算次数（防止无限循环）。
		}
	}
	return res, nil
}

func (r *Registry) audit(ctx context.Context, name string, args json.RawMessage, res Result, err error, latency int) {
	if r.Auditor == nil {
		return
	}
	entry := AuditEntry{
		Kind: name, Target: target(args), TargetHash: hashTarget(target(args)),
		FromCache: res.FromCache, ResultCount: res.ResultCount, CharsOut: res.CharsOut,
		LatencyMs: latency, RAGLevel: res.RAGLevel,
	}
	if name == "web_fetch" {
		entry.Domain = utils.DomainOf(entry.Target)
	}
	if len(res.Refs) > 0 && res.Refs[0].PageID != nil {
		entry.PageID = res.Refs[0].PageID
	}
	if err != nil {
		if e, ok := msvcErrors.As(err); ok {
			entry.ErrorCode = string(e.Code)
		} else {
			entry.ErrorCode = string(msvcErrors.EInternal)
		}
	}
	r.Auditor.LogToolCall(ctx, entry)
}

func target(args json.RawMessage) string {
	var m map[string]any
	_ = json.Unmarshal(args, &m)
	for _, k := range []string{"url", "query", "text"} {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	return string(args)
}

func hashTarget(s string) string { return utils.URLHash(strings.TrimSpace(s)) }
