package repository

import "msfv/internal/repository/cache"

// Cache 聚合全部缓存能力（Redis 必需，02 §4.4）。
type Cache struct {
	APIKeys *cache.APIKeyCache
}

// Cache 返回缓存集合。
func (r *Repository) Cache() *Cache {
	return &Cache{APIKeys: cache.NewAPIKeyCache(r.Redis)}
}

// VerifyQueue 返回核验队列。
func (r *Repository) VerifyQueue() *cache.VerifyQueue {
	return cache.NewVerifyQueue(r.Redis)
}
