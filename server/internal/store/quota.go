// Package store — provider quota snapshots (B9).
package store

import (
	"context"
	"time"
)

// QuotaSnapshot mirrors provider_quota_snapshots.
type QuotaSnapshot struct {
	ID         int64
	Provider   string
	Model      string
	WindowKind string
	Percent    int
	Status     string
	ResetsAt   *time.Time
	Source     string
	RawJSON    string
	CheckedAt  time.Time
}

// InsertQuotaSnapshot appends one usage reading.
func (d *DB) InsertQuotaSnapshot(ctx context.Context, s *QuotaSnapshot) error {
	_, err := d.ExecContext(ctx,
		`INSERT INTO provider_quota_snapshots (provider, model, window_kind, percent, status, resets_at, source, raw_json, checked_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.Provider, s.Model, s.WindowKind, s.Percent, s.Status, s.ResetsAt, s.Source, s.RawJSON, s.CheckedAt)
	return err
}

// LatestQuotaSnapshot returns the most recent reading for a provider/model pair.
func (d *DB) LatestQuotaSnapshot(ctx context.Context, provider, model string) (*QuotaSnapshot, error) {
	var s QuotaSnapshot
	var resets *time.Time
	err := d.QueryRowContext(ctx,
		`SELECT id, provider, model, window_kind, percent, status, resets_at, source, raw_json, checked_at
		 FROM provider_quota_snapshots WHERE provider = ? AND model = ?
		 ORDER BY checked_at DESC, id DESC LIMIT 1`, provider, model).
		Scan(&s.ID, &s.Provider, &s.Model, &s.WindowKind, &s.Percent, &s.Status, &resets, &s.Source, &s.RawJSON, &s.CheckedAt)
	if err != nil {
		return nil, err
	}
	s.ResetsAt = resets
	return &s, nil
}
