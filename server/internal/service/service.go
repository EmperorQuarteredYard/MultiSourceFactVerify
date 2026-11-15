// Package service holds use-case orchestration for tasks, items, uploads, and
// feedback reassembly. Transport calls into this package; it never imports
// transport (04 §1 layering).
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/item"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/events"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/idgen"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// Publisher enqueues item ids for the worker.
type Publisher interface {
	Push(ctx context.Context, itemID int64) error
}

// noopPublisher keeps the API usable when no queue is wired (tests, read-only
// deployments). Items stay queued in the database and the worker's crash
// recovery picks them up once a queue exists.
type noopPublisher struct{ logger *slog.Logger }

func (p noopPublisher) Push(ctx context.Context, itemID int64) error {
	if p.logger != nil {
		p.logger.Warn("queue not configured; item left queued", "item_id", itemID)
	}
	return nil
}

// Service coordinates task and item lifecycle.
type Service struct {
	DB     *store.DB
	Bus    *events.Bus
	Queue  Publisher
	Logger *slog.Logger

	MaxClaimLen   int
	MaxRows       int
	DefaultRigor  string
	PromptVersion string
	Now           func() time.Time
}

func New(db *store.DB, bus *events.Bus, q Publisher, logger *slog.Logger) *Service {
	if q == nil {
		q = noopPublisher{logger: logger}
	}
	return &Service{DB: db, Bus: bus, Queue: q, Logger: logger, Now: func() time.Time { return time.Now().UTC() }}
}

// ClaimInput is one submitted claim (WS claim.submit or xlsx row).
type ClaimInput struct {
	TaskID   string `json:"task_id"`
	FactID   string `json:"fact_id"`
	Text     string `json:"text"`
	Rigor    string `json:"rigor"`
	RowSeq   int    `json:"row_seq"`
	Workflow string `json:"workflow_raw"`
	// APIKeyID is the key the caller authenticated with, 0 for JWT callers. It
	// is carried onto the item so the worker can record it on consume_records
	// (gap 42); it never appears in a client-facing payload.
	APIKeyID int64 `json:"-"`
}

// ClaimOutcome reports what happened for one claim.
type ClaimOutcome struct {
	Item      *store.Item
	Created   bool
	Error     *apperr.Error
	FactID    string
	TaskPubID string
}

// EnsureTask resolves or creates the implicit page-mode task (02 §1.6).
func (s *Service) EnsureTask(ctx context.Context, userID int64, externalTaskID, rigor string) (*store.Task, bool, error) {
	task := &store.Task{
		PublicID:       idgen.TaskID(),
		UserID:         userID,
		Source:         enum.SourcePage,
		ExternalTaskID: externalTaskID,
		Status:         enum.TaskRunning,
		Rigor:          rigor,
		PromptVersion:  s.PromptVersion,
	}
	return s.DB.GetOrCreateTask(ctx, task)
}

// SubmitClaims creates items for a claim batch. Each claim is handled
// independently: one failure never rolls back the others (06 §3.3).
//
// apiKeyID is the key the caller authenticated with, 0 when it used a JWT. It is
// only used where the caller did not already put it on the claim.
func (s *Service) SubmitClaims(ctx context.Context, userID int64, source, rigor string, apiKeyID int64, claims []ClaimInput) []ClaimOutcome {
	out := make([]ClaimOutcome, 0, len(claims))
	for _, c := range claims {
		if c.APIKeyID == 0 {
			c.APIKeyID = apiKeyID
		}
		task, _, err := s.ensureTaskFor(ctx, userID, source, c.TaskID, chooseRigor(c.Rigor, rigor, s.DefaultRigor))
		if err != nil {
			out = append(out, ClaimOutcome{FactID: c.FactID, Error: apperr.Internal(err)})
			continue
		}
		out = append(out, s.submitOne(ctx, task, c))
	}
	return out
}

