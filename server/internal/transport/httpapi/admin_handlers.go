// Admin console handlers (ADR-039, D3).
//
// The admin side is deliberately more permissive than the user side: it may
// return `argument`, `provider`, `prompt_version` and `detail`, because the
// point is to decide billing, model choice and next actions (05 §2.9). It is
// gated by requireAdmin and never reachable with an ordinary token.
package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/pricing"
)

// adminItem is the admin view of one item: the user-visible projection plus the
// internals the user DTO removes.
func (s *Server) handleAdminGetItem(c *gin.Context) {
	it, err := s.Store.ItemByPublicID(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeErr(c, apperr.NotFound())
		return
	}
	v, err := s.itemView(c, it)
	if err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	// Internals the user side strips (B4/B5). Present only here.
	v["argument"] = it.ExplanationRaw
	v["provider"] = it.Provider
	v["prompt_version"] = it.PromptVersion
	v["rigor"] = it.Rigor
	v["attempt"] = it.Attempt
	v["row_seq"] = it.RowSeq
	v["claim_text"] = it.ClaimText
	v["workflow"] = it.Workflow
	v["search_calls"] = it.SearchCalls
	v["fetch_calls"] = it.FetchCalls
	v["tokens_total"] = it.TokensTotal
	v["budget_exhausted"] = it.BudgetExhausted
	v["retry_count"] = it.RetryCount
	v["manual_retry_count"] = it.ManualRetryCount
	v["last_error_code"] = it.LastErrorCode
	v["last_error_class"] = it.LastErrorClass
	v["created_at"] = it.CreatedAt.UTC().Format(time.RFC3339)

	// Tool spend for this item: the call list plus the priced split. Without
	// this the console can say "12 fetches" but not "12 fetches cost 6 fen".
	toolCalls, err := s.Store.RecentToolCalls(c.Request.Context(), it.PublicID, "", 200)
	if err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	v["tool_calls"] = toolCalls
	v["tool_cost"] = s.toolCostFor(c, it.ID)

	v["detail"] = map[string]any{
		"user_id":      it.UserID,
		"internal_id":  it.ID,
		"manual_edit":  it.ManualOverrideJSON != "",
		"illusion_raw": it.IllusionJSON,
	}
	writeJSON(c, http.StatusOK, v)
}

// toolCostFor returns the latest cost row for an item, split into tool and
// model spend, plus the per-item total. Returns nil when no row exists yet.
func (s *Server) toolCostFor(c *gin.Context, itemID int64) any {
	row, err := s.Store.ItemCost(c.Request.Context(), itemID)
	if err != nil {
		return nil
	}
	return row
}

// handleAdminToolCalls lists tool invocations (search/fetch), filterable by item
// and kind. This is what makes the tool half of the cost auditable: "which
// URLs did we pay to fetch, how many came from cache, what did they return".
func (s *Server) handleAdminToolCalls(c *gin.Context) {
	limit := queryInt(c, "limit", 100, 1, 500)
	kind := c.Query("kind")
	if kind != "" && kind != "search" && kind != "fetch" {
		writeErr(c, apperr.Validation("kind 只能是 search 或 fetch"))
		return
	}
	calls, err := s.Store.RecentToolCalls(c.Request.Context(), c.Query("item_id"), kind, limit)
	if err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	writeJSON(c, http.StatusOK, map[string]any{"calls": calls, "next_cursor": nil})
}

// handleAdminToolUsage aggregates tool usage and spend for the dashboard.
//
// The window defaults to 24h; `since` accepts an RFC3339 timestamp for longer
// looks. Cost columns only exist from migration 0004 onward, so the response
// states the window it measured instead of implying a lifetime total.
func (s *Server) handleAdminToolUsage(c *gin.Context) {
	since := time.Now().UTC().Add(-24 * time.Hour)
	if v := c.Query("since"); v != "" {
		ts, err := time.Parse(time.RFC3339, v)
		if err != nil {
			writeErr(c, apperr.Validation("since 需为 RFC3339 时间"))
			return
		}
		since = ts
	}

	usage, err := s.Store.ToolTotals(c.Request.Context(), &since)
	if err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	toolMu, modelMu, err := s.Store.ToolCostSplit(c.Request.Context(), &since)
	if err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	domains, err := s.Store.TopToolDomains(c.Request.Context(), &since, 20)
	if err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	perDay, err := s.Store.CacheShiftByDay(c.Request.Context(), since)
	if err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}

	total := usage.Searches + usage.Fetches
	hitRate := 0.0
	if total > 0 {
		hitRate = float64(usage.CacheHits) / float64(total)
	}
	rates := s.Settings.ToolRates
	if !rates.Set() {
		rates = pricing.DefaultToolRates()
	}

	writeJSON(c, http.StatusOK, map[string]any{
		"since":  since.Format(time.RFC3339),
		"window": "custom",
		"totals": map[string]any{
			"searches": usage.Searches, "fetches": usage.Fetches,
			"cache_hits": usage.CacheHits, "cache_hit_rate": hitRate,
			"failures": usage.Failures, "chars_out": usage.CharsOut,
		},
		// Split so "is this expensive because of retrieval or tokens" is
		// answerable without a second query.
		"cost": map[string]any{
			"tool_micros":  toolMu,
			"model_micros": modelMu,
			"total_micros": toolMu + modelMu,
			"currency":     "CNY",
		},
		"rates": map[string]any{
			"search_per_call": rates.Search,
			"fetch_per_call":  rates.Fetch,
		},
		"top_domains": domains,
		"per_day":     perDay,
	})
}

// handleAdminGetUser summarises one user for billing and support work.
func (s *Server) handleAdminGetUser(c *gin.Context) {
	u, err := s.Store.UserByPublicID(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeErr(c, apperr.NotFound())
		return
	}
	writeJSON(c, http.StatusOK, map[string]any{
		"user_id":        u.PublicID,
		"email":          u.Email,
		"authority":      u.Authority,
		"role":           u.Role,
		"status":         u.Status,
		"credit_balance": u.CreditBalance,
		"registered_via": u.RegisteredVia,
		"created_at":     u.CreatedAt.UTC().Format(time.RFC3339),
		"detail": map[string]any{
			"internal_id": u.ID,
		},
	})
}

// handleAdminStats gives the dashboard a single call for the numbers it shows
// most often. Every field is read straight from the tables so the console can
// reconcile billing without guessing (05 §2.9). The SQL lives in the store
// layer so the transport depends on Store, not on a *sql.DB (ADR-044).
func (s *Server) handleAdminStats(c *gin.Context) {
	stats, err := s.Store.AdminStats(c.Request.Context())
	if err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	writeJSON(c, http.StatusOK, map[string]any{
		"counts": map[string]int{
			"users": stats.Users, "tasks": stats.Tasks, "items": stats.Items,
			"failed": stats.Failed, "ready": stats.Ready, "budget_exhausted": stats.BudgetExhausted,
		},
		"providers": stats.Providers,
	})
}
