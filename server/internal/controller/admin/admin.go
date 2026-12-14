// Package admin 实现 /admin/v1 数据驾驶舱与运营治理接口（06/06）。
package admin

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"msfv/internal/controller/httpx"
	"msfv/internal/controller/middleware"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/service"
)

// Controller 持有管理端依赖。
type Controller struct {
	httpx.Base
	Svc *service.Service
}

// New 构造 controller。
func New(b httpx.Base, svc *service.Service) *Controller { return &Controller{Base: b, Svc: svc} }

func (h *Controller) actor(c *gin.Context) (service.Actor, bool) {
	cred := middleware.FromContext(c)
	actor, err := h.Svc.Verify(c.Request.Context(), service.Credential{Bearer: cred.Bearer, APIKey: cred.APIKey}, true)
	if err != nil {
		h.WriteErr(c, err)
		return service.Actor{}, false
	}
	return actor, true
}

func (h *Controller) cursorLimit(c *gin.Context) (int64, int) {
	cursor, _ := strconv.ParseInt(c.Query("cursor"), 10, 64)
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	return cursor, limit
}

func windowSince(raw string) time.Time {
	now := time.Now().UTC()
	switch raw {
	case "1h":
		return now.Add(-time.Hour)
	case "7d":
		return now.AddDate(0, 0, -7)
	case "30d":
		return now.AddDate(0, 0, -30)
	case "24h", "":
		return now.Add(-24 * time.Hour)
	}
	return now.Add(-24 * time.Hour)
}

func parseSince(raw string) time.Time {
	if raw == "" {
		return time.Now().UTC().Add(-24 * time.Hour)
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		return t
	}
	return time.Now().UTC().Add(-24 * time.Hour)
}

// Metrics GET /admin/v1/metrics。
func (h *Controller) Metrics(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	out, err := h.Svc.AdminMetrics(c.Request.Context(), actor, windowSince(c.Query("window")))
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	out["window"] = c.DefaultQuery("window", "24h")
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// ProviderQuota GET /admin/v1/provider-quota。
func (h *Controller) ProviderQuota(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	out, err := h.Svc.AdminProviderQuota(c.Request.Context(), actor)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Fallback POST /admin/v1/provider-quota/fallback。
func (h *Controller) Fallback(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var in struct {
		Enable bool   `json:"enable"`
		Reason string `json:"reason" binding:"required"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("reason", "必填"))
		return
	}
	if err := h.Svc.AdminSetFallback(c.Request.Context(), actor, in.Enable, in.Reason); err != nil {
		h.WriteErr(c, err)
		return
	}
	out, _ := h.Svc.AdminProviderQuota(c.Request.Context(), actor)
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// ToolUsage GET /admin/v1/tool-usage。
func (h *Controller) ToolUsage(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	out, err := h.Svc.AdminToolUsage(c.Request.Context(), actor, parseSince(c.Query("since")))
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// ToolCalls GET /admin/v1/tool-calls。
func (h *Controller) ToolCalls(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	cursor, limit := h.cursorLimit(c)
	out, err := h.Svc.AdminToolCalls(c.Request.Context(), actor, c.Query("task_id"), c.Query("kind"), c.Query("domain"), cursor, limit)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// ModelCalls GET /admin/v1/model-calls。
func (h *Controller) ModelCalls(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	cursor, limit := h.cursorLimit(c)
	var turn *int
	if raw := c.Query("turn_index"); raw != "" {
		v, _ := strconv.Atoi(raw)
		turn = &v
	}
	out, err := h.Svc.AdminModelCalls(c.Request.Context(), actor, c.Query("task_id"), c.Query("provider"), c.Query("model"), c.Query("prompt_version"), turn, cursor, limit)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// CostSummary GET /admin/v1/cost-summary。
func (h *Controller) CostSummary(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	out, err := h.Svc.AdminCostSummary(c.Request.Context(), actor, windowSince(c.DefaultQuery("window", "7d")))
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	out["window"] = c.DefaultQuery("window", "7d")
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// ResetPassword POST /admin/v1/users/{user_id}/password-reset（D31）。
func (h *Controller) ResetPassword(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var in struct {
		NewPassword string `json:"new_password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("new_password", "必填"))
		return
	}
	out, err := h.Svc.AdminResetPassword(c.Request.Context(), actor, c.Param("user_id"), in.NewPassword)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "密码已重置", out)
}

// GrantCredits POST /admin/v1/credits/grant。
func (h *Controller) GrantCredits(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var in dto.GrantCreditsRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("body", "缺少 user_id / credits / reason"))
		return
	}
	out, err := h.Svc.AdminGrantCredits(c.Request.Context(), actor, in)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Reconcile GET /admin/v1/reconcile。
func (h *Controller) Reconcile(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	day := time.Now().UTC()
	if raw := c.Query("date"); raw != "" {
		if t, err := time.Parse("2006-01-02", raw); err == nil {
			day = t
		}
	}
	out, err := h.Svc.AdminReconcile(c.Request.Context(), actor, day)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Users GET /admin/v1/users。
func (h *Controller) Users(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	cursor, limit := h.cursorLimit(c)
	out, err := h.Svc.AdminUsers(c.Request.Context(), actor, strings.TrimSpace(c.Query("q")),
		c.Query("authority"), c.Query("role"), c.Query("status"), cursor, limit)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// UserDetail GET /admin/v1/users/{user_id}。
func (h *Controller) UserDetail(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	out, err := h.Svc.AdminUserDetail(c.Request.Context(), actor, c.Param("user_id"))
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// PatchUser PATCH /admin/v1/users/{user_id}。
func (h *Controller) PatchUser(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var in struct {
		Status    *string `json:"status"`
		Authority *string `json:"authority"`
		Role      *string `json:"role"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误"))
		return
	}
	if err := h.Svc.AdminPatchUser(c.Request.Context(), actor, c.Param("user_id"), in.Status, in.Authority, in.Role); err != nil {
		h.WriteErr(c, err)
		return
	}
	out, err := h.Svc.AdminUserDetail(c.Request.Context(), actor, c.Param("user_id"))
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}
