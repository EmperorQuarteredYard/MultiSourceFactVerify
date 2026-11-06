// Package store — credits, billing transactions, retry quota.
package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
)

// LedgerEntry mirrors credit_ledger.
type LedgerEntry struct {
	ID           int64  `json:"id"`
	Type         string `json:"type"`
	Delta        int    `json:"delta"`
	BalanceAfter int    `json:"balance_after"`
	RefType      string `json:"ref_type,omitempty"`
	RefID        string `json:"ref_id,omitempty"`
	Note         string `json:"note,omitempty"`
	CreatedAt    string `json:"created_at"`
}

// Ledger type values (02 §5.1, Q10). The column is constrained to exactly these
// four by migration 0006, so a typo used to be a silent write that the admin
// billing roll-up then missed (gap 37).
const (
	LedgerRecharge = "recharge"
	LedgerConsume  = "consume"
	LedgerGrant    = "grant"
	LedgerRefund   = "refund"
)

// LedgerTypes lists the accepted values, for validation messages.
var LedgerTypes = []string{LedgerRecharge, LedgerConsume, LedgerGrant, LedgerRefund}

// IsLedgerType reports whether kind is one of the four stored ledger types.
func IsLedgerType(kind string) bool {
	for _, k := range LedgerTypes {
		if k == kind {
			return true
		}
	}
	return false
}

// GrantCredits adds credits (recharge / grant / refund) in one transaction.
// kind must be one of LedgerTypes: a negative delta is a consume and does not
// belong here (ChargeAndReady writes it).
func (d *DB) GrantCredits(ctx context.Context, userID int64, delta int, kind, refType, refID, note string) (int, error) {
	if delta <= 0 {
		return 0, errors.New("grant delta must be positive")
	}
	if !IsLedgerType(kind) {
		return 0, errors.New("unknown credit_ledger.type: " + kind)
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var balance int
	if err := tx.QueryRowContext(ctx, `SELECT credit_balance FROM users WHERE id = ? FOR UPDATE`, userID).Scan(&balance); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	balance += delta
	if _, err := tx.ExecContext(ctx, `UPDATE users SET credit_balance = ? WHERE id = ?`, balance, userID); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO credit_ledger (user_id, delta, balance_after, type, ref_type, ref_id, note) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		userID, delta, balance, kind, refType, refID, note); err != nil {
		return 0, err
	}
	return balance, tx.Commit()
}

// consumeKeyFor returns the key id recorded by an earlier charge of the same
// item, or 0 when there is none (or it was charged from the user site).
func (d *DB) consumeKeyFor(ctx context.Context, itemID int64) int64 {
	var key sql.NullInt64
	if err := d.QueryRowContext(ctx,
		`SELECT api_key_id FROM consume_records WHERE item_id = ? AND api_key_id IS NOT NULL
		  ORDER BY id DESC LIMIT 1`, itemID).Scan(&key); err != nil {
		return 0
	}
	if !key.Valid {
		return 0
	}
	return key.Int64
}