func chooseRigor(claimRigor, batchRigor, def string) string {
	if claimRigor != "" {
		return claimRigor
	}
	if batchRigor != "" {
		return batchRigor
	}
	if def != "" {
		return def
	}
	return enum.RigorFull
}

func (s *Service) ensureTaskFor(ctx context.Context, userID int64, source, externalID, rigor string) (*store.Task, bool, error) {
	task := &store.Task{
		PublicID:       idgen.TaskID(),
		UserID:         userID,
		Source:         source,
		ExternalTaskID: externalID,
		Status:         enum.TaskRunning,
		Rigor:          rigor,
		PromptVersion:  s.PromptVersion,
	}
	return s.DB.GetOrCreateTask(ctx, task)
}

// submitOne resolves idempotency and creates or returns the item.
func (s *Service) submitOne(ctx context.Context, task *store.Task, c ClaimInput) ClaimOutcome {
	res := ClaimOutcome{FactID: c.FactID, TaskPubID: task.ExternalTaskID}

	if existing, err := s.DB.ItemByUserFact(ctx, task.UserID, task.ID, c.FactID); err == nil {
		// Idempotent hit: return the current snapshot, do not create or charge.
		res.Item = existing
		return res
	}
	if len([]rune(c.Text)) > s.MaxClaimLen {
		res.Error = apperr.Validation("陈述长度超过上限")
		return res
	}

	workflow := c.Workflow
	if workflow == "" {
		workflow = "pending"
	}
	rowSeq := c.RowSeq
	if rowSeq == 0 {
		start := time.Date(s.Now().Year(), s.Now().Month(), s.Now().Day(), 0, 0, 0, 0, time.UTC)
		seq, err := s.DB.NextRowSeq(ctx, task.ID, task.Source == enum.SourcePage, start, start.AddDate(0, 0, 1))
		if err != nil {
			res.Error = apperr.Internal(err)
			return res
		}
		rowSeq = seq
	}

	user, err := s.DB.UserByID(ctx, task.UserID)
	if err != nil {
		res.Error = apperr.Internal(err)
		return res
	}
	it := &store.Item{
		PublicID:      idgen.ItemID(user.PublicID, task.ExternalTaskID, c.FactID, 0),
		UserID:        task.UserID,
		TaskID:        task.ID,
		FactID:        c.FactID,
		Attempt:       0,
		RowSeq:        rowSeq,
		ClaimText:     c.Text,
		Workflow:      workflow,
		Status:        enum.ItemQueued,
		PromptVersion: s.PromptVersion,
		Rigor:         task.Rigor,
		Version:       1,
		APIKeyID:      c.APIKeyID,
	}
	// An empty claim is accepted as no_need: it is still an item, occupies an
	// export position, and is never billed (06 §2.3).
	if isBlank(c.Text) {
		it.Status = enum.ItemReady
		it.AdoptionStatus = enum.NoNeed
	}

	if err := s.DB.CreateItem(ctx, it); err != nil {
		// Lost the race on the unique key: return the existing row.
		if existing, e2 := s.DB.ItemByUserFact(ctx, task.UserID, task.ID, c.FactID); e2 == nil {
			res.Item = existing
			return res
		}
		res.Error = apperr.Internal(err)
		return res
	}
	// tasks.total_items is maintained by the items trigger (0005, gap 44):
	// counting here as well would double-count and still miss recheck/delete.
	res.Item = it
	res.Created = true

	if it.Status == enum.ItemQueued {
		if err := s.Queue.Push(ctx, it.ID); err != nil {
			s.Logger.Error("enqueue failed", "item_id", it.ID, "err", err)
		}
	}
	return res
}

func isBlank(s string) bool {
	for _, r := range s {
		if r != ' ' && r != '\t' && r != '\n' && r != '\r' && r != '　' {
			return false
		}
	}
	return true
}

