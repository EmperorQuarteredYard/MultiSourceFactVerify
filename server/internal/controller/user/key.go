package user

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"msfv/internal/controller/httpx"
	"msfv/internal/controller/middleware"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/service"
)

// KeyController 处理 /keys。
type KeyController struct {
	httpx.Base
	Svc *service.Service
}

// NewKeyController 构造 controller。
func NewKeyController(b httpx.Base, svc *service.Service) *KeyController {
	return &KeyController{Base: b, Svc: svc}
}

func (h *KeyController) actorJWT(c *gin.Context) (service.Actor, bool) {
	cred := middleware.FromContext(c)
	actor, err := h.Svc.VerifyJWT(c.Request.Context(), service.Credential{Bearer: cred.Bearer, APIKey: cred.APIKey})
	if err != nil {
		h.WriteErr(c, err)
		return service.Actor{}, false
	}
	return actor, true
}

// List GET /keys。
func (h *KeyController) List(c *gin.Context) {
	actor, ok := h.actorJWT(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	out, err := h.Svc.ListKeys(c.Request.Context(), actor, c.Query("cursor"), limit)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Create POST /keys。
func (h *KeyController) Create(c *gin.Context) {
	actor, ok := h.actorJWT(c)
	if !ok {
		return
	}
	var in dto.CreateKeyRequest
	if err := c.ShouldBindJSON(&in); err != nil && !errors.Is(err, io.EOF) {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误"))
		return
	}
	out, err := h.Svc.CreateKey(c.Request.Context(), actor, in.Note)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusCreated, "已创建", out)
}

// Patch PATCH /keys/{key_id}。
func (h *KeyController) Patch(c *gin.Context) {
	actor, ok := h.actorJWT(c)
	if !ok {
		return
	}
	var in dto.UpdateKeyRequest
	if err := c.ShouldBindJSON(&in); err != nil || in.Status != "disabled" {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("status", "仅接受 disabled"))
		return
	}
	out, err := h.Svc.DisableKey(c.Request.Context(), actor, c.Param("key_id"))
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Delete DELETE /keys/{key_id}。
func (h *KeyController) Delete(c *gin.Context) {
	actor, ok := h.actorJWT(c)
	if !ok {
		return
	}
	out, err := h.Svc.DeleteKey(c.Request.Context(), actor, c.Param("key_id"))
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}
