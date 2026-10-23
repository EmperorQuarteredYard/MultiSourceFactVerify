// Package events implements the per-user WebSocket event sequence and replay
// window (06 §3.2). event_id is scoped to the user, not the connection, and is
// persisted in Redis so reconnects can ask for everything after last_event_id.
package events

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Envelope is the wire format for every WS message.
type Envelope struct {
	V       int             `json:"v"`
	Type    string          `json:"type"`
	EventID int64           `json:"event_id,omitempty"`
	TS      string          `json:"ts,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// Bus publishes user-scoped events to Redis and to local subscribers.
type Bus struct {
	rdb    *redis.Client
	window int64
	ttl    time.Duration
	local  *localHub
}

func NewBus(rdb *redis.Client, window int, ttl time.Duration) *Bus {
	return &Bus{rdb: rdb, window: int64(window), ttl: ttl, local: newLocalHub()}
}

// Local exposes the in-process subscription hub for the WS gateway.
func (b *Bus) Local() *localHub { return b.local }

func seqKey(userID int64) string  { return fmt.Sprintf("events:seq:%d", userID) }
func listKey(userID int64) string { return fmt.Sprintf("events:%d", userID) }

// Publish assigns the next user-scoped event id, stores the envelope in the
// replay window, and pushes it to local subscribers.
func (b *Bus) Publish(ctx context.Context, userID int64, typ string, payload any) (*Envelope, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	id, err := b.rdb.Incr(ctx, seqKey(userID)).Result()
	if err != nil {
		return nil, err
	}
	env := &Envelope{V: 1, Type: typ, EventID: id, TS: time.Now().UTC().Format(time.RFC3339), Payload: raw}
	buf, err := json.Marshal(env)
	if err != nil {
		return nil, err
	}
	key := listKey(userID)
	pipe := b.rdb.TxPipeline()
	pipe.RPush(ctx, key, buf)
	pipe.LTrim(ctx, key, -b.window, -1)
	pipe.Expire(ctx, key, b.ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}
	b.local.publish(userID, env)
	return env, nil
}

// Replay returns events with id > since. truncated reports that the requested
// point fell outside the retained window, in which case the client must do a
// full resync.
func (b *Bus) Replay(ctx context.Context, userID int64, since int64) (events []*Envelope, truncated bool) {
	if since <= 0 {
		return nil, false
	}
	latest, err := b.rdb.Get(ctx, seqKey(userID)).Int64()
	if err != nil && err != redis.Nil {
		return nil, false
	}
	if latest <= since {
		return nil, false
	}
	items, err := b.rdb.LRange(ctx, listKey(userID), 0, -1).Result()
	if err != nil {
		return nil, false
	}
	firstID := int64(0)
	for _, it := range items {
		var env Envelope
		if err := json.Unmarshal([]byte(it), &env); err != nil {
			continue
		}
		if firstID == 0 {
			firstID = env.EventID
		}
		if env.EventID > since {
			events = append(events, &env)
		}
	}
	// If the client's cursor predates the oldest retained event by more than the
	// window, the gap is unrecoverable.
	if len(items) == 0 {
		return nil, false
	}
	retainedCount := int64(len(items))
	if latest-since > retainedCount {
		return events, true
	}
	_ = firstID
	return events, false
}

// CurrentSeq returns the latest event id for a user (0 when none).
func (b *Bus) CurrentSeq(ctx context.Context, userID int64) int64 {
	v, err := b.rdb.Get(ctx, seqKey(userID)).Result()
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseInt(v, 10, 64)
	return n
}