// RetryItem applies the two-layer retry limit and requeues (09 §3.2).
func (s *Service) RetryItem(ctx context.Context, userID int64, publicItemID string) error {
	it, err := s.DB.ItemByPublicID(ctx, publicItemID)
	if err != nil || it.UserID != userID {
		return apperr.NotFound()
	}
	switch it.Status {
	case enum.ItemFailed, enum.ItemReady, enum.ItemArchived, enum.ItemBlocked, enum.ItemRetryWait, enum.ItemQueued:
	default:
		return apperr.Conflict("当前状态不支持重试")
	}
	return s.RetryItemWithQuota(ctx, it, 3, 0.5, 10, 3)
}

// RetryItemWithQuota is the configurable variant used by the worker and tests.
func (s *Service) RetryItemWithQuota(ctx context.Context, it *store.Item, maxManual int, ratio float64, base, days int) error {
	if err := s.DB.CheckAndConsumeRetryQuota(ctx, it.UserID, it, maxManual, ratio, base, days, s.Now()); err != nil {
		return err
	}
	if err := s.Queue.Push(ctx, it.ID); err != nil {
		s.Logger.Error("retry enqueue failed", "item_id", it.ID, "err", err)
	}
	return nil
}

// ResumeTask takes a paused task back to running and requeues its blocked
// items (02 §2.1: `paused` exits to `running` once the user has dealt with the
// cause). `paused` is written when the balance does not cover the unit price,
// and nothing else ever leaves it — without an explicit resume the task is
// stuck forever, even after a top-up (gap 41).
//
// Returns the number of requeued items. A task that is not paused is a no-op
// rather than an error: the client's view of the state may simply be stale.
func (s *Service) ResumeTask(ctx context.Context, userID int64, publicTaskID string) (int, error) {
	// Accept either id form, as the REST handlers do (Q13): the workbench holds
	// the platform's external id.
	t, err := s.DB.TaskByPublicID(ctx, publicTaskID)
	if err != nil {
		if t, err = s.DB.TaskByExternal(ctx, userID, enum.SourcePage, publicTaskID); err != nil {
			if t, err = s.DB.TaskByExternal(ctx, userID, enum.SourceXlsx, publicTaskID); err != nil {
				return 0, apperr.NotFound()
			}
		}
	}
	if t.UserID != userID {
		return 0, apperr.NotFound()
	}
	queued, err := s.DB.ResumeTask(ctx, t.ID)
	if err != nil {
		return 0, apperr.Internal(err)
	}
	for _, itemID := range queued {
		if err := s.Queue.Push(ctx, itemID); err != nil {
			s.Logger.Error("resume enqueue failed", "item_id", itemID, "err", err)
		}
	}
	if fresh, err := s.DB.TaskByID(ctx, t.ID); err == nil && fresh.Status != t.Status {
		s.publishTaskState(ctx, fresh)
	}
	return len(queued), nil
}

// publishTaskState emits task.state after a status change made outside the
// worker (resume). Same payload shape as the orchestrator's so the client only
// parses one (06 §3.3).
func (s *Service) publishTaskState(ctx context.Context, t *store.Task) {
	counts, err := s.DB.CountItems(ctx, t.ID)
	if err != nil {
		return
	}
	progress := 0.0
	if counts.Total > 0 {
		progress = float64(counts.Submitted+counts.Archived) / float64(counts.Total)
	}
	_, _ = s.Bus.Publish(ctx, t.UserID, "task.state", map[string]any{
		// See orchestrator.publishTaskState: the external id is what the panel
		// scopes on (03 §8).
		"task_id":          t.PublicID,
		"external_task_id": t.ExternalTaskID,
		"status":           t.Status,
		"progress":         progress,
		"counts": map[string]int{
			"total": counts.Total, "queued": counts.Queued, "verifying": counts.Verifying,
			"ready": counts.Ready, "blocked": counts.Blocked, "failed": counts.Failed,
			"submitted": counts.Submitted, "archived": counts.Archived,
		},
	})
}

