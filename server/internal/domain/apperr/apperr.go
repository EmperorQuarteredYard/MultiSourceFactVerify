// Package apperr defines business error codes, their classes, and the single
// place where codes are folded for user-facing responses.
// Authority: docs/design/04 §5.1, 06 §4, 05 §2 B2.
package apperr

import (
	"errors"
	"fmt"
	"net/http"
)

// Class is the error classification used for retry and folding decisions.
type Class string

const (
	ClassTransient  Class = "transient"
	ClassModel      Class = "model"
	ClassUserAction Class = "user_action"
	ClassPermanent  Class = "permanent"
	ClassInternal   Class = "internal"
)

// Business codes. Only a subset is ever visible to users (see Fold).
const (
	CodeTimeout             = "E_TIMEOUT"
	CodeNetwork             = "E_NETWORK"
	CodeUpstream5xx         = "E_UPSTREAM_5XX"
	CodeRateLimit           = "E_RATE_LIMIT"
	CodeInjectionDetected   = "E_INJECTION_DETECTED"
	CodeParseFailed         = "E_PARSE_FAILED"
	CodeEmptyStatus         = "E_EMPTY_STATUS"
	CodeBudgetExhausted     = "E_BUDGET_EXHAUSTED"
	CodeQuotaExceeded       = "E_QUOTA_EXCEEDED"
	CodeRetryLimit          = "E_RETRY_LIMIT"
	CodeConcurrencyExceeded = "E_CONCURRENCY_EXCEEDED"
	CodePlanExpired         = "E_PLAN_EXPIRED"
	CodeKeyInvalid          = "E_KEY_INVALID"
	CodeContentRejected     = "E_CONTENT_REJECTED"
	CodePaymentUnavailable  = "E_PAYMENT_UNAVAILABLE"
	CodeInternal            = "E_INTERNAL"

	// User-facing protocol codes.
	CodeUnauthorized         = "E_UNAUTHORIZED"
	CodeForbidden            = "E_FORBIDDEN"
	CodeNotFound             = "E_NOT_FOUND"
	CodeValidation           = "E_VALIDATION"
	CodeInviteInvalid        = "E_INVITE_INVALID"
	CodeRegistrationRejected = "E_REGISTRATION_REJECTED"
	CodeConflict             = "E_CONFLICT"
)

// Error carries everything needed for classification, retry policy, and output.
type Error struct {
	Code    string
	Class   Class
	Message string // user-facing message (Chinese, actionable where applicable)
	Cause   error  // internal cause; never serialized to user responses
	Scope   string // only for E_RETRY_LIMIT: "item" | "user"
	Detail  string // admin-only diagnosis; omitted from user DTOs
}

func (e *Error) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.Cause }

// Retryable reports whether automatic retry is allowed for this class.
func (e *Error) Retryable() bool {
	return e.Class == ClassTransient || e.Class == ClassModel
}

func New(code string, class Class, msg string) *Error {
	return &Error{Code: code, Class: class, Message: msg}
}

func Wrap(code string, class Class, msg string, cause error) *Error {
	return &Error{Code: code, Class: class, Message: msg, Cause: cause}
}

// Common constructors.

func Validation(msg string) *Error { return New(CodeValidation, ClassPermanent, msg) }
func Unauthorized() *Error {
	return New(CodeUnauthorized, ClassUserAction, "未登录或登录已过期，请重新登录")
}
func Forbidden(msg string) *Error { return New(CodeForbidden, ClassPermanent, msg) }
func NotFound() *Error            { return New(CodeNotFound, ClassPermanent, "资源不存在") }
func Conflict(msg string) *Error  { return New(CodeConflict, ClassPermanent, msg) }
func Internal(cause error) *Error {
	return Wrap(CodeInternal, ClassInternal, "内部错误，请稍后重试", cause)
}
func QuotaExceeded() *Error {
	return New(CodeQuotaExceeded, ClassUserAction, "积分不足，请充值后继续")
}
func RetryLimit(scope string) *Error {
	msg := "该条目的重试次数已用完"
	if scope == "user" {
		msg = "今日重试额度已用完，可明日再试"
	}
	return &Error{Code: CodeRetryLimit, Class: ClassUserAction, Message: msg, Scope: scope}
}
func KeyInvalid() *Error {
	return New(CodeKeyInvalid, ClassUserAction, "凭证无效，请重新填入 key")
}
// PaymentUnavailable is the recharge placeholder: the endpoint exists so clients
// get a deterministic answer, but no payment channel is wired (06 §4).
func PaymentUnavailable() *Error {
	return New(CodePaymentUnavailable, ClassPermanent, "充值功能尚未开放")
}
func InviteInvalid() *Error {
	return New(CodeInviteInvalid, ClassPermanent, "邀请码无效、已过期或用尽")
}
func RegistrationRejected() *Error {
	return New(CodeRegistrationRejected, ClassPermanent, "当前无法完成注册，请稍后重试或更换邮箱")
}
func BudgetExhausted(cause error) *Error {
	return Wrap(CodeBudgetExhausted, ClassModel, "内部错误，请稍后重试", cause)
}
func ParseFailed(cause error) *Error {
	return Wrap(CodeParseFailed, ClassModel, "内部错误，请稍后重试", cause)
}
func EmptyStatus(cause error) *Error {
	return Wrap(CodeEmptyStatus, ClassModel, "内部错误，请稍后重试", cause)
}
func Timeout(cause error) *Error {
	return Wrap(CodeTimeout, ClassTransient, "内部错误，请稍后重试", cause)
}
func Network(cause error) *Error {
	return Wrap(CodeNetwork, ClassTransient, "内部错误，请稍后重试", cause)
}
func Upstream5xx(cause error) *Error {
	return Wrap(CodeUpstream5xx, ClassTransient, "内部错误，请稍后重试", cause)
}
func RateLimited() *Error {
	return New(CodeRateLimit, ClassTransient, "请求过于频繁，请稍后重试")
}
func ContentRejected() *Error {
	return New(CodeContentRejected, ClassPermanent, "结果不可用")
}

