// Package channels builds the model and tool adapters from configuration.
//
// Both the API (for text polishing, D8/Q2) and the worker (for verification)
// need a model router, and they must use the same provider precedence: main
// channel first, fallback second, stub when running offline. Keeping the
// construction in one place stops the two processes from drifting.
package channels

import (
	"log/slog"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/config"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/model"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/tools"
)

// Build returns the model router plus the search/fetch tools. Tool adapters are
// shared so callers can use one value for both interfaces when they match.
func Build(cfg *config.Config, logger *slog.Logger) (*model.Router, tools.Searcher, tools.Fetcher) {
	if cfg.ModelProvider == "stub" {
		stub := tools.NewStubTools()
		return model.NewRouter(model.NewStubClient(""), nil), stub, stub
	}

	var primary, fallback model.Client
	switch cfg.OpenCodeProtocol {
	case "messages":
		primary = model.NewAnthropicClient("opencode", cfg.OpenCodeBaseURL, cfg.OpenCodeAPIKey,
			cfg.OpenCodeModel, cfg.OpenCodeUserAgent, true)
	default:
		primary = model.NewOpenAIClient(cfg.OpenCodeBaseURL, cfg.OpenCodeAPIKey, cfg.OpenCodeModel, cfg.OpenCodeUserAgent)
	}
	if cfg.DeepSeekAPIKey != "" {
		fallback = model.NewAnthropicClient("deepseek", cfg.DeepSeekBaseURL, cfg.DeepSeekAPIKey,
			cfg.DeepSeekModel, cfg.OpenCodeUserAgent, false)
	}
	if cfg.OpenCodeAPIKey == "" && logger != nil {
		logger.Warn("OPENCODE_API_KEY is empty; only the fallback channel is available")
	}

	if cfg.ToolProvider == "stub" {
		stub := tools.NewStubTools()
		return model.NewRouter(primary, fallback), stub, stub
	}
	dt := tools.NewDeepSeekTools(cfg.DeepSeekToolsBase, cfg.DSWebSearchKey)
	if cfg.DSWebSearchKey == "" && logger != nil {
		logger.Warn("DS_WEBSEARCH_KEY is empty; live tools will fail")
	}
	return model.NewRouter(primary, fallback), dt, dt
}

// BuildModel returns only the router, for callers that do not verify items.
func BuildModel(cfg *config.Config, logger *slog.Logger) *model.Router {
	r, _, _ := Build(cfg, logger)
	return r
}

// BuildPolishRouter is BuildModel for the free explanation polish (D8/Q2).
//
// The polish task is a plain text edit, not a verification: offline the stub has
// to echo the user's text rather than answer with a verification JSON, otherwise
// a real edit would be replaced by an unrelated object. Online the router is the
// same one Build returns.
func BuildPolishRouter(cfg *config.Config, logger *slog.Logger) *model.Router {
	if cfg.ModelProvider == "stub" {
		return model.NewRouter(model.NewStubClient(model.StubPolishMode), nil)
	}
	r, _, _ := Build(cfg, logger)
	return r
}
