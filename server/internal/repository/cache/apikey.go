// Package cache 是 repository 层的 Redis 缓存与轻量队列实现（02 §4.4）。
package cache

import (
	"context"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// APIKeyEntry 是 Key 校验缓存条目。
type APIKeyEntry struct {
	UserID    int64
	PublicID  string
	Role      string
	Authority string
	KeyID     int64
}

// APIKeyCache 封装 apikey:{hash} 的读写（TTL 5 分钟）。
type APIKeyCache struct {
	rdb *redis.Client
}

// NewAPIKeyCache 构造缓存。
func NewAPIKeyCache(rdb *redis.Client) *APIKeyCache { return &APIKeyCache{rdb: rdb} }

func apiKeyKey(hash string) string { return "apikey:" + hash }

// Get 读取缓存；未命中返回 ok=false。
func (c *APIKeyCache) Get(ctx context.Context, hash string) (APIKeyEntry, bool) {
	if c == nil || c.rdb == nil {
		return APIKeyEntry{}, false
	}
	m, err := c.rdb.HGetAll(ctx, apiKeyKey(hash)).Result()
	if err != nil || len(m) == 0 {
		return APIKeyEntry{}, false
	}
	uid, _ := strconv.ParseInt(m["uid"], 10, 64)
	kid, _ := strconv.ParseInt(m["key_id"], 10, 64)
	return APIKeyEntry{UserID: uid, PublicID: m["public_id"], Role: m["role"], Authority: m["authority"], KeyID: kid}, true
}

// Set 写入缓存。
func (c *APIKeyCache) Set(ctx context.Context, hash string, e APIKeyEntry, ttl time.Duration) {
	if c == nil || c.rdb == nil {
		return
	}
	_ = c.rdb.HSet(ctx, apiKeyKey(hash), map[string]any{
		"uid": e.UserID, "public_id": e.PublicID, "role": e.Role,
		"authority": e.Authority, "key_id": e.KeyID,
	}).Err()
	_ = c.rdb.Expire(ctx, apiKeyKey(hash), ttl).Err()
}

// Delete 删除缓存（禁用 / 删除 Key 后失效）。
func (c *APIKeyCache) Delete(ctx context.Context, hash string) {
	if c == nil || c.rdb == nil {
		return
	}
	_ = c.rdb.Del(ctx, apiKeyKey(hash)).Err()
}
