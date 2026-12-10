package admin

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
)

// PromptVersions GET /admin/v1/prompt-versions。
func (h *Controller) PromptVersions(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	cursor, limit := h.cursorLimit(c)
	out, err := h.Svc.AdminPromptVersions(c.Request.Context(), actor, c.Query("status"), cursor, limit)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// CreatePrompt POST /admin/v1/prompt-versions。
func (h *Controller) CreatePrompt(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var in dto.CreatePromptRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("blocks", "必填"))
		return
	}
	out, err := h.Svc.AdminCreatePrompt(c.Request.Context(), actor, in)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusCreated, "成功", out)
}

// UpdatePrompt PATCH /admin/v1/prompt-versions/{id}。
func (h *Controller) UpdatePrompt(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var in dto.UpdatePromptRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误"))
		return
	}
	if err := h.Svc.AdminUpdatePrompt(c.Request.Context(), actor, id, in); err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", gin.H{"id": id})
}

// ActivatePrompt POST /admin/v1/prompt-versions/{id}/activate。
func (h *Controller) ActivatePrompt(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := h.Svc.AdminActivatePrompt(c.Request.Context(), actor, id); err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", gin.H{"id": id, "status": "active"})
}

// RollbackPrompt POST /admin/v1/prompt-versions/{id}/rollback。
func (h *Controller) RollbackPrompt(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := h.Svc.AdminRollbackPrompt(c.Request.Context(), actor, id); err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", gin.H{"id": id, "status": "active"})
}

// PreviewPrompt POST /admin/v1/prompt-versions/{id}/preview。
func (h *Controller) PreviewPrompt(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var in struct {
		TaskText string `json:"task_text"`
		Rigor    string `json:"rigor"`
	}
	_ = c.ShouldBindJSON(&in)
	out, err := h.Svc.AdminPreviewPrompt(c.Request.Context(), actor, id, in.TaskText, in.Rigor)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}
