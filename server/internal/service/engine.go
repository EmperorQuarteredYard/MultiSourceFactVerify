package service

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"msfv/internal/LLM"
	"msfv/internal/agentTool"
	"msfv/internal/config"
	"msfv/internal/domain/budget"
	"msfv/internal/domain/enum"
	"msfv/internal/domain/pricing"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
	"msfv/internal/service/verify"
)

// Publisher 推送事件（WS 网关实现；未接入时为空实现）。
type Publisher interface {
	Publish(userID int64, eventType string, payload any)
}

// Enqueuer 是核验队列的入队能力（service 在事务外调用）。
type Enqueuer interface {
	EnqueueVerify(ctx context.Context, taskIDs ...int64) error
}

type ctxKey string

const (
	ctxTaskID ctxKey = "task_id"
	ctxUserID ctxKey = "user_id"
)

func taskIDFrom(ctx context.Context) int64 {
	if v, ok := ctx.Value(ctxTaskID).(int64); ok {
		return v
	}
	return 0
}

func userIDFrom(ctx context.Context) int64 {
	if v, ok := ctx.Value(ctxUserID).(int64); ok {
		return v
	}
	return 0
}

// Engine 是内置核验协程池（02 §1.1 / §9.2）。
type Engine struct {
	Svc       *Service
	Prompt    *verify.PromptSet
	Loop      *verify.Loop
	Queue     *verifyQueue
	Publisher Publisher
	Workers   int

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// verifyQueue 包一层，便于测试替换。
type verifyQueue struct{ repo *repository.Repository }

func (q *verifyQueue) Enqueue(ctx context.Context, id int64) error {
	return q.repo.VerifyQueue().Enqueue(ctx, id)
}

func (q *verifyQueue) Dequeue(ctx context.Context, d time.Duration) (int64, bool) {
	return q.repo.VerifyQueue().Dequeue(ctx, d)
}

// newToolRegistry 注册已确认上游的工具。
// get_stock_data / get_weather 只有占位代码，上游确认前不注册给模型（D32）。
func newToolRegistry(cfg *config.Config, cache *agentTool.RedisCache) *agentTool.Registry {
	return agentTool.NewRegistry(
		agentTool.NewWebSearch(cfg.SearchBaseURL, cfg.SearchKey, cache),
		agentTool.NewWebFetch(cfg.FetchBaseURL, cfg.SearchKey, cfg.KnowledgeURL, cache),
		agentTool.NewRAGSearch(cfg.KnowledgeURL),
	)
}

// NewEngine 装配模型通道、工具注册表与 loop。
func NewEngine(svc *Service) *Engine {
	cfg := svc.Cfg
	var secondary LLM.Client
	if cfg.DeepSeekAPIKey != "" {
		secondary = &LLM.AnthropicClient{BaseURL: cfg.DeepSeekBaseURL, APIKey: cfg.DeepSeekAPIKey, Model: cfg.DeepSeekModel}
	}
	router := LLM.NewRouter(
		&LLM.OpenAIClient{BaseURL: cfg.OpenCodeBaseURL, APIKey: cfg.OpenCodeAPIKey, Model: cfg.OpenCodeModel},
		secondary,
	)
	cache := agentTool.NewRedisCache(svc.Repo.Redis)
	tools := newToolRegistry(cfg, cache)
	e := &Engine{Svc: svc, Prompt: verify.DefaultPrompt(), Workers: cfg.VerifyConcurrency,
		Queue: &verifyQueue{repo: svc.Repo}}
	tools.Auditor = e
	e.Loop = &verify.Loop{Router: router, Tools: tools, Model: cfg.OpenCodeModel,
		Prompt: e.Prompt, MaxTurns: 8, Logger: e, Timeout: 240 * time.Second}
	return e
}

// SetPublisher 注入事件发布器。
func (e *Engine) SetPublisher(p Publisher) { e.Publisher = p }

// Start 启动有界协程池；ctx 取消后优雅退出。
func (e *Engine) Start(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	e.cancel = cancel
	workers := e.Workers
	if workers < 1 {
		workers = 1
	}
	for i := 0; i < workers; i++ {
		e.wg.Add(1)
		go func() {
			defer e.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				default:
				}
				id, ok := e.Queue.Dequeue(ctx, 2*time.Second)
				if !ok {
					continue
				}
				e.process(ctx, id)
			}
		}()
	}
	slog.Info("核验协程池已启动", "workers", workers)
}

// Stop 等待协程退出。
func (e *Engine) Stop() {
	if e.cancel != nil {
		e.cancel()
	}
	e.wg.Wait()
}

// EnqueueVerify 实现 Enqueuer。
func (e *Engine) EnqueueVerify(ctx context.Context, taskIDs ...int64) error {
	for _, id := range taskIDs {
		if err := e.Queue.Enqueue(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// LogModelCall 实现 verify.CallLogger。
func (e *Engine) LogModelCall(ctx context.Context, rec verify.CallRecord) {
	taskID := rec.TaskID
	row := &repository.ModelCallLog{
		TraceID: "", AnnotationTaskID: &taskID, TurnIndex: rec.TurnIndex,
		Provider: rec.Provider, Model: rec.Model, Protocol: rec.Protocol,
		PromptVersion: e.Prompt.Version, ServerVersion: e.Svc.Cfg.ServerVersion,
		StatusCode: rec.StatusCode, TTFTMs: rec.Metrics.TTFTMs, TTAFTMs: rec.Metrics.TTAFTMs,
		TokensPerSec: ptrFloat(rec.Metrics.TokensPerSec), LatencyMs: rec.Metrics.DurationMs,
		TokensIn: rec.Metrics.Tokens.In, TokensCached: rec.Metrics.Tokens.Cached,
		TokensOut: rec.Metrics.Tokens.Out, ResponseDigest: rec.Digest, CreatedAt: time.Now().UTC(),
	}
	if rec.ErrorCode != "" {
		code := rec.ErrorCode
		row.ErrorCode = &code
	}
	if err := e.Svc.Repo.DB.WithContext(context.Background()).Create(row).Error; err != nil {
		slog.Debug("写 model_call_logs 失败", "err", err)
	}
}

// LogToolCall 实现 agentTool.Auditor。
func (e *Engine) LogToolCall(ctx context.Context, in agentTool.AuditEntry) {
	taskID, userID := taskIDFrom(ctx), userIDFrom(ctx)
	row := &repository.ToolCallLog{
		AnnotationTaskID: &taskID, UserID: &userID, Kind: in.Kind, Target: in.Target,
		Domain: in.Domain, FromCache: in.FromCache, ResultCount: in.ResultCount,
		CharsOut: in.CharsOut, LatencyMs: in.LatencyMs, CreatedAt: time.Now().UTC(),
	}
	if in.TargetHash != "" {
		hash := in.TargetHash
		row.TargetHash = &hash
	}
	if in.ErrorCode != "" {
		code := in.ErrorCode
		row.ErrorCode = &code
	}
	if in.RAGLevel != "" {
		lvl := in.RAGLevel
		row.RAGLevel = &lvl
	}
	row.PageID = in.PageID
	if err := e.Svc.Repo.DB.WithContext(context.Background()).Create(row).Error; err != nil {
		slog.Debug("写 tool_call_logs 失败", "err", err)
	}
}

func ptrFloat(v float64) *float64 {
	if v == 0 {
		return nil
	}
	return &v
}

var _ = enum.RigorFull
var _ = pricing.UnitPrice
var _ = msvcErrors.EInternal
var _ budget.Class
