// Package store — task, item, and evidence persistence.
package store

import (
	"context"
	"database/sql"
	"errors"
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
	res, err := d.ExecContext(ctx,
		`INSERT INTO tasks (public_id, user_id, source, external_task_id, status, rigor, prompt_version, total_items)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		t.PublicID, t.UserID, t.Source, t.ExternalTaskID, t.Status, t.Rigor, t.PromptVersion, t.TotalItems)
	if err != nil {
		return err
	}
	t.ID, _ = res.LastInsertId()
	return nil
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

// IncrementTaskItems bumps the item counter.
func (d *DB) IncrementTaskItems(ctx context.Context, id int64, delta int) error {
	_, err := d.ExecContext(ctx, `UPDATE tasks SET total_items = total_items + ? WHERE id = ?`, delta, id)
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

// CountItems aggregates item status counts for a task.
func (d *DB) CountItems(ctx context.Context, taskID int64) (*TaskCounts, error) {
	rows, err := d.QueryContext(ctx, `SELECT status, COUNT(1) FROM items WHERE task_id = ? GROUP BY status`, taskID)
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
		`SELECT COUNT(1) FROM items WHERE task_id = ? AND created_at >= ? AND created_at < ?`,
		taskID, dayStart, dayEnd).Scan(&submitted)
	if err != nil {
		return 0, 0, err
	}
	err = d.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM items WHERE task_id = ? AND created_at >= ? AND created_at < ?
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
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

const itemCols = `SELECT id, public_item_id, user_id, task_id, fact_id, attempt, row_seq, claim_text, workflow,
 status, adoption_status, COALESCE(rewritten_claim,''), COALESCE(illusion_json,''), COALESCE(explanation_raw,''),
 COALESCE(explanation,''), prompt_version, rigor, provider, version, retry_count, manual_retry_count,
 search_calls, fetch_calls, tokens_total, budget_exhausted, last_error_code, last_error_class, created_at, updated_at,
 COALESCE(manual_override_json,'')
 FROM items`

func scanItemRow(sc interface{ Scan(...any) error }) (*Item, error) {
	var it Item
	err := sc.Scan(&it.ID, &it.PublicID, &it.UserID, &it.TaskID, &it.FactID, &it.Attempt, &it.RowSeq,
		&it.ClaimText, &it.Workflow, &it.Status, &it.AdoptionStatus, &it.RewrittenClaim, &it.IllusionJSON,
		&it.ExplanationRaw, &it.Explanation, &it.PromptVersion, &it.Rigor, &it.Provider, &it.Version,
		&it.RetryCount, &it.ManualRetryCount, &it.SearchCalls, &it.FetchCalls, &it.TokensTotal,
		&it.BudgetExhausted, &it.LastErrorCode, &it.LastErrorClass, &it.CreatedAt, &it.UpdatedAt,
		&it.ManualOverrideJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &it, nil
}

// CreateItem inserts an item and returns its generated id.
func (d *DB) CreateItem(ctx context.Context, it *Item) error {
	res, err := d.ExecContext(ctx,
		`INSERT INTO items (public_item_id, user_id, task_id, fact_id, attempt, row_seq, claim_text, workflow,
		 status, prompt_version, rigor, provider, version)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		it.PublicID, it.UserID, it.TaskID, it.FactID, it.Attempt, it.RowSeq, it.ClaimText, it.Workflow,
		it.Status, it.PromptVersion, it.Rigor, it.Provider, it.Version)
	if err != nil {
		return err
	}
	it.ID, _ = res.LastInsertId()
	return nil
}

// ItemByPublicID loads an item by its external id.
func (d *DB) ItemByPublicID(ctx context.Context, publicID string) (*Item, error) {
	return scanItemRow(d.QueryRowContext(ctx, itemCols+` WHERE public_item_id = ?`, publicID))
}

// ItemByUserFact loads the latest attempt for (user, task, fact).
func (d *DB) ItemByUserFact(ctx context.Context, userID, taskID int64, factID string) (*Item, error) {
	return scanItemRow(d.QueryRowContext(ctx,
		itemCols+` WHERE user_id = ? AND task_id = ? AND fact_id = ? ORDER BY attempt DESC LIMIT 1`,
		userID, taskID, factID))
}

// ItemByID loads an item by primary key.
func (d *DB) ItemByID(ctx context.Context, id int64) (*Item, error) {
	return scanItemRow(d.QueryRowContext(ctx, itemCols+` WHERE id = ?`, id))
}

// ListItems lists a task's items ordered by row_seq, filtered by owner.
func (d *DB) ListItems(ctx context.Context, userID, taskID int64, status string, since *time.Time, cursorRow int, cursorID int64, limit int) ([]Item, error) {
	q := itemCols + ` WHERE user_id = ? AND task_id = ?`
	args := []any{userID, taskID}
	if status != "" {
		q += ` AND status = ?`
		args = append(args, status)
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
	q := itemCols + ` WHERE user_id = ? AND task_id = ? AND row_seq > ? ORDER BY row_seq ASC, id ASC LIMIT ?`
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

// CountItemsByTask returns the total number of rows for an export.
func (d *DB) CountItemsByTask(ctx context.Context, taskID int64) (int, error) {
	var n int
	err := d.QueryRowContext(ctx, `SELECT COUNT(1) FROM items WHERE task_id = ?`, taskID).Scan(&n)
	return n, err
}

// NextRowSeq returns the next row_seq for a task. Page mode resets daily.
func (d *DB) NextRowSeq(ctx context.Context, taskID int64, daily bool, dayStart, dayEnd time.Time) (int, error) {
	var maxSeq sql.NullInt64
	var err error
	if daily {
		err = d.QueryRowContext(ctx,
			`SELECT MAX(row_seq) FROM items WHERE task_id = ? AND created_at >= ? AND created_at < ?`,
			taskID, dayStart, dayEnd).Scan(&maxSeq)
	} else {
		err = d.QueryRowContext(ctx, `SELECT MAX(row_seq) FROM items WHERE task_id = ?`, taskID).Scan(&maxSeq)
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

// CountRecentItems counts items created in the last N days for retry quota.
func (d *DB) CountRecentItems(ctx context.Context, userID int64, since time.Time) (int, error) {
	var n int
	err := d.QueryRowContext(ctx, `SELECT COUNT(1) FROM items WHERE user_id = ? AND created_at >= ?`, userID, since).Scan(&n)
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
