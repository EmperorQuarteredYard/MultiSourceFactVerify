// Package controller 是接入层：解析请求、格式校验、调用 service、转译错误并写出响应。
// 禁止在 controller 写业务分支、开事务或直接访问 repository（02 §2.1）。
package controller

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"msfv/internal/config"
	"msfv/internal/repository"
)

// Engine 组装全部路由（唯一路由表，02 §2.2）。
type Engine struct {
	cfg  *config.Config
	repo *repository.Repository
}

// NewEngine 构建 gin 引擎。
func NewEngine(cfg *config.Config, repo *repository.Repository) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	e := &Engine{cfg: cfg, repo: repo}
	r := gin.New()
	r.Use(gin.Recovery())
	r.GET("/healthz", e.healthz)
	return r
}

func (e *Engine) healthz(c *gin.Context) {
	status, err := e.repo.Ping(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "degraded", "deps": status})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "version": e.cfg.ServerVersion, "deps": status})
}
