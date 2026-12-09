package msvcErrors

import (
	"errors"
	"fmt"
)

// Error 是全项目统一的业务错误类型（02 §7.3）。
type Error struct {
	Code    Code
	Class   Class
	Message string
	Scope   string
	Detail  string
	Fields  map[string]string
	Data    any // 结构化附加数据（如 rejected_rows），优先于默认 data
	Cause   error
}

// Error 实现 error。
func (e *Error) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap 支持 errors.Is / errors.As。
func (e *Error) Unwrap() error { return e.Cause }

// New 构造业务错误。
func New(code Code) *Error {
	info := Lookup(code)
	return &Error{Code: code, Class: info.Class, Message: info.Message}
}

// Newf 构造带自定义消息的业务错误。
func Newf(code Code, format string, args ...any) *Error {
	e := New(code)
	e.Message = fmt.Sprintf(format, args...)
	return e
}

// Wrap 包装底层错误。
func Wrap(code Code, cause error, msg string) *Error {
	e := New(code)
	if msg != "" {
		e.Message = msg
	}
	e.Cause = cause
	return e
}

// WithScope 设置作用域（E_RETRY_LIMIT / E_CONCURRENCY_EXCEEDED）。
func (e *Error) WithScope(scope string) *Error {
	cp := *e
	cp.Scope = scope
	return &cp
}

// WithFields 设置字段错误（E_VALIDATION）。
func (e *Error) WithFields(fields map[string]string) *Error {
	cp := *e
	cp.Fields = fields
	return &cp
}

// WithField 追加单个字段错误。
func (e *Error) WithField(field, reason string) *Error {
	cp := *e
	cp.Fields = map[string]string{}
	for k, v := range e.Fields {
		cp.Fields[k] = v
	}
	cp.Fields[field] = reason
	return &cp
}

// WithData 设置结构化附加数据（用于非 fields / scope 的错误详情）。
func (e *Error) WithData(data any) *Error {
	cp := *e
	cp.Data = data
	return &cp
}

// WithMessage 覆盖展示消息。
func (e *Error) WithMessage(msg string) *Error {
	cp := *e
	cp.Message = msg
	return &cp
}

// WithDetail 设置管理端可见的归因摘要。
func (e *Error) WithDetail(detail string) *Error {
	cp := *e
	cp.Detail = detail
	return &cp
}

// As 提取 *Error。
func As(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}
