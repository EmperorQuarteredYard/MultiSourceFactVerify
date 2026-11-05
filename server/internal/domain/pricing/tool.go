// Package pricing — tool call rates (09 §2.1 附录).
package pricing

// ToolRates is the upstream cost of one tool call, in yuan.
//
// Both search and fetch are billed per call by the provider, with no
// peak/idle split (unlike model tokens). The rate is configuration, not a
// constant: the provider changes prices and a deployment must be able to
// follow without a rebuild.
type ToolRates struct {
	Search float64 `json:"search"`
	Fetch  float64 `json:"fetch"`
}

// DefaultToolRates is the rate card used when nothing is configured.
func DefaultToolRates() ToolRates { return ToolRates{Search: 0.005, Fetch: 0.005} }

// Set reports whether the rates were configured. The zero value means "unset",
// so a deployment falls back to the default card rather than reporting free
// calls; a genuinely free tool is expressed by a policy flag, not by pricing
// it at zero (a zero rate silently erases the cost signal the console shows).
func (r ToolRates) Set() bool { return r.Search > 0 || r.Fetch > 0 }

// Valid reports whether both rates are non-negative.
func (r ToolRates) Valid() bool { return r.Search >= 0 && r.Fetch >= 0 }

// CostMicros returns the cost of the given call counts in millionths of a yuan.
func (r ToolRates) CostMicros(searches, fetches int) int64 {
	return int64((float64(searches)*r.Search + float64(fetches)*r.Fetch) * 1e6)
}

// ModelRates is the token price for cost attribution, in yuan per million
// tokens. It mirrors the table in docs/Examples/replay-report.md §3.
//
// This is for *observation* only: credits are priced per item (09 §2), and
// nothing here ever moves a user's balance.
type ModelRates struct {
	CacheHit  float64 `json:"cache_hit"`
	CacheMiss float64 `json:"cache_miss"`
	Output    float64 `json:"output"`
}

// DefaultModelRates is the deepseek-v4-flash idle rate card.
func DefaultModelRates() ModelRates {
	return ModelRates{CacheHit: 0.02, CacheMiss: 1.0, Output: 4.0}
}

// CostMicros prices one model call's token split.
func (m ModelRates) CostMicros(cacheHit, cacheMiss, output int) int64 {
	cost := (float64(cacheHit)*m.CacheHit + float64(cacheMiss)*m.CacheMiss + float64(output)*m.Output) / 1e6
	return int64(cost * 1e6)
}
