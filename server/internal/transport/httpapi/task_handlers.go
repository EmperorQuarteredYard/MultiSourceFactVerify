// Package httpapi — task, item, feedback, and export endpoints (06 §2.3–2.4).
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/item"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/idgen"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// Tasks is the subset of task/queue behaviour the HTTP layer needs. The service
// package implements it; tests may substitute a fake.
type Tasks interface {
	RetryItem(ctx context.Context, userID int64, publicItemID string) error
	RecheckItem(ctx context.Context, userID int64, publicItemID string) (*store.Item, error)
	RepublishItem(ctx context.Context, it *store.Item) error
}

type createTaskReq struct {
	Source         string `json:"source"`
	ExternalTaskID string `json:"external_task_id"`
	Rigor          string `json:"rigor"`
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var req createTaskReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	if req.Source != enum.SourcePage && req.Source != enum.SourceXlsx {
		writeErr(w, r, apperr.Validation("source 必须为 page 或 xlsx"))
		return
	}
	if strings.TrimSpace(req.ExternalTaskID) == "" {
		writeErr(w, r, apperr.Validation("external_task_id 必填"))
		return
	}
	rigor := req.Rigor
	if rigor == "" {
		rigor = s.Settings.DefaultRigor
	}
	if !enum.IsRigor(rigor) {
		writeErr(w, r, apperr.Validation("rigor 取值不合法"))
		return
	}
	u := mustUser(r)
	if err := s.checkRigor(u.Authority, rigor); err != nil {
		writeErr(w, r, err)
		return
	}
	task := &store.Task{
		PublicID:       idgen.TaskID(),
		UserID:         u.ID,
		Source:         req.Source,
		ExternalTaskID: req.ExternalTaskID,
		Status:         enum.TaskRunning,
		Rigor:          rigor,
		PromptVersion:  s.PromptVersion,
	}
	got, created, err := s.DB.GetOrCreateTask(r.Context(), task)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"task_id":          got.PublicID,
		"external_task_id": got.ExternalTaskID,
		"source":           got.Source,
		"status":           got.Status,
		"rigor":            got.Rigor,
		"created":          created,
	})
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	u := mustUser(r)
	limit := queryInt(r, "limit", 50, 1, 200)
	cursor := int64(queryInt(r, "cursor", 0, 0, 1<<30))
	tasks, err := s.DB.ListTasks(r.Context(), u.ID, cursor, limit)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	out := make([]map[string]any, 0, len(tasks))
	var next any
	for _, t := range tasks {
		out = append(out, taskView(&t))
		next = t.ID
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": out, "next_cursor": next})
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	t, err := s.ownedTask(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	counts, err := s.DB.CountItems(r.Context(), t.ID)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	progress := 0.0
	if counts.Total > 0 {
		progress = float64(counts.Submitted+counts.Archived) / float64(counts.Total)
	}
	v := taskView(t)
	v["progress"] = progress
	v["counts"] = map[string]int{
		"total": counts.Total, "queued": counts.Queued, "verifying": counts.Verifying,
		"ready": counts.Ready, "blocked": counts.Blocked, "failed": counts.Failed,
		"submitted": counts.Submitted, "archived": counts.Archived,
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleTaskStats(w http.ResponseWriter, r *http.Request) {
	t, err := s.ownedTask(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	date := r.URL.Query().Get("date")
	start, end, ok := dayBounds(date)
	if !ok {
		writeErr(w, r, apperr.Validation("date 格式不正确或超出最近 30 天"))
		return
	}
	submitted, completed, err := s.DB.CountItemsToday(r.Context(), t.ID, start, end)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	if date == "" {
		date = start.Format("2006-01-02")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"task_id": t.PublicID, "date": date,
		"submitted_today": submitted, "completed_today": completed, "total_items": t.TotalItems,
	})
}

func (s *Server) handleTaskItems(w http.ResponseWriter, r *http.Request) {
	t, err := s.ownedTask(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	limit := queryInt(r, "limit", 50, 1, 200)
	var since *time.Time
	if v := r.URL.Query().Get("updated_since"); v != "" {
		if ts, err := time.Parse(time.RFC3339, v); err == nil {
			since = &ts
		}
	}
	cursorRow := queryInt(r, "cursor_row", 0, 0, 1<<30)
	cursorID := int64(queryInt(r, "cursor_id", 0, 0, 1<<30))
	items, err := s.DB.ListItems(r.Context(), t.UserID, t.ID, r.URL.Query().Get("status"), since, cursorRow, cursorID, limit)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	views := make([]any, 0, len(items))
	var next any
	for i := range items {
		v, err := s.itemView(r, &items[i])
		if err != nil {
			writeErr(w, r, apperr.Internal(err))
			return
		}
		views = append(views, v)
		next = map[string]any{"row_seq": items[i].RowSeq, "id": items[i].ID}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": views, "next_cursor": next})
}

func (s *Server) handleGetItem(w http.ResponseWriter, r *http.Request) {
	it, err := s.ownedItem(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	v, err := s.itemView(r, it)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	writeJSON(w, http.StatusOK, v)
}

type patchItemReq struct {
	AdoptionStatus *string   `json:"adoption_status"`
	RewrittenClaim *string   `json:"rewritten_claim"`
	Explanation    *string   `json:"explanation"`
	EvidenceLinks  *[]string `json:"evidence_links"`
}

func (s *Server) handlePatchItem(w http.ResponseWriter, r *http.Request) {
	it, err := s.ownedItem(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	var req patchItemReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	if req.AdoptionStatus != nil && !enum.IsAdoption(*req.AdoptionStatus) {
		writeErr(w, r, apperr.Validation("adoption_status 取值不合法"))
		return
	}
	if req.AdoptionStatus != nil && *req.AdoptionStatus == enum.Rewrite &&
		(req.RewrittenClaim == nil || strings.TrimSpace(*req.RewrittenClaim) == "") {
		writeErr(w, r, apperr.Validation("改写结论必须填写改写后的陈述"))
		return
	}
	override, _ := json.Marshal(req)
	if err := s.DB.SaveManualOverride(r.Context(), it.ID, string(override)); err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	s.DB.Audit(r.Context(), "user", mustUser(r).PublicID, "item_edit", it.PublicID, string(override))
	v, err := s.itemView(r, it)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleDeleteItem(w http.ResponseWriter, r *http.Request) {
	it, err := s.ownedItem(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if err := s.DB.UpdateItemState(r.Context(), it.ID, enum.ItemArchived, "", ""); err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"item_id": it.PublicID, "status": enum.ItemArchived})
}

func (s *Server) handleRetryItem(w http.ResponseWriter, r *http.Request) {
	it, err := s.ownedItem(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if err := s.Tasks.RetryItem(r.Context(), it.UserID, it.PublicID); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"item_id": it.PublicID, "status": enum.ItemQueued})
}

func (s *Server) handleRecheckItem(w http.ResponseWriter, r *http.Request) {
	it, err := s.ownedItem(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	newItem, err := s.Tasks.RecheckItem(r.Context(), it.UserID, it.PublicID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"item_id": newItem.PublicID, "fact_id": newItem.FactID,
		"attempt": newItem.Attempt, "status": newItem.Status,
	})
}

type feedbackReq struct {
	Items []struct {
		ItemID    string `json:"item_id"`
		ContentID string `json:"content_id"`
		Feedback  string `json:"feedback"`
		Reason    string `json:"reason"`
	} `json:"items"`
}

func (s *Server) handleFeedback(w http.ResponseWriter, r *http.Request) {
	var req feedbackReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	u := mustUser(r)
	results := make([]map[string]any, 0, len(req.Items))
	for _, f := range req.Items {
		if !enum.IsFeedback(f.Feedback) {
			results = append(results, map[string]any{"item_id": f.ItemID, "content_id": f.ContentID, "ok": false, "code": apperr.CodeValidation})
			continue
		}
		it, err := s.DB.ItemByPublicID(r.Context(), f.ItemID)
		if err != nil || it.UserID != u.ID {
			results = append(results, map[string]any{"item_id": f.ItemID, "content_id": f.ContentID, "ok": false, "code": apperr.CodeNotFound})
			continue
		}
		reason := f.Reason
		if reason == "" {
			reason = "manual"
		}
		ok, err := s.DB.UpdateFeedback(r.Context(), it.ID, f.ContentID, f.Feedback, reason, u.PublicID)
		if err != nil || !ok {
			results = append(results, map[string]any{"item_id": f.ItemID, "content_id": f.ContentID, "ok": false, "code": apperr.CodeNotFound})
			continue
		}
		// Reordering is a pure reassembly: no model call, no charge (04 §7, 09 §3.3).
		_ = s.Tasks.RepublishItem(r.Context(), it)
		results = append(results, map[string]any{"item_id": f.ItemID, "content_id": f.ContentID, "ok": true})
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) handleExportData(w http.ResponseWriter, r *http.Request) {
	t, err := s.ownedTask(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	limit := queryInt(r, "limit", s.Settings.ExportPageSize, 1, s.Settings.ExportPageSize)
	cursor := queryInt(r, "cursor", 0, 0, 1<<30)
	rows, err := s.DB.ExportRows(r.Context(), t.UserID, t.ID, cursor, limit)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	total, err := s.DB.CountItemsByTask(r.Context(), t.ID)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}

	out := make([]map[string]any, 0, len(rows))
	var nextCursor any
	prev := cursor
	seqOK := true
	for i := range rows {
		it := &rows[i]
		if it.RowSeq != prev+1 {
			seqOK = false
		}
		prev = it.RowSeq
		v, err := s.exportRow(r, it)
		if err != nil {
			writeErr(w, r, apperr.Internal(err))
			return
		}
		out = append(out, v)
		nextCursor = it.RowSeq
	}
	// The final page returns a null cursor so the client knows it is done.
	if len(rows) < limit {
		nextCursor = nil
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"task_id":     t.ExternalTaskID,
		"total":       total,
		"seq_ok":      seqOK,
		"rows":        out,
		"next_cursor": nextCursor,
	})
}

// exportRow builds one export row. argument, provider, and prompt_version are
// structurally absent (B4, 06 §2.3).
func (s *Server) exportRow(r *http.Request, it *store.Item) (map[string]any, error) {
	var ill item.Illusion
	if it.IllusionJSON != "" {
		_ = json.Unmarshal([]byte(it.IllusionJSON), &ill)
	}
	rows, err := s.DB.ListEvidence(r.Context(), it.ID)
	if err != nil {
		return nil, err
	}
	links := make([]map[string]any, 0, len(rows))
	for _, ev := range rows {
		if ev.Feedback == enum.FeedbackUnrelated {
			continue
		}
		var raw []string
		_ = json.Unmarshal([]byte(ev.RawKeyTextJSON), &raw)
		if raw == nil {
			raw = []string{}
		}
		links = append(links, map[string]any{"url": ev.URL, "raw_key_text": raw})
	}
	return map[string]any{
		"row_seq":                 it.RowSeq,
		"fact_id":                 it.FactID,
		"adoption_status":         it.AdoptionStatus,
		"adoption_status_display": enum.AdoptionDisplay(it.AdoptionStatus),
		"explanation":             it.Explanation,
		"rewritten_claim":         it.RewrittenClaim,
		"evidence_links":          links,
		"workflow":                it.Workflow,
	}, nil
}

// ---- shared helpers ----

func (s *Server) checkRigor(authority, rigor string) error {
	if rigor == enum.RigorLite && !s.liteAllowed(authority) {
		return apperr.Forbidden("当前账号不可使用该档位")
	}
	return nil
}

func (s *Server) ownedTask(r *http.Request, publicID string) (*store.Task, error) {
	u := mustUser(r)
	t, err := s.DB.TaskByPublicID(r.Context(), publicID)
	if err != nil {
		return nil, apperr.NotFound()
	}
	// Other users' tasks are indistinguishable from missing ones (06 §2.3).
	if t.UserID != u.ID {
		return nil, apperr.NotFound()
	}
	return t, nil
}

func (s *Server) ownedItem(r *http.Request, publicID string) (*store.Item, error) {
	u := mustUser(r)
	it, err := s.DB.ItemByPublicID(r.Context(), publicID)
	if err != nil {
		return nil, apperr.NotFound()
	}
	if it.UserID != u.ID {
		return nil, apperr.NotFound()
	}
	return it, nil
}

// itemView projects an item into the user-visible DTO (02 §1.3).
func (s *Server) itemView(r *http.Request, it *store.Item) (map[string]any, error) {
	var ill item.Illusion
	if it.IllusionJSON != "" {
		_ = json.Unmarshal([]byte(it.IllusionJSON), &ill)
	}
	rows, err := s.DB.ListEvidence(r.Context(), it.ID)
	if err != nil {
		return nil, err
	}
	unrelated := map[string]bool{}
	links := make([]map[string]any, 0, len(rows))
	for _, ev := range rows {
		if ev.Feedback == enum.FeedbackUnrelated {
			unrelated[ev.ContentID] = true
			continue
		}
		var raw []string
		_ = json.Unmarshal([]byte(ev.RawKeyTextJSON), &raw)
		if raw == nil {
			raw = []string{}
		}
		links = append(links, map[string]any{
			"url": ev.URL, "raw_key_text": raw, "authority": ev.Authority,
		})
	}
	// Rebuild the explanation so unrelated evidence is excluded without a model
	// call (04 §7).
	explanation := item.BuildExplanation(&ill, func(contentID, link string) bool { return unrelated[contentID] })
	if explanation == "" {
		explanation = it.Explanation
	}

	var taskPublicID string
	if t, err := s.DB.TaskByID(r.Context(), it.TaskID); err == nil {
		taskPublicID = t.ExternalTaskID
	}
	return map[string]any{
		"item_id":         it.PublicID,
		"task_id":         taskPublicID,
		"fact_id":         it.FactID,
		"status":          it.Status,
		"adoption_status": it.AdoptionStatus,
		"rewritten_claim": it.RewrittenClaim,
		"illusion":        item.ProjectIllusion(&ill),
		"explanation":     explanation,
		"evidence_links":  links,
		"version":         it.Version,
		"updated_at":      it.UpdatedAt.UTC().Format(time.RFC3339),
	}, nil
}

func taskView(t *store.Task) map[string]any {
	return map[string]any{
		"task_id":          t.PublicID,
		"external_task_id": t.ExternalTaskID,
		"source":           t.Source,
		"status":           t.Status,
		"rigor":            t.Rigor,
		"total_items":      t.TotalItems,
		"created_at":       t.CreatedAt.UTC().Format(time.RFC3339),
		"updated_at":       t.UpdatedAt.UTC().Format(time.RFC3339),
	}
}
