// Admin console handlers (ADR-039, D3).
//
// The admin side is deliberately more permissive than the user side: it may
// return `argument`, `provider`, `prompt_version` and `detail`, because the
// point is to decide billing, model choice and next actions (05 §2.9). It is
// gated by requireAdmin and never reachable with an ordinary token.
package httpapi

import (
	"net/http"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
)

// adminItem is the admin view of one item: the user-visible projection plus the
// internals the user DTO removes.
func (s *Server) handleAdminGetItem(w http.ResponseWriter, r *http.Request) {
	it, err := s.DB.ItemByPublicID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, r, apperr.NotFound())
		return
	}
	v, err := s.itemView(r, it)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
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
	v["detail"] = map[string]any{
		"user_id":      it.UserID,
		"internal_id":  it.ID,
		"manual_edit":  it.ManualOverrideJSON != "",
		"illusion_raw": it.IllusionJSON,
	}
	writeJSON(w, http.StatusOK, v)
}

// handleAdminGetUser summarises one user for billing and support work.
func (s *Server) handleAdminGetUser(w http.ResponseWriter, r *http.Request) {
	u, err := s.DB.UserByPublicID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, r, apperr.NotFound())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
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
// reconcile billing without guessing (05 §2.9).
func (s *Server) handleAdminStats(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var users, tasks, items, failed, budgetExhausted, ready int
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM users`).Scan(&users)
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM tasks`).Scan(&tasks)
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM items`).Scan(&items)
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM items WHERE status = 'failed'`).Scan(&failed)
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM items WHERE budget_exhausted = 1`).Scan(&budgetExhausted)
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM items WHERE status = 'ready'`).Scan(&ready)

	// Per-provider call and failure counts: the basis for "which model are we
	// actually using, and is it healthy".
	providerRows, err := s.DB.QueryContext(ctx,
		`SELECT provider, COUNT(1), SUM(error_code <> '') FROM model_call_logs GROUP BY provider`)
	providers := []map[string]any{}
	if err == nil {
		defer providerRows.Close()
		for providerRows.Next() {
			var provider string
			var calls, failures int
			if providerRows.Scan(&provider, &calls, &failures) == nil {
				providers = append(providers, map[string]any{
					"provider": provider, "calls": calls, "failures": failures,
				})
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"counts": map[string]int{
			"users": users, "tasks": tasks, "items": items,
			"failed": failed, "ready": ready, "budget_exhausted": budgetExhausted,
		},
		"providers": providers,
	})
}
