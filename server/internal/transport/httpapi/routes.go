// Package httpapi — route table (06 §2).
package httpapi

import (
	"net/http"
)

// Routes builds the mux. Paths are under /api/v1; health checks are unversioned.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /readyz", s.handleReadyz)

	// Auth (public).
	mux.HandleFunc("POST /api/v1/auth/register", s.handleRegister)
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/refresh", s.handleRefresh)
	mux.HandleFunc("GET /api/v1/auth/signup-policy", s.handleSignupPolicy)

	// Account.
	mux.HandleFunc("GET /api/v1/me", s.requireUser(s.handleMe))
	mux.HandleFunc("POST /api/v1/me/invite-upgrade", s.requireUser(s.handleInviteUpgrade))
	mux.HandleFunc("PATCH /api/v1/me/preferences", s.requireUser(s.handlePatchPreferences))

	// Keys.
	mux.HandleFunc("GET /api/v1/keys", s.requireUser(s.handleKeysList))
	mux.HandleFunc("POST /api/v1/keys", s.requireUser(s.handleKeysCreate))
	mux.HandleFunc("PATCH /api/v1/keys/{id}", s.requireUser(s.handleKeysPatch))
	mux.HandleFunc("DELETE /api/v1/keys/{id}", s.requireUser(s.handleKeysDelete))

	// Credits.
	mux.HandleFunc("GET /api/v1/credits/balance", s.requireUser(s.handleBalance))
	mux.HandleFunc("GET /api/v1/credits/ledger", s.requireUser(s.handleLedger))
	mux.HandleFunc("POST /api/v1/credits/recharge", s.requireUser(s.idempotent(s.handleRecharge)))

	// Tasks.
	mux.HandleFunc("POST /api/v1/tasks", s.requireUser(s.idempotent(s.handleCreateTask)))
	mux.HandleFunc("GET /api/v1/tasks", s.requireUser(s.handleListTasks))
	mux.HandleFunc("GET /api/v1/tasks/{id}", s.requireUser(s.handleGetTask))
	mux.HandleFunc("GET /api/v1/tasks/{id}/items", s.requireUser(s.handleTaskItems))
	mux.HandleFunc("GET /api/v1/tasks/{id}/stats", s.requireUser(s.handleTaskStats))
	mux.HandleFunc("POST /api/v1/tasks/{id}/resume", s.requireUser(s.idempotent(s.handleResumeTask)))
	mux.HandleFunc("GET /api/v1/tasks/{id}/export-data", s.requireUser(s.handleExportData))
	mux.HandleFunc("POST /api/v1/upload/xlsx", s.requireUser(s.idempotent(s.handleUploadXlsx)))

	// Items.
	mux.HandleFunc("GET /api/v1/items/{id}", s.requireUser(s.handleGetItem))
	mux.HandleFunc("PATCH /api/v1/items/{id}", s.requireUser(s.handlePatchItem))
	mux.HandleFunc("DELETE /api/v1/items/{id}", s.requireUser(s.handleDeleteItem))
	mux.HandleFunc("POST /api/v1/items/{id}/retry", s.requireUser(s.idempotent(s.handleRetryItem)))
	mux.HandleFunc("POST /api/v1/items/{id}/recheck", s.requireUser(s.idempotent(s.handleRecheckItem)))

	// Feedback.
	mux.HandleFunc("POST /api/v1/feedback", s.requireUser(s.idempotent(s.handleFeedback)))

	// Admin console (ADR-039). Same process, same JWT, role=admin required.
	// Admin responses intentionally expose argument/provider/prompt_version/detail.
	mux.HandleFunc("GET /admin/v1/stats", s.requireAdmin(s.handleAdminStats))
	mux.HandleFunc("GET /admin/v1/items/{id}", s.requireAdmin(s.handleAdminGetItem))
	mux.HandleFunc("GET /admin/v1/users/{id}", s.requireAdmin(s.handleAdminGetUser))
	mux.HandleFunc("GET /admin/v1/tool-calls", s.requireAdmin(s.handleAdminToolCalls))
	mux.HandleFunc("GET /admin/v1/tool-usage", s.requireAdmin(s.handleAdminToolUsage))
	mux.HandleFunc("GET /admin/v1/users", s.requireAdmin(s.handleAdminListUsers))
	mux.HandleFunc("GET /admin/v1/items", s.requireAdmin(s.handleAdminListItems))
	mux.HandleFunc("GET /admin/v1/audit", s.requireAdmin(s.handleAdminAudit))
	mux.HandleFunc("GET /admin/v1/billing", s.requireAdmin(s.handleAdminBilling))
	mux.HandleFunc("GET /admin/v1/providers", s.requireAdmin(s.handleAdminProviders))
	mux.HandleFunc("GET /admin/v1/quota", s.requireAdmin(s.handleAdminQuota))
	mux.HandleFunc("GET /admin/v1/prompts", s.requireAdmin(s.handleAdminPrompts))
	mux.HandleFunc("POST /admin/v1/credits/grant", s.requireAdmin(s.handleAdminGrantCredits))
	mux.HandleFunc("PATCH /admin/v1/users/{id}/role", s.requireAdmin(s.handleAdminSetRole))

	var h http.Handler = mux
	h = s.withCORS(h)
	h = s.withTrace(h)
	h = s.withRecovery(h)
	return h
}

// idempotent wraps a write handler with the Idempotency-Key contract.
func (s *Server) idempotent(next http.HandlerFunc) http.HandlerFunc {
	if s.Idempotency == nil {
		return next
	}
	return s.Idempotency.Middleware(next)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "version": s.Version})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	dbErr := s.DB.PingContext(ctx)
	ready := dbErr == nil
	if s.ReadyCheck != nil && !s.ReadyCheck(ctx) {
		ready = false
	}
	status := http.StatusOK
	if !ready {
		status = http.StatusServiceUnavailable
	}
	body := map[string]any{"ready": ready, "database": dbErr == nil}
	if dbErr != nil {
		body["database_error"] = "unavailable"
	}
	writeJSON(w, status, body)
}
