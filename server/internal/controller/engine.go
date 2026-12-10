// Package controller 是接入层：解析请求、格式校验、调用 service、转译错误并写出响应。
// 禁止在 controller 写业务分支、开事务或直接访问 repository（02 §2.1）。
package controller

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"msfv/internal/config"
	"msfv/internal/controller/middleware"
	"msfv/internal/repository"
	"msfv/internal/service"
)

// Engine 组装全部路由（唯一路由表见 router.go）。
type Engine struct {
	Base
	Svc *service.Service
	Hub *service.EventHub
}

// NewEngine 构建 gin 引擎。中间件顺序固定：
// recovery → trace → cors → credential（ratelimit / idempotency 在业务分组内再挂）。
func NewEngine(cfg *config.Config, repo *repository.Repository) *gin.Engine {
	return NewEngineWithService(cfg, repo, service.New(cfg, repo))
}

// NewEngineWithService 用外部装配好的 service 构建引擎（main 共享同一份 service / 队列）。
func NewEngineWithService(cfg *config.Config, repo *repository.Repository, svc *service.Service) *gin.Engine {
	return NewEngineWithHub(cfg, repo, svc, service.NewEventHub(repo))
}

// NewEngineWithHub 复用外部事件中心（main 里 Engine 与 WS 共享同一 hub）。
func NewEngineWithHub(cfg *config.Config, repo *repository.Repository, svc *service.Service, hub *service.EventHub) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	e := &Engine{Base: Base{Cfg: cfg, Repo: repo}, Svc: svc, Hub: hub}
	r := gin.New()
	r.Use(middleware.Recovery(), middleware.Trace(), middleware.CORS(), middleware.CredentialExtractor())
	r.NoRoute(e.noRoute)
	r.NoMethod(e.noRoute)
	e.registerRoutes(r)
	return r
}

func (e *Engine) healthz(c *gin.Context) {
	status, err := e.Repo.Ping(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "degraded", "deps": status})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "version": e.Cfg.ServerVersion, "deps": status})
}
