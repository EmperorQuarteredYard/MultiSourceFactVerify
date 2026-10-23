// Package queue is the Redis-backed item work queue with a delayed-retry set
// and a requeue sweeper for crashed workers (04 §3.2–3.3).
package queue

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	keyPending    = "task:queue"
	keyProcessing = "task:queue:processing"
	keyDelayed    = "task:queue:delayed"
)

// Queue enqueues item ids for the worker.
type Queue struct{ rdb *redis.Client }

func New(rdb *redis.Client) *Queue { return &Queue{rdb: rdb} }

// Push adds an item id to the tail of the pending queue.
func (q *Queue) Push(ctx context.Context, itemID int64) error {
	return q.rdb.LPush(ctx, keyPending, itemID).Err()
}

// PushDelayed schedules an item for the pending queue after delay. Used for the
// retry backoff; the schedule survives API and worker restarts because it lives
// in Redis, not in a process timer (04 §3.3).
func (q *Queue) PushDelayed(ctx context.Context, itemID int64, delay time.Duration) error {
	if delay < 0 {
		delay = 0
	}
	due := time.Now().Add(delay).UnixMilli()
	return q.rdb.ZAdd(ctx, keyDelayed, redis.Z{Score: float64(due), Member: itemID}).Err()
}

// promoteDueScript moves up to ARGV[2] due members from the delayed set to the
// pending list atomically, so a crash cannot lose or duplicate a retry.
var promoteDueScript = redis.NewScript(`
local due = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', ARGV[1], 'LIMIT', 0, ARGV[2])
for _, v in ipairs(due) do
	if redis.call('ZREM', KEYS[1], v) == 1 then
		redis.call('LPUSH', KEYS[2], v)
	end
end
return #due`)

// PromoteDue moves every item whose delay has elapsed into the pending queue.
// The caller must treat the item as "ready to resume" (status retry_wait).
func (q *Queue) PromoteDue(ctx context.Context, now time.Time, limit int) (int, error) {
	if limit <= 0 {
		limit = 100
	}
	n, err := promoteDueScript.Run(ctx, q.rdb, []string{keyDelayed, keyPending},
		now.UnixMilli(), limit).Int()
	return n, err
}

// Pop blocks up to timeout for the next item id, moving it into the processing
// list so a crash leaves a recoverable trace. Returns (0, nil) on timeout.
func (q *Queue) Pop(ctx context.Context, timeout time.Duration) (int64, error) {
	res, err := q.rdb.BRPopLPush(ctx, keyPending, keyProcessing, timeout).Int64()
	if err == redis.Nil {
		return 0, nil
	}
	return res, err
}

// Ack removes a completed item from the processing list.
func (q *Queue) Ack(ctx context.Context, itemID int64) error {
	return q.rdb.LRem(ctx, keyProcessing, 1, itemID).Err()
}

// RequeueProcessing moves every in-flight item back to pending. Called on worker
// startup; per-item status guards prevent double processing.
func (q *Queue) RequeueProcessing(ctx context.Context) (int, error) {
	moved := 0
	for {
		v, err := q.rdb.RPopLPush(ctx, keyProcessing, keyPending).Int64()
		if err == redis.Nil {
			return moved, nil
		}
		if err != nil {
			return moved, err
		}
		_ = v
		moved++
	}
}

// Depth reports pending, in-flight, and scheduled counts.
func (q *Queue) Depth(ctx context.Context) (pending, processing int64, err error) {
	pipe := q.rdb.Pipeline()
	p := pipe.LLen(ctx, keyPending)
	pr := pipe.LLen(ctx, keyProcessing)
	_, err = pipe.Exec(ctx)
	return p.Val(), pr.Val(), err
}

// DelayedDepth reports how many retries are waiting for their backoff to elapse.
func (q *Queue) DelayedDepth(ctx context.Context) (int64, error) {
	return q.rdb.ZCard(ctx, keyDelayed).Result()
}
