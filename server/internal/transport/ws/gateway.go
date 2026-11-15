// Package ws implements the WebSocket gateway: hello, claim.submit, replay, and
// event fan-out. Authority: docs/design/06 §3.
package ws

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/auth"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/events"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/idem"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/service"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
	"github.com/coder/websocket"
)

// Gateway serves /ws.
type Gateway struct {
	Auth        *auth.Service
	DB          *store.DB
	Bus         *events.Bus
	Claims      *service.Service
	Logger      *slog.Logger
	LiteOK      func(authority string) bool
	MaxClaimLen int
	// Idem deduplicates claim.submit batches by client_msg_id (D7). Nil disables.
	Idem *idem.Store
}

type inEnvelope struct {
	V       int             `json:"v"`
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

type outEnvelope struct {
	V       int    `json:"v"`
	Type    string `json:"type"`
	EventID int64  `json:"event_id"`
	TS      string `json:"ts,omitempty"`
	Payload any    `json:"payload,omitempty"`
}

// ServeHTTP upgrades the connection and runs the session loop.
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // app_key travels in the hello frame, not headers
	})
	if err != nil {
		return
	}
	defer conn.CloseNow()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	conn.SetReadLimit(1 << 20)

	// The first frame must be hello; anything else closes the connection.
	var hello inEnvelope
	if err := readFrame(ctx, conn, &hello); err != nil || hello.Type != "hello" {
		_ = writeFrame(ctx, conn, outEnvelope{V: 1, Type: "error", Payload: map[string]any{"code": apperr.CodeKeyInvalid, "message": "缺少握手"}})
		_ = conn.Close(websocket.StatusPolicyViolation, "hello required")
		return
	}
	var hp struct {
		AppKey        string `json:"app_key"`
		LastEventID   int64  `json:"last_event_id"`
		ClientVersion string `json:"client_version"`
	}
	_ = json.Unmarshal(hello.Payload, &hp)

	p, err := g.Auth.AuthenticateAPIKey(ctx, hp.AppKey)
	if err != nil {
		_ = writeFrame(ctx, conn, outEnvelope{V: 1, Type: "error", Payload: map[string]any{
			"code": apperr.CodeKeyInvalid, "message": "凭证无效，请重新填入 key",
		}})
		_ = conn.Close(websocket.StatusPolicyViolation, "invalid key")
		return
	}
	user := p.User

	// Replay before subscribing so no event can be delivered twice or dropped.
	replayed, truncated := g.Bus.Replay(ctx, user.ID, hp.LastEventID)
	sub := g.Bus.Local().Subscribe(user.ID)
	defer g.Bus.Local().Unsubscribe(user.ID, sub)

	_ = writeFrame(ctx, conn, outEnvelope{V: 1, Type: "hello_ack", EventID: g.Bus.CurrentSeq(ctx, user.ID), TS: now(), Payload: map[string]any{
		"session_id":       "s_" + user.PublicID,
		"user_id":          user.PublicID,
		"authority":        user.Authority,
		"rigors":           enum.RigorsFor(user.Authority, g.liteAllowed(user.Authority)),
		"replay_truncated": truncated,
	}})
	for _, env := range replayed {
		_ = writeRaw(ctx, conn, env)
	}

	// Writer: fan-out channel plus direct replies.
	out := make(chan any, 64)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case env, ok := <-sub:
				if !ok {
					return
				}
				if err := writeRaw(ctx, conn, env); err != nil {
					cancel()
					return
				}
			case v, ok := <-out:
				if !ok {
					return
				}
				switch msg := v.(type) {
				case *events.Envelope:
					if err := writeRaw(ctx, conn, msg); err != nil {
						cancel()
						return
					}
				case outEnvelope:
					if err := writeFrame(ctx, conn, msg); err != nil {
						cancel()
						return
					}
				}
			}
		}
	}()
	defer close(out)

	// Reader loop.
	for {
		var frame inEnvelope
		if err := readFrame(ctx, conn, &frame); err != nil {
			break
		}
		switch frame.Type {
		case "ping":
			out <- outEnvelope{V: 1, Type: "pong", TS: now(), Payload: map[string]any{"ts": now()}}
		case "claim.submit":
			g.handleClaimSubmit(ctx, user, p.APIKeyID, frame.Payload, out)
		case "feedback.submit":
			g.handleFeedback(ctx, user, frame.Payload, out)
		case "task.stop":
			g.handleTaskStop(ctx, user, frame.Payload)
		case "task.resume":
			g.handleTaskResume(ctx, user, frame.Payload, out)
		case "item.review":
			g.handleItemReview(ctx, user, frame.Payload, out)
		case "probe.report":
			g.handleProbeReport(ctx, user, frame.Payload, out)
		default:
			out <- outEnvelope{V: 1, Type: "error", TS: now(), Payload: map[string]any{
				"code": apperr.CodeValidation, "message": "未知消息类型",
			}}
		}
	}
	cancel()
	_ = conn.Close(websocket.StatusNormalClosure, "")
	wg.Wait()
}

