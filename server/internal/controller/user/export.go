package user

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"msfv/internal/controller/httpx"
	"msfv/internal/controller/middleware"
	"msfv/internal/msvcErrors"
	"msfv/internal/service"
)

// ExportController 处理导出数据与统计。
type ExportController struct {
	httpx.Base
	Svc *service.Service
}

// NewExportController 构造 controller。
func NewExportController(b httpx.Base, svc *service.Service) *ExportController {
	return &ExportController{Base: b, Svc: svc}
}

func (h *ExportController) actor(c *gin.Context) (service.Actor, bool) {
	cred := middleware.FromContext(c)
	a, err := h.Svc.Verify(c.Request.Context(), service.Credential{Bearer: cred.Bearer, APIKey: cred.APIKey}, false)
	if err != nil {
		h.WriteErr(c, err)
		return service.Actor{}, false
	}
	return a, true
}

// ExportData GET /batches/{batch}/export-data。
func (h *ExportController) ExportData(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	cursor, err := strconv.Atoi(c.DefaultQuery("cursor", "0"))
	if err != nil || cursor < 0 {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("cursor", "必须为非负整数"))
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "2000"))
	out, err := h.Svc.ExportData(c.Request.Context(), actor, c.Param("batch"), cursor, limit)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Stats GET /batches/{batch}/stats。
func (h *ExportController) Stats(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	day, err := parseDate(c, "date")
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	out, err := h.Svc.BatchStats(c.Request.Context(), actor, c.Param("batch"), day)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}
