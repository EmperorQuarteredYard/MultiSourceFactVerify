package user

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
)

// Preferences PATCH /me/preferences。
func (h *AuthController) Preferences(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var in dto.PreferencesRequest
	if !bindJSON(c, &in) {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误"))
		return
	}
	out, err := h.Svc.UpdatePreferences(c.Request.Context(), actor, in)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// InviteUpgrade POST /me/invite-upgrade。
func (h *AuthController) InviteUpgrade(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var in dto.InviteUpgradeRequest
	if !bindJSON(c, &in) {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("invite_code", "必填"))
		return
	}
	out, err := h.Svc.InviteUpgrade(c.Request.Context(), actor, in.InviteCode)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "升级成功", out)
}

// DeleteMe DELETE /me（账号注销，D34）。
func (h *AuthController) DeleteMe(c *gin.Context) {
	actor, ok := h.actorJWT(c)
	if !ok {
		return
	}
	out, err := h.Svc.DeleteAccount(c.Request.Context(), actor)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "已注销", out)
}

// ForgotPassword POST /auth/password/forgot（恒定成功）。
func (h *AuthController) ForgotPassword(c *gin.Context) {
	var in dto.ForgotPasswordRequest
	if !bindJSON(c, &in) {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("email", "必填"))
		return
	}
	if err := h.Svc.ForgotPassword(c.Request.Context(), in.Email); err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "如果该邮箱已注册，重置请求已提交", nil)
}

// ResetPassword POST /auth/password/reset。
func (h *AuthController) ResetPassword(c *gin.Context) {
	var in dto.ResetPasswordRequest
	if !bindJSON(c, &in) {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误"))
		return
	}
	if err := h.Svc.ResetPassword(c.Request.Context(), in.Token, in.NewPassword); err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "密码已重置，请重新登录", nil)
}

// ChangePassword POST /auth/password/change。
func (h *AuthController) ChangePassword(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var in dto.ChangePasswordRequest
	if !bindJSON(c, &in) {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误"))
		return
	}
	if err := h.Svc.ChangePassword(c.Request.Context(), actor, in.OldPassword, in.NewPassword); err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "密码已修改，请重新登录", nil)
}
