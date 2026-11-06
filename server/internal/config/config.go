// Package config loads process configuration from environment variables.
// See docs/design/10-部署与工程结构.md §3.
package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/pricing"
)

// Config is the full runtime configuration. Environment variables are the
// initial values; runtime-tunable switches live in system_config.
type Config struct {
	HTTPAddr string
	LogLevel string

	DatabaseURL string
	RedisURL    string

	OpenCodeBaseURL   string
	OpenCodeAPIKey    string
	OpenCodePlan      string
	OpenCodeProtocol  string
	OpenCodeModel     string
	OpenCodeMonthlyUS float64
	OpenCodeUserAgent string

	DeepSeekBaseURL string
	DeepSeekAPIKey  string
	DeepSeekModel   string

	DSWebSearchKey     string
	DeepSeekToolsBase  string
	ModelProvider      string // stub | live
	ToolProvider       string // stub | live
	ServerVersion      string
	PromptVersion      string
	MaxSearchPerItem   int
	MaxFetchPerItem    int
	FetchTextMaxChars  int
	MaxTokensPerItem   int
	ItemTimeoutSeconds int

	// Tool pricing (09 §8). Per call, no peak/idle split; observe-only.
	ToolSearchYuan float64
	ToolFetchYuan  float64

	JWTSecret         string
	AccessTokenTTL    time.Duration
	RefreshTokenTTL   time.Duration
	PublicSignup      bool
	RiskBlockedDomain []string
	RiskIPLimit       int
	RiskWindow        time.Duration
	CreditFull        int
	CreditNorm        int
	CreditLite        int
	CreditLowWarn     int
	MaxManualRetry    int
	RetryQuotaRatio   float64
	RetryQuotaBase    int
	RetryQuotaDays    int
	LiteAllowedAuth   string

	MaxRowsPerTask      int
	MaxClaimLen         int
	ExportPageSize      int
	DefaultRigor        string
	EventReplayWindow   int
	EventReplayTTL      time.Duration
	IdempotencyTTL      time.Duration
	WorkerConcurrency   int
	ModelConcurrency    int
	ToolConcurrency     int
	ProviderQuotaWarn   float64
	ProviderQuotaCritic float64
	QuotaPollSeconds    int

	// RateLimitRPS / RateLimitBurst throttle per-principal writes (D11). The
	// default must be high enough that a normal user never notices it.
	RateLimitRPS   float64
	RateLimitBurst int

	// CORSAllowedOrigins is the allow-list for the static front-ends (H-2).
	// Empty or "*" means any origin, including the `null` origin a `file://`
	// page sends.
	CORSAllowedOrigins string
}

