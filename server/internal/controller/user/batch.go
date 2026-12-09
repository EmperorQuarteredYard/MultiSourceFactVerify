package user

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"msfv/internal/controller/httpx"
	"msfv/internal/controller/middleware"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/service"
)

// BatchController 处理批次与任务入库接口。
type BatchController struct {
	httpx.Base
	Svc *service.Service
}

// NewBatchController 构造 controller。
func NewBatchController(b httpx.Base, svc *service.Service) *BatchController {
	return &BatchController{Base: b, Svc: svc}
}

func (h *BatchController) actor(c *gin.Context, jwtOnly bool) (service.Actor, bool) {
	cred := middleware.FromContext(c)
	c2 := service.Credential{Bearer: cred.Bearer, APIKey: cred.APIKey}
	var (
		a   service.Actor
		err error
	)
	if jwtOnly {
		a, err = h.Svc.VerifyJWT(c.Request.Context(), c2)
	} else {
		a, err = h.Svc.Verify(c.Request.Context(), c2, false)
	}
	if err != nil {
		h.WriteErr(c, err)
		return service.Actor{}, false
	}
	return a, true
}

// Create POST /batches。
func (h *BatchController) Create(c *gin.Context) {
	actor, ok := h.actor(c, false)
	if !ok {
		return
	}
	var in dto.CreateBatchRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误"))
		return
	}
	out, err := h.Svc.CreateBatch(c.Request.Context(), actor, in)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	status := http.StatusOK
	if out.Created {
		status = http.StatusCreated
	}
	h.WriteOK(c, status, "成功", out)
}

// Intake POST /batches/{batch}/tasks。
func (h *BatchController) Intake(c *gin.Context) {
	actor, ok := h.actor(c, false)
	if !ok {
		return
	}
	var in dto.BatchTasksRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("tasks", "请求体格式错误"))
		return
	}
	out, err := h.Svc.IntakeTasks(c.Request.Context(), actor, c.Param("batch"), in)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusAccepted, "已受理", out)
}

// List GET /batches。
func (h *BatchController) List(c *gin.Context) {
	actor, ok := h.actor(c, false)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	from, err := parseDate(c, "from")
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	to, err := parseDate(c, "to")
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	out, err := h.Svc.ListBatches(c.Request.Context(), actor, c.Query("cursor"), limit, c.Query("stage"), from, to)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Detail GET /batches/{batch}。
func (h *BatchController) Detail(c *gin.Context) {
	actor, ok := h.actor(c, false)
	if !ok {
		return
	}
	out, err := h.Svc.BatchDetail(c.Request.Context(), actor, c.Param("batch"))
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Patch PATCH /batches/{batch}。
func (h *BatchController) Patch(c *gin.Context) {
	actor, ok := h.actor(c, true)
	if !ok {
		return
	}
	var in dto.PatchBatchRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误"))
		return
	}
	out, err := h.Svc.PatchBatch(c.Request.Context(), actor, c.Param("batch"), in)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Pause POST /batches/{batch}/pause。
func (h *BatchController) Pause(c *gin.Context) {
	actor, ok := h.actor(c, false)
	if !ok {
		return
	}
	out, err := h.Svc.PauseBatch(c.Request.Context(), actor, c.Param("batch"))
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Resume POST /batches/{batch}/resume。
func (h *BatchController) Resume(c *gin.Context) {
	actor, ok := h.actor(c, false)
	if !ok {
		return
	}
	out, err := h.Svc.ResumeBatch(c.Request.Context(), actor, c.Param("batch"))
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Stop POST /batches/{batch}/stop。
func (h *BatchController) Stop(c *gin.Context) {
	actor, ok := h.actor(c, false)
	if !ok {
		return
	}
	out, err := h.Svc.StopBatch(c.Request.Context(), actor, c.Param("batch"))
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusAccepted, "已请求停止", out)
}
