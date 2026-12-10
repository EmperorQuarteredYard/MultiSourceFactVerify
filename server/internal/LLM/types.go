// Package LLM 封装与大模型提供商的流式通信与性能指标采集（02 §9）。
// 业务只依赖 Client 接口与 Router，不感知协议差异。
package LLM

import (
	"context"
	"encoding/json"
	"time"
)

// Message 是对话中的一条消息。
type Message struct {
	Role       string     `json:"role"` // system / user / assistant / tool
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

// ToolCall 是模型请求的工具调用。
type ToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// ToolSchema 是提供给模型的工具定义（由 agentTool 注册表导出）。
type ToolSchema struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema"`
}

// Usage 是 token 统计。
type Usage struct {
	In     int
	Cached int
	Out    int
}

// Request 是一次流式请求。
type Request struct {
	System    string
	Messages  []Message
	Tools     []ToolSchema
	MaxTokens int
	// SessionID 写入 x-opencode-session，提高 prompt 缓存命中。
	SessionID string
}

// Metrics 是单轮流式请求的性能指标（02 §9.1）。
type Metrics struct {
	TTFTMs       *int
	TTAFTMs      *int
	TokensPerSec float64
	DurationMs   int
	Tokens       Usage
}

// Response 是一轮完整响应（内部由流式增量拼装）。
type Response struct {
	Content      string
	ToolCalls    []ToolCall
	Metrics      Metrics
	FinishReason string
	RawDigest    string
}

// Client 是模型通道。
type Client interface {
	Name() string
	Protocol() string
	Stream(ctx context.Context, req Request, turnIndex int) (Response, error)
}

// NowFunc 便于测试注入时钟。
type NowFunc func() time.Time
