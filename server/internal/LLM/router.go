package LLM

import (
	"context"
	"sync"
	"time"

	"msfv/internal/msvcErrors"
)

// Router 负责主 / 备通道路由与熔断（D07：熔断自动切，额度切换需人工）。
type Router struct {
	Primary      Client
	Secondary    Client
	Threshold    int
	OpenDuration time.Duration
	Now          NowFunc

	mu        sync.Mutex
	failures  int
	openUntil time.Time
}

// NewRouter 构造路由。
func NewRouter(primary, secondary Client) *Router {
	return &Router{Primary: primary, Secondary: secondary, Threshold: 10, OpenDuration: 60 * time.Second}
}

func (r *Router) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Router) open() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.now().Before(r.openUntil)
}

func (r *Router) record(err error) {
	if err == nil {
		r.mu.Lock()
		r.failures = 0
		r.mu.Unlock()
		return
	}
	if e, ok := msvcErrors.As(err); ok && e.Class != msvcErrors.ClassTransient {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failures++
	if r.failures >= r.Threshold {
		r.openUntil = r.now().Add(r.OpenDuration)
		r.failures = 0
	}
}

// Stream 选择通道并执行流式请求；返回实际使用的客户端。
func (r *Router) Stream(ctx context.Context, req Request, turnIndex int) (Response, Client, error) {
	client := r.Primary
	if r.open() && r.Secondary != nil {
		client = r.Secondary
	}
	resp, err := client.Stream(ctx, req, turnIndex)
	r.record(err)
	return resp, client, err
}

// FallbackActive 报告当前是否由备用通道承载。
func (r *Router) FallbackActive() bool { return r.open() }
