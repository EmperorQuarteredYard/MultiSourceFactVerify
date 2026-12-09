// Package dto 定义对外的请求 / 响应结构与内部传输结构。
// 响应包络见 docs/design/06-API接口/README.md §2：所有 HTTP 响应统一为
// {code, message, data}，失败时 data 为 null 且附 trace_id。
package dto

// Response 是唯一响应包络。
type Response struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
	TraceID string `json:"trace_id,omitempty"`
	Detail  string `json:"detail,omitempty"` // 仅管理端路由
}

// OK 构造成功响应。
func OK(message string, data any) Response {
	if message == "" {
		message = "成功"
	}
	return Response{Code: "OK", Message: message, Data: data}
}

// Fail 构造失败响应。
func Fail(code, message, traceID string) Response {
	return Response{Code: code, Message: message, Data: nil, TraceID: traceID}
}

// Page 是分页列表的固定 data 形态。
type Page[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
	Total      *int64  `json:"total"`
}

// NewPage 构造分页结果；items 为空时序列化为 [] 而不是 null。
func NewPage[T any](items []T, next *string, total *int64) Page[T] {
	if items == nil {
		items = []T{}
	}
	return Page[T]{Items: items, NextCursor: next, Total: total}
}
