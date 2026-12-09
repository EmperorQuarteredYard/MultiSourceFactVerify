package service

import (
	"context"
	"encoding/json"
	"time"

	"msfv/internal/domain/enum"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
)

// ExportData 返回导出用的有序分页数据；服务端不生成文件（B4）。
func (s *Service) ExportData(ctx context.Context, actor Actor, batchRef string, cursor, limit int) (dto.ExportDataResponse, error) {
	if limit <= 0 {
		limit = 2000
	}
	if limit > 2000 {
		limit = 2000
	}
	b, err := s.ResolveBatch(ctx, actor.UserID, batchRef)
	if err != nil {
		return dto.ExportDataResponse{}, err
	}
	rows, err := s.Repo.Tasks().ExportRows(ctx, actor.UserID, b.BatchID, cursor, limit+1)
	if err != nil {
		return dto.ExportDataResponse{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	var next *int
	if len(rows) > limit {
		rows = rows[:limit]
		if last := rows[len(rows)-1].RowSeq; last != nil {
			v := *last
			next = &v
		}
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		if r.ResultID > 0 {
			ids = append(ids, r.ResultID)
		}
	}
	evMap, err := s.Repo.Evidence().ByResults(ctx, ids)
	if err != nil {
		return dto.ExportDataResponse{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	out := dto.ExportDataResponse{BatchID: b.BatchID, Rows: make([]dto.ExportRow, 0, len(rows)), NextCursor: next}
	for _, r := range rows {
		row := dto.ExportRow{
			RowSeq: r.RowSeq, FactID: r.FactID, AdoptionStatus: r.AdoptionStatus,
			Explanation: r.Explanation, RewrittenClaim: r.RewrittenClaim,
			Workflow: r.Workflow, EvidenceLinks: []dto.ExportEvidence{},
		}
		if r.AdoptionStatus != nil {
			row.AdoptionStatusDisplay = enum.AdoptionToChinese(*r.AdoptionStatus)
		}
		for _, ev := range evMap[r.ResultID] {
			if ev.Feedback == enum.FeedbackUnrelated {
				continue
			}
			var keys []string
			if len(ev.RawKeyTextJSON) > 0 {
				_ = json.Unmarshal(ev.RawKeyTextJSON, &keys)
			}
			if keys == nil {
				keys = []string{}
			}
			row.EvidenceLinks = append(row.EvidenceLinks, dto.ExportEvidence{Link: ev.URL, RawKeyText: keys})
		}
		out.Rows = append(out.Rows, row)
	}
	seqs, err := s.Repo.Tasks().RowSeqs(ctx, actor.UserID, b.BatchID)
	if err != nil {
		return dto.ExportDataResponse{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	out.SeqOK = contiguousFromOne(seqs)
	counts, err := s.Repo.Batches().Counts(ctx, actor.UserID, b.BatchID)
	if err != nil {
		return dto.ExportDataResponse{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	out.Total = counts.Total
	_ = s.Repo.AddAudit(ctx, &repository.AuditLog{
		ActorType: "user", ActorID: actor.PublicID, Action: "export_data",
		Target: "batch:" + b.BatchID, CreatedAt: s.now(),
	})
	return out, nil
}

func contiguousFromOne(seqs []int) bool {
	for i, v := range seqs {
		if v != i+1 {
			return false
		}
	}
	return true
}

// BatchStats 返回当日提交 / 完成 / 失败与总数。
func (s *Service) BatchStats(ctx context.Context, actor Actor, batchRef string, day *time.Time) (dto.StatsResponse, error) {
	b, err := s.ResolveBatch(ctx, actor.UserID, batchRef)
	if err != nil {
		return dto.StatsResponse{}, err
	}
	at := s.now()
	if day != nil {
		at = *day
		if diff := s.now().Sub(at); diff > 30*24*time.Hour || diff < -24*time.Hour {
			return dto.StatsResponse{}, msvcErrors.New(msvcErrors.EValidation).WithField("date", "仅支持最近 30 天")
		}
	}
	c, err := s.Repo.Tasks().Stats(ctx, actor.UserID, b.BatchID, at)
	if err != nil {
		return dto.StatsResponse{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return dto.StatsResponse{
		BatchID: b.BatchID, Date: at.UTC().Format("2006-01-02"),
		SubmittedToday: c.Submitted, FinishedToday: c.Finished, FailedToday: c.Failed,
		TotalTasks: c.Total,
	}, nil
}
