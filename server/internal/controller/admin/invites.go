package admin

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"msfv/internal/msvcErrors"
)

// InviteCodes GET /admin/v1/invite-codes。
func (h *Controller) InviteCodes(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	cursor, limit := h.cursorLimit(c)
	out, err := h.Svc.AdminInviteCodes(c.Request.Context(), actor, c.Query("status"), cursor, limit)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// CreateInvites POST /admin/v1/invite-codes。
func (h *Controller) CreateInvites(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var in struct {
		Count     int        `json:"count" binding:"required"`
		MaxUses   int        `json:"max_uses"`
		ExpiresAt *time.Time `json:"expires_at"`
		Note      string     `json:"note"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("count", "必填"))
		return
	}
	out, err := h.Svc.AdminCreateInvites(c.Request.Context(), actor, in.Count, in.MaxUses, in.ExpiresAt, in.Note)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusCreated, "成功", out)
}

// DisableInvite PATCH /admin/v1/invite-codes/{id}。
func (h *Controller) DisableInvite(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var in struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.Status != "disabled" {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("status", "仅接受 disabled"))
		return
	}
	if err := h.Svc.AdminDisableInvite(c.Request.Context(), actor, id); err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", gin.H{"id": id, "status": "disabled"})
}

// SignupPolicy GET /admin/v1/signup-policy。
func (h *Controller) SignupPolicy(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	out, err := h.Svc.AdminSignupPolicy(c.Request.Context(), actor)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// PatchSignupPolicy PATCH /admin/v1/signup-policy。
func (h *Controller) PatchSignupPolicy(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var in struct {
		PublicSignupEnabled bool   `json:"public_signup_enabled"`
		Reason              string `json:"reason" binding:"required"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("reason", "必填"))
		return
	}
	out, err := h.Svc.AdminPatchSignupPolicy(c.Request.Context(), actor, in.PublicSignupEnabled, in.Reason)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// RiskEvents GET /admin/v1/signup-risk-events。
func (h *Controller) RiskEvents(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))
	out, err := h.Svc.AdminRiskEvents(c.Request.Context(), actor, c.Query("result"), c.Query("email_domain"), limit)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}
