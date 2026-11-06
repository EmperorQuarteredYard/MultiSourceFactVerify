// Package store — task, item, and evidence persistence.
package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Task mirrors the tasks table.
type Task struct {
	ID             int64
	PublicID       string
	UserID         int64
	Source         string
	ExternalTaskID string
	Status         string
	Rigor          string
	PromptVersion  string
	TotalItems     int
	CreatedAt      time.Time
	UpdatedAt      time.Time
	FinishedAt     *time.Time
}

const taskCols = `SELECT id, public_id, user_id, source, external_task_id, status, rigor, prompt_version,
 total_items, created_at, updated_at, finished_at FROM tasks`

func (d *DB) scanTask(row *sql.Row) (*Task, error) {
	var t Task
	var fin sql.NullTime
	err := row.Scan(&t.ID, &t.PublicID, &t.UserID, &t.Source, &t.ExternalTaskID, &t.Status, &t.Rigor,
		&t.PromptVersion, &t.TotalItems, &t.CreatedAt, &t.UpdatedAt, &fin)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if fin.Valid {
		v := fin.Time
		t.FinishedAt = &v
	}
	return &t, nil
}

// TaskByExternal resolves a task by (user, source, external id).
func (d *DB) TaskByExternal(ctx context.Context, userID int64, source, externalID string) (*Task, error) {
	return d.scanTask(d.QueryRowContext(ctx, taskCols+` WHERE user_id = ? AND source = ? AND external_task_id = ?`,
		userID, source, externalID))
}

// TaskByPublicID loads a task by its external-facing id.
func (d *DB) TaskByPublicID(ctx context.Context, publicID string) (*Task, error) {
	return d.scanTask(d.QueryRowContext(ctx, taskCols+` WHERE public_id = ?`, publicID))
}

