package user

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"msfv/internal/controller/httpx"
	"msfv/internal/controller/middleware"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/service"
)

// TaskController 处理标注任务查询与编辑接口。
type TaskController struct {
	httpx.Base
	Svc *service.Service
}

// NewTaskController 构造 controller。
func NewTaskController(b httpx.Base, svc *service.Service) *TaskController {
	return &TaskController{Base: b, Svc: svc}
}

func (h *TaskController) actor(c *gin.Context, jwtOnly bool) (service.Actor, bool) {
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

// List GET /batches/{batch}/tasks。
func (h *TaskController) List(c *gin.Context) {
	actor, ok := h.actor(c, false)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	var rowSeq *int
	if raw := c.Query("row_seq"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("row_seq", "必须为整数"))
			return
		}
		rowSeq = &n
	}
	var updatedSince *time.Time
	if raw := c.Query("updated_since"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("updated_since", "必须为 ISO 8601"))
			return
		}
		updatedSince = &t
	}
	out, err := h.Svc.ListTasks(c.Request.Context(), actor, c.Param("batch"), c.Query("state"), c.Query("status"), rowSeq, updatedSince, c.Query("cursor"), limit)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Get GET /tasks/{task}。
func (h *TaskController) Get(c *gin.Context) {
	actor, ok := h.actor(c, false)
	if !ok {
		return
	}
	out, err := h.Svc.GetTask(c.Request.Context(), actor, c.Param("task"))
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// GetByFact GET /tasks?batch_id=&fact_id=。
func (h *TaskController) GetByFact(c *gin.Context) {
	actor, ok := h.actor(c, false)
	if !ok {
		return
	}
	batchRef := c.Query("batch_id")
	if batchRef == "" {
		batchRef = c.Query("batch_name")
	}
	factID := c.Query("fact_id")
	if batchRef == "" || factID == "" {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("batch_id", "batch_id 与 fact_id 都必填"))
		return
	}
	out, err := h.Svc.GetTaskByFact(c.Request.Context(), actor, batchRef, factID)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Patch PATCH /tasks/{task}。
func (h *TaskController) Patch(c *gin.Context) {
	actor, ok := h.actor(c, true)
	if !ok {
		return
	}
	var in dto.PatchTaskRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误"))
		return
	}
	out, err := h.Svc.PatchTask(c.Request.Context(), actor, c.Param("task"), in)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Delete DELETE /tasks/{task}。
func (h *TaskController) Delete(c *gin.Context) {
	actor, ok := h.actor(c, true)
	if !ok {
		return
	}
	out, err := h.Svc.DeleteTask(c.Request.Context(), actor, c.Param("task"))
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Versions GET /tasks/{task}/versions。
func (h *TaskController) Versions(c *gin.Context) {
	actor, ok := h.actor(c, true)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	out, err := h.Svc.ListVersions(c.Request.Context(), actor, c.Param("task"), limit)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Retry POST /tasks/{task}/retry（不计费，受双层额度约束）。
func (h *TaskController) Retry(c *gin.Context) {
	actor, ok := h.actor(c, false)
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&in); err != nil && !errors.Is(err, io.EOF) {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误"))
		return
	}
	out, err := h.Svc.RetryTask(c.Request.Context(), actor, c.Param("task"), in.Reason)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusAccepted, "已重新入队", out)
}

// Recheck POST /tasks/{task}/recheck（新建版本，计费）。
func (h *TaskController) Recheck(c *gin.Context) {
	actor, ok := h.actor(c, false)
	if !ok {
		return
	}
	var in struct {
		Rigor string `json:"rigor"`
	}
	if err := c.ShouldBindJSON(&in); err != nil && !errors.Is(err, io.EOF) {
		h.WriteErr(c, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误"))
		return
	}
	out, err := h.Svc.RecheckTask(c.Request.Context(), actor, c.Param("task"), in.Rigor)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusAccepted, "已重新核查", out)
}
