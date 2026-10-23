package events

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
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
//
// Cross-process delivery uses a Redis Pub/Sub channel per user (D4). The API
// process and the worker are separate processes, so writing to the replay list
// alone would never reach a live WebSocket session: the worker's events would
// only surface on reconnect. Every Bus instance also runs a subscriber that
// feeds its own local hub, deduplicating the events it published itself.
type Bus struct {
	rdb    *redis.Client
	window int64
	ttl    time.Duration
	local  *localHub
	node   string // identifies this Bus instance in the pub/sub fan-out

	ctx    context.Context
	cancel context.CancelFunc
	sub    *redis.PubSub
	wg     sync.WaitGroup
}

func NewBus(rdb *redis.Client, window int, ttl time.Duration) *Bus {
	ctx, cancel := context.WithCancel(context.Background())
	b := &Bus{
		rdb: rdb, window: int64(window), ttl: ttl, local: newLocalHub(),
		node: newNodeID(), ctx: ctx, cancel: cancel,
	}
	b.startFanout()
	return b
}

// Local exposes the in-process subscription hub for the WS gateway.
func (b *Bus) Local() *localHub { return b.local }

func seqKey(userID int64) string  { return fmt.Sprintf("events:seq:%d", userID) }
func listKey(userID int64) string { return fmt.Sprintf("events:%d", userID) }
func chanKey(userID int64) string { return fmt.Sprintf("events:bus:%d", userID) }

// fanoutMsg is what travels on the Redis Pub/Sub channel.
type fanoutMsg struct {
	Node string    `json:"node"`
	User int64     `json:"user"`
	Env  *Envelope `json:"env"`
}

// startFanout subscribes once and dispatches every message to the local hub.
// The subscription pattern is per-process; channels are created lazily by the
// first PUBLISH for a user, so the subscriber pattern is global.
func (b *Bus) startFanout() {
	b.sub = b.rdb.PSubscribe(b.ctx, "events:bus:*")
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		ch := b.sub.Channel(redis.WithChannelSize(256))
		for {
			select {
			case <-b.ctx.Done():
				return
			case msg, ok := <-ch:
				if !ok {
					return
				}
				var fm fanoutMsg
				if err := json.Unmarshal([]byte(msg.Payload), &fm); err != nil || fm.Env == nil {
					continue
				}
				if fm.Node == b.node {
					// This instance already delivered it locally.
					continue
				}
				b.local.publish(fm.User, fm.Env)
			}
		}
	}()
}

// Close stops the fan-out subscriber. Call it on process shutdown.
func (b *Bus) Close() error {
	b.cancel()
	if b.sub != nil {
		_ = b.sub.Close()
	}
	b.wg.Wait()
	return nil
}

// Publish assigns the next user-scoped event id, stores the envelope in the
// replay window, fans it out to every process (Pub/Sub), and delivers it to the
// local subscribers of this process.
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

	// Fan out to other processes. Failure here must not fail the publish: the
	// replay window still holds the event, and the client recovers on reconnect.
	if msg, err := json.Marshal(fanoutMsg{Node: b.node, User: userID, Env: env}); err == nil {
		if err := b.rdb.Publish(ctx, chanKey(userID), msg).Err(); err != nil && b.ctx.Err() == nil {
			slog.Debug("event fan-out publish failed", "user_id", userID, "event_id", id, "err", err)
		}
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
	for _, it := range items {
		var env Envelope
		if err := json.Unmarshal([]byte(it), &env); err != nil {
			continue
		}
		if env.EventID > since {
			events = append(events, &env)
		}
	}
	// If the client's cursor predates the oldest retained event, the gap is
	// unrecoverable.
	if len(items) == 0 {
		return nil, false
	}
	retainedCount := int64(len(items))
	if latest-since > retainedCount {
		return events, true
	}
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

var nodeCounter struct {
	sync.Mutex
	n int
}

// newNodeID returns a per-process identifier. Redis Pub/Sub echoes a message to
// the publisher, so the subscriber needs to tell "my own event" from "another
// process's event".
func newNodeID() string {
	nodeCounter.Lock()
	defer nodeCounter.Unlock()
	nodeCounter.n++
	return strconv.FormatInt(time.Now().UnixNano(), 36) + "-" + strconv.Itoa(nodeCounter.n)
}
