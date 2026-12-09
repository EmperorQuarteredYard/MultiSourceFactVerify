package msvcErrors

import (
	"errors"
	"net/http"
	"testing"
)

func TestTranslateFolding(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantCode   Code
		wantStatus int
	}{
		{"timeout 折叠", New(ETimeout), EInternal, http.StatusInternalServerError},
		{"network 折叠", New(ENetwork), EInternal, http.StatusInternalServerError},
		{"upstream5xx 折叠", New(EUpstream5xx), EInternal, http.StatusInternalServerError},
		{"parse 折叠", New(EParseFailed), EInternal, http.StatusInternalServerError},
		{"empty 折叠", New(EEmptyStatus), EInternal, http.StatusInternalServerError},
		{"budget 折叠", New(EBudgetExhausted), EInternal, http.StatusInternalServerError},
		{"internal 原样", New(EInternal), EInternal, http.StatusInternalServerError},
		{"quota 原样", New(EQuotaExceeded), EQuotaExceeded, http.StatusPaymentRequired},
		{"retry_limit 原样", New(ERetryLimit), ERetryLimit, http.StatusConflict},
		{"rate_limit 原样", New(ERateLimit), ERateLimit, http.StatusTooManyRequests},
		{"validation 原样", New(EValidation), EValidation, http.StatusBadRequest},
		{"content_rejected 原样", New(EContentRejected), EContentRejected, http.StatusUnprocessableEntity},
		{"未知错误折叠", errors.New("boom"), EInternal, http.StatusInternalServerError},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Translate(c.err)
			if got.Code != c.wantCode || got.HTTPStatus != c.wantStatus {
				t.Fatalf("Translate = %s/%d，期望 %s/%d", got.Code, got.HTTPStatus, c.wantCode, c.wantStatus)
			}
		})
	}
}

func TestTranslateCarriesActionableData(t *testing.T) {
	v := Translate(New(EValidation).WithField("email", "必填"))
	data, ok := v.Data.(map[string]any)
	if !ok || data["fields"] == nil {
		t.Fatalf("E_VALIDATION 应带 fields: %#v", v.Data)
	}
	r := Translate(New(ERetryLimit).WithScope("user"))
	data, ok = r.Data.(map[string]any)
	if !ok || data["scope"] != "user" {
		t.Fatalf("E_RETRY_LIMIT 应带 scope: %#v", r.Data)
	}
}

func TestTranslateHidesInternalDetailFromMessage(t *testing.T) {
	got := Translate(Wrap(ENetwork, errors.New("dial tcp timeout"), ""))
	if got.Message == "" || got.Code != EInternal {
		t.Fatalf("折叠结果异常: %+v", got)
	}
	if got.Detail == "" {
		t.Fatal("detail 应保留真实归因（仅管理端下发）")
	}
}

func TestAllCodesHaveInfo(t *testing.T) {
	for _, c := range All() {
		info := Lookup(c)
		if info.Message == "" || info.HTTPStatus == 0 || info.Class == "" {
			t.Errorf("码 %s 的码表不完整: %+v", c, info)
		}
	}
}
