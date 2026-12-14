// Package user 实现 /api/v1 下的用户端与拓展端接口。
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

// AuthController 处理账号与密钥接口。
type AuthController struct {
	httpx.Base
	Svc *service.Service
}

// NewAuthController 构造 controller。
func NewAuthController(b httpx.Base, svc *service.Service) *AuthController {
	return &AuthController{Base: b, Svc: svc}
}

func bindJSON(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		return false
	}
	return true
}

func (h *AuthController) actorJWT(c *gin.Context) (service.Actor, bool) {
	cred := middleware.FromContext(c)
	actor, err := h.Svc.VerifyJWT(c.Request.Context(), service.Credential{Bearer: cred.Bearer, APIKey: cred.APIKey})
	if err != nil {
		h.WriteErr(c, err)
		return service.Actor{}, false
	}
	return actor, true
}

func (h *AuthController) actor(c *gin.Context) (service.Actor, bool) {
	cred := middleware.FromContext(c)
	actor, err := h.Svc.Verify(c.Request.Context(), service.Credential{Bearer: cred.Bearer, APIKey: cred.APIKey}, false)
	if err != nil {
		h.WriteErr(c, err)
		return service.Actor{}, false
	}
	return actor, true
}

// Register POST /auth/register。
func (h *AuthController) Register(c *gin.Context) {
	var in dto.RegisterRequest
	if !bindJSON(c, &in) {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误"))
		return
	}
	out, err := h.Svc.Register(c.Request.Context(), in)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusCreated, "注册成功", out)
}

// Login POST /auth/login。
func (h *AuthController) Login(c *gin.Context) {
	var in dto.LoginRequest
	if !bindJSON(c, &in) {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误"))
		return
	}
	out, err := h.Svc.Login(c.Request.Context(), in)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Refresh POST /auth/refresh。
func (h *AuthController) Refresh(c *gin.Context) {
	var in dto.RefreshRequest
	if !bindJSON(c, &in) {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误"))
		return
	}
	out, err := h.Svc.Refresh(c.Request.Context(), in.RefreshToken)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Logout POST /auth/logout。
func (h *AuthController) Logout(c *gin.Context) {
	cred := middleware.FromContext(c)
	out, err := h.Svc.Logout(c.Request.Context(), cred.Bearer)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "已登出", out)
}

// SignupPolicy GET /auth/signup-policy。
func (h *AuthController) SignupPolicy(c *gin.Context) {
	out, err := h.Svc.SignupPolicy(c.Request.Context())
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Me GET /me。
func (h *AuthController) Me(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	out, err := h.Svc.Me(c.Request.Context(), actor)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}
