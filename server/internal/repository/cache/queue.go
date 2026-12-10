package cache

import (
	"context"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// VerifyQueue 是待核验标注任务队列（verify:queue）。
type VerifyQueue struct{ rdb *redis.Client }

// NewVerifyQueue 构造队列。
func NewVerifyQueue(rdb *redis.Client) *VerifyQueue { return &VerifyQueue{rdb: rdb} }

const verifyQueueKey = "verify:queue"

// Enqueue 入队（LPUSH）。
func (q *VerifyQueue) Enqueue(ctx context.Context, taskID int64) error {
	if q == nil || q.rdb == nil {
		return nil
	}
	return q.rdb.LPush(ctx, verifyQueueKey, strconv.FormatInt(taskID, 10)).Err()
}

// Dequeue 阻塞取任务（BRPOP），超时返回 ok=false。
func (q *VerifyQueue) Dequeue(ctx context.Context, timeout time.Duration) (int64, bool) {
	if q == nil || q.rdb == nil {
		return 0, false
	}
	res, err := q.rdb.BRPop(ctx, timeout, verifyQueueKey).Result()
	if err != nil || len(res) != 2 {
		return 0, false
	}
	id, err := strconv.ParseInt(res[1], 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}

// Depth 返回队列长度（管理端指标用）。
func (q *VerifyQueue) Depth(ctx context.Context) int64 {
	if q == nil || q.rdb == nil {
		return 0
	}
	return q.rdb.LLen(ctx, verifyQueueKey).Val()
}