// CreateTask inserts a task.
func (d *DB) CreateTask(ctx context.Context, t *Task) error {
	err := d.QueryRowContext(ctx,
		`INSERT INTO tasks (public_id, user_id, source, external_task_id, status, rigor, prompt_version, total_items)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		t.PublicID, t.UserID, t.Source, t.ExternalTaskID, t.Status, t.Rigor, t.PromptVersion, t.TotalItems).Scan(&t.ID)
	return err
}

// GetOrCreateTask implements the (user_id, source, external_task_id) idempotency.
func (d *DB) GetOrCreateTask(ctx context.Context, t *Task) (*Task, bool, error) {
	if existing, err := d.TaskByExternal(ctx, t.UserID, t.Source, t.ExternalTaskID); err == nil {
		return existing, false, nil
	} else if !errors.Is(err, ErrNotFound) {
		return nil, false, err
	}
	if err := d.CreateTask(ctx, t); err != nil {
		// Lost a race: re-read.
		if existing, e2 := d.TaskByExternal(ctx, t.UserID, t.Source, t.ExternalTaskID); e2 == nil {
			return existing, false, nil
		}
		return nil, false, err
	}
	return t, true, nil
}

// TaskByID loads a task by primary key.
func (d *DB) TaskByID(ctx context.Context, id int64) (*Task, error) {
	return d.scanTask(d.QueryRowContext(ctx, taskCols+` WHERE id = ?`, id))
}

// SetTaskStatusIfRunning pauses a task only when it is still running.
func (d *DB) SetTaskStatusIfRunning(ctx context.Context, id int64, status string) error {
	_, err := d.ExecContext(ctx, `UPDATE tasks SET status = ? WHERE id = ? AND status = 'running'`, status, id)
	return err
}

// ResumeTask moves a paused task back to running and returns the blocked items
// that were requeued, so the caller can push them onto the work queue.
//
// `paused` has no exit otherwise (02 §2.1): the orchestrator parks a task there
// when the balance does not cover the unit price, and every later ProcessItem
// returns early. Without this the task stays stuck even after the user tops up.
// A cancelled or completed task is not resurrected here — those are deliberate
// end states, and resuming them would contradict task.stop.
func (d *DB) ResumeTask(ctx context.Context, id int64) ([]int64, error) {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		`UPDATE tasks SET status = 'running' WHERE id = ? AND status = 'paused'`, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, nil
	}
	// blocked is the state the orchestrator writes when it refuses to charge
	// (quota / key). Items that failed for other reasons stay failed: they are
	// the user's call to retry, and retry has its own quota.
	rows, err := tx.QueryContext(ctx,
		`SELECT id FROM items WHERE task_id = ? AND status = 'blocked' AND`+currentItem+` ORDER BY row_seq, id`, id)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var itemID int64
		if err := rows.Scan(&itemID); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, itemID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, itemID := range ids {
		if _, err := tx.ExecContext(ctx,
			`UPDATE items SET status = 'queued', last_error_code = '', last_error_class = '',
			 version = version + 1 WHERE id = ?`, itemID); err != nil {
			return nil, err
		}
	}
	return ids, tx.Commit()
}

// BumpRetry increments the automatic retry counter.
func (d *DB) BumpRetry(ctx context.Context, id int64) error {
	_, err := d.ExecContext(ctx, `UPDATE items SET retry_count = retry_count + 1 WHERE id = ?`, id)
	return err
}

// SetTaskStatus updates the task state.
func (d *DB) SetTaskStatus(ctx context.Context, id int64, status string) error {
	_, err := d.ExecContext(ctx, `UPDATE tasks SET status = ? WHERE id = ?`, status, id)
	return err
}

// ListTasks returns a user's tasks ordered newest first, with cursor on id.
func (d *DB) ListTasks(ctx context.Context, userID int64, cursor int64, limit int) ([]Task, error) {
	q := taskCols + ` WHERE user_id = ?`
	args := []any{userID}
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
	var out []Task
	for rows.Next() {
		var t Task
		var fin sql.NullTime
		if err := rows.Scan(&t.ID, &t.PublicID, &t.UserID, &t.Source, &t.ExternalTaskID, &t.Status, &t.Rigor,
			&t.PromptVersion, &t.TotalItems, &t.CreatedAt, &t.UpdatedAt, &fin); err != nil {
			return nil, err
		}
		if fin.Valid {
			v := fin.Time
			t.FinishedAt = &v
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TaskCounts aggregates item statuses for task.state events and stats.
type TaskCounts struct {
	Total     int
	Queued    int
	Verifying int
	Ready     int
	Blocked   int
	Failed    int
	Submitted int
	Archived  int
}

// CountItems aggregates item status counts for a task. Progress and the
// task-completion check both read this, so history and deleted rows must not
// count (02 §2.3).
func (d *DB) CountItems(ctx context.Context, taskID int64) (*TaskCounts, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT status, COUNT(1) FROM items WHERE task_id = ? AND`+currentItem+` GROUP BY status`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	c := &TaskCounts{}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		c.Total += n
		switch st {
		case "queued":
			c.Queued += n
		case "verifying":
			c.Verifying += n
		case "ready":
			c.Ready += n
		case "blocked":
			c.Blocked += n
		case "failed":
			c.Failed += n
		case "submitted":
			c.Submitted += n
		case "archived":
			c.Archived += n
		}
	}
	return c, rows.Err()
}

// CountItemsToday returns submitted and completed counts for a UTC date.
func (d *DB) CountItemsToday(ctx context.Context, taskID int64, dayStart, dayEnd time.Time) (submitted, completed int, err error) {
	err = d.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM items WHERE task_id = ? AND`+currentItem+`
		 AND created_at >= ? AND created_at < ?`,
		taskID, dayStart, dayEnd).Scan(&submitted)
	if err != nil {
		return 0, 0, err
	}
	err = d.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM items WHERE task_id = ? AND`+currentItem+`
		 AND created_at >= ? AND created_at < ?
		 AND status IN ('ready','confirmed','submitted','archived')`,
		taskID, dayStart, dayEnd).Scan(&completed)
	return submitted, completed, err
}

