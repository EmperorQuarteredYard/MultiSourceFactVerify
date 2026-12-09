package controller

import (
	"github.com/gin-gonic/gin"

	"msfv/internal/controller/httpx"
	"msfv/internal/msvcErrors"
)

// Base 是 controller 的公共依赖与错误出口（实现见 httpx 包，避免与子包形成导入环）。
type Base = httpx.Base

// AdminScope 标记管理端路由（决定是否下发 detail）。
var AdminScope = httpx.AdminScope

// noRoute 保证 404 / 405 也走统一包络。
func (e *Engine) noRoute(c *gin.Context) {
	e.WriteErr(c, msvcErrors.New(msvcErrors.ENotFound).WithMessage("接口不存在"))
}
