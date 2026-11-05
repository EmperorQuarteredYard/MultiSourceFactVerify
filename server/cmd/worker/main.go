// Command worker consumes the item queue and runs the verification chain.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/channels"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/config"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/budget"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/pricing"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/prompt"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/events"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/orchestrator"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/queue"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/quota"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/worker"
	"github.com/redis/go-redis/v9"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		panic(err)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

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

	router, searcher, fetcher := channels.Build(cfg, logger)

	orch := orchestrator.New(orchestrator.Options{
		DB:            db,
		Bus:           events.NewBus(rdb, cfg.EventReplayWindow, cfg.EventReplayTTL),
		Router:        router,
		Tools:         searcher,
		Fetcher:       fetcher,
		Blocks:        prompt.DefaultBlocks(),
		Limits:        budget.Limits{MaxSearch: cfg.MaxSearchPerItem, MaxFetch: cfg.MaxFetchPerItem, MaxChars: cfg.FetchTextMaxChars, MaxTokens: cfg.MaxTokensPerItem},
		Prices:        cfg.Prices(),
		ToolRates:     cfg.ToolRates(),
		ModelRates:    pricing.DefaultModelRates(),
		ServerVersion: cfg.ServerVersion,
		PromptVersion: cfg.PromptVersion,
		ItemTimeout:   time.Duration(cfg.ItemTimeoutSeconds) * time.Second,
		Logger:        logger,
	})

	w := &worker.Worker{
		DB:           db,
		Queue:        queue.New(rdb),
		Orchestrator: orch,
		Pool:         worker.NewPool(cfg.ModelConcurrency),
		Logger:       logger,
		PollTimeout:  2 * time.Second,
	}
	logger.Info("worker started", "concurrency", cfg.WorkerConcurrency, "provider", cfg.ModelProvider)
	go runQuotaMonitor(ctx, cfg, db, rdb, logger)
	w.Run(ctx, cfg.WorkerConcurrency)
	logger.Info("worker stopped")
}

// runQuotaMonitor polls the subscription usage endpoint (B9). It runs only in
// live mode with a key: the stub channel has no quota to observe. Failures are
// logged and never stop the worker (04 §9.2).
func runQuotaMonitor(ctx context.Context, cfg *config.Config, db *store.DB, rdb *redis.Client, logger *slog.Logger) {
	if cfg.ModelProvider == "stub" || cfg.OpenCodeAPIKey == "" {
		logger.Info("quota monitor disabled", "reason", "stub provider or missing OPENCODE_API_KEY")
		return
	}
	m := &quota.Monitor{
		Client:        &quota.Client{BaseURL: cfg.OpenCodeBaseURL, APIKey: cfg.OpenCodeAPIKey, UserAgent: cfg.OpenCodeUserAgent},
		DB:            db,
		Redis:         rdb,
		Provider:      "opencode",
		Model:         cfg.OpenCodeModel,
		Interval:      time.Duration(cfg.QuotaPollSeconds) * time.Second,
		WarnRatio:     cfg.ProviderQuotaWarn,
		CriticalRatio: cfg.ProviderQuotaCritic,
		Logger:        logger,
	}
	m.Run(ctx)
}
