// Package repository 封装 PostgreSQL（pgvector）与 Redis 的全部数据读写。
// 规则见 docs/design/02 §4：不包含业务分支，向 service 暴露领域语义方法。
package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// Repository 持有数据库句柄与缓存客户端。
type Repository struct {
	DB    *gorm.DB
	Redis *redis.Client
	Clock func() time.Time
}

// Open 建立数据库与 Redis 连接并做可达性检查。
// Redis 是必需依赖：不可达时返回错误，由调用方 fail-fast（02 §4.4、D24）。
func Open(ctx context.Context, dsn, redisURL string) (*Repository, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger:                 gormlogger.Default.LogMode(gormlogger.Error),
		SkipDefaultTransaction: true,
	})
	if err != nil {
		return nil, fmt.Errorf("repository: 打开数据库失败: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("repository: 获取 sql.DB 失败: %w", err)
	}
	sqlDB.SetMaxOpenConns(40)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(time.Hour)
	if err := sqlDB.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("repository: 数据库不可达: %w", err)
	}

	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("repository: REDIS_URL 非法: %w", err)
	}
	rdb := redis.NewClient(opt)
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("repository: Redis 不可达: %w", err)
	}
	return &Repository{DB: db, Redis: rdb, Clock: func() time.Time { return time.Now().UTC() }}, nil
}

// Close 释放连接。
func (r *Repository) Close() error {
	if r.Redis != nil {
		_ = r.Redis.Close()
	}
	if r.DB != nil {
		if sqlDB, err := r.DB.DB(); err == nil {
			return sqlDB.Close()
		}
	}
	return nil
}

// Tx 是事务包装器，service 通过它显式控制事务边界（02 §3.1）。
type Tx struct {
	db *gorm.DB
}

// DB 返回事务内的 GORM 句柄。
func (t *Tx) DB() *gorm.DB { return t.db }

// Tx 在事务中执行 fn；fn 返回错误即回滚。
func (r *Repository) Tx(ctx context.Context, fn func(tx *Tx) error) error {
	return r.DB.WithContext(ctx).Transaction(func(db *gorm.DB) error {
		return fn(&Tx{db: db})
	})
}

// Ping 检查数据库与 Redis 健康状态（/healthz 用）。
func (r *Repository) Ping(ctx context.Context) (map[string]string, error) {
	out := map[string]string{"postgres": "ok", "redis": "ok"}
	sqlDB, err := r.DB.DB()
	if err != nil {
		return nil, err
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		out["postgres"] = "error"
		return out, err
	}
	if err := r.Redis.Ping(ctx).Err(); err != nil {
		out["redis"] = "error"
		return out, err
	}
	return out, nil
}
