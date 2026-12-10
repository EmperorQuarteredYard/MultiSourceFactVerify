package admin

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
)

// DomainRules GET /admin/v1/domain-rules。
func (h *Controller) DomainRules(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	cursor, limit := h.cursorLimit(c)
	out, err := h.Svc.AdminDomainRules(c.Request.Context(), actor, c.Query("kind"), c.Query("status"), cursor, limit)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// PatchDomainRule PATCH /admin/v1/domain-rules/{id}。
func (h *Controller) PatchDomainRule(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var in struct {
		Kind   string `json:"kind" binding:"required"`
		Reason string `json:"reason" binding:"required"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("kind", "必填"))
		return
	}
	if err := h.Svc.AdminPatchDomainRule(c.Request.Context(), actor, id, in.Kind, in.Reason); err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", gin.H{"id": id, "kind": in.Kind})
}

// FetchCache GET /admin/v1/fetch-cache。
func (h *Controller) FetchCache(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	out, err := h.Svc.AdminFetchCache(c.Request.Context(), actor)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// DeleteFetchCache DELETE /admin/v1/fetch-cache/{url_hash}。
func (h *Controller) DeleteFetchCache(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	hash := c.Param("url_hash")
	if err := h.Svc.AdminDeleteFetchCache(c.Request.Context(), actor, hash); err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", gin.H{"url_hash": hash, "deleted": true})
}

// TaskBudget GET /admin/v1/task-budget。
func (h *Controller) TaskBudget(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	out, err := h.Svc.AdminBudget(c.Request.Context(), actor)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// PatchTaskBudget PATCH /admin/v1/task-budget。
func (h *Controller) PatchTaskBudget(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var in dto.UpdateBudgetRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误"))
		return
	}
	out, err := h.Svc.AdminPatchBudget(c.Request.Context(), actor, in)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Audit GET /admin/v1/audit。
func (h *Controller) Audit(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	cursor, limit := h.cursorLimit(c)
	out, err := h.Svc.AdminAudit(c.Request.Context(), actor, c.Query("action"), c.Query("actor_id"), cursor, limit)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}
