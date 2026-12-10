package admin

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// Batches GET /admin/v1/batches。
func (h *Controller) Batches(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	cursor, limit := h.cursorLimit(c)
	userID, _ := strconv.ParseInt(c.Query("user_id"), 10, 64)
	out, err := h.Svc.AdminBatches(c.Request.Context(), actor, userID, c.Query("stage"), cursor, limit)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// Tasks GET /admin/v1/tasks。
func (h *Controller) Tasks(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	cursor, limit := h.cursorLimit(c)
	var budget *bool
	if raw := c.Query("budget_exhausted"); raw != "" {
		v := raw == "true"
		budget = &v
	}
	out, err := h.Svc.AdminTasks(c.Request.Context(), actor, c.Query("batch_id"), c.Query("status"),
		c.Query("adoption_status"), budget, c.Query("domain"), cursor, limit)
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}

// TaskDetail GET /admin/v1/tasks/{task_id}。
func (h *Controller) TaskDetail(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	out, err := h.Svc.AdminTaskDetail(c.Request.Context(), actor, c.Param("task_id"))
	if err != nil {
		h.WriteErr(c, err)
		return
	}
	h.WriteOK(c, http.StatusOK, "成功", out)
}
