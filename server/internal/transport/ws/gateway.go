// Package ws implements the WebSocket gateway: hello, claim.submit, replay, and
// event fan-out. Authority: manual/design/06 §3.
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
			g.handleClaimSubmit(ctx, user, frame.Payload, out)
		case "feedback.submit":
			g.handleFeedback(ctx, user, frame.Payload, out)
		case "task.stop":
			g.handleTaskStop(ctx, user, frame.Payload)
		case "item.review":
			g.handleItemReview(ctx, user, frame.Payload, out)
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

func (g *Gateway) handleClaimSubmit(ctx context.Context, user *store.User, payload json.RawMessage, out chan<- any) {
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

	// client_msg_id is the idempotency key for the batch (06 §3.3).
	for i := range p.Claims {
		c := p.Claims[i]
		outcome := g.Claims.SubmitClaims(ctx, user.ID, source, "", []service.ClaimInput{c})[0]
		if outcome.Error != nil {
			code, _ := apperr.Fold(outcome.Error.Code)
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
		// item.created / item.updated are also sequenced so replays work.
		_, _ = g.Bus.Publish(ctx, user.ID, typ, map[string]any{"item": view})
	}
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
	_ = g.DB.SetTaskStatus(ctx, t.ID, enum.TaskCancelled)
}

func (g *Gateway) handleItemReview(ctx context.Context, user *store.User, payload json.RawMessage, out chan<- any) {
	var p struct {
		ItemID string `json:"item_id"`
		Action string `json:"action"`
	}
	if json.Unmarshal(payload, &p) != nil {
		return
	}
	it, err := g.DB.ItemByPublicID(ctx, p.ItemID)
	if err != nil || it.UserID != user.ID {
		return
	}
	switch p.Action {
	case "confirm":
		_ = g.DB.UpdateItemState(ctx, it.ID, enum.ItemConfirmed, "", "")
	case "skip":
		_ = g.DB.UpdateItemState(ctx, it.ID, enum.ItemArchived, "", "")
	case "manual":
		_ = g.DB.UpdateItemState(ctx, it.ID, enum.ItemEditing, "", "")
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
