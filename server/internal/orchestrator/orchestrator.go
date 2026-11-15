// Package orchestrator runs one item through the verification chain:
// queue → verifying → model/tools loop → parse → store → ready → charge.
// Authority: docs/design/04 §3, §4.2–4.5, 08 §1, 09 §4.
package orchestrator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/budget"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/item"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/parse"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/pricing"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/prompt"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/events"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/model"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/tools"
)

// Options configures one orchestrator instance.
type Options struct {
	DB      *store.DB
	Bus     *events.Bus
	Router  *model.Router
	Tools   tools.Searcher
	Fetcher tools.Fetcher
	Blocks  *prompt.Blocks
	Limits  budget.Limits
	Prices  pricing.Table
	// ToolRates / ModelRates price the per-item cost log (09 §8). They never
	// affect what a user is charged; observe-only.
	ToolRates     pricing.ToolRates
	ModelRates    pricing.ModelRates
	ServerVersion string
	PromptVersion string
	ItemTimeout   time.Duration
	MaxToolRounds int
	Logger        *slog.Logger
}

// Orchestrator processes items.
type Orchestrator struct {
	opts Options
}

func New(opts Options) *Orchestrator {
	if opts.MaxToolRounds == 0 {
		opts.MaxToolRounds = 6
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if !opts.Prices.Valid() {
		opts.Prices = pricing.Default()
	}
	if !opts.ToolRates.Set() {
		opts.ToolRates = pricing.DefaultToolRates()
	}
	if opts.ModelRates == (pricing.ModelRates{}) {
		opts.ModelRates = pricing.DefaultModelRates()
	}
	return &Orchestrator{opts: opts}
}

// ProcessItem executes the verification for one queued item.
func (o *Orchestrator) ProcessItem(ctx context.Context, itemID int64) error {
	ctx, cancel := context.WithTimeout(ctx, o.opts.ItemTimeout)
	defer cancel()

	it, err := o.opts.DB.ItemByID(ctx, itemID)
	if err != nil {
		return err
	}
	// Only queued items are processed, plus retry_wait items that the delayed
	// queue has promoted back (04 §3.3). This guards against duplicate delivery.
	if it.Status != enum.ItemQueued && it.Status != enum.ItemRetryWait {
		return nil
	}

	// task.stop means "schedule nothing new" (D9). Items already running are
	// allowed to finish so no half-charged work is left behind; this check is
	// what makes the stop take effect for everything still queued.
	task, err := o.opts.DB.TaskByID(ctx, it.TaskID)
	if err != nil {
		return err
	}
	if task.Status == enum.TaskCancelled || task.Status == enum.TaskCancelling ||
		task.Status == enum.TaskPaused || task.Status == enum.TaskCompleted {
		return nil
	}

	// Precondition: balance must cover the unit price before any model call (09 §4).
	price := o.opts.Prices.Price(it.Rigor)
	balance, err := o.opts.DB.Balance(ctx, it.UserID)
	if err != nil {
		return err
	}
	if balance < price {
		_ = o.opts.DB.UpdateItemState(ctx, it.ID, enum.ItemBlocked, apperr.CodeQuotaExceeded, string(apperr.ClassUserAction))
		o.setTaskPaused(ctx, it.TaskID)
		o.publishError(ctx, it, apperr.QuotaExceeded())
		return nil
	}

	if err := o.opts.DB.UpdateItemState(ctx, it.ID, enum.ItemVerifying, "", ""); err != nil {
		return err
	}
	// UpdateItemState bumps version, so the in-memory copy must follow or the
	// optimistic check in ChargeAndReady rejects this very transition.
	it.Status = enum.ItemVerifying
	it.Version++

	res, meter, provider, tokensIn, tokensOut, err := o.verify(ctx, it)
	if err != nil {
		return o.handleFailure(ctx, it, err, meter, provider, tokensIn, tokensOut)
	}

	// Budget exhausted without a parseable result → failed, not billed (04 §4.2).
	if meter.Exhausted && res == nil {
		_ = o.opts.DB.UpdateItemBudget(ctx, it.ID, meter.Searches, meter.Fetches, meter.Tokens, true)
		_ = o.opts.DB.UpdateItemState(ctx, it.ID, enum.ItemFailed, apperr.CodeBudgetExhausted, string(apperr.ClassModel))
		o.logCost(it, meter, provider, tokensIn, tokensOut)
		o.publishItemUpdate(ctx, it)
		return nil
	}
	written, err := o.persistResult(ctx, it, res, meter, provider, tokensIn, tokensOut)
	if err != nil {
		return err
	}
	if written {
		o.publishResult(ctx, it)
		o.publishTaskState(ctx, it.TaskID)
	}
	return nil
}

// verify runs the model/tool loop and returns a parsed result.
func (o *Orchestrator) verify(ctx context.Context, it *store.Item) (*parse.Result, *budget.Meter, string, int, int, error) {
	meter := budget.NewMeter(o.opts.Limits)
	// Counters accumulate across retries of the same item (08 §1).
	meter.Resume(it.SearchCalls, it.FetchCalls, it.TokensTotal, it.BudgetExhausted)

	system := prompt.Build(o.opts.Blocks, it.Rigor, meter.Limits.MaxSearch, meter.Limits.MaxFetch)
	userMsg := fmt.Sprintf("请核查以下陈述：\n\n<claim>\n%s\n</claim>", it.ClaimText)

	toolDefs := []model.ToolDef{
		{Name: "search", Description: "检索网页。输入查询串，返回标题、链接与摘要。", InputSchema: prompt.SearchToolDef()},
		{Name: "fetch", Description: "抓取指定网页的 Markdown 正文。", InputSchema: prompt.FetchToolDef()},
	}

	msgs := []model.Message{{Role: model.RoleUser, Content: userMsg}}
	var lastText string
	provider, modelName := "", ""
	tokensIn, tokensOut := 0, 0

	for round := 0; round < o.opts.MaxToolRounds; round++ {
		if ctx.Err() != nil {
			return nil, meter, provider, tokensIn, tokensOut, apperr.Timeout(ctx.Err())
		}
		resp, err := o.opts.Router.Complete(ctx, &model.Request{
			System:    system,
			Messages:  msgs,
			Tools:     toolDefs,
			MaxTokens: 16384,
			SessionID: it.PublicID,
			TraceID:   it.PublicID,
		})
		if err != nil {
			o.logCall(ctx, it, provider, modelName, resp, 0, err)
			return nil, meter, provider, tokensIn, tokensOut, classifyModelErr(err)
		}
		provider = resp.Provider
		modelName = resp.Model
		tokensIn += resp.Usage.InputTokens
		tokensOut += resp.Usage.OutputTokens
		o.logCall(ctx, it, provider, modelName, resp, resp.LatencyMS, nil)
		if ok := meter.AddTokens(resp.Usage.InputTokens + resp.Usage.OutputTokens); !ok {
			// Token cap hit: try to parse whatever text we already have.
			lastText = resp.Text
			break
		}
		// The split prices this call; the cap above already counted the sum.
		meter.AddUsage(resp.Usage.CacheHitTokens, resp.Usage.CacheMissTokens, resp.Usage.OutputTokens)
		if len(resp.ToolCalls) == 0 {
			lastText = resp.Text
			break
		}

		// Echo the assistant turn, then append tool results.
		msgs = append(msgs, model.Message{Role: model.RoleAssistant, Content: resp.Text, ToolCalls: resp.ToolCalls})
		for _, tc := range resp.ToolCalls {
			out := o.runTool(ctx, it, meter, tc)
			msgs = append(msgs, model.Message{Role: model.RoleTool, ToolCallID: tc.ID, ToolName: tc.Name, Content: out})
		}
		if meter.Exhausted {
			break
		}
	}

	if strings.TrimSpace(lastText) == "" {
		if meter.Exhausted {
			return nil, meter, provider, tokensIn, tokensOut, nil
		}
		return nil, meter, provider, tokensIn, tokensOut, apperr.ParseFailed(fmt.Errorf("model produced no final answer"))
	}

	parsed, err := parse.Parse(lastText, it.Rigor, it.ClaimText)
	if err != nil {
		// The digest in model_call_logs is capped at 200 chars, which is not
		// enough to diagnose a parse failure. Log the whole text (to the
		// process log only, never to storage) so the cause is visible.
		o.opts.Logger.Warn("parse failed",
			"item_id", it.PublicID, "rigor", it.Rigor,
			"err", err.Error(), "text", lastText)
		return nil, meter, provider, tokensIn, tokensOut, err
	}
	return parsed, meter, provider, tokensIn, tokensOut, nil
}

// runTool executes one tool call, returning text for the model. Budget denials
// are returned as text, never as errors (04 §4.2).
//
// Every invocation is also written to tool_call_logs so the tool half of the
// cost can be audited per item (09 §8, migration 0004). Logging is best-effort.
func (o *Orchestrator) runTool(ctx context.Context, it *store.Item, meter *budget.Meter, tc model.ToolCall) string {
	switch tc.Name {
	case "search":
		if !meter.AllowSearch() {
			return meter.SearchDeniedMessage()
		}
		var args struct {
			Query string `json:"query"`
		}
		if err := json.Unmarshal([]byte(tc.Arguments), &args); err != nil {
			return "参数解析失败：search 需要 query 字段。"
		}
		meter.RecordSearch()
		started := time.Now()
		resp, err := o.opts.Tools.Search(ctx, args.Query, 8)
		if err != nil {
			o.logTool(it, &store.ToolCallLog{
				Kind: "search", Target: args.Query, LatencyMS: msSince(started),
				ErrorCode: toolErrCode(err),
			})
			return "检索失败：" + err.Error() + "。请换用其他查询串或基于已有证据收敛。"
		}
		text := renderSearch(resp)
		o.logTool(it, &store.ToolCallLog{
			Kind: "search", Target: args.Query, FromCache: resp.FromCache,
			ResultCount: len(resp.Results), CharsOut: len([]rune(text)),
			LatencyMS: msSince(started),
		})
		return text

	case "fetch":
		if !meter.AllowFetch() {
			return meter.FetchDeniedMessage()
		}
		var args struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal([]byte(tc.Arguments), &args); err != nil {
			return "参数解析失败：fetch 需要 url 字段。"
		}
		meter.RecordFetch()
		started := time.Now()
		resp, err := o.opts.Fetcher.Fetch(ctx, args.URL)
		if err != nil {
			o.logTool(it, &store.ToolCallLog{
				Kind: "fetch", Target: args.URL, Domain: store.DomainOf(args.URL),
				LatencyMS: msSince(started), ErrorCode: toolErrCode(err),
			})
			return "抓取失败：" + err.Error() + "。请改用其他来源或基于已有证据收敛。"
		}
		text, truncated := meter.Truncate(resp.Text)
		note := ""
		if truncated {
			note = "\n\n[正文已截断]"
		}
		out := fmt.Sprintf("标题：%s\n\n正文：\n%s%s", resp.Title, text, note)
		o.logTool(it, &store.ToolCallLog{
			Kind: "fetch", Target: args.URL, Domain: store.DomainOf(args.URL),
			FromCache: resp.FromCache, ResultCount: 1, CharsOut: len([]rune(out)),
			LatencyMS: msSince(started),
		})
		return out

	default:
		return "未知工具：" + tc.Name
	}
}

func renderSearch(resp *tools.SearchResponse) string {
	if resp == nil || len(resp.Results) == 0 {
		return "未找到结果。请调整查询串。"
	}
	var b strings.Builder
	b.WriteString("检索结果（按相关度降序）：\n")
	for i, r := range resp.Results {
		summary := r.Summary
		if strings.TrimSpace(summary) == "" {
			summary = r.Snippet
		}
		fmt.Fprintf(&b, "\n%d. %s\n   链接：%s\n   摘要：%s", i+1, r.Title, r.URL, summary)
		if r.AuthorityScore >= 3 {
			b.WriteString("\n   [权威性提示：高]")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// logTool records one tool invocation. Never fails the item.
func (o *Orchestrator) logTool(it *store.Item, l *store.ToolCallLog) {
	l.ItemID = it.ID
	l.UserID = it.UserID
	l.TargetHash = sha256Hex(l.Target)
	o.opts.DB.LogToolCall(context.Background(), l)
}

// msSince is a small helper so the call sites read as one expression.
func msSince(started time.Time) int { return int(time.Since(started).Milliseconds()) }

// toolErrCode maps a tool failure to a stable code for the log row.
func toolErrCode(err error) string {
	var te *tools.ToolError
	if errors.As(err, &te) {
		return "E_TOOL_" + strings.ToUpper(te.Kind)
	}
	return "E_TOOL"
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// persistResult writes the parsed result, evidence, explanation, then charges.
func (o *Orchestrator) persistResult(ctx context.Context, it *store.Item, res *parse.Result, meter *budget.Meter, provider string, tokensIn, tokensOut int) (bool, error) {
	ill := &res.Illusion

	// Apply the domain blacklist: a blacklisted link is dropped from evidence but
	// the fetch itself was still allowed (04 §4.5, 08 §3.5).
	dropped := applyBlacklist(ill, o.opts.Blocks.Blacklist)

	// content_id is assigned by the server at parse time and is stable within the
	// attempt (02 §1.4).
	AssignContentIDs(ill)

	explanationRaw := item.BuildExplanation(ill, nil)
	illJSON, err := json.Marshal(ill)
	if err != nil {
		return false, err
	}

	view := *it
	view.Status = enum.ItemReady
	view.AdoptionStatus = res.AdoptionStatus
	view.RewrittenClaim = res.RewrittenClaim
	view.IllusionJSON = string(illJSON)
	view.ExplanationRaw = explanationRaw
	// Transcription is off by default; explanation == explanation_raw (04 §4.6).
	view.Explanation = explanationRaw
	view.Provider = provider
	view.SearchCalls = meter.Searches
	view.FetchCalls = meter.Fetches
	view.TokensTotal = meter.Tokens
	view.BudgetExhausted = meter.Exhausted

	evidenceRows := buildEvidenceRows(it.ID, ill)

	// Evidence and item row are written together, then the charge transaction runs.
	if err := o.opts.DB.ReplaceEvidence(ctx, it.ID, evidenceRows); err != nil {
		return false, err
	}
	// The key the item was submitted with, 0 for user-site submissions (02 §4).
	charged, err := o.opts.DB.ChargeAndReady(ctx, &view, it.Version, it.APIKeyID, it.PublicID, o.opts.Prices.Price(it.Rigor))
	if err != nil {
		// A quota failure here means the balance changed since the pre-check.
		var ae *apperr.Error
		if asErr(err, &ae) && ae.Code == apperr.CodeQuotaExceeded {
			_ = o.opts.DB.UpdateItemState(ctx, it.ID, enum.ItemBlocked, ae.Code, string(ae.Class))
			o.setTaskPaused(ctx, it.TaskID)
			o.publishError(ctx, it, ae)
			return false, nil
		}
		return false, err
	}
	_ = dropped
	o.logCost(it, meter, provider, tokensIn, tokensOut)
	return charged, nil
}

// logCost writes the per-item cost row. A failed item that burned tokens and
// tool calls still spent money, so this runs on every terminal path — otherwise
// the console would under-report exactly the expensive failures. Observation
// only: it never moves a balance (09 §2).
func (o *Orchestrator) logCost(it *store.Item, meter *budget.Meter, provider string, tokensIn, tokensOut int) {
	if meter == nil {
		return
	}
	toolMu := o.opts.ToolRates.CostMicros(meter.Searches, meter.Fetches)
	modelMu := o.opts.ModelRates.CostMicros(meter.CacheHitTokens, meter.CacheMissTokens, tokensOut)
	o.opts.DB.LogCost(context.Background(), it.ID, provider, meter.Searches, meter.Fetches,
		tokensIn, tokensOut, toolMu, modelMu)
}

// handleFailure maps an error to a state transition and notification.
// meter/tokensIn/tokensOut may be nil/0 when the failure happened before any
// model call; the cost row is still written so a failed item's spend is visible.
func (o *Orchestrator) handleFailure(ctx context.Context, it *store.Item, err error, meter *budget.Meter, provider string, tokensIn, tokensOut int) error {
	ae := toAppError(err)
	o.opts.DB.LogErrorEvent(ctx, it.PublicID, ae.Code, string(ae.Class), it.TaskID, it.ID, err.Error(), "")
	o.logCost(it, meter, provider, tokensIn, tokensOut)

	switch ae.Class {
	case apperr.ClassTransient, apperr.ClassModel:
		// Automatic retry is bounded by retry_count (04 §5.4).
		if it.RetryCount < maxAutoRetry(ae.Class) {
			_ = o.opts.DB.BumpRetry(ctx, it.ID)
			_ = o.opts.DB.UpdateItemState(ctx, it.ID, enum.ItemRetryWait, ae.Code, string(ae.Class))
			o.publishItemUpdate(ctx, it)
			return nil
		}
		_ = o.opts.DB.UpdateItemState(ctx, it.ID, enum.ItemFailed, ae.Code, string(ae.Class))
	case apperr.ClassUserAction:
		if ae.Code == apperr.CodeKeyInvalid || ae.Code == apperr.CodeQuotaExceeded {
			_ = o.opts.DB.UpdateItemState(ctx, it.ID, enum.ItemBlocked, ae.Code, string(ae.Class))
			o.setTaskPaused(ctx, it.TaskID)
		} else {
			_ = o.opts.DB.UpdateItemState(ctx, it.ID, enum.ItemFailed, ae.Code, string(ae.Class))
		}
	default:
		_ = o.opts.DB.UpdateItemState(ctx, it.ID, enum.ItemFailed, ae.Code, string(ae.Class))
	}
	o.publishItemUpdate(ctx, it)
	o.publishError(ctx, it, ae)
	return nil
}

func maxAutoRetry(class apperr.Class) int {
	if class == apperr.ClassTransient {
		return 3
	}
	return 1
}

func (o *Orchestrator) setTaskPaused(ctx context.Context, taskID int64) {
	_ = o.opts.DB.SetTaskStatusIfRunning(ctx, taskID, enum.TaskPaused)
}

func (o *Orchestrator) publishResult(ctx context.Context, it *store.Item) {
	fresh, err := o.opts.DB.ItemByID(ctx, it.ID)
	if err != nil {
		return
	}
	view, err := o.userView(ctx, fresh)
	if err != nil {
		return
	}
	// item.result is the semantic "this item produced a result" event; the
	// subsequent item.updated may also be triggered by feedback reordering,
	// which is a different thing entirely (06 §3.3, D6).
	_, _ = o.opts.Bus.Publish(ctx, fresh.UserID, "item.result", map[string]any{"item": view})
	o.publishItemUpdate(ctx, fresh)
}

func (o *Orchestrator) publishItemUpdate(ctx context.Context, it *store.Item) {
	fresh, err := o.opts.DB.ItemByID(ctx, it.ID)
	if err != nil {
		return
	}
	view, err := o.userView(ctx, fresh)
	if err != nil {
		return
	}
	_, _ = o.opts.Bus.Publish(ctx, fresh.UserID, "item.updated", map[string]any{"item": view})
}

func (o *Orchestrator) publishError(ctx context.Context, it *store.Item, ae *apperr.Error) {
	code, _ := apperr.Fold(ae.Code)
	p := map[string]any{
		"code":    code,
		"message": ae.Message,
		"item_id": it.PublicID,
	}
	if ae.Code == apperr.CodeRetryLimit {
		p["scope"] = ae.Scope
	}
	_, _ = o.opts.Bus.Publish(ctx, it.UserID, "error", p)
}

// PublishTaskState is the exported form used by integration tests to drive the
// completion rule without running a whole item. It is a no-op outside tests in
// practice: production calls it from ProcessItem after every transition.
func (o *Orchestrator) PublishTaskState(ctx context.Context, taskID int64) {
	o.publishTaskState(ctx, taskID)
}

func (o *Orchestrator) publishTaskState(ctx context.Context, taskID int64) {
	task, err := o.opts.DB.TaskByID(ctx, taskID)
	if err != nil {
		return
	}
	counts, err := o.opts.DB.CountItems(ctx, taskID)
	if err != nil {
		return
	}
	// Every item has reached a terminal state → the task is done (02 §2.1).
	//
	// Only xlsx batches have an end: they are uploaded as a fixed set of rows,
	// so "no item left to work on" really means done. A page-mode task stays
	// running forever because the user can keep submitting new facts into the
	// same task id (02 §1.6), and marking it completed would refuse the next
	// claim (Q14 / A8).
	if task.Source == enum.SourceXlsx && counts.Total > 0 && allTerminal(counts) {
		o.finishTask(ctx, task, counts)
	}

	progress := 0.0
	if counts.Total > 0 {
		progress = float64(counts.Submitted+counts.Archived) / float64(counts.Total)
	}
	_, _ = o.opts.Bus.Publish(ctx, task.UserID, "task.state", map[string]any{
		// `task_id` is the internal id; `external_task_id` is the platform id the
		// item DTO calls `task_id` (B1). The side panel scopes events by the
		// external id, so a task.state without it cannot be attributed to the
		// right panel when two are open (03 §8).
		"task_id":          task.PublicID,
		"external_task_id": task.ExternalTaskID,
		"status":           task.Status,
		"progress":         progress,
		"counts": map[string]int{
			"total": counts.Total, "queued": counts.Queued, "verifying": counts.Verifying,
			"ready": counts.Ready, "blocked": counts.Blocked, "failed": counts.Failed,
			"submitted": counts.Submitted, "archived": counts.Archived,
		},
	})
}

// allTerminal reports whether no item is still actionable. `ready` and
// `blocked` both wait on the user, so they keep the task open (02 §2.1).
func allTerminal(c *store.TaskCounts) bool {
	return c.Queued+c.Verifying+c.Ready+c.Blocked == 0
}

// finishTask moves a running task to completed and emits task.done once.
// It is idempotent: SetTaskStatusIfRunning only matches a running task, so a
// duplicate call from a concurrent worker is a no-op and emits nothing.
func (o *Orchestrator) finishTask(ctx context.Context, task *store.Task, counts *store.TaskCounts) {
	if task.Status != enum.TaskRunning {
		return
	}
	if err := o.opts.DB.SetTaskStatusIfRunning(ctx, task.ID, enum.TaskCompleted); err != nil {
		return
	}
	task.Status = enum.TaskCompleted
	_, _ = o.opts.Bus.Publish(ctx, task.UserID, "task.done", map[string]any{
		"task_id":          task.PublicID,
		"external_task_id": task.ExternalTaskID,
		"summary": map[string]int{
			"total":     counts.Total,
			"failed":    counts.Failed,
			"submitted": counts.Submitted,
			"archived":  counts.Archived,
		},
	})
}

func (o *Orchestrator) userView(ctx context.Context, it *store.Item) (*item.UserView, error) {
	var ill item.Illusion
	if it.IllusionJSON != "" {
		_ = json.Unmarshal([]byte(it.IllusionJSON), &ill)
	}
	rows, err := o.opts.DB.ListEvidence(ctx, it.ID)
	if err != nil {
		return nil, err
	}
	isUnrelated := func(contentID, link string) bool {
		for _, r := range rows {
			if r.Feedback == enum.FeedbackUnrelated && (r.ContentID == contentID || (contentID == "" && r.URL == link)) {
				return true
			}
		}
		return false
	}
	feedbackOf := map[string]string{}
	for _, r := range rows {
		feedbackOf[r.ContentID] = r.Feedback
	}
	// The workbench keys everything off the ids the user already holds (B1):
	// `task_id` is the platform's external id, and `claim_text` is what the
	// side panel compares against the page. Leaving them empty made every
	// `item.result` render with a blank task and a blank claim, while
	// `item.created` (built from the same item by the service) had both.
	view := &item.UserView{
		ItemID:         it.PublicID,
		FactID:         it.FactID,
		ClaimText:      it.ClaimText,
		Status:         it.Status,
		AdoptionStatus: it.AdoptionStatus,
		RewrittenClaim: it.RewrittenClaim,
		Illusion: item.ProjectIllusionWithFeedback(&ill, func(cid, link string) (string, bool) {
			v, ok := feedbackOf[cid]
			return v, ok
		}),
		Explanation:   it.Explanation,
		EvidenceLinks: item.FlattenLinks(&ill, isUnrelated),
		Version:       it.Version,
	}
	if t, err := o.opts.DB.TaskByID(ctx, it.TaskID); err == nil {
		view.TaskID = t.ExternalTaskID
	}
	return view, nil
}

func (o *Orchestrator) logCall(ctx context.Context, it *store.Item, provider, modelName string, resp *model.Response, latency int, err error) {
	code := ""
	if err != nil {
		ae := toAppError(err)
		code = ae.Code
	}
	tok := store.TokenCounts{}
	digest := ""
	if resp != nil {
		tok.In = resp.Usage.InputTokens
		tok.Out = resp.Usage.OutputTokens
		tok.CacheHit = resp.Usage.CacheHitTokens
		tok.CacheMiss = resp.Usage.CacheMissTokens
		// Only a digest is stored; full responses never enter the log (04 §5.3).
		digest = truncate([]rune(resp.Text), 200)
	}
	o.opts.DB.LogModelCall(ctx, it.PublicID, it.ID, provider, modelName, it.PromptVersion, o.opts.ServerVersion,
		statusCode(err), latency, tok, it.RetryCount, code, digest)
}

func truncate(r []rune, n int) string {
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n])
}

func statusCode(err error) int {
	if err == nil {
		return 200
	}
	return 500
}

// applyBlacklist removes blacklisted domains from the evidence set.
func applyBlacklist(ill *item.Illusion, blacklist []string) int {
	if len(blacklist) == 0 {
		return 0
	}
	dropped := 0
	for si := range ill.Content {
		evs := ill.Content[si].VerificationNote.Content
		kept := evs[:0]
		for _, e := range evs {
			if hostInList(e.Link, blacklist) {
				dropped++
				continue
			}
			kept = append(kept, e)
		}
		ill.Content[si].VerificationNote.Content = kept
	}
	return dropped
}

func hostInList(link string, list []string) bool {
	u, err := url.Parse(link)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, d := range list {
		d = strings.ToLower(strings.TrimSpace(d))
		if d == "" {
			continue
		}
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// AssignContentIDs stamps every evidence line with its attempt-stable id.
// Exported so contract tests can exercise the same server-side scheme.
func AssignContentIDs(ill *item.Illusion) {
	for si := range ill.Content {
		for ei := range ill.Content[si].VerificationNote.Content {
			ill.Content[si].VerificationNote.Content[ei].ContentID = fmt.Sprintf("ct_%d_%02d", si+1, ei+1)
		}
	}
}

func buildEvidenceRows(itemID int64, ill *item.Illusion) []store.EvidenceRow {
	var rows []store.EvidenceRow
	for si, sec := range ill.Content {
		for ei, ev := range sec.VerificationNote.Content {
			basis := ev.AuthorityBasis
			if basis == "" {
				basis = enum.BasisModel
			}
			rows = append(rows, store.EvidenceRow{
				ItemID:         itemID,
				FactPointSeq:   si + 1,
				ContentSeq:     ei + 1,
				ContentID:      ev.ContentID,
				URL:            ev.Link,
				URLHash:        store.HashURL(ev.Link),
				URLNorm:        store.NormalizeURL(ev.Link),
				Domain:         store.DomainOf(ev.Link),
				Argument:       ev.Argument,
				RawKeyTextJSON: mustJSON(ev.RawKeyText),
				Authority:      ev.Authority,
				AuthorityBasis: basis,
				Feedback:       enum.FeedbackUnreviewed,
				PageState:      enum.PageUnchecked,
				HitResult:      enum.HitNA,
			})
		}
	}
	return rows
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func classifyModelErr(err error) error {
	var te *model.TransportError
	if asErr(err, &te) {
		switch te.Code {
		case "E_SESSION_ID_MISSING":
			// A configuration fault, not an upstream outage: retrying cannot help,
			// and the operator must see the real cause (verified 2026-10-23).
			return apperr.Internal(fmt.Errorf("x-opencode-session missing: %w", te))
		case "E_TIMEOUT":
			return apperr.Timeout(te)
		case "E_RATE_LIMIT":
			return apperr.RateLimited()
		case "E_UPSTREAM_5XX":
			return apperr.Upstream5xx(te)
		default:
			return apperr.Network(te)
		}
	}
	if strings.Contains(err.Error(), "context deadline exceeded") {
		return apperr.Timeout(err)
	}
	return apperr.Internal(err)
}

func asErr(err error, target any) bool { return errors.As(err, target) }

func toAppError(err error) *apperr.Error {
	var ae *apperr.Error
	if asErr(err, &ae) {
		return ae
	}
	return apperr.Internal(err)
}
