package httpx

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"msfv/internal/config"
	"msfv/internal/controller/middleware"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
)

// Base 是所有 controller 的公共依赖与错误出口（02 §2.3）。
type Base struct {
	Cfg  *config.Config
	Repo *repository.Repository
}

// writeErr 是唯一的错误出口：Translate 决定折叠、状态码与 data，
// detail 只在管理端路由下发。
func (h *Base) writeErr(c *gin.Context, err error) {
	pub := msvcErrors.Translate(err)
	body := dto.Response{
		Code:    string(pub.Code),
		Message: pub.Message,
		Data:    pub.Data,
		TraceID: middleware.TraceID(c),
	}
	if c.GetBool("isAdminRoute") && pub.Detail != "" {
		body.Detail = pub.Detail
	}
	if pub.RetryAfter > 0 {
		c.Header("Retry-After", strconv.Itoa(pub.RetryAfter))
	}
	c.JSON(pub.HTTPStatus, body)
}

// writeOK 写出成功包络。
func (h *Base) writeOK(c *gin.Context, status int, message string, data any) {
	c.JSON(status, dto.OK(message, data))
}

// WriteErr 是 writeErr 的导出入口（供子包 controller 使用）。
func (h *Base) WriteErr(c *gin.Context, err error) { h.writeErr(c, err) }

// WriteOK 是 writeOK 的导出入口。
func (h *Base) WriteOK(c *gin.Context, status int, message string, data any) {
	h.writeOK(c, status, message, data)
}

// noRoute 保证 404 / 405 也走统一包络。
func (h *Base) noRoute(c *gin.Context) {
	h.writeErr(c, msvcErrors.New(msvcErrors.ENotFound).WithMessage("接口不存在"))
}

// AdminScope 标记当前路由属于管理端（决定是否下发 detail）。
func AdminScope() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("isAdminRoute", true)
		c.Next()
	}
}

var _ = http.StatusOK