// ChargeAndReady performs the ready-state transition and credit deduction in a
// single transaction (09 §4). It is idempotent per (item_id, attempt) via the
// consume_records unique key, and uses the item version for optimistic concurrency.
//
// price is the unit price resolved from the configured table (pricing.Table); the
// caller passes it so this transaction cannot drift from the balance endpoint.
//
// apiKeyID, when > 0, is stored on the consume record: 02 §4 defines that column
// as "the per-key consumption breakdown", so leaving it NULL made that dimension
// of the table unusable (gap 42). It is the key the item was submitted with; a
// user-site request carries no key and legitimately stores NULL.
//
// Returns (charged, err). charged=false with a nil error means the item had
// already been charged for this attempt.
func (d *DB) ChargeAndReady(ctx context.Context, it *Item, expectedVersion int, apiKeyID int64, taskPublicID string, price int) (bool, error) {
	if apiKeyID <= 0 {
		// The key is not part of the item row, so a resumed/reprocessed item can
		// only recover it from the item's own earlier attempts. Same attempt is a
		// retry of the same work: it keeps the original key rather than NULL.
		apiKeyID = d.consumeKeyFor(ctx, it.ID)
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	// 1. Idempotency: one charge per (item, attempt).
	var existing int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM consume_records WHERE item_id = ? AND attempt = ?`, it.ID, it.Attempt).Scan(&existing); err != nil {
		return false, err
	}

	var balance int
	if err := tx.QueryRowContext(ctx, `SELECT credit_balance FROM users WHERE id = ? FOR UPDATE`, it.UserID).Scan(&balance); err != nil {
		return false, err
	}
	if price <= 0 {
		price = unitPriceFor(it.Rigor)
	}

	if existing > 0 {
		// Already charged: only advance state, never double-charge.
		if ok, err := updateItemResultTx(ctx, tx, it, expectedVersion); err != nil {
			return false, err
		} else if !ok {
			return false, apperr.Conflict("条目已被更新，请刷新后重试")
		}
		return false, tx.Commit()
	}

	if balance < price {
		return false, apperr.QuotaExceeded()
	}

	ok, err := updateItemResultTx(ctx, tx, it, expectedVersion)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, apperr.Conflict("条目已被更新，请刷新后重试")
	}

	newBalance := balance - price
	if _, err := tx.ExecContext(ctx, `UPDATE users SET credit_balance = ? WHERE id = ?`, newBalance, it.UserID); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO credit_ledger (user_id, delta, balance_after, type, ref_type, ref_id) VALUES (?, ?, ?, ?, 'item', ?)`,
		it.UserID, -price, newBalance, LedgerConsume, it.PublicID); err != nil {
		return false, err
	}
	var keyArg any
	if apiKeyID > 0 {
		keyArg = apiKeyID
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO consume_records (api_key_id, user_id, task_id, item_id, attempt, rigor, units)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		keyArg, it.UserID, it.TaskID, it.ID, it.Attempt, it.Rigor, price); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO item_results (item_id, adoption_status, explanation, links_json, rewritten_claim)
		 VALUES (?, ?, ?, ?, ?)`, it.ID, it.AdoptionStatus, it.Explanation, linksJSON(it), it.RewrittenClaim); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func updateItemResultTx(ctx context.Context, tx *Tx, it *Item, expectedVersion int) (bool, error) {
	res, err := tx.ExecContext(ctx,
		`UPDATE items SET status = ?, adoption_status = ?, rewritten_claim = ?, illusion_json = ?,
		 explanation_raw = ?, explanation = ?, version = version + 1, provider = ?,
		 search_calls = ?, fetch_calls = ?, tokens_total = ?, budget_exhausted = ?,
		 last_error_code = '', last_error_class = ''
		 WHERE id = ? AND version = ?`,
		it.Status, it.AdoptionStatus, it.RewrittenClaim, it.IllusionJSON,
		it.ExplanationRaw, it.Explanation, it.Provider,
		it.SearchCalls, it.FetchCalls, it.TokensTotal, it.BudgetExhausted,
		it.ID, expectedVersion)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// unitPriceFor is the fallback price table used only when a caller passes no
// price. Production callers resolve the price from pricing.Table so configured
// values apply; keeping the default here avoids a zero charge on a programming
// slip.
func unitPriceFor(rigor string) int {
	switch rigor {
	case enum.RigorLite:
		return 2
	case enum.RigorNorm:
		return 4
	default:
		return 5
	}
}

// Tx-wrapped helper lives in billing.go of the service package; this stub keeps
// the JSON shape stable for item_results.
func linksJSON(it *Item) string { return it.IllusionJSON }

// Balance returns the current credit balance.
func (d *DB) Balance(ctx context.Context, userID int64) (int, error) {
	var b int
	err := d.QueryRowContext(ctx, `SELECT credit_balance FROM users WHERE id = ?`, userID).Scan(&b)
	return b, err
}

// LedgerWindow is the optional half-open time filter on the ledger
// (`from` inclusive, `to` exclusive). A nil bound means unbounded on that side.
type LedgerWindow struct {
	From *time.Time
	To   *time.Time
}

// Ledger lists credit ledger entries for a user, newest first.
func (d *DB) Ledger(ctx context.Context, userID int64, kind string, win LedgerWindow, cursor int64, limit int) ([]LedgerEntry, error) {
	q := `SELECT id, type, delta, balance_after, ref_type, ref_id, note, created_at FROM credit_ledger WHERE user_id = ?`
	args := []any{userID}
	if kind != "" {
		q += ` AND type = ?`
		args = append(args, kind)
	}
	if win.From != nil {
		q += ` AND created_at >= ?`
		args = append(args, *win.From)
	}
	if win.To != nil {
		q += ` AND created_at < ?`
		args = append(args, *win.To)
	}
	if cursor > 0 {
		q += ` AND id < ?`
		args = append(args, cursor)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// Non-nil so an empty page serialises as `[]`, not `null` (06 §2.2 always
	// shows an array; a client that does `entries.length` must not crash).
	out := []LedgerEntry{}
	for rows.Next() {
		var e LedgerEntry
		var created time.Time
		if err := rows.Scan(&e.ID, &e.Type, &e.Delta, &e.BalanceAfter, &e.RefType, &e.RefID, &e.Note, &created); err != nil {
			return nil, err
		}
		e.CreatedAt = created.UTC().Format(time.RFC3339)
		out = append(out, e)
	}
	return out, rows.Err()
}

// RetryQuotaState is the authoritative user-level retry quota row.
type RetryQuotaState struct {
	Used int
}

// CheckAndConsumeRetryQuota atomically validates the two-layer retry limit and
// consumes one unit. Authority: 09 §3.2, B6.
func (d *DB) CheckAndConsumeRetryQuota(ctx context.Context, userID int64, item *Item, maxManual int, ratio float64, base, windowDays int, now time.Time) error {
	// Layer 1 — item level.
	if item.ManualRetryCount >= maxManual {
		return apperr.RetryLimit("item")
	}

	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	since := now.AddDate(0, 0, -windowDays)
	var recent int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM items WHERE user_id = ? AND created_at >= ?`, userID, since).Scan(&recent); err != nil {
		return err
	}
	quota := int(float64(recent)*ratio) + base

	day := now.UTC().Format("2006-01-02")
	var used int
	err = tx.QueryRowContext(ctx,
		`SELECT used_count FROM retry_quota_usage WHERE user_id = ? AND usage_date = ? FOR UPDATE`, userID, day).Scan(&used)
	if errors.Is(err, sql.ErrNoRows) {
		used = 0
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO retry_quota_usage (user_id, usage_date, used_count) VALUES (?, ?, 0)`, userID, day); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	// Layer 2 — user level, rolling daily quota.
	if used >= quota {
		return apperr.RetryLimit("user")
	}

	res, err := tx.ExecContext(ctx,
		`UPDATE items SET manual_retry_count = manual_retry_count + 1, status = 'queued',
		 last_error_code = '', last_error_class = '', version = version + 1
		 WHERE id = ? AND manual_retry_count = ?`, item.ID, item.ManualRetryCount)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.Conflict("条目状态已变化，请刷新后重试")
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE retry_quota_usage SET used_count = used_count + 1 WHERE user_id = ? AND usage_date = ?`,
		userID, day); err != nil {
		return err
	}
	return tx.Commit()
}