// Load reads .env (if present) then the environment and validates required keys.
func Load() (*Config, error) {
	_ = loadDotEnv(".env")

	c := &Config{
		HTTPAddr:            env("HTTP_ADDR", ":18080"),
		LogLevel:            env("LOG_LEVEL", "info"),
		DatabaseURL:         env("DATABASE_URL", "postgres://msfv:msfv_pass@127.0.0.1:15432/msfv?sslmode=disable"),
		RedisURL:            env("REDIS_URL", "redis://127.0.0.1:16379/0"),
		OpenCodeBaseURL:     strings.TrimRight(env("OPENCODE_BASE_URL", "https://opencode.ai/zen/go/v1"), "/"),
		OpenCodeAPIKey:      env("OPENCODE_API_KEY", ""),
		OpenCodePlan:        env("OPENCODE_PLAN", "go"),
		OpenCodeProtocol:    env("OPENCODE_PROTOCOL", "chat_completions"),
		OpenCodeModel:       env("OPENCODE_MODEL", "deepseek-v4-flash"),
		OpenCodeMonthlyUS:   envFloat("OPENCODE_MODEL_MONTHLY_LIMIT_USD", 80),
		OpenCodeUserAgent:   env("OPENCODE_USER_AGENT", "msfv-server/0.1"),
		DeepSeekBaseURL:     strings.TrimRight(env("DEEPSEEK_BASE_URL", "https://api.deepseek.com/anthropic"), "/"),
		DeepSeekAPIKey:      env("DEEPSEEK_API_KEY", ""),
		DeepSeekModel:       env("DEEPSEEK_MODEL", "claude-sonnet-4-5"),
		DSWebSearchKey:      env("DS_WEBSEARCH_KEY", ""),
		DeepSeekToolsBase:   strings.TrimRight(env("DEEPSEEK_TOOLS_BASE_URL", "https://api.deepseek.com"), "/"),
		ModelProvider:       env("MODEL_PROVIDER", "stub"),
		ToolProvider:        env("TOOL_PROVIDER", "stub"),
		ServerVersion:       env("SERVER_VERSION", "0.1.0-mvp"),
		PromptVersion:       env("PROMPT_VERSION", "pv_20261023_1"),
		MaxSearchPerItem:    envInt("MAX_SEARCH_PER_ITEM", 3),
		MaxFetchPerItem:     envInt("MAX_FETCH_PER_ITEM", 12),
		FetchTextMaxChars:   envInt("FETCH_TEXT_MAX_CHARS", 8000),
		MaxTokensPerItem:    envInt("MAX_TOKENS_PER_ITEM", 32768),
		ItemTimeoutSeconds:  envInt("ITEM_TIMEOUT_SECONDS", 240),
		ToolSearchYuan:      envFloat("TOOL_SEARCH_YUAN_PER_CALL", 0.005),
		ToolFetchYuan:       envFloat("TOOL_FETCH_YUAN_PER_CALL", 0.005),
		JWTSecret:           env("JWT_SECRET", "dev-only-change-me"),
		AccessTokenTTL:      time.Duration(envInt("ACCESS_TOKEN_TTL_SECONDS", 900)) * time.Second,
		RefreshTokenTTL:     time.Duration(envInt("REFRESH_TOKEN_TTL_HOURS", 168)) * time.Hour,
		PublicSignup:        envBool("PUBLIC_SIGNUP_ENABLED", false),
		RiskBlockedDomain:   splitCSV(env("SIGNUP_RISK_BLOCKLIST_DOMAINS", "mailinator.com,guerrillamail.com,10minutemail.com")),
		RiskIPLimit:         envInt("SIGNUP_RISK_IP_LIMIT", 20),
		RiskWindow:          time.Duration(envInt("SIGNUP_RISK_WINDOW_MINUTES", 60)) * time.Minute,
		CreditFull:          envInt("CREDIT_FULL", 5),
		CreditNorm:          envInt("CREDIT_NORM", 4),
		CreditLite:          envInt("CREDIT_LITE", 2),
		CreditLowWarn:       envInt("CREDIT_LOW_WARN", 50),
		MaxManualRetry:      envInt("MAX_MANUAL_RETRY", 3),
		RetryQuotaRatio:     envFloat("RETRY_QUOTA_RATIO", 0.5),
		RetryQuotaBase:      envInt("RETRY_QUOTA_BASE", 10),
		RetryQuotaDays:      envInt("RETRY_QUOTA_WINDOW_DAYS", 3),
		LiteAllowedAuth:     env("LITE_ALLOWED_AUTHORITY", "cobuilder"),
		MaxRowsPerTask:      envInt("MAX_ROWS_PER_TASK", 5000),
		MaxClaimLen:         envInt("MAX_CLAIM_LEN", 2000),
		ExportPageSize:      envInt("DEFAULT_EXPORT_PAGE_SIZE", 2000),
		DefaultRigor:        env("DEFAULT_RIGOR", "full"),
		EventReplayWindow:   envInt("EVENT_REPLAY_WINDOW", 1000),
		EventReplayTTL:      time.Duration(envInt("EVENT_REPLAY_TTL_HOURS", 24)) * time.Hour,
		IdempotencyTTL:      time.Duration(envInt("IDEMPOTENCY_TTL_HOURS", 24)) * time.Hour,
		WorkerConcurrency:   envInt("WORKER_CONCURRENCY", 2),
		ModelConcurrency:    envInt("MODEL_CONCURRENCY", 4),
		ToolConcurrency:     envInt("TOOL_CONCURRENCY", 4),
		ProviderQuotaWarn:   envFloat("QUOTA_WARN_RATIO", 0.70),
		ProviderQuotaCritic: envFloat("QUOTA_CRITICAL_RATIO", 0.85),
		QuotaPollSeconds:    envInt("QUOTA_POLL_SECONDS", 600),
		RateLimitRPS:        envFloat("RATE_LIMIT_RPS", 10),
		RateLimitBurst:      envInt("RATE_LIMIT_BURST", 20),
		CORSAllowedOrigins:  env("CORS_ALLOWED_ORIGINS", "*"),
	}
	return c, nil
}

// UnitPrice returns the credit price per item for a rigor.
func (c *Config) UnitPrice(rigor string) int { return c.Prices().Price(rigor) }

// Prices returns the configured price table. Invalid or missing values fall back
// to the reviewed defaults (09 §2.1) rather than billing zero.
func (c *Config) Prices() pricing.Table {
	t := pricing.Table{Full: c.CreditFull, Norm: c.CreditNorm, Lite: c.CreditLite}
	if !t.Valid() {
		return pricing.Default()
	}
	return t
}

// ToolRates returns the configured per-call tool rates (09 §8).
func (c *Config) ToolRates() pricing.ToolRates {
	r := pricing.ToolRates{Search: c.ToolSearchYuan, Fetch: c.ToolFetchYuan}
	if !r.Set() {
		return pricing.DefaultToolRates()
	}
	return r
}

// LiteAllowed reports whether an authority level may use the lite rigor.
func (c *Config) LiteAllowed(authority string) bool {
	for _, a := range splitCSV(c.LiteAllowedAuth) {
		if a == authority {
			return true
		}
	}
	return false
}

func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		v = strings.Trim(v, `"'`)
		if _, exists := os.LookupEnv(k); !exists {
			_ = os.Setenv(k, v)
		}
	}
	return nil
}

func env(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v, ok := os.LookupEnv(k); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return def
}

func envFloat(k string, def float64) float64 {
	if v, ok := os.LookupEnv(k); ok {
		if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			return n
		}
	}
	return def
}

func envBool(k string, def bool) bool {
	if v, ok := os.LookupEnv(k); ok {
		if b, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil {
			return b
		}
	}
	return def
}

func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (c *Config) String() string {
	return fmt.Sprintf("http=%s provider=%s tool=%s prompt=%s", c.HTTPAddr, c.ModelProvider, c.ToolProvider, c.PromptVersion)
}