func (g *Gateway) handleClaimSubmit(ctx context.Context, user *store.User, apiKeyID int64, payload json.RawMessage, out chan<- any) {
	var p struct {
		ClientMsgID string               `json:"client_msg_id"`
		Source      string               `json:"source"`
		Claims      []service.ClaimInput `json:"claims"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		out <- outEnvelope{V: 1, Type: "error", TS: now(), Payload: map[string]any{
			"code": apperr.CodeValidation, "message": "请求体格式不正确",
		}}
		return
	}
	source := p.Source
	if source == "" {
		source = enum.SourcePage
	}

	// client_msg_id is the idempotency key for the batch (06 §3.3, D7).
	// A repeat replays the first outcome rather than silently doing nothing:
	// the client sent it again because it never saw the reply.
	if p.ClientMsgID != "" && g.Idem != nil {
		claimed, recorded := g.Idem.Claim(ctx, user.ID, p.ClientMsgID)
		if !claimed {
			replayClaimOutcome(ctx, g, user, recorded, out)
			return
		}
	}

	// Collected so the first pass can be replayed if the same client_msg_id
	// arrives again within the TTL.
	type emitted struct {
		Type    string `json:"type"`
		FactID  string `json:"fact_id,omitempty"`
		ItemID  string `json:"item_id,omitempty"`
		Code    string `json:"code,omitempty"`
		Message string `json:"message,omitempty"`
	}
	var results []emitted

	for i := range p.Claims {
		c := p.Claims[i]
		// Per-claim rigor checks run before SubmitClaims so a rejected claim does
		// not implicitly create its task (06 §3.3).
		if c.Rigor != "" && !enum.IsRigor(c.Rigor) {
			results = append(results, emitted{Type: "error", FactID: c.FactID,
				Code: apperr.CodeValidation, Message: "rigor 取值不合法"})
			out <- outEnvelope{V: 1, Type: "error", TS: now(), Payload: map[string]any{
				"code": apperr.CodeValidation, "message": "rigor 取值不合法", "fact_id": c.FactID,
			}}
			continue
		}
		if c.Rigor == enum.RigorLite && !g.liteAllowed(user.Authority) {
			results = append(results, emitted{Type: "error", FactID: c.FactID,
				Code: apperr.CodeForbidden, Message: "当前账号不可使用该档位"})
			out <- outEnvelope{V: 1, Type: "error", TS: now(), Payload: map[string]any{
				"code": apperr.CodeForbidden, "message": "当前账号不可使用该档位", "fact_id": c.FactID,
			}}
			continue
		}
		outcome := g.Claims.SubmitClaims(ctx, user.ID, source, "", apiKeyID, []service.ClaimInput{c})[0]
		if outcome.Error != nil {
			code, _ := apperr.Fold(outcome.Error.Code)
			results = append(results, emitted{Type: "error", FactID: c.FactID,
				Code: code, Message: outcome.Error.Message})
			out <- outEnvelope{V: 1, Type: "error", TS: now(), Payload: map[string]any{
				"code": code, "message": outcome.Error.Message, "fact_id": c.FactID,
			}}
			continue
		}
		view, err := g.Claims.UserView(ctx, outcome.Item)
		if err != nil {
			continue
		}
		typ := "item.updated"
		if outcome.Created {
			typ = "item.created"
		}
		results = append(results, emitted{Type: typ, FactID: c.FactID, ItemID: outcome.Item.PublicID})
		// item.created / item.updated are also sequenced so replays work.
		_, _ = g.Bus.Publish(ctx, user.ID, typ, map[string]any{"item": view})
	}

	if g.Idem != nil && p.ClientMsgID != "" {
		_ = g.Idem.Save(ctx, user.ID, p.ClientMsgID, results)
	}
}

// replayClaimOutcome re-emits the events of a batch whose client_msg_id was
// already processed (D7). Event ids are freshly assigned: the replay is a new
// delivery, and clients dedupe by event_id.
func replayClaimOutcome(ctx context.Context, g *Gateway, user *store.User, raw json.RawMessage, out chan<- any) {
	var results []struct {
		Type    string `json:"type"`
		FactID  string `json:"fact_id"`
		ItemID  string `json:"item_id"`
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &results) != nil {
		return
	}
	for _, r := range results {
		switch r.Type {
		case "error":
			out <- outEnvelope{V: 1, Type: "error", TS: now(), Payload: map[string]any{
				"code": r.Code, "message": r.Message, "fact_id": r.FactID,
			}}
		case "item.created", "item.updated":
			it, err := g.DB.ItemByPublicID(ctx, r.ItemID)
			if err != nil || it.UserID != user.ID {
				continue
			}
			view, err := g.Claims.UserView(ctx, it)
			if err != nil {
				continue
			}
			_, _ = g.Bus.Publish(ctx, user.ID, r.Type, map[string]any{"item": view})
		}
	}
}

// publishTaskStateFor emits task.state after a status change made outside the
// orchestrator (task.stop). The shape matches the orchestrator's event so the
// client only has one payload to parse (06 §3.3).
func (g *Gateway) publishTaskStateFor(ctx context.Context, t *store.Task) {
	counts, err := g.DB.CountItems(ctx, t.ID)
	if err != nil {
		return
	}
	progress := 0.0
	if counts.Total > 0 {
		progress = float64(counts.Submitted+counts.Archived) / float64(counts.Total)
	}
	_, _ = g.Bus.Publish(ctx, t.UserID, "task.state", map[string]any{
		// Same shape as the orchestrator's event: the panel scopes on the
		// external id (03 §8).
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

func (g *Gateway) handleFeedback(ctx context.Context, user *store.User, payload json.RawMessage, out chan<- any) {
	var p struct {
		Items []struct {
			ItemID    string `json:"item_id"`
			ContentID string `json:"content_id"`
			Feedback  string `json:"feedback"`
			Reason    string `json:"reason"`
		} `json:"items"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return
	}
	for _, f := range p.Items {
		it, err := g.DB.ItemByPublicID(ctx, f.ItemID)
		if err != nil || it.UserID != user.ID || !enum.IsFeedback(f.Feedback) {
			continue
		}
		reason := f.Reason
		if reason == "" {
			reason = "manual"
		}
		if ok, _ := g.DB.UpdateFeedback(ctx, it.ID, f.ContentID, f.Feedback, reason, user.PublicID); ok {
			_ = g.Claims.RepublishItem(ctx, it)
		}
	}
}

