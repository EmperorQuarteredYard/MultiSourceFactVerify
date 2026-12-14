package cache

import (
	"context"
	"fmt"
	"math/rand"
	"time"

	"github.com/redis/go-redis/v9"
)

// RateLimiter 是 Redis 滑动窗口限流器（D30）。
type RateLimiter struct {
	RDB *redis.Client
	Now func() time.Time
}

// NewRateLimiter 构造限流器。
func NewRateLimiter(rdb *redis.Client) *RateLimiter {
	return &RateLimiter{RDB: rdb, Now: func() time.Time { return time.Now().UTC() }}
}

var allowScript = redis.NewScript(`
local key = KEYS[1]
local now = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local limit = tonumber(ARGV[3])
local member = ARGV[4]
redis.call('ZREMRANGEBYSCORE', key, '-inf', now - window)
redis.call('ZADD', key, now, member)
redis.call('PEXPIRE', key, window)
local n = redis.call('ZCARD', key)
if n > limit then
  local oldest = redis.call('ZRANGE', key, 0, 0, 'WITHSCORES')
  local retry = window
  if oldest[2] then retry = tonumber(oldest[2]) + window - now end
  if retry < 1 then retry = 1 end
  return {0, retry}
end
return {1, 0}
`)

// Allow 在 window 内最多放行 limit 次；返回是否放行与建议的重试等待。
func (l *RateLimiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error) {
	if limit <= 0 || window <= 0 {
		return true, 0, nil
	}
	now := l.Now()
	member := fmt.Sprintf("%d:%d", now.UnixNano(), rand.Int63())
	res, err := allowScript.Run(ctx, l.RDB, []string{key}, now.UnixMilli(), window.Milliseconds(), limit, member).Slice()
	if err != nil {
		return false, 0, err
	}
	if len(res) != 2 {
		return false, 0, fmt.Errorf("ratelimit: 脚本返回格式异常")
	}
	allowed, _ := res[0].(int64)
	retryMs, _ := res[1].(int64)
	return allowed == 1, time.Duration(retryMs) * time.Millisecond, nil
}
