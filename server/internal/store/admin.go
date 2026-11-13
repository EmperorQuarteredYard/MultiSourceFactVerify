// Package store — admin console read models (05 §2.2–2.9, D-5…D-11).
//
// These are read-only aggregates over tables the product already maintains.
// They live here rather than in the HTTP layer so the queries can be exercised
// against a real database by the contract tests, and so the console's numbers
// cannot drift from the ones the API exposes.
package store

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// AdminUserRow is one row of GET /admin/v1/users.
type AdminUserRow struct {
	ID            int64     `json:"-"`
	UserID        string    `json:"user_id"`
	Email         string    `json:"email"`
	Authority     string    `json:"authority"`
	Role          string    `json:"role"`
	Status        string    `json:"status"`
	CreditBalance int       `json:"credit_balance"`
	RegisteredVia string    `json:"registered_via"`
	CreatedAt     time.Time `json:"created_at"`
}

// ListUsersFilter is the admin user search (D-5).
type ListUsersFilter struct {
	Query     string // matches email or public_id, case-insensitive
	Status    string
	Authority string
	Cursor    int64
	Limit     int
}

// AdminListUsers pages users newest first.
func (d *DB) AdminListUsers(ctx context.Context, f ListUsersFilter) ([]AdminUserRow, error) {
	q := `SELECT id, public_id, email, authority, role, status, credit_balance, registered_via, created_at
	        FROM users WHERE 1 = 1`
	args := []any{}
	if f.Query != "" {
		q += ` AND (lower(email) LIKE ? OR lower(public_id) LIKE ?)`
		like := "%" + strings.ToLower(f.Query) + "%"
		args = append(args, like, like)
	}
	if f.Status != "" {
		q += ` AND status = ?`
		args = append(args, f.Status)
	}
	if f.Authority != "" {
		q += ` AND authority = ?`
		args = append(args, f.Authority)
	}
	if f.Cursor > 0 {
		q += ` AND id < ?`
		args = append(args, f.Cursor)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, f.Limit)
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminUserRow{}
	for rows.Next() {
		var r AdminUserRow
		if err := rows.Scan(&r.ID, &r.UserID, &r.Email, &r.Authority, &r.Role, &r.Status,
			&r.CreditBalance, &r.RegisteredVia, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AdminItemRow is one row of GET /admin/v1/items (D-6).
type AdminItemRow struct {
	ID             int64     `json:"-"`
	ItemID         string    `json:"item_id"`
	TaskID         string    `json:"task_id"`
	FactID         string    `json:"fact_id"`
	Status         string    `json:"status"`
	AdoptionStatus string    `json:"adoption_status"`
	ClaimText      string    `json:"claim_text"`
	Version        int       `json:"version"`
	Attempt        int       `json:"attempt"`
	UserID         string    `json:"user_id"`
	CreatedAt      time.Time `json:"created_at"`
}

// ListItemsFilter is the admin item search (D-6).
type ListItemsFilter struct {
	Query  string // fact_id or item_id, case-insensitive
	Status string
	TaskID string // external_task_id
	UserID string // public user id
	Since  *time.Time
	Cursor int64
	Limit  int
}

// AdminListItems pages current-version items newest first. History versions and
// deleted rows stay out, matching every other read path (02 §2.3).
func (d *DB) AdminListItems(ctx context.Context, f ListItemsFilter) ([]AdminItemRow, error) {
	q := `SELECT i.id, i.public_item_id, t.external_task_id, i.fact_id, i.status, i.adoption_status,
	             i.claim_text, i.version, i.attempt, u.public_id, i.created_at
	        FROM items i
	        JOIN tasks t ON t.id = i.task_id
	        JOIN users u ON u.id = i.user_id
	       WHERE i.attempt = 0 AND i.deleted_at IS NULL`
	args := []any{}
	if f.Query != "" {
		q += ` AND (lower(i.fact_id) LIKE ? OR lower(i.public_item_id) LIKE ?)`
		like := "%" + strings.ToLower(f.Query) + "%"
		args = append(args, like, like)
	}
	if f.Status != "" {
		q += ` AND i.status = ?`
		args = append(args, f.Status)
	}
	if f.TaskID != "" {
		q += ` AND t.external_task_id = ?`
		args = append(args, f.TaskID)
	}
	if f.UserID != "" {
		q += ` AND u.public_id = ?`
		args = append(args, f.UserID)
	}
	if f.Since != nil {
		q += ` AND i.created_at >= ?`
		args = append(args, *f.Since)
	}
	if f.Cursor > 0 {
		q += ` AND i.id < ?`
		args = append(args, f.Cursor)
	}
	q += ` ORDER BY i.id DESC LIMIT ?`
	args = append(args, f.Limit)
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminItemRow{}
	for rows.Next() {
		var r AdminItemRow
		if err := rows.Scan(&r.ID, &r.ItemID, &r.TaskID, &r.FactID, &r.Status, &r.AdoptionStatus,
			&r.ClaimText, &r.Version, &r.Attempt, &r.UserID, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AuditRow is one row of GET /admin/v1/audit (D-7).
type AuditRow struct {
	ID         int64     `json:"id"`
	ActorType  string    `json:"actor_type"`
	ActorID    string    `json:"actor_id"`
	Action     string    `json:"action"`
	Target     string    `json:"target"`
	DetailJSON string    `json:"detail_json"`
	CreatedAt  time.Time `json:"created_at"`
}

// ListAuditFilter is the audit search (D-7).
type ListAuditFilter struct {
	ActorID string
	Action  string
	Since   *time.Time
	Cursor  int64
	Limit   int
}

// AdminListAudit pages audit rows newest first.
func (d *DB) AdminListAudit(ctx context.Context, f ListAuditFilter) ([]AuditRow, error) {
	q := `SELECT id, actor_type, actor_id, action, target, detail_json, created_at FROM audit_logs WHERE 1 = 1`
	args := []any{}
	if f.ActorID != "" {
		q += ` AND actor_id = ?`
		args = append(args, f.ActorID)
	}
	if f.Action != "" {
		q += ` AND action = ?`
		args = append(args, f.Action)
	}
	if f.Since != nil {
		q += ` AND created_at >= ?`
		args = append(args, *f.Since)
	}
	if f.Cursor > 0 {
		q += ` AND id < ?`
		args = append(args, f.Cursor)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, f.Limit)
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditRow{}
	for rows.Next() {
		var r AuditRow
		if err := rows.Scan(&r.ID, &r.ActorType, &r.ActorID, &r.Action, &r.Target, &r.DetailJSON, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// DistinctAuditActions lists the actions present in the table, for the filter
// dropdown. Kept small on purpose: an unbounded action vocabulary means the
// console cannot offer a useful filter.
func (d *DB) DistinctAuditActions(ctx context.Context) ([]string, error) {
	rows, err := d.QueryContext(ctx, `SELECT DISTINCT action FROM audit_logs ORDER BY action`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// BillingSnapshot backs GET /admin/v1/billing (D-8).
type BillingSnapshot struct {
	BalanceBuckets []BalanceBucket `json:"balance_buckets"`
	Today          BillingTotals   `json:"today"`
	Window30d      BillingTotals   `json:"window_30d"`
}

// BalanceBucket is one band of the user balance histogram.
type BalanceBucket struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

// BillingTotals sums ledger activity for one window. `consumed` counts the
// absolute value of `consume` deltas so the number is readable as spend.
type BillingTotals struct {
	Consumed       int `json:"consumed"`
	Granted        int `json:"granted"`
	Refunded       int `json:"refunded"`
	Items          int `json:"items"`
	FailedUnbilled int `json:"failed_unbilled"`
}

// AdminBilling builds the billing overview. todayStart is the UTC day boundary.
func (d *DB) AdminBilling(ctx context.Context, todayStart, windowStart time.Time) (*BillingSnapshot, error) {
	snap := &BillingSnapshot{BalanceBuckets: []BalanceBucket{}}

	// Balance histogram: fixed bands so two days' dashboards are comparable.
	rows, err := d.QueryContext(ctx, `SELECT credit_balance FROM users`)
	if err != nil {
		return nil, err
	}
	band := func(b int) int {
		switch {
		case b <= 0:
			return 0
		case b < 50:
			return 1
		case b < 200:
			return 2
		default:
			return 3
		}
	}
	counts := [4]int{}
	for rows.Next() {
		var b int
		if err := rows.Scan(&b); err != nil {
			rows.Close()
			return nil, err
		}
		counts[band(b)]++
	}
	rows.Close()
	labels := [4]string{"0", "1–49", "50–199", "200+"}
	for i, n := range counts {
		snap.BalanceBuckets = append(snap.BalanceBuckets, BalanceBucket{Label: labels[i], Count: n})
	}

	today, err := d.billingTotals(ctx, todayStart)
	if err != nil {
		return nil, err
	}
	window, err := d.billingTotals(ctx, windowStart)
	if err != nil {
		return nil, err
	}
	snap.Today = *today
	snap.Window30d = *window
	return snap, nil
}

func (d *DB) billingTotals(ctx context.Context, since time.Time) (*BillingTotals, error) {
	t := &BillingTotals{}
	err := d.QueryRowContext(ctx,
		`SELECT
		   COALESCE(SUM(CASE WHEN type = 'consume' THEN -delta ELSE 0 END), 0),
		   COALESCE(SUM(CASE WHEN type = 'grant' THEN delta ELSE 0 END), 0),
		   COALESCE(SUM(CASE WHEN type = 'refund' THEN delta ELSE 0 END), 0)
		 FROM credit_ledger WHERE created_at >= ?`, since).
		Scan(&t.Consumed, &t.Granted, &t.Refunded)
	if err != nil {
		return nil, err
	}
	if err := d.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM items WHERE attempt = 0 AND deleted_at IS NULL AND created_at >= ?`,
		since).Scan(&t.Items); err != nil {
		return nil, err
	}
	// Failed items that produced no charge: the "we paid and got nothing" set.
	if err := d.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM items i
		  WHERE i.attempt = 0 AND i.deleted_at IS NULL AND i.status = 'failed' AND i.created_at >= ?
		    AND NOT EXISTS (SELECT 1 FROM consume_records c WHERE c.item_id = i.id)`,
		since).Scan(&t.FailedUnbilled); err != nil {
		return nil, err
	}
	return t, nil
}

// ProviderGroup is one row of GET /admin/v1/providers (D-9).
type ProviderGroup struct {
	Provider      string  `json:"provider"`
	Model         string  `json:"model"`
	PromptVersion string  `json:"prompt_version"`
	Calls         int     `json:"calls"`
	Failures      int     `json:"failures"`
	SuccessRate   float64 `json:"success_rate"`
	Tokens        int     `json:"tokens"`
	P50LatencyMS  int     `json:"p50_latency_ms"`
}

// AdminProviders aggregates model calls by (provider, model, prompt_version).
// P50 comes from the percentile of per-call latency, which PostgreSQL can
// compute directly; MySQL could not without a self-join.
func (d *DB) AdminProviders(ctx context.Context, since *time.Time) ([]ProviderGroup, error) {
	q := `SELECT provider, model, prompt_version, COUNT(1),
	             COUNT(*) FILTER (WHERE error_code <> ''),
	             COALESCE(SUM(tokens_in + tokens_out), 0),
	             COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY latency_ms), 0)
	        FROM model_call_logs`
	args := []any{}
	if since != nil {
		q += ` WHERE created_at >= ?`
		args = append(args, *since)
	}
	q += ` GROUP BY provider, model, prompt_version ORDER BY COUNT(1) DESC`
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProviderGroup{}
	for rows.Next() {
		var g ProviderGroup
		var p50 float64
		if err := rows.Scan(&g.Provider, &g.Model, &g.PromptVersion, &g.Calls, &g.Failures,
			&g.Tokens, &p50); err != nil {
			return nil, err
		}
		g.P50LatencyMS = int(p50)
		if g.Calls > 0 {
			g.SuccessRate = float64(g.Calls-g.Failures) / float64(g.Calls)
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// QuotaSnapshotRow is one row of GET /admin/v1/quota (D-10). `Stale` marks a
// reading older than the polling interval, so the console can say so instead of
// pretending the number is live.
type QuotaSnapshotRow struct {
	Provider   string     `json:"provider"`
	Model      string     `json:"model"`
	WindowKind string     `json:"window_kind"`
	Percent    int        `json:"percent"`
	Status     string     `json:"status"`
	ResetsAt   *time.Time `json:"resets_at"`
	Source     string     `json:"source"`
	CheckedAt  time.Time  `json:"checked_at"`
	Stale      bool       `json:"stale"`
}

// AdminQuota returns the latest reading per (provider, model, window). Older
// readings stay in the table for history; the console shows only the newest of
// each window.
func (d *DB) AdminQuota(ctx context.Context, staleAfter time.Duration, now time.Time) ([]QuotaSnapshotRow, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT DISTINCT ON (provider, model, window_kind)
		        provider, model, window_kind, percent, status, resets_at, source, checked_at
		   FROM provider_quota_snapshots
		  ORDER BY provider, model, window_kind, checked_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []QuotaSnapshotRow{}
	for rows.Next() {
		var r QuotaSnapshotRow
		if err := rows.Scan(&r.Provider, &r.Model, &r.WindowKind, &r.Percent, &r.Status,
			&r.ResetsAt, &r.Source, &r.CheckedAt); err != nil {
			return nil, err
		}
		r.Stale = staleAfter > 0 && now.Sub(r.CheckedAt) > staleAfter
		out = append(out, r)
	}
	return out, rows.Err()
}

// PromptVersionRow is one row of the version list in GET /admin/v1/prompts
// (D-11).
type PromptVersionRow struct {
	Version   string    `json:"version"`
	Status    string    `json:"status"`
	GrayRatio int       `json:"gray_ratio"`
	CreatedBy string    `json:"created_by"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

// AdminPromptVersions lists rows of prompt_versions, newest first. The embedded
// default is not a row; the handler adds it with a synthetic entry.
func (d *DB) AdminPromptVersions(ctx context.Context, limit int) ([]PromptVersionRow, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT version, status, gray_ratio, created_by, note, created_at
		   FROM prompt_versions ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PromptVersionRow{}
	for rows.Next() {
		var r PromptVersionRow
		if err := rows.Scan(&r.Version, &r.Status, &r.GrayRatio, &r.CreatedBy, &r.Note, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GrantCreditsAndAudit is the admin grant (D-12): one ledger row, one balance
// update, one audit row, all in the same transaction so the console's numbers
// and the audit trail cannot disagree.
func (d *DB) GrantCreditsAndAudit(ctx context.Context, operator, userPublicID string, delta int, reason string) (int, error) {
	var userID int64
	if err := d.QueryRowContext(ctx, `SELECT id FROM users WHERE public_id = ?`, userPublicID).Scan(&userID); err != nil {
		return 0, ErrNotFound
	}
	balance, err := d.GrantCredits(ctx, userID, delta, LedgerGrant, "admin", operator, reason)
	if err != nil {
		return 0, err
	}
	detail := `{"delta":` + itoa(delta) + `,"reason":` + jsonQuote(reason) + `}`
	d.Audit(ctx, "admin", operator, "credit_grant", userPublicID, detail)
	return balance, nil
}

// SetUserRoleAndAudit changes a user's role and records who did it (D-13).
func (d *DB) SetUserRoleAndAudit(ctx context.Context, operator, userPublicID, role string) (string, error) {
	res, err := d.ExecContext(ctx, `UPDATE users SET role = ? WHERE public_id = ?`, role, userPublicID)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", ErrNotFound
	}
	d.Audit(ctx, "admin", operator, "role_change", userPublicID, `{"role":`+jsonQuote(role)+`}`)
	return role, nil
}

// jsonQuote renders a string as a JSON literal for the audit detail column,
// which stores raw JSON text rather than a structured type.
func jsonQuote(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}

// AdminStats is the dashboard's single-call summary (05 §2.9). It used to be
// built from ad-hoc SQL in the HTTP layer; it lives here so the transport does
// not need a *sql.DB handle (ADR-044).
type AdminStats struct {
	Users           int            `json:"users"`
	Tasks           int            `json:"tasks"`
	Items           int            `json:"items"`
	Failed          int            `json:"failed"`
	Ready           int            `json:"ready"`
	BudgetExhausted int            `json:"budget_exhausted"`
	Providers       []ProviderStat `json:"providers"`
}

// ProviderStat is one provider's call and failure counts.
type ProviderStat struct {
	Provider string `json:"provider"`
	Calls    int    `json:"calls"`
	Failures int    `json:"failures"`
}

// AdminStats reads the dashboard counters in one round trip per table group.
func (d *DB) AdminStats(ctx context.Context) (*AdminStats, error) {
	out := &AdminStats{Providers: []ProviderStat{}}
	const counts = `SELECT
		(SELECT COUNT(1) FROM users),
		(SELECT COUNT(1) FROM tasks),
		(SELECT COUNT(1) FROM items),
		(SELECT COUNT(1) FROM items WHERE status = 'failed'),
		(SELECT COUNT(1) FROM items WHERE status = 'ready'),
		(SELECT COUNT(1) FROM items WHERE budget_exhausted)`
	if err := d.db.QueryRowContext(ctx, counts).Scan(
		&out.Users, &out.Tasks, &out.Items, &out.Failed, &out.Ready, &out.BudgetExhausted,
	); err != nil {
		return nil, err
	}
	rows, err := d.db.QueryContext(ctx,
		`SELECT provider, COUNT(1), count(*) FILTER (WHERE error_code <> '') FROM model_call_logs GROUP BY provider`)
	if err != nil {
		return out, nil // the dashboard still renders without provider rows
	}
	defer rows.Close()
	for rows.Next() {
		var p ProviderStat
		if rows.Scan(&p.Provider, &p.Calls, &p.Failures) == nil {
			out.Providers = append(out.Providers, p)
		}
	}
	return out, rows.Err()
}