// Item mirrors the items table.
type Item struct {
	ID               int64
	PublicID         string
	UserID           int64
	TaskID           int64
	FactID           string
	Attempt          int
	RowSeq           int
	ClaimText        string
	Workflow         string
	Status           string
	AdoptionStatus   string
	RewrittenClaim   string
	IllusionJSON     string
	ExplanationRaw   string
	Explanation      string
	PromptVersion    string
	Rigor            string
	Provider         string
	Version          int
	RetryCount       int
	ManualRetryCount int
	SearchCalls      int
	FetchCalls       int
	TokensTotal      int
	BudgetExhausted  bool
	LastErrorCode    string
	LastErrorClass   string
	// ManualOverrideJSON holds the user's saved edit (02 §1.6). Present in every
	// read path so a saved edit is visible immediately (D8).
	ManualOverrideJSON string
	// APIKeyID is the key the item was submitted with, 0 when it came from the
	// user site (Bearer). It is what makes consume_records.api_key_id carry a
	// value at charge time (gap 42, migration 0005).
	APIKeyID int64
	// DeletedAt marks a row the user deleted (02 §2.3). Nil means live. It is
	// the only judgement for "deleted": bumping `attempt` alone cannot tell a
	// gap in the history apart from a version that was removed.
	DeletedAt *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

// currentItem is the read-path predicate from 02 §2.3: every user-facing list,
// detail, export, and count sees only the current, undeleted version.
const currentItem = ` attempt = 0 AND deleted_at IS NULL`

const itemCols = `SELECT id, public_item_id, user_id, task_id, fact_id, attempt, row_seq, claim_text, workflow,
 status, adoption_status, COALESCE(rewritten_claim,''), COALESCE(illusion_json,''), COALESCE(explanation_raw,''),
 COALESCE(explanation,''), prompt_version, rigor, provider, version, retry_count, manual_retry_count,
 search_calls, fetch_calls, tokens_total, budget_exhausted, last_error_code, last_error_class, deleted_at,
 created_at, updated_at, COALESCE(manual_override_json,''), COALESCE(api_key_id, 0)
 FROM items`

func scanItemRow(sc interface{ Scan(...any) error }) (*Item, error) {
	var it Item
	var deleted sql.NullTime
	err := sc.Scan(&it.ID, &it.PublicID, &it.UserID, &it.TaskID, &it.FactID, &it.Attempt, &it.RowSeq,
		&it.ClaimText, &it.Workflow, &it.Status, &it.AdoptionStatus, &it.RewrittenClaim, &it.IllusionJSON,
		&it.ExplanationRaw, &it.Explanation, &it.PromptVersion, &it.Rigor, &it.Provider, &it.Version,
		&it.RetryCount, &it.ManualRetryCount, &it.SearchCalls, &it.FetchCalls, &it.TokensTotal,
		&it.BudgetExhausted, &it.LastErrorCode, &it.LastErrorClass, &deleted, &it.CreatedAt, &it.UpdatedAt,
		&it.ManualOverrideJSON, &it.APIKeyID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if deleted.Valid {
		t := deleted.Time
		it.DeletedAt = &t
	}
	return &it, nil
}

// CreateItem inserts an item and returns its generated id.
func (d *DB) CreateItem(ctx context.Context, it *Item) error {
	return d.QueryRowContext(ctx,
		`INSERT INTO items (public_item_id, user_id, task_id, fact_id, attempt, row_seq, claim_text, workflow,
		 status, prompt_version, rigor, provider, version, api_key_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		it.PublicID, it.UserID, it.TaskID, it.FactID, it.Attempt, it.RowSeq, it.ClaimText, it.Workflow,
		it.Status, it.PromptVersion, it.Rigor, it.Provider, it.Version, nullableKey(it.APIKeyID)).Scan(&it.ID)
}

// ListHistoryItems returns the non-deleted past versions of a task's facts —
// the comparison view in 05 §1.6. An empty factID returns every fact's history.
func (d *DB) ListHistoryItems(ctx context.Context, userID, taskID int64, factID string, limit int) ([]Item, error) {
	q := itemCols + ` WHERE user_id = ? AND task_id = ? AND deleted_at IS NULL AND attempt > 0`
	args := []any{userID, taskID}
	if factID != "" {
		q += ` AND fact_id = ?`
		args = append(args, factID)
	}
	q += ` ORDER BY fact_id ASC, attempt ASC, id ASC LIMIT ?`
	args = append(args, limit)
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		it, err := scanItemRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *it)
	}
	return out, rows.Err()
}

// DeleteItemCurrent implements the delete rule in 02 §2.3: the current row is
// marked deleted and pushed out of the version range, then the newest live
// history version (if any) is copied back as attempt = 0.
//
// deletedPublicID renames the row being deleted so its history form keeps the
// globally unique key free; restoredPublicID is the id the restored row gets.
// Returns the new current item, or nil when the fact has no live version left.
func (d *DB) DeleteItemCurrent(ctx context.Context, it *Item, deletedPublicID, restoredPublicID string) (*Item, error) {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// The version range is scoped to one (user, task, fact) because that is the
	// unique key these numbers live under (02 §2.3). FOR UPDATE serialises two
	// concurrent deletes on the same fact, which would otherwise compute the
	// same next attempt and collide.
	maxAttempt, err := lockFactVersions(ctx, tx, it.UserID, it.TaskID, it.FactID)
	if err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE items SET attempt = ?, deleted_at = now(), public_item_id = ?, version = version + 1
		  WHERE id = ?`,
		maxAttempt+1, deletedPublicID, it.ID); err != nil {
		return nil, err
	}

	// The current row is gone; promote the newest surviving version.
	var restoreID int64
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM items WHERE user_id = ? AND task_id = ? AND fact_id = ?
		  AND attempt > 0 AND deleted_at IS NULL ORDER BY attempt DESC LIMIT 1`,
		it.UserID, it.TaskID, it.FactID).Scan(&restoreID)
	if errors.Is(err, sql.ErrNoRows) {
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	promoted, err := d.promoteTx(ctx, tx, restoreID, restoredPublicID)
	if err != nil {
		return nil, err
	}
	return promoted, tx.Commit()
}

// RecheckCreate implements the re-check rule in 02 §2.3: the old current row
// becomes history (attempt = max + 1) and a fresh current row is inserted with
// attempt = 0. The caller passes the row to insert; its Attempt must be 0.
//
// historyPublicID renames the demoted row. The new row takes the plain current
// id, so the old one must give it up or both collide on
// uk_items_public_item_id.
func (d *DB) RecheckCreate(ctx context.Context, old *Item, fresh *Item, historyPublicID string) error {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	maxAttempt, err := lockFactVersions(ctx, tx, old.UserID, old.TaskID, old.FactID)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE items SET attempt = ?, public_item_id = ? WHERE id = ?`,
		maxAttempt+1, historyPublicID, old.ID); err != nil {
		return err
	}
	if err := d.createItemTx(ctx, tx, fresh); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteHistoryItem marks a past version as deleted. It leaves the current row
// untouched (02 §2.3).
func (d *DB) DeleteHistoryItem(ctx context.Context, it *Item) error {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	maxAttempt, err := lockFactVersions(ctx, tx, it.UserID, it.TaskID, it.FactID)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE items SET attempt = ?, deleted_at = now(), version = version + 1 WHERE id = ?`,
		maxAttempt+1, it.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// promoteTx copies a history row into a new attempt = 0 row. The copy keeps the
// result fields so the user keeps seeing the last verified state; only the
// identity and the position in the version range change.
func (d *DB) promoteTx(ctx context.Context, tx *Tx, id int64, newPublicID string) (*Item, error) {
	var it Item
	var deleted sql.NullTime
	err := tx.QueryRowContext(ctx, `SELECT `+strings.Join([]string{
		"id", "public_item_id", "user_id", "task_id", "fact_id", "attempt", "row_seq", "claim_text", "workflow",
		"status", "adoption_status", "COALESCE(rewritten_claim,'')", "COALESCE(illusion_json,'')",
		"COALESCE(explanation_raw,'')", "COALESCE(explanation,'')", "prompt_version", "rigor", "provider",
		"version", "retry_count", "manual_retry_count", "search_calls", "fetch_calls", "tokens_total",
		"budget_exhausted", "last_error_code", "last_error_class", "deleted_at", "created_at", "updated_at",
		"COALESCE(manual_override_json,'')", "COALESCE(api_key_id, 0)",
	}, ", ")+` FROM items WHERE id = ?`, id).Scan(
		&it.ID, &it.PublicID, &it.UserID, &it.TaskID, &it.FactID, &it.Attempt, &it.RowSeq,
		&it.ClaimText, &it.Workflow, &it.Status, &it.AdoptionStatus, &it.RewrittenClaim, &it.IllusionJSON,
		&it.ExplanationRaw, &it.Explanation, &it.PromptVersion, &it.Rigor, &it.Provider, &it.Version,
		&it.RetryCount, &it.ManualRetryCount, &it.SearchCalls, &it.FetchCalls, &it.TokensTotal,
		&it.BudgetExhausted, &it.LastErrorCode, &it.LastErrorClass, &deleted, &it.CreatedAt, &it.UpdatedAt,
		&it.ManualOverrideJSON, &it.APIKeyID)
	if err != nil {
		return nil, err
	}

	// Only the identity changes: the copy gets attempt = 0 and a fresh public
	// id, so it cannot collide with the history row it came from (that one keeps
	// attempt > 0 and stays visible in the comparison view).
	src := it
	restored := &src
	restored.Attempt = 0
	restored.PublicID = newPublicID
	restored.DeletedAt = nil
	if err := d.createItemTx(ctx, tx, restored); err != nil {
		return nil, err
	}
	// Evidence is copied rather than moved: the history version keeps its own
	// links so the comparison view still shows what it was based on.
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO evidence_links (item_id, fact_point_seq, content_seq, content_id, url, url_hash, url_norm,
		 domain, argument, raw_key_text_json, authority, authority_basis, feedback, page_state, hit_result)
		 SELECT ?, fact_point_seq, content_seq, content_id, url, url_hash, url_norm, domain, argument,
		        raw_key_text_json, authority, authority_basis, feedback, page_state, hit_result
		   FROM evidence_links WHERE item_id = ? ORDER BY fact_point_seq, content_seq`,
		restored.ID, it.ID); err != nil {
		return nil, err
	}
	return restored, nil
}

// lockFactVersions locks every version row of one (user, task, fact) and returns
// the highest attempt in use. PostgreSQL refuses `MAX(...) … FOR UPDATE`
// ("FOR UPDATE is not allowed with aggregate functions"), so the maximum is
// computed here after the rows are locked.
//
// Locking the rows — not a counter — is what keeps two concurrent deletes or
// re-checks from computing the same next attempt and colliding on
// uk_items_user_task_fact.
func lockFactVersions(ctx context.Context, tx *Tx, userID, taskID int64, factID string) (int, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT attempt FROM items WHERE user_id = ? AND task_id = ? AND fact_id = ? FOR UPDATE`,
		userID, taskID, factID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	maxAttempt := -1
	for rows.Next() {
		var a int
		if err := rows.Scan(&a); err != nil {
			return 0, err
		}
		if a > maxAttempt {
			maxAttempt = a
		}
	}
	return maxAttempt, rows.Err()
}

// createItemTx is CreateItem inside a caller's transaction.
func (d *DB) createItemTx(ctx context.Context, tx *Tx, it *Item) error {
	return tx.QueryRowContext(ctx,
		`INSERT INTO items (public_item_id, user_id, task_id, fact_id, attempt, row_seq, claim_text, workflow,
		 status, adoption_status, rewritten_claim, illusion_json, explanation_raw, explanation, prompt_version,
		 rigor, provider, version, retry_count, manual_retry_count, search_calls, fetch_calls, tokens_total,
		 budget_exhausted, manual_override_json, last_error_code, last_error_class, api_key_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		it.PublicID, it.UserID, it.TaskID, it.FactID, it.Attempt, it.RowSeq, it.ClaimText, it.Workflow,
		it.Status, it.AdoptionStatus, it.RewrittenClaim, it.IllusionJSON, it.ExplanationRaw, it.Explanation,
		it.PromptVersion, it.Rigor, it.Provider, it.Version, it.RetryCount, it.ManualRetryCount,
		it.SearchCalls, it.FetchCalls, it.TokensTotal, it.BudgetExhausted, it.ManualOverrideJSON,
		it.LastErrorCode, it.LastErrorClass, nullableKey(it.APIKeyID)).Scan(&it.ID)
}

// ItemByPublicID loads a live item by its external id. A history version opens
// by id too — a user holding a link to an older one can still see it — but a
// deleted row never resolves.
func (d *DB) ItemByPublicID(ctx context.Context, publicID string) (*Item, error) {
	return scanItemRow(d.QueryRowContext(ctx, itemCols+` WHERE public_item_id = ? AND deleted_at IS NULL`, publicID))
}

// ItemByUserFact loads the current version for (user, task, fact).
func (d *DB) ItemByUserFact(ctx context.Context, userID, taskID int64, factID string) (*Item, error) {
	return scanItemRow(d.QueryRowContext(ctx,
		itemCols+` WHERE user_id = ? AND task_id = ? AND fact_id = ? AND`+currentItem,
		userID, taskID, factID))
}

// ItemByID loads an item by primary key.
func (d *DB) ItemByID(ctx context.Context, id int64) (*Item, error) {
	return scanItemRow(d.QueryRowContext(ctx, itemCols+` WHERE id = ?`, id))
}

// ListItems lists a task's current items ordered by row_seq, filtered by owner.
func (d *DB) ListItems(ctx context.Context, userID, taskID int64, statuses []string, since *time.Time, cursorRow int, cursorID int64, limit int) ([]Item, error) {
	q := itemCols + ` WHERE user_id = ? AND task_id = ? AND` + currentItem
	args := []any{userID, taskID}
	if len(statuses) > 0 {
		// Multi-value on purpose: a user-facing state spans several internal
		// statuses (05 §1.6), and filtering in the client would break cursor
		// pagination (gap 36 / A3).
		placeholders := make([]string, len(statuses))
		for i, st := range statuses {
			placeholders[i] = "?"
			args = append(args, st)
		}
		q += ` AND status IN (` + strings.Join(placeholders, ",") + `)`
	}
	if since != nil {
		q += ` AND updated_at >= ?`
		args = append(args, *since)
	}
	if cursorID > 0 {
		q += ` AND (row_seq > ? OR (row_seq = ? AND id > ?))`
		args = append(args, cursorRow, cursorRow, cursorID)
	}
	q += ` ORDER BY row_seq ASC, id ASC LIMIT ?`
	args = append(args, limit)
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		it, err := scanItemRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *it)
	}
	return out, rows.Err()
}

