// Package ratelimit implements a per-principal token bucket on top of Redis.
//
// D11: the limit must be high enough that a normal user never notices it — the
// goal is to stop a leaked key from draining the model budget, not to shape
// ordinary traffic. Default 10 requests/second per user with a burst of 20.
package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Limiter is a Redis-backed token bucket.
type Limiter struct {
	rdb    *redis.Client
	rate   float64 // tokens per second
	burst  float64 // bucket capacity
	prefix string
}

// New builds a limiter. A non-positive rate disables limiting (returns a nil
// *Limiter, and Allow always succeeds).
func New(rdb *redis.Client, rate float64, burst int) *Limiter {
	if rdb == nil || rate <= 0 {
		return nil
	}
	if burst <= 0 {
		burst = int(rate * 2)
		if burst < 1 {
			burst = 1
		}
	}
	return &Limiter{rdb: rdb, rate: rate, burst: float64(burst), prefix: "ratelimit:"}
}

// tokenBucketScript refills and consumes atomically. KEYS[1] is the bucket key.
// ARGV: rate, burst, now_ms, cost. Returns {allowed, remaining}.
var tokenBucketScript = redis.NewScript(`
local key = KEYS[1]
local rate = tonumber(ARGV[1])
local burst = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local cost = tonumber(ARGV[4])

local data = redis.call('HMGET', key, 'tokens', 'ts')
local tokens = tonumber(data[1])
local ts = tonumber(data[2])
if tokens == nil then
  tokens = burst
  ts = now
end
-- Refill for the elapsed time, capped at the bucket size.
local elapsed = math.max(0, now - ts) / 1000.0
tokens = math.min(burst, tokens + elapsed * rate)

local allowed = 0
if tokens >= cost then
  tokens = tokens - cost
  allowed = 1
end

redis.call('HSET', key, 'tokens', tokens, 'ts', now)
-- Keep the key alive long enough for a full refill even when traffic stops.
redis.call('PEXPIRE', key, math.ceil(burst / rate * 1000) + 1000)
return {allowed, math.floor(tokens)}
`)

// Result reports the decision.
type Result struct {
	Allowed   bool
	Remaining int
	// RetryAfter is a hint for the client when Allowed is false.
	RetryAfter time.Duration
}

// Allow consumes one token for key. Fail-open: a Redis error lets the request
// through, because the rate limiter protects the model budget, not availability.
func (l *Limiter) Allow(ctx context.Context, key string) Result {
	if l == nil {
		return Result{Allowed: true}
	}
	now := time.Now().UnixMilli()
	res, err := tokenBucketScript.Run(ctx, l.rdb,
		[]string{l.prefix + key},
		l.rate, l.burst, now, 1,
	).Slice()
	if err != nil || len(res) < 2 {
		return Result{Allowed: true}
	}
	allowed, _ := res[0].(int64)
	remaining, _ := res[1].(int64)
	if allowed == 1 {
		return Result{Allowed: true, Remaining: int(remaining)}
	}
	// One token refills in 1/rate seconds.
	wait := time.Duration(float64(time.Second) / l.rate)
	if wait < time.Millisecond {
		wait = time.Millisecond
	}
	return Result{Allowed: false, Remaining: int(remaining), RetryAfter: wait}
}

// KeyFor builds the bucket key for an authenticated principal.
func KeyFor(userID int64) string { return fmt.Sprintf("user:%d", userID) }
