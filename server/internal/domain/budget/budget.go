// Package budget enforces the per-item resource limits (B10).
// Counters accumulate across retries of the same item and reset only when a new
// attempt is created (04 §4.2, 08 §1).
package budget

import (
	"fmt"
)

// Limits are the configured hard caps for one item.
type Limits struct {
	MaxSearch int
	MaxFetch  int
	MaxChars  int // per-fetch body truncation
	MaxTokens int // cumulative, input + output
}

// DefaultLimits mirror B10.
func DefaultLimits() Limits {
	return Limits{MaxSearch: 3, MaxFetch: 12, MaxChars: 8000, MaxTokens: 32768}
}

// Meter tracks usage for one item. It is not safe for concurrent use; one item
// is processed by one goroutine at a time.
type Meter struct {
	Limits   Limits
	Searches int
	Fetches  int
	Tokens   int
	// Exhausted marks that the token cap ended the item.
	Exhausted bool
}

func NewMeter(l Limits) *Meter { return &Meter{Limits: l} }

// Resume restores counters from a persisted item (retries continue accumulating).
func (m *Meter) Resume(search, fetch, tokens int, exhausted bool) {
	m.Searches = search
	m.Fetches = fetch
	m.Tokens = tokens
	m.Exhausted = exhausted
}

// AllowSearch reports whether another search call may proceed.
func (m *Meter) AllowSearch() bool { return m.Searches < m.Limits.MaxSearch }

// AllowFetch reports whether another fetch call may proceed.
func (m *Meter) AllowFetch() bool { return m.Fetches < m.Limits.MaxFetch }

// SearchDeniedMessage is returned to the model as tool output, not raised as an
// error (04 §4.2): the model must converge on existing evidence.
func (m *Meter) SearchDeniedMessage() string {
	return fmt.Sprintf("已达检索上限（%d 次）。请基于已有证据收敛结论，不要重复检索。", m.Limits.MaxSearch)
}

// FetchDeniedMessage is the fetch equivalent.
func (m *Meter) FetchDeniedMessage() string {
	return fmt.Sprintf("已达抓取上限（%d 次）。请基于已有证据收敛结论，不要重复抓取。", m.Limits.MaxFetch)
}

// RecordSearch consumes one search slot.
func (m *Meter) RecordSearch() { m.Searches++ }

// RecordFetch consumes one fetch slot.
func (m *Meter) RecordFetch() { m.Fetches++ }

// AddTokens accumulates token usage; returns false when the cap is now exceeded.
func (m *Meter) AddTokens(n int) bool {
	m.Tokens += n
	if m.Tokens > m.Limits.MaxTokens {
		m.Exhausted = true
	}
	return !m.Exhausted
}

// Truncate cuts a fetched body to MaxChars. The full body remains in object
// storage; only the model context is truncated (04 §4.2, 08 §1).
func (m *Meter) Truncate(text string) (string, bool) {
	r := []rune(text)
	if len(r) <= m.Limits.MaxChars {
		return text, false
	}
	return string(r[:m.Limits.MaxChars]), true
}
