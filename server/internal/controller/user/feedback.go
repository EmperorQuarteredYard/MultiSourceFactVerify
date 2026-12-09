package user

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"msfv/internal/controller/httpx"
	"msfv/internal/controller/middleware"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/service"
)

// FeedbackController 处理 POST /feedback。
type FeedbackController struct {
	httpx.Base
	Svc *service.Service
}

// NewFeedbackController 构造 controller。
func NewFeedbackController(b httpx.Base, svc *service.Service) *FeedbackController {
	return &FeedbackController{Base: b, Svc: svc}
}

// Submit POST /feedback。
func (h *FeedbackController) Submit(c *gin.Context) {
	cred := middleware.FromContext(c)
	actor, err := h.Svc.Verify(c.Request.Context(), service.Credential{Bearer: cred.Bearer, APIKey: cred.APIKey}, false)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	var in dto.FeedbackRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("items", "请求体格式错误"))
		return
	}
	out, err := h.Svc.SubmitFeedback(c.Request.Context(), actor, in)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}
