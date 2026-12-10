package mcp

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gin-gonic/gin"

	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/service"
)

func (s *Server) dispatch(c *gin.Context, actor service.Actor, name string, args json.RawMessage) (any, error) {
	ctx := c.Request.Context()
	switch name {
	case "verify_fact":
		var in struct {
			Tasks     []dto.WSTaskInput `json:"tasks"`
			BatchID   string            `json:"batch_id"`
			BatchName string            `json:"batch_name"`
			Rigor     string            `json:"rigor"`
		}
		if err := json.Unmarshal(args, &in); err != nil || len(in.Tasks) == 0 {
			return nil, msvcErrors.New(msvcErrors.EValidation).WithField("tasks", "必填")
		}
		for i := range in.Tasks {
			if in.Tasks[i].BatchID == "" {
				in.Tasks[i].BatchID = in.BatchID
			}
			if in.Tasks[i].BatchName == "" {
				in.Tasks[i].BatchName = in.BatchName
			}
			if in.Tasks[i].Rigor == "" {
				in.Tasks[i].Rigor = in.Rigor
			}
		}
		submitted := s.Svc.SubmitWSTasks(ctx, actor, in.Tasks)
		results := make([]any, 0, len(submitted))
		for _, r := range submitted {
			if r.Code != "" {
				results = append(results, gin.H{"fact_id": r.FactID, "error": r.Code})
				continue
			}
			view, err := s.waitResult(ctx, actor, r.Task.TaskID, 120*time.Second)
			if err != nil {
				results = append(results, gin.H{"fact_id": r.FactID, "error": "E_TIMEOUT"})
				continue
			}
			results = append(results, view)
		}
		return gin.H{"results": results}, nil
	case "create_batch":
		var in struct {
			BatchID   string               `json:"batch_id"`
			BatchName string               `json:"batch_name"`
			Rigor     string               `json:"rigor"`
			Tasks     []dto.BatchTaskInput `json:"tasks"`
		}
		if err := json.Unmarshal(args, &in); err != nil {
			return nil, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误")
		}
		b, err := s.Svc.CreateBatch(ctx, actor, dto.CreateBatchRequest{BatchID: in.BatchID, BatchName: in.BatchName, Rigor: in.Rigor})
		if err != nil {
			return nil, err
		}
		if len(in.Tasks) > 0 {
			return s.Svc.IntakeTasks(ctx, actor, b.BatchID, dto.BatchTasksRequest{Tasks: in.Tasks})
		}
		return b, nil
	case "get_batch":
		var in struct {
			BatchID   string `json:"batch_id"`
			BatchName string `json:"batch_name"`
		}
		_ = json.Unmarshal(args, &in)
		return s.Svc.BatchDetail(ctx, actor, refOf(in.BatchID, in.BatchName))
	case "get_task":
		var in struct {
			TaskID  string `json:"task_id"`
			BatchID string `json:"batch_id"`
			FactID  string `json:"fact_id"`
		}
		if err := json.Unmarshal(args, &in); err != nil {
			return nil, msvcErrors.New(msvcErrors.EValidation).WithField("body", "请求体格式错误")
		}
		if in.TaskID != "" {
			return s.Svc.GetTask(ctx, actor, in.TaskID)
		}
		if in.BatchID == "" || in.FactID == "" {
			return nil, msvcErrors.New(msvcErrors.EValidation).WithField("task_id", "task_id 或 (batch_id,fact_id) 至少一组")
		}
		return s.Svc.GetTaskByFact(ctx, actor, in.BatchID, in.FactID)
	case "retry_task":
		var in struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal(args, &in); err != nil || in.TaskID == "" {
			return nil, msvcErrors.New(msvcErrors.EValidation).WithField("task_id", "必填")
		}
		return s.Svc.RetryTask(ctx, actor, in.TaskID, "mcp")
	default:
		return nil, msvcErrors.New(msvcErrors.ENotFound).WithMessage("未知工具：" + name)
	}
}

// waitResult 轮询到终态（confirm_queued / finish / verify_failed / verify_blocked / ignore）。
func (s *Server) waitResult(ctx context.Context, actor service.Actor, taskID string, timeout time.Duration) (dto.TaskView, error) {
	deadline := time.Now().Add(timeout)
	for {
		view, err := s.Svc.GetTask(ctx, actor, taskID)
		if err != nil {
			return view, err
		}
		switch view.Status {
		case "confirm_queued", "confirm_processing", "finish", "ignore", "verify_failed", "verify_blocked", "confirm_retry":
			return view, nil
		}
		if time.Now().After(deadline) {
			return view, msvcErrors.New(msvcErrors.ETimeout)
		}
		select {
		case <-ctx.Done():
			return view, ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}
