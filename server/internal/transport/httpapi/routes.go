// Package httpapi — route table (06 §2).
package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Routes builds the gin engine. Paths are under /api/v1; health checks are
// unversioned. The table is unchanged from the net/http version — gin is a
// routing implementation, not an interface change (ADR-044).
func (s *Server) Routes() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	// gin's own logger is off: the request log must carry the same trace id and
	// fields as the rest of the service (04 §5.3).
	r.Use(s.withRecovery, s.withTrace, s.withCORS)

	r.GET("/healthz", s.handleHealthz)
	r.GET("/readyz", s.handleReadyz)

	// Auth (public).
	auth := r.Group("/api/v1/auth")
	{
		auth.POST("/register", s.handleRegister)
		auth.POST("/login", s.handleLogin)
		auth.POST("/refresh", s.handleRefresh)
		auth.GET("/signup-policy", s.handleSignupPolicy)
	}

	// Everything below requires a signed-in account (JWT or API key, B1).
	v1 := r.Group("/api/v1", Middleware(s.requireUser))
	{
		v1.GET("/me", s.handleMe)
		v1.POST("/me/invite-upgrade", s.handleInviteUpgrade)
		v1.PATCH("/me/preferences", s.handlePatchPreferences)

		v1.GET("/keys", s.handleKeysList)
		v1.POST("/keys", s.handleKeysCreate)
		v1.PATCH("/keys/:id", s.handleKeysPatch)
		v1.DELETE("/keys/:id", s.handleKeysDelete)

		v1.GET("/credits/balance", s.handleBalance)
		v1.GET("/credits/ledger", s.handleLedger)
		v1.POST("/credits/recharge", s.idempotent(s.handleRecharge))

		v1.POST("/tasks", s.idempotent(s.handleCreateTask))
		v1.GET("/tasks", s.handleListTasks)
		v1.GET("/tasks/:id", s.handleGetTask)
		v1.GET("/tasks/:id/items", s.handleTaskItems)
		v1.GET("/tasks/:id/stats", s.handleTaskStats)
		v1.POST("/tasks/:id/resume", s.idempotent(s.handleResumeTask))
		v1.GET("/tasks/:id/export-data", s.handleExportData)
		v1.POST("/upload/xlsx", s.idempotent(s.handleUploadXlsx))

		v1.GET("/items/:id", s.handleGetItem)
		v1.PATCH("/items/:id", s.handlePatchItem)
		v1.DELETE("/items/:id", s.handleDeleteItem)
		v1.POST("/items/:id/retry", s.idempotent(s.handleRetryItem))
		v1.POST("/items/:id/recheck", s.idempotent(s.handleRecheckItem))

		v1.POST("/feedback", s.idempotent(s.handleFeedback))
	}

	// Admin console (ADR-039). Same process, same JWT, role=admin required.
	// Admin responses intentionally expose argument/provider/prompt_version/detail.
	admin := r.Group("/admin/v1", Middleware(s.requireAdmin))
	{
		admin.GET("/stats", s.handleAdminStats)
		admin.GET("/items/:id", s.handleAdminGetItem)
		admin.GET("/users/:id", s.handleAdminGetUser)
		admin.GET("/tool-calls", s.handleAdminToolCalls)
		admin.GET("/tool-usage", s.handleAdminToolUsage)
		admin.GET("/users", s.handleAdminListUsers)
		admin.GET("/items", s.handleAdminListItems)
		admin.GET("/audit", s.handleAdminAudit)
		admin.GET("/billing", s.handleAdminBilling)
		admin.GET("/providers", s.handleAdminProviders)
		admin.GET("/quota", s.handleAdminQuota)
		admin.GET("/prompts", s.handleAdminPrompts)
		admin.POST("/credits/grant", s.handleAdminGrantCredits)
		admin.PATCH("/users/:id/role", s.handleAdminSetRole)
	}

	r.NoRoute(notFound)
	return r
}

// idempotent wraps a write handler with the Idempotency-Key contract.
func (s *Server) idempotent(next gin.HandlerFunc) gin.HandlerFunc {
	if s.Idempotency == nil {
		return next
	}
	return s.Idempotency.Middleware(next)
}

func (s *Server) handleHealthz(c *gin.Context) {
	writeJSON(c, http.StatusOK, map[string]any{"status": "ok", "version": s.Version})
}

func (s *Server) handleReadyz(c *gin.Context) {
	ctx := c.Request.Context()
	dbErr := s.Store.PingContext(ctx)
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
	writeJSON(c, status, body)
}
