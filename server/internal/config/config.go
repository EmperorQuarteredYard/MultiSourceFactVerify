// Package config 负责加载运行期配置。
//
// 约定（docs/design/02 §12）：静态配置来自环境变量（server/.env 或容器 env_file），
// 运行期可调参数存 system_config 表由管理端热更新；这里只提供启动所需的部分。
package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config 是 MSFV-server 的启动配置。
type Config struct {
	Env           string
	Addr          string
	DatabaseURL   string
	RedisURL      string
	JWTSecret     string
	JWTSecretPrev string
	ServerVersion string
	LogLevel      string

	// 基础层
	KnowledgeURL string

	// 模型通道
	OpenCodeAPIKey  string
	OpenCodeBaseURL string
	OpenCodeModel   string
	DeepSeekAPIKey  string
	DeepSeekBaseURL string
	DeepSeekModel   string

	// 工具通道
	SearchKey       string
	SearchBaseURL   string
	FetchBaseURL    string
	ToolSearchPrice float64
	ToolFetchPrice  float64

	// 核验与配额
	VerifyConcurrency int
	RetryQuotaRatio   float64
	RetryQuotaBase    int
	RetryQuotaDays    int
	MaxManualRetry    int

	// 令牌
	AccessTTL  time.Duration
	RefreshTTL time.Duration

	// 登录 / 注册限流（D30）
	AuthRateLimitWindow  time.Duration
	AuthRateLimitAccount int
	AuthRateLimitIP      int
}

// Load 读取 .env（若存在）与环境变量，返回配置。
// 变量优先级：进程环境变量 > .env 文件 > 默认值。
func Load() (*Config, error) {
	fileVars, err := readEnvFiles()
	if err != nil {
		return nil, err
	}
	get := func(names ...string) string {
		for _, n := range names {
			if v, ok := os.LookupEnv(n); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
			if v, ok := fileVars[n]; ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	cfg := &Config{
		Env:                  envOr(get("MSFV_ENV", "ENV"), "dev"),
		Addr:                 envOr(get("MSFV_ADDR", "HTTP_ADDR"), ":18080"),
		DatabaseURL:          get("MSFV_DATABASE_URL", "DATABASE_URL"),
		RedisURL:             get("MSFV_REDIS_URL", "REDIS_URL"),
		JWTSecret:            get("MSFV_JWT_SECRET", "JWT_SECRET"),
		JWTSecretPrev:        get("MSFV_JWT_SECRET_PREVIOUS", "JWT_SECRET_PREVIOUS"),
		ServerVersion:        envOr(get("MSFV_SERVER_VERSION", "SERVER_VERSION"), "dev"),
		LogLevel:             envOr(get("MSFV_LOG_LEVEL", "LOG_LEVEL"), "info"),
		KnowledgeURL:         envOr(get("MSFV_KNOWLEDGE_URL", "KNOWLEDGE_URL"), "http://127.0.0.1:8081"),
		OpenCodeAPIKey:       get("OPENCODE_API_KEY"),
		OpenCodeBaseURL:      envOr(get("OPENCODE_BASE_URL"), "https://opencode.ai/zen/go/v1"),
		OpenCodeModel:        envOr(get("OPENCODE_MODEL"), "deepseek-v4.1-flash"),
		DeepSeekAPIKey:       get("DEEPSEEK_API_KEY"),
		DeepSeekBaseURL:      envOr(get("DEEPSEEK_BASE_URL"), "https://api.deepseek.com/anthropic"),
		DeepSeekModel:        envOr(get("DEEPSEEK_MODEL"), "deepseek-flash"),
		SearchKey:            get("DS_WEBSEARCH_KEY"),
		SearchBaseURL:        envOr(get("SEARCH_BASE_URL"), "https://api.deepseek.com/v1/tools/search"),
		FetchBaseURL:         envOr(get("FETCH_BASE_URL"), "https://api.deepseek.com/v1/tools/fetch"),
		ToolSearchPrice:      envFloat(get("TOOL_SEARCH_YUAN_PER_CALL"), 0.005),
		ToolFetchPrice:       envFloat(get("TOOL_FETCH_YUAN_PER_CALL"), 0.005),
		VerifyConcurrency:    envInt(get("MAX_VERIFY_CONCURRENCY"), 4),
		RetryQuotaRatio:      envFloat(get("RETRY_QUOTA_RATIO"), 0.5),
		RetryQuotaBase:       envInt(get("RETRY_QUOTA_BASE"), 10),
		RetryQuotaDays:       envInt(get("RETRY_QUOTA_WINDOW_DAYS"), 3),
		MaxManualRetry:       envInt(get("MAX_MANUAL_RETRY"), 3),
		AccessTTL:            durationOr(get("ACCESS_TOKEN_TTL"), 15*time.Minute),
		RefreshTTL:           durationOr(get("REFRESH_TOKEN_TTL"), 30*24*time.Hour),
		AuthRateLimitWindow:  durationOr(get("AUTH_RATE_LIMIT_WINDOW"), 15*time.Minute),
		AuthRateLimitAccount: envInt(get("AUTH_RATE_LIMIT_ACCOUNT"), 5),
		AuthRateLimitIP:      envInt(get("AUTH_RATE_LIMIT_IP"), 20),
	}
	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("config: DATABASE_URL 未设置")
	}
	if cfg.RedisURL == "" {
		return nil, fmt.Errorf("config: REDIS_URL 未设置（Redis 是必需依赖）")
	}
	if cfg.JWTSecret == "" {
		if cfg.Env == "prod" {
			return nil, fmt.Errorf("config: JWT_SECRET 未设置")
		}
		cfg.JWTSecret = "dev-insecure-secret-change-me"
		slog.Warn("config: JWT_SECRET 未设置，使用开发默认值")
	}
	if cfg.VerifyConcurrency < 1 {
		cfg.VerifyConcurrency = 1
	}
	return cfg, nil
}

// readEnvFiles 依次读取当前目录与 ./server 目录的 .env。
// 支持 KEY = value、KEY=value 与 # 注释；不覆盖进程环境变量。
func readEnvFiles() (map[string]string, error) {
	out := map[string]string{}
	for _, p := range []string{".env", "server/.env"} {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			k, v, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			k = strings.TrimSpace(k)
			v = strings.TrimSpace(v)
			v = strings.Trim(v, "\"'")
			if _, exists := out[k]; !exists {
				out[k] = v
			}
		}
	}
	return out, nil
}

func envOr(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

func envInt(v string, def int) int {
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func envFloat(v string, def float64) float64 {
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return f
}

func durationOr(v string, def time.Duration) time.Duration {
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}
