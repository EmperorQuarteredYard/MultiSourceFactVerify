package store

import (
	"context"
	"strconv"
	"time"
)

// ToolCallLog is one upstream tool invocation (migration 0004).
type ToolCallLog struct {
	ID          int64
	ItemID      int64
	UserID      int64
	Kind        string // search | fetch
	Target      string
	TargetHash  string
	Domain      string
	FromCache   bool
	ResultCount int
	CharsOut    int
	LatencyMS   int
	ErrorCode   string
	CreatedAt   time.Time
}

// LogToolCall appends one tool invocation. Observation only: a write error is
// swallowed, because failing to record telemetry must never fail an item.
func (d *DB) LogToolCall(ctx context.Context, l *ToolCallLog) {
	_, _ = d.ExecContext(ctx,
		`INSERT INTO tool_call_logs (item_id, user_id, kind, target, target_hash, domain,
		 from_cache, result_count, chars_out, latency_ms, error_code)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.ItemID, l.UserID, l.Kind, truncateRunes(l.Target, 1024), l.TargetHash, l.Domain,
		l.FromCache, l.ResultCount, l.CharsOut, l.LatencyMS, l.ErrorCode)
}

// ToolUsage is the aggregate for an item or a time window.
type ToolUsage struct {
	Searches    int   `json:"searches"`
	Fetches     int   `json:"fetches"`
	CacheHits   int   `json:"cache_hits"`
	Failures    int   `json:"failures"`
	CharsOut    int   `json:"chars_out"`
	ToolCostMu  int64 `json:"tool_cost_micros"`
	ModelCostMu int64 `json:"model_cost_micros"`
}

// ToolCallRow is one row of the admin tool-call list.
type ToolCallRow struct {
	ID          int64  `json:"id"`
	ItemID      string `json:"item_id"`
	FactID      string `json:"fact_id"`
	UserID      string `json:"user_id"`
	Kind        string `json:"kind"`
	Target      string `json:"target"`
	Domain      string `json:"domain,omitempty"`
	FromCache   bool   `json:"from_cache"`
	ResultCount int    `json:"result_count"`
	CharsOut    int    `json:"chars_out"`
	LatencyMS   int    `json:"latency_ms"`
	ErrorCode   string `json:"error_code,omitempty"`
	CreatedAt   string `json:"created_at"`
}

// ToolTotals aggregates tool usage over a window. `since` nil means all time.
func (d *DB) ToolTotals(ctx context.Context, since *time.Time) (ToolUsage, error) {
	// PostgreSQL has no boolean-to-int cast in aggregates; FILTER expresses the
	// same thing and can use the indexes directly.
	q := `SELECT
	        count(*) FILTER (WHERE kind = 'search'),
	        count(*) FILTER (WHERE kind = 'fetch'),
	        count(*) FILTER (WHERE from_cache),
	        count(*) FILTER (WHERE error_code <> ''),
	        COALESCE(SUM(chars_out), 0)
	      FROM tool_call_logs`
	args := []any{}
	if since != nil {
		q += ` WHERE created_at >= ?`
		args = append(args, *since)
	}
	var u ToolUsage
	err := d.QueryRowContext(ctx, q, args...).Scan(
		&u.Searches, &u.Fetches, &u.CacheHits, &u.Failures, &u.CharsOut)
	return u, err
}

// ToolCostSplit sums the cost columns of item_cost_logs. Rows written before
// migration 0004 carry zero, so the caller must not treat this as complete for
// historical data (the admin console labels the window).
func (d *DB) ToolCostSplit(ctx context.Context, since *time.Time) (toolMu, modelMu int64, err error) {
	q := `SELECT COALESCE(SUM(tool_cost_micros), 0), COALESCE(SUM(model_cost_micros), 0) FROM item_cost_logs`
	args := []any{}
	if since != nil {
		q += ` WHERE created_at >= ?`
		args = append(args, *since)
	}
	err = d.QueryRowContext(ctx, q, args...).Scan(&toolMu, &modelMu)
	return
}

// TopToolDomains returns the most-fetched domains in the window.
func (d *DB) TopToolDomains(ctx context.Context, since *time.Time, limit int) ([]map[string]any, error) {
	q := `SELECT domain, COUNT(1), count(*) FILTER (WHERE from_cache)
	        FROM tool_call_logs
	       WHERE kind = 'fetch' AND domain <> ''`
	args := []any{}
	if since != nil {
		q += ` AND created_at >= ?`
		args = append(args, *since)
	}
	q += ` GROUP BY domain ORDER BY COUNT(1) DESC, domain ASC LIMIT ?`
	args = append(args, limit)
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var domain string
		var calls, cacheHits int
		if err := rows.Scan(&domain, &calls, &cacheHits); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"domain": domain, "calls": calls, "cache_hits": cacheHits,
		})
	}
	return out, rows.Err()
}

// RecentToolCalls lists tool invocations, newest first, for the admin console
// and for the per-item drill-down.
func (d *DB) RecentToolCalls(ctx context.Context, itemPublicID string, kind string, limit int) ([]ToolCallRow, error) {
	q := `SELECT t.id, i.public_item_id, i.fact_id, u.public_id, t.kind, t.target, t.domain,
	             t.from_cache, t.result_count, t.chars_out, t.latency_ms, t.error_code, t.created_at
	        FROM tool_call_logs t
	        JOIN items i ON i.id = t.item_id
	        JOIN users u ON u.id = t.user_id
	       WHERE 1 = 1`
	args := []any{}
	if itemPublicID != "" {
		q += ` AND i.public_item_id = ?`
		args = append(args, itemPublicID)
	}
	if kind != "" {
		q += ` AND t.kind = ?`
		args = append(args, kind)
	}
	q += ` ORDER BY t.id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ToolCallRow{}
	for rows.Next() {
		var r ToolCallRow
		var created time.Time
		if err := rows.Scan(&r.ID, &r.ItemID, &r.FactID, &r.UserID, &r.Kind, &r.Target, &r.Domain,
			&r.FromCache, &r.ResultCount, &r.CharsOut, &r.LatencyMS, &r.ErrorCode, &created); err != nil {
			return nil, err
		}
		r.CreatedAt = created.UTC().Format(time.RFC3339)
		out = append(out, r)
	}
	return out, rows.Err()
}

// ItemCost is the priced cost of one item, split by source.
type ItemCost struct {
	SearchCalls   int    `json:"search_calls"`
	FetchCalls    int    `json:"fetch_calls"`
	ToolMicros    int64  `json:"tool_cost_micros"`
	ModelMicros   int64  `json:"model_cost_micros"`
	TotalMicros   int64  `json:"total_cost_micros"`
	TokensIn      int    `json:"tokens_in"`
	TokensOut     int    `json:"tokens_out"`
	Provider      string `json:"provider"`
	CreatedAt     string `json:"created_at"`
	HasCostDetail bool   `json:"has_cost_detail"`
}

// ItemCost returns the most recent cost row for an item. Rows written before
// migration 0004 have zero splits; HasCostDetail tells the console not to show
// them as "free".
func (d *DB) ItemCost(ctx context.Context, itemID int64) (*ItemCost, error) {
	var c ItemCost
	var created time.Time
	err := d.QueryRowContext(ctx,
		`SELECT search_calls, fetch_calls, tool_cost_micros, model_cost_micros, est_cost_micros,
		        tokens_in, tokens_out, provider, created_at
		   FROM item_cost_logs WHERE item_id = ? ORDER BY id DESC LIMIT 1`, itemID).
		Scan(&c.SearchCalls, &c.FetchCalls, &c.ToolMicros, &c.ModelMicros, &c.TotalMicros,
			&c.TokensIn, &c.TokensOut, &c.Provider, &created)
	if err != nil {
		return nil, err
	}
	c.CreatedAt = created.UTC().Format(time.RFC3339)
	c.HasCostDetail = c.ToolMicros > 0 || c.ModelMicros > 0
	return &c, nil
}

// CacheShift is the before/after of one cache-affecting change, bucketed by day.
type CacheShift struct {
	Day          string `json:"day"`
	Searches     int    `json:"searches"`
	Fetches      int    `json:"fetches"`
	CacheHits    int    `json:"cache_hits"`
	CacheHitRate string `json:"cache_hit_rate"`
}

// CacheShiftByDay returns per-day tool usage so the console can show whether a
// traffic-shaping change actually moved the cache hit rate. Empty days are
// omitted rather than filled with zeroes.
func (d *DB) CacheShiftByDay(ctx context.Context, since time.Time) ([]CacheShift, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD') AS day,
		        count(*) FILTER (WHERE kind = 'search'), count(*) FILTER (WHERE kind = 'fetch'),
		        count(*) FILTER (WHERE from_cache)
		   FROM tool_call_logs
		  WHERE created_at >= ?
		  GROUP BY day ORDER BY day ASC`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CacheShift{}
	for rows.Next() {
		var c CacheShift
		if err := rows.Scan(&c.Day, &c.Searches, &c.Fetches, &c.CacheHits); err != nil {
			return nil, err
		}
		total := c.Searches + c.Fetches
		if total > 0 {
			c.CacheHitRate = formatRate(c.CacheHits, total)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func formatRate(n, d int) string {
	if d == 0 {
		return "0%"
	}
	return strconv.FormatFloat(float64(n)/float64(d)*100, 'f', 1, 64) + "%"
}

// truncateRunes caps a string by runes, not bytes: a Chinese query cut at a
// byte boundary would end in a replacement character.
func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
