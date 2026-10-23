// Package quota — persistence for provider usage snapshots and the poller.
package quota

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
	"github.com/redis/go-redis/v9"
)

// RedisKeyFor is the cache key holding the latest ratio per provider.
func RedisKeyFor(provider string) string { return "provider:quota:" + provider }

// CachedRatio is the value written to Redis and read by the scheduler.
type CachedRatio struct {
	Percent   int    `json:"percent"`
	Level     Level  `json:"level"`
	Window    string `json:"window"`
	Status    string `json:"status"`
	ResetsAt  string `json:"resets_at,omitempty"`
	Source    string `json:"source"`
	Stale     bool   `json:"stale"`
	CheckedAt string `json:"checked_at"`
}

// Monitor polls the provider and persists results.
type Monitor struct {
	Client        *Client
	DB            *store.DB
	Redis         *redis.Client
	Provider      string
	Model         string
	Interval      time.Duration
	TTL           time.Duration
	WarnRatio     float64
	CriticalRatio float64
	Logger        *slog.Logger
	Now           func() time.Time
}

// Run polls until ctx is cancelled. The first poll happens immediately so a
// restart does not leave a window without data.
func (m *Monitor) Run(ctx context.Context) {
	if m.Interval <= 0 {
		m.Interval = 10 * time.Minute
	}
	if m.Now == nil {
		m.Now = func() time.Time { return time.Now().UTC() }
	}
	if m.Logger == nil {
		m.Logger = slog.Default()
	}
	if m.TTL <= 0 {
		m.TTL = 10 * time.Minute
	}

	m.pollOnce(ctx)
	t := time.NewTicker(m.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.pollOnce(ctx)
		}
	}
}

// pollOnce performs a single poll. Any failure keeps the last good value and
// marks it stale; verification is never blocked (04 §9.2).
func (m *Monitor) pollOnce(ctx context.Context) {
	callCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	usage, err := m.Client.Fetch(callCtx)
	now := m.Now()
	if err != nil {
		m.Logger.Warn("usage poll failed; keeping last snapshot", "provider", m.Provider, "err", err)
		m.markStale(ctx, now)
		return
	}

	raw, _ := json.Marshal(usage)
	snap := BuildSnapshot(m.Provider, m.Model, usage, raw, now)
	if err := m.DB.InsertQuotaSnapshot(ctx, &store.QuotaSnapshot{
		Provider: snap.Provider, Model: snap.Model, WindowKind: snap.WindowKind,
		Percent: snap.Percent, Status: snap.Status, ResetsAt: snap.ResetsAt,
		Source: snap.Source, RawJSON: snap.RawJSON, CheckedAt: snap.CheckedAt,
	}); err != nil {
		m.Logger.Error("persist quota snapshot failed", "err", err)
	}

	cached := CachedRatio{
		Percent:   snap.Percent,
		Level:     Classify(snap.Percent, m.WarnRatio, m.CriticalRatio),
		Window:    snap.WindowKind,
		Status:    snap.Status,
		Source:    snap.Source,
		Stale:     false,
		CheckedAt: now.Format(time.RFC3339),
	}
	if snap.ResetsAt != nil {
		cached.ResetsAt = snap.ResetsAt.Format(time.RFC3339)
	}
	buf, _ := json.Marshal(cached)
	if err := m.Redis.Set(ctx, RedisKeyFor(m.Provider), buf, m.TTL).Err(); err != nil {
		m.Logger.Error("cache quota ratio failed", "err", err)
	}
	if cached.Level != LevelOK {
		m.Logger.Warn("model quota pressure", "provider", m.Provider, "percent", cached.Percent,
			"level", cached.Level, "window", cached.Window)
	}
}

func (m *Monitor) markStale(ctx context.Context, now time.Time) {
	key := RedisKeyFor(m.Provider)
	raw, err := m.Redis.Get(ctx, key).Bytes()
	if err != nil {
		return
	}
	var cached CachedRatio
	if json.Unmarshal(raw, &cached) != nil {
		return
	}
	cached.Stale = true
	cached.CheckedAt = now.Format(time.RFC3339)
	buf, _ := json.Marshal(cached)
	// Keep the stale marker alive for an hour so alerting can see it.
	_ = m.Redis.Set(ctx, key, buf, time.Hour).Err()
}
