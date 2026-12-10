// Package ws 是 WebSocket 网关（06/05）：hello 鉴权、事件重放、上行消息分派。
package ws

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"

	"msfv/internal/domain/enum"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/service"
)

// Gateway 持有 service 与事件中心。
type Gateway struct {
	Svc *service.Service
	Hub *service.EventHub
}

// NewGateway 构造网关。
func NewGateway(svc *service.Service, hub *service.EventHub) *Gateway {
	return &Gateway{Svc: svc, Hub: hub}
}

type envelope struct {
	V       int             `json:"v"`
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

type session struct {
	conn   *websocket.Conn
	svc    *service.Service
	hub    *service.EventHub
	userID int64
	actor  service.Actor
	send   chan []byte
}

// Send 实现 service.eventSink（非阻塞，慢客户端丢弃）。
func (s *session) Send(_ int64, raw []byte) {
	select {
	case s.send <- raw:
	default:
	}
}

// Handle 升级连接并处理会话。
func (g *Gateway) Handle(c *gin.Context) {
	conn, err := websocket.Accept(c.Writer, c.Request, &websocket.AcceptOptions{
		OriginPatterns: []string{"*"},
	})
	if err != nil {
		slog.Debug("ws 升级失败", "err", err)
		return
	}
	s := &session{conn: conn, svc: g.Svc, hub: g.Hub, send: make(chan []byte, 64)}
	defer conn.CloseNow()

	ctx := c.Request.Context()
	hello, err := s.readHello(ctx)
	if err != nil {
		s.writeError(ctx, err, "")
		_ = conn.Close(websocket.StatusPolicyViolation, "unauthorized")
		return
	}
	actor, err := g.Svc.VerifyAPIKey(ctx, hello.AppKey)
	if err != nil {
		s.writeError(ctx, err, "")
		_ = conn.Close(websocket.StatusPolicyViolation, "invalid key")
		return
	}
	s.actor, s.userID = actor, actor.UserID

	events, truncated := g.Hub.Replay(ctx, actor.UserID, hello.LastEventID)
	ack := map[string]any{
		"v": 1, "type": "hello_ack", "ts": time.Now().UTC().Format(time.RFC3339),
		"payload": map[string]any{
			"session_id": "s_" + time.Now().Format("150405"), "user_id": actor.PublicID,
			"authority": actor.Authority, "rigors": enum.RigorsFor(actor.Authority),
			"replay_truncated": truncated, "selectors_version": 0,
		},
	}
	if seq, err := g.Svc.Repo.Redis.Get(ctx, "events:seq:"+itoa(actor.UserID)).Int64(); err == nil {
		ack["event_id"] = seq
	}
	if raw, err := json.Marshal(ack); err == nil {
		s.enqueue(raw)
	}
	for _, raw := range events {
		s.enqueue(raw)
	}

	g.Hub.Attach(actor.UserID, s)
	defer g.Hub.Detach(actor.UserID, s)

	go s.writeLoop(ctx)
	s.readLoop(ctx)
}

type helloPayload struct {
	AppKey      string `json:"app_key"`
	ClientVer   string `json:"client_version"`
	LastEventID int64  `json:"last_event_id"`
}

func (s *session) readHello(ctx context.Context) (helloPayload, error) {
	readCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	_, raw, err := s.conn.Read(readCtx)
	if err != nil {
		return helloPayload{}, msvcErrors.New(msvcErrors.EUnauthorized)
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil || env.Type != "hello" {
		return helloPayload{}, msvcErrors.New(msvcErrors.EValidation).WithMessage("首条消息必须为 hello")
	}
	var hp helloPayload
	if err := json.Unmarshal(env.Payload, &hp); err != nil || hp.AppKey == "" {
		return helloPayload{}, msvcErrors.New(msvcErrors.EKeyInvalid)
	}
	return hp, nil
}

func (s *session) writeLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case raw := <-s.send:
			wCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := s.conn.Write(wCtx, websocket.MessageText, raw)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

func (s *session) readLoop(ctx context.Context) {
	for {
		_, raw, err := s.conn.Read(ctx)
		if err != nil {
			return
		}
		var env envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			s.writeError(ctx, msvcErrors.New(msvcErrors.EValidation).WithMessage("非法信封"), "")
			continue
		}
		s.dispatch(ctx, env)
	}
}

func (s *session) enqueue(raw []byte) {
	select {
	case s.send <- raw:
	default:
	}
}

func (s *session) writeError(ctx context.Context, err error, taskID string) {
	pub := msvcErrors.Translate(err)
	payload := map[string]any{"code": string(pub.Code), "message": pub.Message, "trace_id": randomTrace()}
	if taskID != "" {
		payload["task_id"] = taskID
	}
	if pub.Data != nil {
		if m, ok := pub.Data.(map[string]any); ok {
			for k, v := range m {
				payload[k] = v
			}
		}
	}
	raw, _ := json.Marshal(map[string]any{"v": 1, "type": "error", "ts": time.Now().UTC().Format(time.RFC3339), "payload": payload})
	s.enqueue(raw)
}

func (s *session) sendJSON(v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	s.enqueue(raw)
}

var _ = http.StatusOK
var _ = dto.TaskView{}