// handleProbeReport stores the three-layer probe result for evidence rows the
// client actually looked at (Q21 / A13, 06 §3.3).
//
// The extension computes page reachability (03 §4.2), raw_key_text hits (§4.3)
// and authority (§4.4) for every row it renders. Until this message existed the
// first two had nowhere to go: `evidence_links.page_state` / `hit_result` were
// written as `unchecked` / `n/a` at parse time and never updated, so the domain
// statistics the cache and blacklist work depends on had no data source.
//
// The report is per row and best-effort: an unknown content_id or an
// out-of-enum value is skipped, never fatal, because a stale client must not be
// able to break the session. `client_msg_id` shares the claim idempotency table
// (D7), so a resend after a reconnect replays instead of double-writing.
func (g *Gateway) handleProbeReport(ctx context.Context, user *store.User, payload json.RawMessage, out chan<- any) {
	var p struct {
		ClientMsgID string `json:"client_msg_id"`
		ItemID      string `json:"item_id"`
		Results     []struct {
			ContentID string `json:"content_id"`
			PageState string `json:"page_state"`
			HitResult string `json:"hit_result"`
		} `json:"results"`
	}
	if json.Unmarshal(payload, &p) != nil || p.ItemID == "" {
		out <- outEnvelope{V: 1, Type: "error", TS: now(), Payload: map[string]any{
			"code": apperr.CodeValidation, "message": "请求体格式不正确",
		}}
		return
	}
	it, err := g.DB.ItemByPublicID(ctx, p.ItemID)
	if err != nil || it.UserID != user.ID {
		// Same rule as every other item operation: a foreign id is E_NOT_FOUND,
		// not a silent success (06 §1).
		out <- outEnvelope{V: 1, Type: "error", TS: now(), Payload: map[string]any{
			"code": apperr.CodeNotFound, "message": "条目不存在", "item_id": p.ItemID,
		}}
		return
	}
	if p.ClientMsgID != "" && g.Idem != nil {
		claimed, recorded := g.Idem.Claim(ctx, user.ID, p.ClientMsgID)
		if !claimed {
			// Replay the first outcome; the rows are already written.
			out <- outEnvelope{V: 1, Type: "probe.reviewed", TS: now(), Payload: recorded}
			return
		}
	}

	stored, skipped := 0, 0
	for _, r := range p.Results {
		if r.ContentID == "" ||
			(r.PageState != "" && !enum.IsPageState(r.PageState)) ||
			(r.HitResult != "" && !enum.IsHitResult(r.HitResult)) {
			skipped++
			continue
		}
		ok, err := g.DB.UpdateProbe(ctx, it.ID, r.ContentID, r.PageState, r.HitResult)
		if err != nil || !ok {
			skipped++
			continue
		}
		stored++
	}
	reply := map[string]any{"item_id": it.PublicID, "stored": stored, "skipped": skipped}
	if p.ClientMsgID != "" && g.Idem != nil {
		_ = g.Idem.Save(ctx, user.ID, p.ClientMsgID, reply)
	}
	out <- outEnvelope{V: 1, Type: "probe.reviewed", TS: now(), Payload: reply}
}

