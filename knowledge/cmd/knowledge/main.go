// Command knowledge 是 MSFV-knowledge：证据清洗、向量化与检索（07 §5）。
// 独占 rag schema；MSFV-server 只通过内部 HTTP 访问。
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"msfv-knowledge/internal/embed"
	"msfv-knowledge/internal/rag"
)

type config struct {
	Addr          string
	DatabaseURL   string
	EmbedURL      string
	EmbedKey      string
	EmbedModel    string
	EmbedDim      int
	VerifyEnabled bool
}

func loadConfig() (config, error) {
	get := func(k, def string) string {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
		return def
	}
	dim, _ := strconv.Atoi(get("EMBEDDING_DIM", "1024"))
	cfg := config{
		Addr: get("KNOWLEDGE_ADDR", ":8081"), DatabaseURL: os.Getenv("DATABASE_URL"),
		EmbedURL: get("EMBEDDING_BASE_URL", ""), EmbedKey: get("EMBEDDING_API_KEY", ""),
		EmbedModel: get("EMBEDDING_MODEL", "qwen3-embedding-8b"), EmbedDim: dim,
		VerifyEnabled: get("RAG_VERIFY_ENABLED", "true") != "false",
	}
	if cfg.DatabaseURL == "" {
		return cfg, errors.New("knowledge: DATABASE_URL 未设置")
	}
	return cfg, nil
}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		slog.Error("配置错误", "err", err)
		os.Exit(1)
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := rag.NewStore(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("数据库不可达", "err", err)
		os.Exit(1)
	}
	defer store.Close()
	embedder := embed.New(cfg.EmbedURL, cfg.EmbedKey, cfg.EmbedModel, cfg.EmbedDim)

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "embedding": embedder.Enabled()})
	})
	r.GET("/internal/rag/page", func(c *gin.Context) {
		page, err := store.GetPage(c.Request.Context(), c.Query("url_norm"))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				c.JSON(http.StatusNotFound, gin.H{"code": "E_NOT_FOUND"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"code": "E_INTERNAL"})
			return
		}
		c.JSON(http.StatusOK, page)
	})
	r.POST("/internal/rag/ingest", func(c *gin.Context) {
		handleIngest(c, store, embedder)
	})
	r.POST("/internal/rag/probe", func(c *gin.Context) {
		if !cfg.VerifyEnabled {
			c.JSON(http.StatusConflict, gin.H{"code": "E_DISABLED"})
			return
		}
		var in rag.IngestInput
		if err := c.ShouldBindJSON(&in); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": "E_VALIDATION"})
			return
		}
		in.VerifySource = "client_probe"
		handleIngest(c, store, embedder)
	})
	r.POST("/internal/rag/search", func(c *gin.Context) {
		var in struct {
			Text  string `json:"text"`
			Limit int    `json:"limit"`
		}
		if err := c.ShouldBindJSON(&in); err != nil || strings.TrimSpace(in.Text) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"code": "E_VALIDATION"})
			return
		}
		if !embedder.Enabled() {
			c.JSON(http.StatusOK, gin.H{"items": []any{}})
			return
		}
		vec, err := embedder.Embed(c.Request.Context(), in.Text)
		if err != nil {
			slog.Warn("embedding 失败，返回空召回", "err", err)
			c.JSON(http.StatusOK, gin.H{"items": []any{}})
			return
		}
		items, err := store.Search(c.Request.Context(), vec, in.Limit)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": "E_INTERNAL"})
			return
		}
		if items == nil {
			items = []rag.SearchItem{}
		}
		go func(urls []string) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			store.TouchHits(ctx, urls)
		}(urlsOf(items))
		c.JSON(http.StatusOK, gin.H{"items": items})
	})

	srv := &http.Server{Addr: cfg.Addr, Handler: r, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		slog.Info("MSFV-knowledge 启动", "addr", cfg.Addr, "embedding", embedder.Enabled())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("监听失败", "err", err)
			stop()
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
}

func handleIngest(c *gin.Context, store *rag.Store, embedder *embed.Client) {
	var in rag.IngestInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "E_VALIDATION"})
		return
	}
	if err := rag.ValidateIngest(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "E_VALIDATION", "message": err.Error()})
		return
	}
	expires := rag.ClampExpiry(time.Now().UTC(), in.ExpiresAt)
	pageID, err := store.UpsertPage(c.Request.Context(), &in, expires)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": "E_INTERNAL"})
		return
	}
	resp := gin.H{"stored": true, "page_id": pageID}
	if embedder.Enabled() {
		text := in.VectorText
		if strings.TrimSpace(text) == "" {
			text = in.Title
		}
		if strings.TrimSpace(text) != "" {
			if vec, err := embedder.Embed(c.Request.Context(), text); err == nil {
				if vid, err := store.UpsertVector(c.Request.Context(), &in, embedder.Model, vec, nil); err == nil {
					if err := store.Link(c.Request.Context(), vid, pageID, 1.0); err == nil {
						resp["vector_id"] = vid
					}
				}
			} else {
				slog.Warn("向量化失败，页面已入库", "err", err)
			}
		}
	}
	c.JSON(http.StatusOK, resp)
}

func urlsOf(items []rag.SearchItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.URLNorm)
	}
	return out
}