// RecheckItem creates a new current version and bills it separately (09 §2).
//
// The old row becomes history: its attempt is pushed past the current maximum
// inside the same transaction, and the new row takes attempt = 0 (02 §2.3).
// That keeps every read path on a single constant predicate instead of a
// subquery for the maximum.
func (s *Service) RecheckItem(ctx context.Context, userID, apiKeyID int64, publicItemID string) (*store.Item, error) {
	old, err := s.DB.ItemByPublicID(ctx, publicItemID)
	if err != nil || old.UserID != userID {
		return nil, apperr.NotFound()
	}
	if old.Attempt != 0 {
		// Only the current version can be re-checked; an older version has no
		// live result to replace.
		return nil, apperr.Conflict("只有当前版本可以重新核查")
	}
	task, err := s.DB.TaskByID(ctx, old.TaskID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	user, err := s.DB.UserByID(ctx, old.UserID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if apiKeyID <= 0 {
		// A recheck from the user site carries no key; keep the one the fact was
		// originally submitted with so the charge stays attributable (02 §4).
		apiKeyID = old.APIKeyID
	}
	it := &store.Item{
		PublicID:      idgen.ItemID(user.PublicID, task.ExternalTaskID, old.FactID, 0),
		UserID:        old.UserID,
		TaskID:        old.TaskID,
		FactID:        old.FactID,
		Attempt:       0,
		RowSeq:        old.RowSeq,
		ClaimText:     old.ClaimText,
		Workflow:      old.Workflow,
		Status:        enum.ItemQueued,
		PromptVersion: s.PromptVersion,
		Rigor:         old.Rigor,
		Version:       1,
		APIKeyID:      apiKeyID,
	}
	if err := s.DB.RecheckCreate(ctx, old, it, idgen.ItemID(user.PublicID, task.ExternalTaskID, old.FactID, 1)); err != nil {
		s.Logger.Error("recheck create failed", "item_id", old.ID, "err", err)
		return nil, apperr.Conflict("重新核查条目已存在")
	}
	if err := s.Queue.Push(ctx, it.ID); err != nil {
		s.Logger.Error("recheck enqueue failed", "item_id", it.ID, "err", err)
	}
	return it, nil
}

// DeleteItem applies the delete rule in 02 §2.3 and returns the item that is
// current afterwards. Deleting the current version restores the newest history
// version; deleting a history version just removes it. A nil result means the
// fact no longer has any live version.
func (s *Service) DeleteItem(ctx context.Context, userID int64, publicItemID string) (*store.Item, error) {
	it, err := s.DB.ItemByPublicID(ctx, publicItemID)
	if err != nil || it.UserID != userID {
		return nil, apperr.NotFound()
	}
	if it.Attempt > 0 {
		return nil, s.DB.DeleteHistoryItem(ctx, it)
	}
	task, err := s.DB.TaskByID(ctx, it.TaskID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	user, err := s.DB.UserByID(ctx, it.UserID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	// The restored row inherits the fact's identity, so links the user already
	// holds keep resolving. The deleted row is renamed to a history id first,
	// which frees the current one.
	restored, err := s.DB.DeleteItemCurrent(ctx, it,
		idgen.ItemID(user.PublicID, task.ExternalTaskID, it.FactID, 1), it.PublicID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return restored, nil
}

// RepublishItem recomputes the user-visible explanation after feedback changes
// and emits item.updated with a bumped version. No model call, no charge.
func (s *Service) RepublishItem(ctx context.Context, it *store.Item) error {
	fresh, err := s.DB.ItemByID(ctx, it.ID)
	if err != nil {
		return err
	}
	var ill item.Illusion
	if fresh.IllusionJSON != "" {
		if err := json.Unmarshal([]byte(fresh.IllusionJSON), &ill); err != nil {
			return err
		}
	}
	rows, err := s.DB.ListEvidence(ctx, fresh.ID)
	if err != nil {
		return err
	}
	unrelated := map[string]bool{}
	for _, r := range rows {
		if r.Feedback == enum.FeedbackUnrelated {
			unrelated[r.ContentID] = true
		}
	}
	explanation := item.BuildExplanation(&ill, func(contentID, link string) bool { return unrelated[contentID] })
	if err := s.DB.UpdateExplanation(ctx, fresh.ID, explanation); err != nil {
		return err
	}
	view, err := s.UserView(ctx, fresh)
	if err != nil {
		return err
	}
	view.Explanation = explanation
	view.Version = fresh.Version + 1
	_, _ = s.Bus.Publish(ctx, fresh.UserID, "item.updated", map[string]any{"item": view})
	return nil
}

// UserView projects an item for the client (02 §1.3).
func (s *Service) UserView(ctx context.Context, it *store.Item) (*item.UserView, error) {
	var ill item.Illusion
	if it.IllusionJSON != "" {
		_ = json.Unmarshal([]byte(it.IllusionJSON), &ill)
	}
	rows, err := s.DB.ListEvidence(ctx, it.ID)
	if err != nil {
		return nil, err
	}
	unrelated := map[string]bool{}
	feedbackOf := map[string]string{}
	for _, r := range rows {
		if r.Feedback == enum.FeedbackUnrelated {
			unrelated[r.ContentID] = true
		}
		feedbackOf[r.ContentID] = r.Feedback
	}
	var taskExternal string
	if t, err := s.DB.TaskByID(ctx, it.TaskID); err == nil {
		taskExternal = t.ExternalTaskID
	}
	return &item.UserView{
		ItemID:         it.PublicID,
		TaskID:         taskExternal,
		FactID:         it.FactID,
		ClaimText:      it.ClaimText,
		Status:         it.Status,
		AdoptionStatus: it.AdoptionStatus,
		RewrittenClaim: it.RewrittenClaim,
		// Feedback comes from evidence_links, not from the frozen
		// illusion_json (gap 40): otherwise a row the user judged keeps
		// showing `unreviewed` on every read.
		Illusion: item.ProjectIllusionWithFeedback(&ill, func(cid, link string) (string, bool) {
			v, ok := feedbackOf[cid]
			return v, ok
		}),
		Explanation:   it.Explanation,
		EvidenceLinks: item.FlattenLinks(&ill, func(cid, link string) bool { return unrelated[cid] }),
		Version:       it.Version,
		UpdatedAt:     it.UpdatedAt.UTC().Format(time.RFC3339),
	}, nil
}

// UploadRow is one validated xlsx row.
type UploadRow struct {
	RowSeq   int    `json:"row_seq"`
	FactID   string `json:"fact_id"`
	Claim    string `json:"claim"`
	Workflow string `json:"workflow_raw"`
}

// RejectRow describes a row rejected at validation.
type RejectRow struct {
	RowSeq int    `json:"row_seq"`
	Reason string `json:"reason"`
	Field  string `json:"field"`
}

// UploadResult is the response to POST /upload/xlsx.
type UploadResult struct {
	TaskID         string      `json:"task_id"`
	InternalTaskID string      `json:"internal_task_id"`
	AcceptedRows   int         `json:"accepted_rows"`
	SkippedRows    int         `json:"skipped_rows"`
	RejectedRows   []RejectRow `json:"rejected_rows"`
}

// Upload adapts UploadXlsx to the transport interface, converting row DTOs.
func (s *Service) Upload(ctx context.Context, userID, apiKeyID int64, queryID, rigor string, mapping map[string]string, rows []UploadRowDTO) (*UploadResult, error) {
	return s.UploadXlsx(ctx, userID, apiKeyID, queryID, rigor, mapping, nil, "", toServiceRows(rows))
}

func toServiceRows(rows []UploadRowDTO) []UploadRow {
	in := make([]UploadRow, 0, len(rows))
	for _, r := range rows {
		in = append(in, UploadRow{RowSeq: r.RowSeq, FactID: r.FactID, Claim: r.Claim, Workflow: r.Workflow})
	}
	return in
}

// UploadRowDTO is the transport-level row shape.
type UploadRowDTO struct {
	RowSeq   int    `json:"row_seq"`
	FactID   string `json:"fact_id"`
	Claim    string `json:"claim"`
	Workflow string `json:"workflow_raw"`
}

// UploadXlsx validates and creates a batch task (06 §2.3).
func (s *Service) UploadXlsx(ctx context.Context, userID, apiKeyID int64, queryID, rigor string, mapping map[string]string, meta *store.UploadMeta, headersJSON string, rows []UploadRow) (*UploadResult, error) {
	if queryID == "" {
		return nil, apperr.Validation("query_id 必填")
	}
	if len(mapping) != 7 {
		return nil, apperr.Validation("column_mapping 必须包含七个键")
	}
	for _, k := range []string{"factId", "claim", "adoptionStatus", "explanation", "rewrittenClaim", "evidenceLinks", "workflow"} {
		if _, ok := mapping[k]; !ok {
			return nil, apperr.Validation("column_mapping 缺少键：" + k)
		}
	}
	if len(rows) > s.MaxRows {
		return nil, apperr.Validation(fmt.Sprintf("行数超过上限（%d）", s.MaxRows))
	}
	// row_seq continuity is checked at the boundary, not deferred to export.
	for i, r := range rows {
		if r.RowSeq != i+1 {
			return nil, apperr.Validation("row_seq 必须从 1 开始连续")
		}
	}

	task, _, err := s.ensureTaskFor(ctx, userID, enum.SourceXlsx, queryID, chooseRigor(rigor, "", s.DefaultRigor))
	if err != nil {
		return nil, apperr.Internal(err)
	}

	seen := map[string]bool{}
	var rejected []RejectRow // nil marshals as null: 06 §2.3 wants null, not []
	accepted, skipped := 0, 0
	for _, r := range rows {
		if r.FactID == "" {
			rejected = append(rejected, RejectRow{RowSeq: r.RowSeq, Reason: apperr.CodeValidation, Field: "fact_id"})
			continue
		}
		if seen[r.FactID] {
			rejected = append(rejected, RejectRow{RowSeq: r.RowSeq, Reason: apperr.CodeValidation, Field: "fact_id"})
			continue
		}
		seen[r.FactID] = true
		if len([]rune(r.Claim)) > s.MaxClaimLen {
			rejected = append(rejected, RejectRow{RowSeq: r.RowSeq, Reason: apperr.CodeValidation, Field: "claim"})
			continue
		}
		out := s.submitOne(ctx, task, ClaimInput{
			TaskID: queryID, FactID: r.FactID, Text: r.Claim, RowSeq: r.RowSeq, Workflow: r.Workflow,
			APIKeyID: apiKeyID,
		})
		if out.Error != nil {
			rejected = append(rejected, RejectRow{RowSeq: r.RowSeq, Reason: out.Error.Code, Field: "claim"})
			continue
		}
		accepted++
		if isBlank(r.Claim) {
			skipped++
		}
	}
	// The batch metadata goes to xlsx_uploads (02 §4, 06 §2.3). Without this row
	// nothing records what was uploaded, which columns were mapped, or how many
	// of the file's rows survived filtering — a failed upload could not be
	// explained after the fact (gap 43).
	metaJSON, _ := json.Marshal(mapping)
	if headersJSON == "" {
		headersJSON = "[]"
	}
	if err := s.DB.RecordXlsxUpload(ctx, task.ID, meta, headersJSON, string(metaJSON),
		len(rows), accepted); err != nil {
		// The task and its items are already created; failing the whole request
		// would strand them. Log and carry on — the upload row is observability,
		// not the business result.
		if s.Logger != nil {
			s.Logger.Error("record xlsx upload failed", "task_id", task.ID, "err", err)
		}
	}
	return &UploadResult{
		TaskID:         task.ExternalTaskID,
		InternalTaskID: task.PublicID,
		AcceptedRows:   accepted,
		SkippedRows:    skipped,
		RejectedRows:   rejected,
	}, nil
}