// classificationByCode mirrors 04 §5.1. Codes not listed are treated as internal,
// which means they fold — fail closed.
var classificationByCode = map[string]Class{
	CodeTimeout:              ClassTransient,
	CodeNetwork:              ClassTransient,
	CodeUpstream5xx:          ClassTransient,
	CodeRateLimit:            ClassTransient,
	CodeInjectionDetected:    ClassPermanent,
	CodeParseFailed:          ClassModel,
	CodeEmptyStatus:          ClassModel,
	CodeBudgetExhausted:      ClassModel,
	CodeQuotaExceeded:        ClassUserAction,
	CodeRetryLimit:           ClassUserAction,
	CodeConcurrencyExceeded:  ClassUserAction,
	CodePlanExpired:          ClassUserAction,
	CodeKeyInvalid:           ClassUserAction,
	CodeContentRejected:      ClassPermanent,
	CodePaymentUnavailable:   ClassPermanent,
	CodeInternal:             ClassInternal,
	CodeUnauthorized:         ClassUserAction,
	CodeForbidden:            ClassPermanent,
	CodeNotFound:             ClassPermanent,
	CodeValidation:           ClassPermanent,
	CodeInviteInvalid:        ClassPermanent,
	CodeRegistrationRejected: ClassPermanent,
	CodeConflict:             ClassPermanent,
}

// ClassOf returns the classification for a code.
func ClassOf(code string) Class {
	if c, ok := classificationByCode[code]; ok {
		return c
	}
	return ClassInternal
}

// Public is the user-facing error body. `detail` is deliberately absent here;
// admin responses add it explicitly.
type Public struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	TraceID string `json:"trace_id,omitempty"`
	Scope   string `json:"scope,omitempty"`
}

// Fold is the ONLY function that decides whether a business code is folded into
// E_INTERNAL. Per B2, only transient / model / internal fold; permanent and
// user_action codes are returned verbatim.
func Fold(code string) (publicCode string, folded bool) {
	switch ClassOf(code) {
	case ClassTransient, ClassModel, ClassInternal:
		return CodeInternal, true
	default:
		return code, false
	}
}

// ToPublic converts any error into the public representation. Unknown errors
// become E_INTERNAL.
func ToPublic(err error, traceID string) (Public, int) {
	var ae *Error
	if !errors.As(err, &ae) {
		return Public{Code: CodeInternal, Message: "内部错误，请稍后重试", TraceID: traceID}, http.StatusInternalServerError
	}
	code, folded := Fold(ae.Code)
	p := Public{Code: code, Message: ae.Message, TraceID: traceID}
	if folded {
		p.Message = "内部错误，请稍后重试"
	}
	if ae.Code == CodeRetryLimit {
		p.Scope = ae.Scope
	}
	return p, HTTPStatus(ae.Code)
}

// HTTPStatus maps a business code to its HTTP status (06 §4).
func HTTPStatus(code string) int {
	switch code {
	case CodeUnauthorized, CodeKeyInvalid:
		return http.StatusUnauthorized
	case CodeForbidden:
		return http.StatusForbidden
	case CodeNotFound:
		return http.StatusNotFound
	case CodeValidation, CodeInviteInvalid, CodeRegistrationRejected:
		return http.StatusBadRequest
	case CodeConflict, CodeRetryLimit, CodePaymentUnavailable:
		return http.StatusConflict
	case CodeRateLimit, CodeConcurrencyExceeded:
		return http.StatusTooManyRequests
	case CodeQuotaExceeded, CodePlanExpired:
		return http.StatusPaymentRequired
	case CodeContentRejected:
		return http.StatusUnprocessableEntity
	default:
		return http.StatusInternalServerError
	}
}
