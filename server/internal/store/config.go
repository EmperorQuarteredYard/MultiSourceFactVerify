// Package store — system_config read/write (D-1 runtime switches and per-user
// preferences).
package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// GetConfig returns the JSON document stored under key, or "" when absent.
func (d *DB) GetConfig(ctx context.Context, key string) (string, error) {
	var v string
	err := d.QueryRowContext(ctx, `SELECT value_json FROM system_config WHERE cfg_key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return v, nil
}

// SetConfig upserts a JSON document. usedBy / committedFrom are operator-facing
// breadcrumbs (`updated_by`); pass the actor's public id.
func (d *DB) SetConfig(ctx context.Context, key, value string) error {
	return d.SetConfigBy(ctx, key, value, "")
}

// SetConfigBy is SetConfig with an explicit actor for `updated_by`.
func (d *DB) SetConfigBy(ctx context.Context, key, value, actor string) error {
	_, err := d.ExecContext(ctx,
		`INSERT INTO system_config (cfg_key, value_json, updated_by, updated_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT (cfg_key) DO UPDATE SET value_json = EXCLUDED.value_json,
		   updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at`,
		key, value, actor, time.Now().UTC())
	return err
}
