package service

import (
	"context"
	"strings"
	"time"

	"msfv/internal/domain/enum"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
	"msfv/internal/utils"
)

const maxIntakeRows = 5000

// IntakeTasks 统一入库标注任务；提供 row_seq 时整请求全有或全无（D14）。
func (s *Service) IntakeTasks(ctx context.Context, actor Actor, ref string, in dto.BatchTasksRequest) (dto.IntakeResponse, error) {
	b, err := s.ResolveBatch(ctx, actor.UserID, ref)
	if err != nil {
		return dto.IntakeResponse{}, err
	}
	if b.Stage == enum.BatchCancelled || b.Stage == enum.BatchFinished {
		return dto.IntakeResponse{}, msvcErrors.New(msvcErrors.EConflict).WithMessage("批次已结束，不能继续入库")
	}
	if err := validateRigor(actor, b.Rigor); err != nil {
		return dto.IntakeResponse{}, err
	}
	n := len(in.Tasks)
	if n == 0 || n > maxIntakeRows {
		return dto.IntakeResponse{}, msvcErrors.New(msvcErrors.EValidation).WithField("tasks", "条数必须为 1–5000")
	}

	hasSeq, allSeq := false, true
	seen := make(map[string]bool, n)
	var rejected []dto.RejectedRow
	for i, t := range in.Tasks {
		if t.RowSeq != nil {
			hasSeq = true
		} else {
			allSeq = false
		}
		if t.RowSeq != nil && *t.RowSeq != i+1 {
			return dto.IntakeResponse{}, msvcErrors.New(msvcErrors.EValidation).WithField("row_seq", "必须从 1 开始连续、无重复")
		}
		factID := strings.TrimSpace(t.FactID)
		text := strings.TrimSpace(t.TaskText)
		switch {
		case factID == "" || len([]rune(factID)) > 64:
			rejected = append(rejected, dto.RejectedRow{Index: i, FactID: t.FactID, Reason: "fact_id 缺失或超过 64 字符"})
		case seen[factID]:
			rejected = append(rejected, dto.RejectedRow{Index: i, FactID: factID, Reason: "duplicate"})
		case text == "" || len([]rune(text)) > 2000:
			rejected = append(rejected, dto.RejectedRow{Index: i, FactID: factID, Reason: "task_text 必须为 1–2000 字符"})
		}
		seen[factID] = true
	}
	if hasSeq && !allSeq {
		return dto.IntakeResponse{}, msvcErrors.New(msvcErrors.EValidation).WithField("row_seq", "要么全部提供，要么全部省略")
	}

	factIDs := make([]string, 0, n)
	for _, t := range in.Tasks {
		factIDs = append(factIDs, strings.TrimSpace(t.FactID))
	}
	existing, err := s.Repo.Tasks().ExistingFactIDs(ctx, actor.UserID, b.BatchID, factIDs)
	if err != nil {
		return dto.IntakeResponse{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	for _, fid := range existing {
		rejected = append(rejected, dto.RejectedRow{FactID: fid, Reason: "duplicate"})
	}
	if len(rejected) > 0 {
		return dto.IntakeResponse{}, msvcErrors.New(msvcErrors.EValidation).
			WithMessage("存在非法行，整请求未入库").
			WithData(map[string]any{"rejected_rows": rejected})
	}

	rows := make([]repository.AnnotationTask, 0, n)
	for _, t := range in.Tasks {
		rows = append(rows, repository.AnnotationTask{
			PublicID: utils.PublicID("at", 10), OwnerID: actor.UserID, BatchID: b.BatchID,
			FactID: strings.TrimSpace(t.FactID), TaskText: strings.TrimSpace(t.TaskText),
			RowSeq: t.RowSeq, Workflow: enum.ValidWorkflow(t.WorkflowRaw),
			Stage: enum.StageVerify, Status: "verify_queued",
			CreatedAt: s.now(), UpdatedAt: s.now(),
		})
	}
	err = s.Repo.Tx(ctx, func(tx *repository.Tx) error {
		if err := tx.Tasks().CreateMany(ctx, rows); err != nil {
			return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
		}
		return tx.Tasks().RefreshBatchTotal(ctx, actor.UserID, b.BatchID)
	})
	if err != nil {
		return dto.IntakeResponse{}, err
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	s.enqueue(ctx, ids...)
	return dto.IntakeResponse{
		BatchID: b.BatchID, BatchName: b.BatchName, AcceptedRows: n, SkippedRows: 0,
		TotalRows: n, RejectedRows: []dto.RejectedRow{},
	}, nil
}

func batchView(b *repository.AnnotationBatch, c repository.BatchCounts, submittedToday int64) dto.BatchView {
	progress := 0.0
	if c.Total > 0 {
		progress = float64(c.Finish) / float64(c.Total)
	}
	return dto.BatchView{
		BatchID: b.BatchID, BatchName: b.BatchName, Stage: b.Stage, Rigor: b.Rigor,
		Progress: progress,
		Counts: dto.BatchCountsView{
			Total: c.Total, Verify: c.Verify, Confirm: c.Confirm, Finish: c.Finish,
			Ignore: c.Ignore, Blocked: c.Blocked, Failed: c.Failed,
		},
		SubmittedToday: submittedToday, CreatedAt: b.CreatedAt.UTC(), FinishedAt: b.FinishedAt,
	}
}

// ListBatches 返回本人批次列表。
func (s *Service) ListBatches(ctx context.Context, actor Actor, cursor string, limit int, stage string, from, to *time.Time) (dto.Page[dto.BatchView], error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if stage != "" && !validBatchStage(stage) {
		return dto.Page[dto.BatchView]{}, msvcErrors.New(msvcErrors.EValidation).WithField("stage", "未知批次阶段")
	}
	rows, err := s.Repo.Batches().List(ctx, actor.UserID, cursor, limit+1, stage, from, to)
	if err != nil {
		return dto.Page[dto.BatchView]{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		v := rows[len(rows)-1].BatchID
		next = &v
	}
	ids := make([]string, 0, len(rows))
	for _, b := range rows {
		ids = append(ids, b.BatchID)
	}
	counts, err := s.Repo.Batches().CountsForBatches(ctx, actor.UserID, ids)
	if err != nil {
		return dto.Page[dto.BatchView]{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	items := make([]dto.BatchView, 0, len(rows))
	for i := range rows {
		b := rows[i]
		today, err := s.Repo.Batches().SubmittedToday(ctx, actor.UserID, b.BatchID, s.now())
		if err != nil {
			return dto.Page[dto.BatchView]{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
		}
		items = append(items, batchView(&b, counts[b.BatchID], today))
	}
	return dto.NewPage(items, next, nil), nil
}

func validBatchStage(stage string) bool {
	switch stage {
	case enum.BatchRunning, enum.BatchPaused, enum.BatchCancelling, enum.BatchFinished, enum.BatchCancelled:
		return true
	}
	return false
}

// BatchDetail 返回批次详情。
func (s *Service) BatchDetail(ctx context.Context, actor Actor, ref string) (dto.BatchDetail, error) {
	b, err := s.ResolveBatch(ctx, actor.UserID, ref)
	if err != nil {
		return dto.BatchDetail{}, err
	}
	c, err := s.Repo.Batches().Counts(ctx, actor.UserID, b.BatchID)
	if err != nil {
		return dto.BatchDetail{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	today, err := s.Repo.Batches().SubmittedToday(ctx, actor.UserID, b.BatchID, s.now())
	if err != nil {
		return dto.BatchDetail{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	v := batchView(b, c, today)
	return dto.BatchDetail{
		BatchView: v, QueueLength: b.QueueLength, PreloadSize: b.PreloadSize,
		LastPauseReason: b.LastPauseReason,
	}, nil
}
