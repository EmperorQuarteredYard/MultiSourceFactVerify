// Package store — user and key persistence.
package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ErrNotFound is returned when a lookup by natural key yields no row.
var ErrNotFound = errors.New("store: not found")

// User mirrors the users table (02 §4).
type User struct {
	ID            int64
	PublicID      string
	Email         string
	PasswordHash  string
	Authority     string
	Status        string
	Role          string
	CreditBalance int
	RegisteredVia string
	UpgradedAt    *time.Time
	CreatedAt     time.Time
}

// CreateUser inserts a user and returns it with its generated ids.
func (d *DB) CreateUser(ctx context.Context, u *User) error {
	if u.Role == "" {
		u.Role = "user"
	}
	return d.QueryRowContext(ctx,
		`INSERT INTO users (public_id, email, password_hash, authority, status, role, credit_balance, registered_via)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		u.PublicID, u.Email, u.PasswordHash, u.Authority, u.Status, u.Role, u.CreditBalance, u.RegisteredVia).Scan(&u.ID)
}

// SetUserRole changes a user's role. Used by the admin bootstrap command.
func (d *DB) SetUserRole(ctx context.Context, email, role string) (bool, error) {
	res, err := d.ExecContext(ctx, `UPDATE users SET role = ? WHERE email = ?`, role, strings.ToLower(email))
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// UserByEmail performs a case-insensitive lookup (emails are stored lowercased).
func (d *DB) UserByEmail(ctx context.Context, email string) (*User, error) {
	return d.scanUser(d.QueryRowContext(ctx, userCols+` FROM users WHERE email = ?`, email))
}

// UserByID loads a user by primary key.
func (d *DB) UserByID(ctx context.Context, id int64) (*User, error) {
	return d.scanUser(d.QueryRowContext(ctx, userCols+` FROM users WHERE id = ?`, id))
}

// UserByPublicID loads a user by its external id.
func (d *DB) UserByPublicID(ctx context.Context, publicID string) (*User, error) {
	return d.scanUser(d.QueryRowContext(ctx, userCols+` FROM users WHERE public_id = ?`, publicID))
}

const userCols = `SELECT id, public_id, email, password_hash, authority, status, role, credit_balance, registered_via, upgraded_at, created_at`

func (d *DB) scanUser(row *sql.Row) (*User, error) {
	var u User
	var upgraded sql.NullTime
	err := row.Scan(&u.ID, &u.PublicID, &u.Email, &u.PasswordHash, &u.Authority, &u.Status, &u.Role,
		&u.CreditBalance, &u.RegisteredVia, &upgraded, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if upgraded.Valid {
		t := upgraded.Time
		u.UpgradedAt = &t
	}
	return &u, nil
}

// UpgradeAuthority promotes a basic user to cobuilder.
func (d *DB) UpgradeAuthority(ctx context.Context, userID int64, authority string, now time.Time) error {
	_, err := d.ExecContext(ctx,
		`UPDATE users SET authority = ?, upgraded_at = ? WHERE id = ?`, authority, now, userID)
	return err
}

// APIKey mirrors the api_keys table. Only the hash is stored.
type APIKey struct {
	ID         int64
	UserID     int64
	PublicID   string
	KeyPrefix  string
	KeyHash    string
	Note       string
	Status     string
	LastUsedAt *time.Time
	CreatedAt  time.Time
}

func (d *DB) CreateAPIKey(ctx context.Context, k *APIKey) error {
	return d.QueryRowContext(ctx,
		`INSERT INTO api_keys (user_id, public_id, key_prefix, key_hash, note, status)
		 VALUES (?, ?, ?, ?, ?, ?) RETURNING id`,
		k.UserID, k.PublicID, k.KeyPrefix, k.KeyHash, k.Note, k.Status).Scan(&k.ID)
}

// APIKeyByHash resolves an active key by its SHA-256 hash.
func (d *DB) APIKeyByHash(ctx context.Context, hash string) (*APIKey, error) {
	var k APIKey
	var last sql.NullTime
	err := d.QueryRowContext(ctx,
		`SELECT id, user_id, public_id, key_prefix, key_hash, note, status, last_used_at, created_at
		 FROM api_keys WHERE key_hash = ?`, hash).
		Scan(&k.ID, &k.UserID, &k.PublicID, &k.KeyPrefix, &k.KeyHash, &k.Note, &k.Status, &last, &k.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if last.Valid {
		t := last.Time
		k.LastUsedAt = &t
	}
	if k.Status != "active" {
		return nil, ErrNotFound
	}
	return &k, nil
}

// ListAPIKeys returns a user's keys, newest first.
func (d *DB) ListAPIKeys(ctx context.Context, userID int64) ([]APIKey, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT id, user_id, public_id, key_prefix, key_hash, note, status, last_used_at, created_at
		 FROM api_keys WHERE user_id = ? ORDER BY id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIKey
	for rows.Next() {
		var k APIKey
		var last sql.NullTime
		if err := rows.Scan(&k.ID, &k.UserID, &k.PublicID, &k.KeyPrefix, &k.KeyHash, &k.Note, &k.Status, &last, &k.CreatedAt); err != nil {
			return nil, err
		}
		if last.Valid {
			t := last.Time
			k.LastUsedAt = &t
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// DisableAPIKey disables a key owned by the user. Returns ErrNotFound otherwise.
func (d *DB) DisableAPIKey(ctx context.Context, userID int64, publicID string) error {
	res, err := d.ExecContext(ctx,
		`UPDATE api_keys SET status = 'disabled' WHERE user_id = ? AND public_id = ?`, userID, publicID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteAPIKey removes a key row for good (Q12). Disabling is a status change;
// deleting is this.
func (d *DB) DeleteAPIKey(ctx context.Context, userID int64, publicID string) error {
	res, err := d.ExecContext(ctx,
		`DELETE FROM api_keys WHERE user_id = ? AND public_id = ?`, userID, publicID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// APIKeyByUserAndPublicID resolves one of a user's keys by its public id, for
// the ownership check before a disable or delete.
func (d *DB) APIKeyByUserAndPublicID(ctx context.Context, userID int64, publicID string) (*APIKey, error) {
	var k APIKey
	var last sql.NullTime
	err := d.QueryRowContext(ctx,
		`SELECT id, user_id, public_id, key_prefix, key_hash, note, status, last_used_at, created_at
		 FROM api_keys WHERE user_id = ? AND public_id = ?`, userID, publicID).
		Scan(&k.ID, &k.UserID, &k.PublicID, &k.KeyPrefix, &k.KeyHash, &k.Note, &k.Status, &last, &k.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if last.Valid {
		t := last.Time
		k.LastUsedAt = &t
	}
	return &k, nil
}

// TouchAPIKey records last use.
func (d *DB) TouchAPIKey(ctx context.Context, id int64, now time.Time) {
	_, _ = d.ExecContext(ctx, `UPDATE api_keys SET last_used_at = ? WHERE id = ?`, now, id)
}
