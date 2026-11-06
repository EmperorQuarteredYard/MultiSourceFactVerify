// Command api serves REST and WebSocket traffic, and applies migrations when
// invoked as `api migrate`.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/auth"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/channels"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/config"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/events"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/idem"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/queue"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/ratelimit"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/rewrite"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/service"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/transport/httpapi"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/transport/ws"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/migrations"
	"github.com/redis/go-redis/v9"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		runMigrate()
		return
	}
	// `api promote-admin <email>` grants the admin role (ADR-039). Kept as a CLI
	// command rather than an HTTP endpoint so it cannot be escalated remotely.
	if len(os.Args) > 2 && os.Args[1] == "promote-admin" {
		runPromoteAdmin(os.Args[2])
		return
	}
	runAPI()
}

func runPromoteAdmin(email string) {
	logger := setupLogger("info")
	cfg, err := config.Load()
	if err != nil {
		logger.Error("config", "err", err)
		os.Exit(1)
	}
	ctx := context.Background()
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("connect", "err", err)
		os.Exit(1)
	}
	defer db.Close()
	ok, err := db.SetUserRole(ctx, email, httpapi.RoleAdmin)
	if err != nil {
		logger.Error("set role", "err", err)
		os.Exit(1)
	}
	if !ok {
		logger.Error("no such user", "email", email)
		os.Exit(1)
	}
	logger.Info("admin role granted", "email", email)
}

func setupLogger(level string) *slog.Logger {
	var lv slog.Level
	switch level {
	case "debug":
		lv = slog.LevelDebug
	case "warn":
		lv = slog.LevelWarn
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}
	h := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lv})
	l := slog.New(h)
	slog.SetDefault(l)
	return l
}

func runMigrate() {
	logger := setupLogger("info")
	cfg, err := config.Load()
	if err != nil {
		logger.Error("config", "err", err)
		os.Exit(1)
	}
	ctx := context.Background()
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("connect", "err", err)
		os.Exit(1)
	}
	defer db.Close()
	applied, err := db.Migrate(ctx, migrations.FS)
	if err != nil {
		logger.Error("migrate", "err", err)
		os.Exit(1)
	}
	logger.Info("migrations applied", "files", applied)
}

// uploaderAdapter bridges the service's row type to the transport's row type.
type uploaderAdapter struct{ svc *service.Service }

func (a uploaderAdapter) Upload(ctx context.Context, userID, apiKeyID int64, queryID, rigor string, mapping map[string]string, meta *httpapi.UploadMeta, rows []httpapi.UploadRow) (*httpapi.UploadResult, error) {
	in := make([]service.UploadRow, 0, len(rows))
	for _, r := range rows {
		in = append(in, service.UploadRow{RowSeq: r.RowSeq, FactID: r.FactID, Claim: r.Claim, Workflow: r.Workflow})
	}
		var sm *store.UploadMeta
	headers := ""
	if meta != nil {
		sm = &store.UploadMeta{FileName: meta.FileName, SheetName: meta.SheetName}
		headers = meta.HeadersJSON
	}
	res, err := a.svc.UploadXlsx(ctx, userID, apiKeyID, queryID, rigor, mapping, sm, headers, in)
	if err != nil {
		return nil, err
	}
	out := &httpapi.UploadResult{
		TaskID: res.TaskID, InternalTaskID: res.InternalTaskID,
		AcceptedRows: res.AcceptedRows, SkippedRows: res.SkippedRows,
	}
	for _, r := range res.RejectedRows {
		out.RejectedRows = append(out.RejectedRows, httpapi.RejectRow{RowSeq: r.RowSeq, Reason: r.Reason, Field: r.Field})
	}
	return out, nil
}

func runAPI() {
	cfg, err := config.Load()
	if err != nil {
		panic(err)
	}
	logger := setupLogger(cfg.LogLevel)
	ctx := context.Background()

	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("postgres unavailable", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	rdbOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		logger.Error("redis url", "err", err)
		os.Exit(1)
	}
	rdb := redis.NewClient(rdbOpts)
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		logger.Error("redis unavailable", "err", err)
		os.Exit(1)
	}

	bus := events.NewBus(rdb, cfg.EventReplayWindow, cfg.EventReplayTTL)
	authSvc := auth.New(db, rdb, cfg.JWTSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	// The API process publishes to the same Redis queue the worker consumes.
	svc := service.New(db, bus, queue.New(rdb), logger)
	svc.MaxClaimLen = cfg.MaxClaimLen
	svc.MaxRows = cfg.MaxRowsPerTask
	svc.DefaultRigor = cfg.DefaultRigor
	svc.PromptVersion = cfg.PromptVersion

	server := &httpapi.Server{
		DB:            db,
		Auth:          &httpapi.AuthService{Core: authSvc},
		Logger:        logger,
		Idempotency:   httpapi.NewIdempotencyStore(rdb, cfg.IdempotencyTTL),
		Tasks:         svc,
		Uploader:      uploaderAdapter{svc},
		PromptVersion: cfg.PromptVersion,
		Version:       cfg.ServerVersion,
		ReadyCheck:    func(ctx context.Context) bool { return rdb.Ping(ctx).Err() == nil },
		Limiter:       ratelimit.New(rdb, cfg.RateLimitRPS, cfg.RateLimitBurst),
		Rewriter:      rewrite.New(channels.BuildPolishRouter(cfg, logger)),
		CORS:          httpapi.ParseCORSOrigins(cfg.CORSAllowedOrigins),
		Settings: httpapi.Settings{
			MaxRowsPerTask: cfg.MaxRowsPerTask,
			MaxClaimLen:    cfg.MaxClaimLen,
			ExportPageSize: cfg.ExportPageSize,
			DefaultRigor:   cfg.DefaultRigor,
			PublicSignup:   cfg.PublicSignup,
			CreditLowWarn:  cfg.CreditLowWarn,
			Prices:           cfg.Prices(),
			ToolRates:        cfg.ToolRates(),
			QuotaPollSeconds: cfg.QuotaPollSeconds,
		},
	}
	server.Signup = &httpapi.SignupService{
		DB:            db,
		PublicSignup:  cfg.PublicSignup,
		BlockedDomain: cfg.RiskBlockedDomain,
		IPLimit:       cfg.RiskIPLimit,
		RiskWindow:    cfg.RiskWindow,
		LiteAllowed:   cfg.LiteAllowed,
	}

	gateway := &ws.Gateway{
		Auth: authSvc, DB: db, Bus: bus, Claims: svc, Logger: logger,
		LiteOK: cfg.LiteAllowed, MaxClaimLen: cfg.MaxClaimLen,
		Idem: idem.New(rdb, cfg.IdempotencyTTL),
	}

	mux := http.NewServeMux()
	mux.Handle("/api/v1/ws", gateway)
	mux.Handle("/ws", gateway)
	mux.Handle("/", server.Routes())

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	logger.Info("api listening", "addr", cfg.HTTPAddr, "version", cfg.ServerVersion,
		"provider", cfg.ModelProvider, "tool_provider", cfg.ToolProvider)

	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("listen", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	logger.Info("api stopped")
}
