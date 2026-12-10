package ws

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/utils"
)

func (s *session) dispatch(ctx context.Context, env envelope) {
	switch env.Type {
	case "ping":
		s.sendJSON(map[string]any{"v": 1, "type": "pong", "ts": time.Now().UTC().Format(time.RFC3339), "payload": map[string]any{"ts": time.Now().Unix()}})
	case "task.submit":
		var p struct {
			ClientMsgID     string            `json:"client_msg_id"`
			AnnotationTasks []dto.WSTaskInput `json:"annotation_tasks"`
		}
		if err := json.Unmarshal(env.Payload, &p); err != nil || len(p.AnnotationTasks) == 0 {
			s.writeError(ctx, msvcErrors.New(msvcErrors.EValidation).WithField("annotation_tasks", "必填"), "")
			return
		}
		for _, res := range s.svc.SubmitWSTasks(ctx, s.actor, p.AnnotationTasks) {
			if res.Code != "" {
				s.writeError(ctx, msvcErrors.New(msvcErrors.Code(res.Code)), res.FactID)
				continue
			}
			evt := "task.created"
			if !res.Created {
				evt = "task.updated"
			}
			s.hub.Publish(s.userID, evt, map[string]any{"task": res.Task})
		}
	case "feedback.submit":
		var p dto.FeedbackRequest
		if err := json.Unmarshal(env.Payload, &p); err != nil {
			s.writeError(ctx, msvcErrors.New(msvcErrors.EValidation).WithField("items", "必填"), "")
			return
		}
		out, err := s.svc.SubmitFeedback(ctx, s.actor, p)
		if err != nil {
			s.writeError(ctx, err, "")
			return
		}
		s.hub.Publish(s.userID, "feedback.accepted", map[string]any{"updated": out.Updated, "skipped": out.Skipped})
	case "task.review":
		var p dto.ReviewInput
		if err := json.Unmarshal(env.Payload, &p); err != nil || p.TaskID == "" {
			s.writeError(ctx, msvcErrors.New(msvcErrors.EValidation).WithField("task_id", "必填"), "")
			return
		}
		status, err := s.svc.ReviewTask(ctx, s.actor, p)
		if err != nil {
			s.writeError(ctx, err, p.TaskID)
			return
		}
		s.hub.Publish(s.userID, "task.updated", map[string]any{"task_id": p.TaskID, "status": status})
	case "probe.report":
		var p struct {
			TaskID  string            `json:"task_id"`
			Results []dto.ProbeResult `json:"results"`
		}
		if err := json.Unmarshal(env.Payload, &p); err != nil || p.TaskID == "" {
			s.writeError(ctx, msvcErrors.New(msvcErrors.EValidation).WithField("task_id", "必填"), "")
			return
		}
		stored, skipped, err := s.svc.ProbeReport(ctx, s.actor, p.TaskID, p.Results)
		if err != nil {
			s.writeError(ctx, err, p.TaskID)
			return
		}
		s.hub.Publish(s.userID, "probe.reviewed", map[string]any{"task_id": p.TaskID, "stored": stored, "skipped": skipped})
	case "batch.stop", "batch.resume":
		var p struct {
			Task      string `json:"task"`
			BatchID   string `json:"batch_id"`
			BatchName string `json:"batch_name"`
		}
		_ = json.Unmarshal(env.Payload, &p)
		ref := p.Task
		if ref == "" {
			ref = p.BatchID
		}
		if ref == "" {
			ref = p.BatchName
		}
		if ref == "" {
			s.writeError(ctx, msvcErrors.New(msvcErrors.EValidation).WithField("task", "必填"), "")
			return
		}
		if env.Type == "batch.stop" {
			out, err := s.svc.StopBatch(ctx, s.actor, ref)
			if err != nil {
				s.writeError(ctx, err, "")
				return
			}
			s.hub.Publish(s.userID, "batch.state", map[string]any{"batch_id": out.BatchID, "stage": out.Stage})
			return
		}
		out, err := s.svc.ResumeBatch(ctx, s.actor, ref)
		if err != nil {
			s.writeError(ctx, err, "")
			return
		}
		s.hub.Publish(s.userID, "batch.resumed", map[string]any{"batch_id": out.BatchID, "requeued": out.Requeued})
	default:
		s.writeError(ctx, msvcErrors.New(msvcErrors.EValidation).WithMessage("未知消息类型"), "")
	}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

func randomTrace() string { return utils.PublicID("tr", 6) }