// handleTaskResume takes a paused task back to running (gap 41). `paused` is
// written when the balance no longer covers the unit price, and nothing else
// ever leaves it, so without this a top-up cannot unstick the task. The reply
// carries how many blocked items were requeued so the workbench can say so.
func (g *Gateway) handleTaskResume(ctx context.Context, user *store.User, payload json.RawMessage, out chan<- any) {
	var p struct {
		TaskID string `json:"task_id"`
	}
	if json.Unmarshal(payload, &p) != nil {
		out <- outEnvelope{V: 1, Type: "error", TS: now(), Payload: map[string]any{
			"code": apperr.CodeValidation, "message": "请求体格式不正确",
		}}
		return
	}
	// Task ids are user-facing (B1); the service resolves either form scoped to
	// this user, so a foreign id is E_NOT_FOUND rather than a silent no-op.
	requeued, err := g.Claims.ResumeTask(ctx, user.ID, p.TaskID)
	if err != nil {
		code := apperr.CodeInternal
		if ae, ok := err.(*apperr.Error); ok {
			code, _ = apperr.Fold(ae.Code)
		}
		out <- outEnvelope{V: 1, Type: "error", TS: now(), Payload: map[string]any{
			"code": code, "message": "任务不存在或不可恢复", "task_id": p.TaskID,
		}}
		return
	}
	out <- outEnvelope{V: 1, Type: "task.resumed", TS: now(), Payload: map[string]any{
		"task_id": p.TaskID, "requeued": requeued,
	}}
}

