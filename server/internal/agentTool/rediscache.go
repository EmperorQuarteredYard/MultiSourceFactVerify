package agentTool

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisCache 是 L1 缓存实现（fetch / search）。
type RedisCache struct{ RDB *redis.Client }

// NewRedisCache 构造缓存。
func NewRedisCache(rdb *redis.Client) *RedisCache { return &RedisCache{RDB: rdb} }

// Get 读取字符串。
func (c *RedisCache) Get(ctx context.Context, key string) (string, bool) {
	if c == nil || c.RDB == nil {
		return "", false
	}
	v, err := c.RDB.Get(ctx, key).Result()
	if err != nil {
		return "", false
	}
	return v, true
}

// Set 写入并设置 TTL。
func (c *RedisCache) Set(ctx context.Context, key, value string, ttl time.Duration) {
	if c == nil || c.RDB == nil {
		return
	}
	_ = c.RDB.Set(ctx, key, value, ttl).Err()
}
