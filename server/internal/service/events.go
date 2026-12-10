package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"time"

	"msfv/internal/repository"
	"msfv/internal/utils"
)

// Event 是 WS 下行信封（02 §11）。
type Event struct {
	V       int    `json:"v"`
	Type    string `json:"type"`
	EventID int64  `json:"event_id"`
	TS      string `json:"ts"`
	Payload any    `json:"payload"`
}

type eventSink interface {
	Send(userID int64, raw []byte)
}

// EventHub 维护按用户单调递增的事件序号、24h 重放窗口与在线会话广播。
type EventHub struct {
	repo  *repository.Repository
	mu    sync.RWMutex
	sinks map[int64]map[eventSink]struct{}
}

// NewEventHub 构造事件中心。
func NewEventHub(repo *repository.Repository) *EventHub {
	return &EventHub{repo: repo, sinks: map[int64]map[eventSink]struct{}{}}
}

// Attach 注册在线会话。
func (h *EventHub) Attach(userID int64, s eventSink) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.sinks[userID] == nil {
		h.sinks[userID] = map[eventSink]struct{}{}
	}
	h.sinks[userID][s] = struct{}{}
}

// Detach 注销会话。
func (h *EventHub) Detach(userID int64, s eventSink) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.sinks[userID], s)
	if len(h.sinks[userID]) == 0 {
		delete(h.sinks, userID)
	}
}

// Publish 实现 Engine 的 Publisher：分配 event_id、落重放窗口并广播。
func (h *EventHub) Publish(userID int64, eventType string, payload any) {
	ctx := context.Background()
	seqKey := fmt.Sprintf("events:seq:%d", userID)
	id, err := h.repo.Redis.Incr(ctx, seqKey).Result()
	if err != nil {
		return
	}
	_ = h.repo.Redis.Expire(ctx, seqKey, 24*time.Hour).Err()
	ev := Event{V: 1, Type: eventType, EventID: id, TS: time.Now().UTC().Format(time.RFC3339), Payload: payload}
	raw, err := json.Marshal(ev)
	if err != nil {
		return
	}
	listKey := fmt.Sprintf("events:%d", userID)
	pipe := h.repo.Redis.Pipeline()
	pipe.LPush(ctx, listKey, raw)
	pipe.LTrim(ctx, listKey, 0, 999)
	pipe.Expire(ctx, listKey, 24*time.Hour)
	_, _ = pipe.Exec(ctx)

	h.mu.RLock()
	defer h.mu.RUnlock()
	for s := range h.sinks[userID] {
		s.Send(userID, raw)
	}
}

// Replay 返回 lastID 之后的事件；超窗返回 truncated=true。
func (h *EventHub) Replay(ctx context.Context, userID, lastID int64) (events [][]byte, truncated bool) {
	if lastID <= 0 {
		return nil, false
	}
	key := fmt.Sprintf("events:%d", userID)
	items, err := h.repo.Redis.LRange(ctx, key, 0, -1).Result()
	if err != nil {
		return nil, false
	}
	oldest := int64(0)
	for _, raw := range items {
		oldest = eventID(raw, oldest)
	}
	if len(items) >= 1000 && oldest > lastID+1 {
		return nil, true
	}
	for _, raw := range items {
		if eventID(raw, 0) > lastID {
			events = append(events, []byte(raw))
		}
	}
	// LRANGE 返回新→旧，重放按时间顺序。
	for i, j := 0, len(events)-1; i < j; i, j = i+1, j-1 {
		events[i], events[j] = events[j], events[i]
	}
	return events, false
}

func eventID(raw string, def int64) int64 {
	var ev struct {
		EventID int64 `json:"event_id"`
	}
	if err := json.Unmarshal([]byte(raw), &ev); err != nil {
		return def
	}
	return ev.EventID
}

// AuditUserID 便于测试解析。
func AuditUserID(v string) int64 { n, _ := strconv.ParseInt(v, 10, 64); return n }

var _ = utils.PublicID
