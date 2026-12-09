// Package msvcErrors 定义业务错误码、分类与对外转译。
// 码表与折叠规则见 docs/design/02 §7；对外码见 docs/design/06-API接口/README.md §3。
package msvcErrors

import "net/http"

// Code 是业务码。
type Code string

// Class 是错误分类（02 §7.2）。
type Class string

const (
	ClassTransient  Class = "transient"
	ClassModel      Class = "model"
	ClassInternal   Class = "internal"
	ClassPermanent  Class = "permanent"
	ClassUserAction Class = "user_action"
	ClassProtocol   Class = "protocol"
)

// 错误码常量。
const (
	ETimeout              Code = "E_TIMEOUT"
	ENetwork              Code = "E_NETWORK"
	EUpstream5xx          Code = "E_UPSTREAM_5XX"
	ERateLimit            Code = "E_RATE_LIMIT"
	EParseFailed          Code = "E_PARSE_FAILED"
	EEmptyStatus          Code = "E_EMPTY_STATUS"
	EBudgetExhausted      Code = "E_BUDGET_EXHAUSTED"
	EQuotaExceeded        Code = "E_QUOTA_EXCEEDED"
	ERetryLimit           Code = "E_RETRY_LIMIT"
	EConcurrencyExceeded  Code = "E_CONCURRENCY_EXCEEDED"
	EKeyInvalid           Code = "E_KEY_INVALID"
	EContentRejected      Code = "E_CONTENT_REJECTED"
	EInternal             Code = "E_INTERNAL"
	EUnauthorized         Code = "E_UNAUTHORIZED"
	EForbidden            Code = "E_FORBIDDEN"
	ENotFound             Code = "E_NOT_FOUND"
	EValidation           Code = "E_VALIDATION"
	EConflict             Code = "E_CONFLICT"
	EInviteInvalid        Code = "E_INVITE_INVALID"
	ERegistrationRejected Code = "E_REGISTRATION_REJECTED"
	EPlanExpired          Code = "E_PLAN_EXPIRED"
	EPaymentUnavailable   Code = "E_PAYMENT_UNAVAILABLE"
)

// Info 是码表的静态属性。
type Info struct {
	Class       Class
	HTTPStatus  int
	Message     string
	RetryAfterS int
}

var table = map[Code]Info{
	ETimeout:              {ClassTransient, http.StatusInternalServerError, "上游请求超时", 0},
	ENetwork:              {ClassTransient, http.StatusInternalServerError, "网络连接失败", 0},
	EUpstream5xx:          {ClassTransient, http.StatusInternalServerError, "上游服务异常", 0},
	EParseFailed:          {ClassModel, http.StatusInternalServerError, "模型输出解析失败", 0},
	EEmptyStatus:          {ClassModel, http.StatusInternalServerError, "采纳情况为空", 0},
	EBudgetExhausted:      {ClassModel, http.StatusInternalServerError, "单条任务资源预算耗尽", 0},
	EInternal:             {ClassInternal, http.StatusInternalServerError, "内部错误，请稍后重试", 0},
	EContentRejected:      {ClassPermanent, http.StatusUnprocessableEntity, "内容被上游拒绝，结果不可用", 0},
	EQuotaExceeded:        {ClassUserAction, http.StatusPaymentRequired, "积分不足，请充值后继续", 0},
	EPlanExpired:          {ClassUserAction, http.StatusPaymentRequired, "套餐已到期", 0},
	EConcurrencyExceeded:  {ClassUserAction, http.StatusTooManyRequests, "并发批次数超限", 1},
	ERetryLimit:           {ClassUserAction, http.StatusConflict, "重试额度已用完", 0},
	EKeyInvalid:           {ClassUserAction, http.StatusUnauthorized, "API Key 无效，请重新填入 key", 0},
	EUnauthorized:         {ClassProtocol, http.StatusUnauthorized, "未认证或凭据无效", 0},
	EForbidden:            {ClassProtocol, http.StatusForbidden, "没有权限执行该操作", 0},
	ENotFound:             {ClassProtocol, http.StatusNotFound, "资源不存在", 0},
	EValidation:           {ClassProtocol, http.StatusBadRequest, "参数错误", 0},
	EConflict:             {ClassProtocol, http.StatusConflict, "操作冲突", 0},
	EInviteInvalid:        {ClassProtocol, http.StatusBadRequest, "邀请码无效或已用尽", 0},
	ERegistrationRejected: {ClassProtocol, http.StatusBadRequest, "注册被拒绝", 0},
	EPaymentUnavailable:   {ClassProtocol, http.StatusConflict, "充值通道暂未开放", 0},
	ERateLimit:            {ClassProtocol, http.StatusTooManyRequests, "请求过于频繁，请稍后再试", 1},
}

// Lookup 返回码表属性；未知码按 E_INTERNAL 处理。
func Lookup(c Code) Info {
	if info, ok := table[c]; ok {
		return info
	}
	return table[EInternal]
}

// All 返回全部码，供测试与文档守护使用。
func All() []Code {
	out := make([]Code, 0, len(table))
	for c := range table {
		out = append(out, c)
	}
	return out
}