func (g *Gateway) handleTaskStop(ctx context.Context, user *store.User, payload json.RawMessage) {
	var p struct {
		TaskID string `json:"task_id"`
	}
	if json.Unmarshal(payload, &p) != nil {
		return
	}
	t, err := g.DB.TaskByPublicID(ctx, p.TaskID)
	if err != nil || t.UserID != user.ID {
		return
	}
	// task.stop means "schedule nothing new" (D9). Items already running finish
	// so the user is not charged for work that never produces a result; the
	// orchestrator skips queued items of a cancelled task.
	if err := g.DB.SetTaskStatus(ctx, t.ID, enum.TaskCancelled); err != nil {
		return
	}
	t.Status = enum.TaskCancelled
	g.publishTaskStateFor(ctx, t)
}

func (g *Gateway) handleItemReview(ctx context.Context, user *store.User, payload json.RawMessage, out chan<- any) {
	var p struct {
		ItemID         string `json:"item_id"`
		Action         string `json:"action"`
		ExternalAction string `json:"external_action"`
	}
	if json.Unmarshal(payload, &p) != nil {
		return
	}
	it, err := g.DB.ItemByPublicID(ctx, p.ItemID)
	if err != nil || it.UserID != user.ID {
		return
	}
	// `confirm` means "the user accepted this result and it goes back to the
	// platform": in page mode the extension writes it into the platform's
	// form, in xlsx mode it becomes part of the export. Both are the
	// `submitted` state in 02 §2.2. Writing `confirmed` alone leaves progress
	// stuck below 100% forever because nothing else ever produces `submitted`
	// (Q15 / A9).
	//
	// `external_action` is the platform-side result the client reports for the
	// same review: "failed" means the user accepted it but the write to the
	// platform did not go through, which stays `confirmed` so it can be retried.
	status := enum.ItemSubmitted
	if p.ExternalAction == "failed" {
		status = enum.ItemConfirmed
	}
	switch p.Action {
	case "confirm":
		_ = g.DB.UpdateItemState(ctx, it.ID, status, "", "")
	case "skip":
		_ = g.DB.UpdateItemState(ctx, it.ID, enum.ItemArchived, "", "")
	case "manual":
		_ = g.DB.UpdateItemState(ctx, it.ID, enum.ItemEditing, "", "")
	}
	// The view must show the state that was just written; `it` still holds the
	// pre-review snapshot.
	if fresh, err := g.DB.ItemByID(ctx, it.ID); err == nil {
		it = fresh
	}
	if v, err := g.Claims.UserView(ctx, it); err == nil {
		_, _ = g.Bus.Publish(ctx, user.ID, "item.updated", map[string]any{"item": v})
	}
}

func (g *Gateway) liteAllowed(authority string) bool {
	if g.LiteOK == nil {
		return authority == enum.AuthorityCobuilder
	}
	return g.LiteOK(authority)
}

func readFrame(ctx context.Context, conn *websocket.Conn, dst any) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	typ, data, err := conn.Read(ctx)
	if err != nil {
		return err
	}
	if typ != websocket.MessageText {
		return nil
	}
	return json.Unmarshal(data, dst)
}

func writeFrame(ctx context.Context, conn *websocket.Conn, v any) error {
	buf, err := json.Marshal(v)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, buf)
}

func writeRaw(ctx context.Context, conn *websocket.Conn, env *events.Envelope) error {
	buf, err := json.Marshal(env)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, buf)
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }
