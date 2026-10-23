// Package worker — the worker loop pulls item ids and runs the orchestrator.
package worker

import (
	"context"
	"log/slog"
	"math/rand"
	"sync"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/orchestrator"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/queue"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// Worker consumes items from Redis and processes them.
type Worker struct {
	DB           *store.DB
	Queue        *queue.Queue
	Orchestrator *orchestrator.Orchestrator
	Pool         *Pool
	Logger       *slog.Logger
	PollTimeout  time.Duration
	// SweepInterval is how often due retries are promoted. It also bounds how
	// late a retry can start; 1s keeps the 0.5s model backoff meaningful.
	SweepInterval time.Duration
	// Now and Jitter are seams for tests.
	Now    func() time.Time
	Jitter func(time.Duration) time.Duration
}

// Run starts n consumers and blocks until ctx is cancelled.
func (w *Worker) Run(ctx context.Context, n int) {
	if n < 1 {
		n = 1
	}
	if w.Now == nil {
		w.Now = func() time.Time { return time.Now() }
	}
	if w.Jitter == nil {
		w.Jitter = jitter
	}
	if w.SweepInterval <= 0 {
		w.SweepInterval = time.Second
	}
	// Recover items left in the processing list by a crashed worker.
	if moved, err := w.Queue.RequeueProcessing(ctx); err == nil && moved > 0 {
		w.Logger.Info("requeued in-flight items", "count", moved)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		w.sweep(ctx)
	}()

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for {
				if ctx.Err() != nil {
					return
				}
				itemID, err := w.Queue.Pop(ctx, w.PollTimeout)
				if err != nil {
					if ctx.Err() != nil {
						return
					}
					w.Logger.Error("queue pop failed", "err", err)
					time.Sleep(time.Second)
					continue
				}
				if itemID == 0 {
					continue
				}
				w.Pool.Do(func() {
					w.process(ctx, itemID)
				})
			}
		}(i)
	}
	wg.Wait()
}

// sweep promotes delayed retries whose backoff has elapsed.
func (w *Worker) sweep(ctx context.Context) {
	t := time.NewTicker(w.SweepInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n, err := w.Queue.PromoteDue(ctx, w.Now(), 100)
			if err != nil {
				w.Logger.Error("promote delayed retries failed", "err", err)
				continue
			}
			if n > 0 {
				w.Logger.Info("promoted delayed retries", "count", n)
			}
		}
	}
}

func (w *Worker) process(ctx context.Context, itemID int64) {
	err := w.Orchestrator.ProcessItem(ctx, itemID)
	if err != nil {
		w.Logger.Error("item processing failed", "item_id", itemID, "err", err)
	}
	w.scheduleRetry(ctx, itemID)
	_ = w.Queue.Ack(ctx, itemID)
}

// scheduleRetry queues the item again when the orchestrator parked it in
// retry_wait (04 §5.4). The delay comes from the error class and the number of
// automatic retries already spent.
func (w *Worker) scheduleRetry(ctx context.Context, itemID int64) {
	if w.DB == nil {
		return
	}
	it, err := w.DB.ItemByID(ctx, itemID)
	if err != nil || it.Status != enum.ItemRetryWait {
		return
	}
	delay := w.Jitter(RetryBackoff(it.LastErrorClass, it.RetryCount))
	if err := w.Queue.PushDelayed(ctx, itemID, delay); err != nil {
		w.Logger.Error("schedule retry failed", "item_id", itemID, "err", err)
		return
	}
	w.Logger.Info("retry scheduled", "item_id", itemID, "delay", delay.String(),
		"retry_count", it.RetryCount, "class", it.LastErrorClass)
}

// RetryBackoff returns the nominal delay before the next automatic attempt
// (04 §5.4, 09 §3.1). retryCount is the number of attempts already spent, so
// the first retry passes 1.
func RetryBackoff(class string, retryCount int) time.Duration {
	if retryCount < 1 {
		retryCount = 1
	}
	switch class {
	case "transient":
		delays := []time.Duration{2 * time.Second, 8 * time.Second, 30 * time.Second}
		return delays[min(retryCount, len(delays))-1]
	case "model":
		delays := []time.Duration{500 * time.Millisecond, 2 * time.Second}
		return delays[min(retryCount, len(delays))-1]
	default:
		return 0
	}
}

// jitter spreads transient retries by ±20% so a shared upstream failure does not
// produce a synchronized retry storm. Model retries are short and left exact.
func jitter(d time.Duration) time.Duration {
	if d <= 0 {
		return 0
	}
	spread := int64(d) / 5
	if spread <= 0 {
		return d
	}
	return d + time.Duration(rand.Int63n(2*spread+1)-spread)
}

// Pool bounds concurrent item processing (model concurrency in MVP is expressed
// here; search/fetch concurrency is bounded by the upstream client timeouts).
type Pool struct{ sem chan struct{} }

func NewPool(n int) *Pool {
	if n < 1 {
		n = 1
	}
	return &Pool{sem: make(chan struct{}, n)}
}

func (p *Pool) Do(fn func()) {
	p.sem <- struct{}{}
	defer func() { <-p.sem }()
	fn()
}
