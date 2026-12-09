package msvcErrors

// Public 是转译后的对外响应属性。
type Public struct {
	Code       Code
	Class      Class
	Message    string
	HTTPStatus int
	Data       any
	Detail     string
	RetryAfter int
}

// Translate 是 controller 将下游错误转换为对外响应的唯一函数（02 §7.3）。
//
// 折叠范围只有 transient / model / internal 三类（B2）：
// 对外一律 E_INTERNAL + 500 + 通用文案，真实码与原因只进 Detail（仅管理端下发）与日志。
func Translate(err error) Public {
	if err == nil {
		info := Lookup(EInternal)
		return Public{Code: EInternal, Class: info.Class, Message: info.Message, HTTPStatus: info.HTTPStatus}
	}
	e, ok := As(err)
	if !ok {
		info := Lookup(EInternal)
		return Public{
			Code: EInternal, Class: info.Class, Message: info.Message,
			HTTPStatus: info.HTTPStatus, Detail: err.Error(),
		}
	}
	info := Lookup(e.Code)
	e.Class = info.Class

	switch e.Class {
	case ClassTransient, ClassModel, ClassInternal:
		inner := Lookup(EInternal)
		return Public{
			Code: EInternal, Class: inner.Class, Message: inner.Message,
			HTTPStatus: inner.HTTPStatus, Detail: e.detailText(),
		}
	default:
		msg := e.Message
		if msg == "" {
			msg = info.Message
		}
		pub := Public{
			Code: e.Code, Class: e.Class, Message: msg,
			HTTPStatus: info.HTTPStatus, Detail: e.detailText(), RetryAfter: info.RetryAfterS,
		}
		if e.Data != nil {
			pub.Data = e.Data
		}
		switch e.Code {
		case EValidation:
			if len(e.Fields) > 0 {
				pub.Data = map[string]any{"fields": e.Fields}
			}
		case ERetryLimit:
			if e.Scope != "" {
				pub.Data = map[string]any{"scope": e.Scope}
			}
		}
		return pub
	}
}

func (e *Error) detailText() string {
	out := string(e.Code)
	if e.Message != "" {
		out += ": " + e.Message
	}
	if e.Cause != nil {
		out += ": " + e.Cause.Error()
	}
	if e.Detail != "" {
		out += " (" + e.Detail + ")"
	}
	return out
}