// ExportRows returns rows for the export-data endpoint ordered by row_seq.
func (d *DB) ExportRows(ctx context.Context, userID, taskID int64, cursor int, limit int) ([]Item, error) {
	q := itemCols + ` WHERE user_id = ? AND task_id = ? AND` + currentItem +
		` AND row_seq > ? ORDER BY row_seq ASC, id ASC LIMIT ?`
	rows, err := d.QueryContext(ctx, q, userID, taskID, cursor, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		it, err := scanItemRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *it)
	}
	return out, rows.Err()
}

// CountItemsByTask returns the number of live current rows for an export.
func (d *DB) CountItemsByTask(ctx context.Context, taskID int64) (int, error) {
	var n int
	err := d.QueryRowContext(ctx, `SELECT COUNT(1) FROM items WHERE task_id = ? AND`+currentItem, taskID).Scan(&n)
	return n, err
}

// NextRowSeq returns the next row_seq for a task. Page mode resets daily.
func (d *DB) NextRowSeq(ctx context.Context, taskID int64, daily bool, dayStart, dayEnd time.Time) (int, error) {
	var maxSeq sql.NullInt64
	var err error
	if daily {
		err = d.QueryRowContext(ctx,
			`SELECT MAX(row_seq) FROM items WHERE task_id = ? AND deleted_at IS NULL
			 AND created_at >= ? AND created_at < ?`,
			taskID, dayStart, dayEnd).Scan(&maxSeq)
	} else {
		err = d.QueryRowContext(ctx,
			`SELECT MAX(row_seq) FROM items WHERE task_id = ? AND deleted_at IS NULL`, taskID).Scan(&maxSeq)
	}
	if err != nil {
		return 0, err
	}
	if !maxSeq.Valid {
		return 1, nil
	}
	return int(maxSeq.Int64) + 1, nil
}