// LogModelCall appends a model_call_logs row.
// TokenCounts is the per-call token split. CacheHit/CacheMiss exist because
// DeepSeek prices cached input two orders of magnitude below a miss; without
// the split the recorded cost is wrong by a large factor.
type TokenCounts struct {
	In        int
	Out       int
	CacheHit  int
	CacheMiss int
}

func (d *DB) LogModelCall(ctx context.Context, traceID string, itemID int64, provider, model, promptVersion, serverVersion string,
	statusCode, latencyMs int, tok TokenCounts, retryCount int, code, digest string) {
	var itemArg any
	if itemID > 0 {
		itemArg = itemID
	}
	_, _ = d.ExecContext(ctx,
		`INSERT INTO model_call_logs (trace_id, item_id, provider, model, prompt_version, server_version,
		 status_code, latency_ms, tokens_in, cache_hit_tokens, cache_miss_tokens, tokens_out, retry_count, error_code, response_digest)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		traceID, itemArg, provider, model, promptVersion, serverVersion, statusCode, latencyMs,
		tok.In, tok.CacheHit, tok.CacheMiss, tok.Out, retryCount, code, digest)
}

// LogErrorEvent appends an error_events row for internal diagnosis.
func (d *DB) LogErrorEvent(ctx context.Context, traceID, code, class string, taskID, itemID int64, cause, diagnosis string) {
	var taskArg, itemArg any
	if taskID > 0 {
		taskArg = taskID
	}
	if itemID > 0 {
		itemArg = itemID
	}
	_, _ = d.ExecContext(ctx,
		`INSERT INTO error_events (trace_id, code, class, task_id, item_id, cause, diagnosis_json) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		traceID, code, class, taskArg, itemArg, cause, diagnosis)
}

// LogCost appends an item_cost_logs row (observation only; never billed).
//
// toolCostMu / modelCostMu split the total so the admin console can answer
// "is this item expensive because of retrieval or because of tokens" without
// joining two tables. Pass 0 for both on the pre-0004 path.
func (d *DB) LogCost(ctx context.Context, itemID int64, provider string, search, fetch, tokensIn, tokensOut int, toolCostMu, modelCostMu int64) {
	total := toolCostMu + modelCostMu
	_, _ = d.ExecContext(ctx,
		`INSERT INTO item_cost_logs (item_id, provider, search_calls, fetch_calls, tool_cost_micros,
		 model_cost_micros, tokens_in, tokens_out, est_cost_micros)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, itemID, provider, search, fetch, toolCostMu, modelCostMu,
		tokensIn, tokensOut, total)
}

// Audit appends an audit_logs row.
func (d *DB) Audit(ctx context.Context, actorType, actorID, action, target, detail string) {
	_, _ = d.ExecContext(ctx,
		`INSERT INTO audit_logs (actor_type, actor_id, action, target, detail_json) VALUES (?, ?, ?, ?, ?)`,
		actorType, actorID, action, target, detail)
}
