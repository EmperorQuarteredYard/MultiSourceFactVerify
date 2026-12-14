package controller

import (
	"github.com/gin-gonic/gin"

	"msfv/internal/controller/admin"
	"msfv/internal/controller/mcp"
	"msfv/internal/controller/middleware"
	"msfv/internal/controller/user"
	wshub "msfv/internal/controller/ws"
	"msfv/internal/repository/cache"
	"msfv/internal/service"
)

// registerRoutes 是唯一路由表（02 §2.2）。
func (e *Engine) registerRoutes(r *gin.Engine) {
	hub := service.NewEventHub(e.Repo)
	if e.Hub != nil {
		hub = e.Hub
	}
	r.GET("/ws", wshub.NewGateway(e.Svc, hub).Handle)
	r.POST("/mcp/v1", mcp.NewServer(e.Svc).Handle)

	r.GET("/healthz", e.healthz)

	auth := user.NewAuthController(e.Base, e.Svc)
	key := user.NewKeyController(e.Base, e.Svc)
	credit := user.NewCreditController(e.Base, e.Svc)
	batch := user.NewBatchController(e.Base, e.Svc)
	task := user.NewTaskController(e.Base, e.Svc)
	fb := user.NewFeedbackController(e.Base, e.Svc)
	exp := user.NewExportController(e.Base, e.Svc)
	adminCtl := admin.New(e.Base, e.Svc)
	ag := r.Group("/admin/v1", AdminScope())
	{
		ag.GET("/metrics", adminCtl.Metrics)
		ag.GET("/provider-quota", adminCtl.ProviderQuota)
		ag.POST("/provider-quota/fallback", adminCtl.Fallback)
		ag.GET("/tool-usage", adminCtl.ToolUsage)
		ag.GET("/tool-calls", adminCtl.ToolCalls)
		ag.GET("/model-calls", adminCtl.ModelCalls)
		ag.GET("/cost-summary", adminCtl.CostSummary)
		ag.POST("/credits/grant", adminCtl.GrantCredits)
		ag.GET("/reconcile", adminCtl.Reconcile)
		ag.GET("/users", adminCtl.Users)
		ag.GET("/users/:user_id", adminCtl.UserDetail)
		ag.PATCH("/users/:user_id", adminCtl.PatchUser)
		ag.POST("/users/:user_id/password-reset", adminCtl.ResetPassword)
		ag.GET("/batches", adminCtl.Batches)
		ag.GET("/tasks", adminCtl.Tasks)
		ag.GET("/tasks/:task_id", adminCtl.TaskDetail)
		ag.GET("/invite-codes", adminCtl.InviteCodes)
		ag.POST("/invite-codes", adminCtl.CreateInvites)
		ag.PATCH("/invite-codes/:id", adminCtl.DisableInvite)
		ag.GET("/signup-policy", adminCtl.SignupPolicy)
		ag.PATCH("/signup-policy", adminCtl.PatchSignupPolicy)
		ag.GET("/signup-risk-events", adminCtl.RiskEvents)
		ag.GET("/prompt-versions", adminCtl.PromptVersions)
		ag.POST("/prompt-versions", adminCtl.CreatePrompt)
		ag.PATCH("/prompt-versions/:id", adminCtl.UpdatePrompt)
		ag.POST("/prompt-versions/:id/activate", adminCtl.ActivatePrompt)
		ag.POST("/prompt-versions/:id/rollback", adminCtl.RollbackPrompt)
		ag.POST("/prompt-versions/:id/preview", adminCtl.PreviewPrompt)
		ag.GET("/domain-rules", adminCtl.DomainRules)
		ag.PATCH("/domain-rules/:id", adminCtl.PatchDomainRule)
		ag.GET("/fetch-cache", adminCtl.FetchCache)
		ag.DELETE("/fetch-cache/:url_hash", adminCtl.DeleteFetchCache)
		ag.GET("/task-budget", adminCtl.TaskBudget)
		ag.PATCH("/task-budget", adminCtl.PatchTaskBudget)
		ag.GET("/audit", adminCtl.Audit)
	}

	authLimit := middleware.AuthRateLimit(
		cache.NewRateLimiter(e.Repo.Redis),
		e.Cfg.AuthRateLimitWindow, e.Cfg.AuthRateLimitAccount, e.Cfg.AuthRateLimitIP,
	)

	api := r.Group("/api/v1")
	{
		api.POST("/auth/register", authLimit("register"), auth.Register)
		api.POST("/auth/login", authLimit("login"), auth.Login)
		api.POST("/auth/refresh", auth.Refresh)
		api.POST("/auth/logout", auth.Logout)
		api.GET("/auth/signup-policy", auth.SignupPolicy)
		api.POST("/auth/password/forgot", authLimit("forgot"), auth.ForgotPassword)
		api.POST("/auth/password/reset", authLimit("reset"), auth.ResetPassword)
		api.POST("/auth/password/change", authLimit("change"), auth.ChangePassword)

		api.GET("/me", auth.Me)
		api.DELETE("/me", auth.DeleteMe)
		api.PATCH("/me/preferences", auth.Preferences)
		api.POST("/me/invite-upgrade", auth.InviteUpgrade)

		api.GET("/keys", key.List)
		api.POST("/keys", key.Create)
		api.PATCH("/keys/:key_id", key.Patch)
		api.DELETE("/keys/:key_id", key.Delete)

		api.GET("/credits/balance", credit.Balance)
		api.GET("/credits/ledger", credit.Ledger)
		api.GET("/credits/consume", credit.Consume)
		api.POST("/credits/recharge", credit.Recharge)
		api.GET("/orders/:order_id", credit.Order)

		api.POST("/batches", batch.Create)
		api.GET("/batches", batch.List)
		api.GET("/batches/:batch", batch.Detail)
		api.PATCH("/batches/:batch", batch.Patch)
		api.POST("/batches/:batch/tasks", batch.Intake)
		api.POST("/batches/:batch/pause", batch.Pause)
		api.POST("/batches/:batch/resume", batch.Resume)
		api.POST("/batches/:batch/stop", batch.Stop)
		api.GET("/batches/:batch/tasks", task.List)

		api.GET("/tasks", task.GetByFact)
		api.GET("/tasks/:task", task.Get)
		api.PATCH("/tasks/:task", task.Patch)
		api.DELETE("/tasks/:task", task.Delete)
		api.GET("/tasks/:task/versions", task.Versions)
		api.POST("/tasks/:task/retry", task.Retry)
		api.POST("/tasks/:task/recheck", task.Recheck)

		api.POST("/feedback", fb.Submit)

		api.GET("/batches/:batch/export-data", exp.ExportData)
		api.GET("/batches/:batch/stats", exp.Stats)
	}
}