// UpdateItemResult writes a successful verification outcome with optimistic
// concurrency on version. Returns false when the row changed underneath.
func (d *DB) UpdateItemResult(ctx context.Context, it *Item, expectedVersion int) (bool, error) {
	res, err := d.ExecContext(ctx,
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

// UpdateItemState changes status and records the error code/class.
func (d *DB) UpdateItemState(ctx context.Context, id int64, status, code, class string) error {
	_, err := d.ExecContext(ctx,
		`UPDATE items SET status = ?, last_error_code = ?, last_error_class = ?, version = version + 1 WHERE id = ?`,
		status, code, class, id)
	return err
}

// UpdateItemBudget persists resource counters without changing status.
func (d *DB) UpdateItemBudget(ctx context.Context, id int64, search, fetch, tokens int, exhausted bool) error {
	_, err := d.ExecContext(ctx,
		`UPDATE items SET search_calls = ?, fetch_calls = ?, tokens_total = ?, budget_exhausted = ? WHERE id = ?`,
		search, fetch, tokens, exhausted, id)
	return err
}

// SaveManualOverride stores the human-edited version of an item.
func (d *DB) SaveManualOverride(ctx context.Context, id int64, override string) error {
	_, err := d.ExecContext(ctx, `UPDATE items SET manual_override_json = ?, version = version + 1 WHERE id = ?`, override, id)
	return err
}

// UpdateExplanation rewrites the user-visible explanation after a reassembly.
func (d *DB) UpdateExplanation(ctx context.Context, id int64, explanation string) error {
	_, err := d.ExecContext(ctx, `UPDATE items SET explanation = ?, explanation_raw = ?, version = version + 1 WHERE id = ?`,
		explanation, explanation, id)
	return err
}

// UpdateItemAttempt creates/repoints an item's attempt fields.
func (d *DB) SetItemClaim(ctx context.Context, id int64, claim, workflow string) error {
	_, err := d.ExecContext(ctx, `UPDATE items SET claim_text = ?, workflow = ? WHERE id = ?`, claim, workflow, id)
	return err
}

// BumpManualRetry increments the manual retry counter and requeues the item.
func (d *DB) BumpManualRetry(ctx context.Context, id int64) error {
	_, err := d.ExecContext(ctx,
		`UPDATE items SET manual_retry_count = manual_retry_count + 1, status = 'queued',
		 last_error_code = '', last_error_class = '', version = version + 1 WHERE id = ?`, id)
	return err
}

// CountRecentItems counts current items created in the last N days for the
// user-level retry quota (B6).
func (d *DB) CountRecentItems(ctx context.Context, userID int64, since time.Time) (int, error) {
	var n int
	err := d.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM items WHERE user_id = ? AND`+currentItem+` AND created_at >= ?`,
		userID, since).Scan(&n)
	return n, err
}

// EvidenceRow mirrors evidence_links for the user projection.
type EvidenceRow struct {
	ID             int64
	ItemID         int64
	FactPointSeq   int
	ContentSeq     int
	ContentID      string
	URL            string
	URLHash        string
	URLNorm        string
	Domain         string
	Argument       string
	RawKeyTextJSON string
	Authority      bool
	AuthorityBasis string
	Feedback       string
	PageState      string
	HitResult      string
}

// ReplaceEvidence deletes all evidence for an item and inserts the new set.
func (d *DB) ReplaceEvidence(ctx context.Context, itemID int64, rows []EvidenceRow) error {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM evidence_links WHERE item_id = ?`, itemID); err != nil {
		return err
	}
	for _, r := range rows {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO evidence_links (item_id, fact_point_seq, content_seq, content_id, url, url_hash, url_norm,
			 domain, argument, raw_key_text_json, authority, authority_basis, feedback, page_state, hit_result)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			itemID, r.FactPointSeq, r.ContentSeq, r.ContentID, r.URL, r.URLHash, r.URLNorm, r.Domain,
			r.Argument, r.RawKeyTextJSON, r.Authority, r.AuthorityBasis, r.Feedback, r.PageState, r.HitResult); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListEvidence returns all evidence rows for an item ordered deterministically.
func (d *DB) ListEvidence(ctx context.Context, itemID int64) ([]EvidenceRow, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT id, item_id, fact_point_seq, content_seq, content_id, url, url_hash, url_norm, domain,
		 argument, raw_key_text_json, authority, authority_basis, feedback, page_state, hit_result
		 FROM evidence_links WHERE item_id = ? ORDER BY fact_point_seq ASC, content_seq ASC`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EvidenceRow
	for rows.Next() {
		var r EvidenceRow
		if err := rows.Scan(&r.ID, &r.ItemID, &r.FactPointSeq, &r.ContentSeq, &r.ContentID, &r.URL, &r.URLHash,
			&r.URLNorm, &r.Domain, &r.Argument, &r.RawKeyTextJSON, &r.Authority, &r.AuthorityBasis,
			&r.Feedback, &r.PageState, &r.HitResult); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UpdateFeedback sets the feedback value on one evidence row, appending history.
func (d *DB) UpdateFeedback(ctx context.Context, itemID int64, contentID, value, reason, operator string) (bool, error) {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var linkID int64
	var from string
	err = tx.QueryRowContext(ctx,
		`SELECT id, feedback FROM evidence_links WHERE item_id = ? AND content_id = ? FOR UPDATE`,
		itemID, contentID).Scan(&linkID, &from)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE evidence_links SET feedback = ? WHERE id = ?`, value, linkID); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO feedback_history (evidence_link_id, from_value, to_value, reason, operator) VALUES (?, ?, ?, ?, ?)`,
		linkID, from, value, reason, operator); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// UpdateProbe records the three-layer probe result for one evidence row
// (Q21 / A13). Empty pageState / hitResult leave the column alone, so a client
// that only learned reachability does not overwrite a hit result it never
// computed.
//
// This is the write half of `probe.report`; without it the extension computed
// page_state and hit_result for every row it showed and then threw them away,
// leaving `domain_rules` statistics with no data source.
func (d *DB) UpdateProbe(ctx context.Context, itemID int64, contentID, pageState, hitResult string) (bool, error) {
	if pageState == "" && hitResult == "" {
		return false, nil
	}
	res, err := d.ExecContext(ctx,
		`UPDATE evidence_links
		    SET page_state = CASE WHEN ? = '' THEN page_state ELSE ? END,
		        hit_result = CASE WHEN ? = '' THEN hit_result ELSE ? END
		  WHERE item_id = ? AND content_id = ?`,
		pageState, pageState, hitResult, hitResult, itemID, contentID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// nullableKey turns the "no key" sentinel into SQL NULL, so the column means
// "submitted with a key" rather than "submitted with key 0" (0005).
func nullableKey(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

// RecordXlsxUpload stores the batch metadata for an upload (02 §4). One row per
// upload; `kept_rows` is the accepted count (accepted_rows, 06 §2.3), and the
// column mapping is kept whole so a later question about a wrong column can be
// answered from the database rather than from the client's memory.
func (d *DB) RecordXlsxUpload(ctx context.Context, taskID int64, meta *UploadMeta, headersJSON, mappingJSON string, totalRows, keptRows int) error {
	fileName, sheetName := "", ""
	if meta != nil {
		fileName, sheetName = meta.FileName, meta.SheetName
	}
	_, err := d.ExecContext(ctx,
		`INSERT INTO xlsx_uploads (task_id, file_name, sheet_name, headers_json, mapping_json, total_rows, kept_rows)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		taskID, fileName, sheetName, headersJSON, mappingJSON, totalRows, keptRows)
	return err
}

// UploadMeta carries the file-level fields of one upload.
type UploadMeta struct {
	FileName  string
	SheetName string
}
