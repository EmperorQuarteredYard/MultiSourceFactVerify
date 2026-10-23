// Package quota tracks the upstream model provider's subscription usage (B9).
//
// OpenCode Go exposes GET /v1/usage returning three windows as percentages of
// the *per-model monthly allowance* (manual/external/opencode-go-api.md §3).
// The monitor polls it, persists every reading to provider_quota_snapshots, and
// caches the latest ratio in Redis for the scheduler. Parsing failures are
// fail-open: they never block verification, they only mark the cached value
// stale (04 §9.2).
package quota

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Window is one usage window as reported by the provider.
type Window struct {
	Status   string `json:"status"`
	Percent  int    `json:"percent"`
	ResetsAt string `json:"resetsAt"`
}

// Usage is the parsed /v1/usage body.
type Usage struct {
	Rolling Window `json:"rolling"`
	Weekly  Window `json:"weekly"`
	Monthly Window `json:"monthly"`
}

// Worst returns the tightest of the three windows: any window near 100% blocks
// requests, so the maximum is the only safe summary (04 §9.2).
func (u Usage) Worst() Window {
	worst := u.Monthly
	if u.Weekly.Percent > worst.Percent {
		worst = u.Weekly
	}
	if u.Rolling.Percent > worst.Percent {
		worst = u.Rolling
	}
	return worst
}

// Level classifies a usage ratio against the response tiers (04 §9.3).
type Level string

const (
	LevelOK       Level = "ok"       // < 70%
	LevelWarn     Level = "warn"     // 70% – 85%: reduce concurrency 30%
	LevelCritical Level = "critical" // 85% – 95%: halve concurrency, pause new work
	LevelExceeded Level = "exceeded" // > 95%: only in-flight items
)

// Classify maps a percentage to a level using configurable thresholds.
func Classify(percent int, warn, critical float64) Level {
	switch {
	case percent > 95:
		return LevelExceeded
	case float64(percent) >= critical*100:
		return LevelCritical
	case float64(percent) >= warn*100:
		return LevelWarn
	default:
		return LevelOK
	}
}

// Error is a parsing or transport failure that must not stop verification.
type Error struct {
	Op  string
	Err error
}

func (e *Error) Error() string { return "quota: " + e.Op + ": " + e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

// ParseUsage decodes the provider response. Missing windows are tolerated: the
// response shape is a newer feature and may change (04 §9.2).
func ParseUsage(body []byte) (Usage, error) {
	var raw struct {
		Usage *Usage `json:"usage"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return Usage{}, &Error{Op: "parse", Err: err}
	}
	if raw.Usage == nil {
		return Usage{}, &Error{Op: "parse", Err: fmt.Errorf("missing usage object")}
	}
	u := *raw.Usage
	for _, w := range []Window{u.Rolling, u.Weekly, u.Monthly} {
		if w.Percent < 0 || w.Percent > 100 {
			return Usage{}, &Error{Op: "parse", Err: fmt.Errorf("percent out of range: %d", w.Percent)}
		}
	}
	return u, nil
}

// Client polls one provider endpoint.
type Client struct {
	BaseURL   string
	APIKey    string
	UserAgent string
	HTTP      *http.Client
}

// Fetch performs one GET /usage call.
func (c *Client) Fetch(ctx context.Context) (Usage, error) {
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		strings.TrimRight(c.BaseURL, "/")+"/usage", nil)
	if err != nil {
		return Usage{}, &Error{Op: "request", Err: err}
	}
	// The usage endpoint authenticates with Bearer (endpoint-based, not
	// provider-based: /messages uses x-api-key).
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	if c.UserAgent != "" {
		// The edge rejects some default library user agents with 403; send an
		// explicit one so a deployment never depends on the Go default.
		req.Header.Set("User-Agent", c.UserAgent)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return Usage{}, &Error{Op: "request", Err: err}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return Usage{}, &Error{Op: "read", Err: err}
	}
	if resp.StatusCode != http.StatusOK {
		return Usage{}, &Error{Op: "status", Err: fmt.Errorf("HTTP %d", resp.StatusCode)}
	}
	return ParseUsage(body)
}

// Snapshot is one persisted reading. WindowKind is the worst window's name so
// the row is comparable across polls.
type Snapshot struct {
	Provider   string
	Model      string
	WindowKind string
	Percent    int
	Status     string
	ResetsAt   *time.Time
	Source     string // "api" | "estimate"
	RawJSON    string
	CheckedAt  time.Time
}

// BuildSnapshot converts one reading into a persistence row.
func BuildSnapshot(provider, model string, u Usage, raw []byte, now time.Time) Snapshot {
	worst := u.Worst()
	kind := "monthly"
	if worst.Percent == u.Rolling.Percent {
		kind = "rolling"
	} else if worst.Percent == u.Weekly.Percent {
		kind = "weekly"
	}
	s := Snapshot{
		Provider: provider, Model: model, WindowKind: kind,
		Percent: worst.Percent, Status: worst.Status,
		Source: "api", RawJSON: string(raw), CheckedAt: now,
	}
	if worst.ResetsAt != "" {
		if t, err := time.Parse(time.RFC3339, worst.ResetsAt); err == nil {
			s.ResetsAt = &t
		}
	}
	return s
}
