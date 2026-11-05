// Package store — invite codes and registration risk events.
package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ConsumeInviteCode validates an invite code and reserves one use atomically.
// Validation and reservation share a transaction to prevent over-issuing (04 §2.3).
func (d *DB) ConsumeInviteCode(ctx context.Context, code string, now time.Time) (bool, int64, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return false, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var id int64
	var maxUses, used int
	var status string
	var expires sql.NullTime
	err = tx.QueryRowContext(ctx,
		`SELECT id, max_uses, used_count, status, expires_at FROM invite_codes WHERE code = ? FOR UPDATE`, code).
		Scan(&id, &maxUses, &used, &status, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, err
	}
	if status != "active" {
		return false, 0, nil
	}
	if expires.Valid && expires.Time.Before(now) {
		return false, 0, nil
	}
	if used >= maxUses {
		return false, 0, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE invite_codes SET used_count = used_count + 1 WHERE id = ?`, id); err != nil {
		return false, 0, err
	}
	return true, id, tx.Commit()
}

// RecordInviteUsage links a consumed code to the account that used it.
func (d *DB) RecordInviteUsage(ctx context.Context, codeID, userID int64) error {
	_, err := d.ExecContext(ctx,
		`INSERT INTO invite_code_usages (code_id, user_id, used_at) VALUES (?, ?, ?)`, codeID, userID, time.Now().UTC())
	return err
}

// CreateInviteCode inserts a code. Used by seeds and admin tooling.
func (d *DB) CreateInviteCode(ctx context.Context, code string, maxUses int, expiresAt *time.Time, note string) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	_, err := d.ExecContext(ctx,
		`INSERT INTO invite_codes (code, max_uses, used_count, expires_at, status, note) VALUES (?, ?, 0, ?, 'active', ?)`,
		code, maxUses, expiresAt, note)
	return err
}

// RecordRiskEvent appends a signup risk decision. Plain-text IPs are never stored.
func (d *DB) RecordRiskEvent(ctx context.Context, emailDomain, ipHash, result, reason string) error {
	_, err := d.ExecContext(ctx,
		`INSERT INTO signup_risk_events (email_domain, ip_hash, result, reason) VALUES (?, ?, ?, ?)`,
		emailDomain, ipHash, result, reason)
	return err
}

// CountRiskEventsByIP counts events for an IP hash since a point in time.
func (d *DB) CountRiskEventsByIP(ctx context.Context, ipHash string, since time.Time) (int, error) {
	var n int
	err := d.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM signup_risk_events WHERE ip_hash = ? AND created_at >= ?`, ipHash, since).Scan(&n)
	return n, err
}
