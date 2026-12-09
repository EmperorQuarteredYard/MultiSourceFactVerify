package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"msfv/internal/controller/middleware"
	"msfv/internal/msvcErrors"
)

func newTestEngine(h gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.Recovery(), middleware.Trace())
	r.GET("/t", h)
	return r
}

func TestWriteErrFoldsInternalAndHidesDetail(t *testing.T) {
	b := &Base{}
	r := newTestEngine(func(c *gin.Context) {
		b.writeErr(c, msvcErrors.New(msvcErrors.ETimeout))
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/t", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("状态码 = %d", w.Code)
	}
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body["code"] != "E_INTERNAL" || body["data"] != nil || body["trace_id"] == nil {
		t.Fatalf("包络不符合契约: %s", w.Body.String())
	}
	if _, exists := body["detail"]; exists {
		t.Fatalf("用户端不应出现 detail: %s", w.Body.String())
	}
}

func TestWriteErrKeepsQuotaAndFields(t *testing.T) {
	b := &Base{}
	r := newTestEngine(func(c *gin.Context) {
		b.writeErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("email", "必填"))
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/t", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("状态码 = %d", w.Code)
	}
	var body struct {
		Code string `json:"code"`
		Data struct {
			Fields map[string]string `json:"fields"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body.Code != "E_VALIDATION" || body.Data.Fields["email"] == "" {
		t.Fatalf("包络不符合契约: %s", w.Body.String())
	}
}

func TestAdminRouteCarriesDetail(t *testing.T) {
	b := &Base{}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.Trace(), AdminScope())
	r.GET("/t", func(c *gin.Context) { b.writeErr(c, msvcErrors.New(msvcErrors.ETimeout)) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/t", nil))
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body["detail"] == nil || body["detail"] == "" {
		t.Fatalf("管理端应带 detail: %s", w.Body.String())
	}
}
