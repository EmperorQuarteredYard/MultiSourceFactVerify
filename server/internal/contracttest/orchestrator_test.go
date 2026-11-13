// End-to-end tests for the verification chain (P5a) against a real database.
// The model and tools are deterministic stubs; storage, billing, and event
// emission are the production code paths.
package contracttest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/budget"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/item"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/pricing"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/prompt"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/model"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/orchestrator"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/queue"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/tools"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/worker"
)

// emptyClient returns a model response with no parseable body, for budget tests.
type emptyClient struct{ tokens int }

func (c emptyClient) Complete(ctx context.Context, req *model.Request) (*model.Response, error) {
	return &model.Response{Text: "", Usage: model.Usage{InputTokens: c.tokens, OutputTokens: 1}, Provider: "stub"}, nil
}
func (c emptyClient) Name() string     { return "stub" }
func (c emptyClient) Model() string    { return "stub-model" }
func (c emptyClient) Protocol() string { return "stub" }

func newOrch(env *Env, client model.Client, limits budget.Limits) *orchestrator.Orchestrator {
	stub := tools.NewStubTools()
	return orchestrator.New(orchestrator.Options{
		DB:          env.DB,
		Bus:         env.Bus,
		Router:      model.NewRouter(client, nil),
		Tools:       stub,
		Fetcher:     stub,
		Blocks:      prompt.DefaultBlocks(),
		Limits:      limits,
		Prices:      pricing.Default(),
		ItemTimeout: 20 * time.Second,
	})
}

// seedOneItem creates a user, task, and queued item, returning the item.
func seedOneItem(t *testing.T, env *Env, credits int) *store.Item {
	t.Helper()
	return seedItemWith(t, env, credits, enum.RigorFull, 0, enum.ItemQueued)
}

// seedItemWith is the parameterised form: the billing fixtures pin rigor and
// attempt, so the seed must follow the fixture rather than hardcode "full/0".
func seedItemWith(t *testing.T, env *Env, credits int, rigor string, attempt int, status string) *store.Item {
	t.Helper()
	ctx := context.Background()
	u := &store.User{
		PublicID: "u_orch", Email: "orch@example.com", PasswordHash: "x",
		Authority: enum.AuthorityCobuilder, Status: enum.UserActive,
		CreditBalance: credits, RegisteredVia: enum.ViaPublic,
	}
	if err := env.DB.CreateUser(ctx, u); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	task := &store.Task{
		PublicID: "t_orch", UserID: u.ID, Source: enum.SourcePage, ExternalTaskID: "208272",
		Status: enum.TaskRunning, Rigor: rigor, PromptVersion: "pv_test",
	}
	if err := env.DB.CreateTask(ctx, task); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	it := &store.Item{
		PublicID: "it_orch_1", UserID: u.ID, TaskID: task.ID, FactID: "N0021", Attempt: attempt, RowSeq: 1,
		ClaimText: "公司于 1999 年成立于深圳", Workflow: "pending", Status: status,
		PromptVersion: "pv_test", Rigor: rigor, Version: 1,
	}
	if err := env.DB.CreateItem(ctx, it); err != nil {
		t.Fatalf("seed item: %v", err)
	}
	return it
}

// TestVerificationChainReady charges on success and assembles the explanation
// from argument text while keeping argument out of the client projection (B5).
func TestVerificationChainReady(t *testing.T) {
	env := Start(t)
	it := seedOneItem(t, env, 100)
	orch := newOrch(env, model.NewStubClient(""), budget.DefaultLimits())

	if err := orch.ProcessItem(context.Background(), it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}

	fresh, err := env.DB.ItemByID(context.Background(), it.ID)
	if err != nil {
		t.Fatalf("load item: %v", err)
	}
	if fresh.Status != enum.ItemReady {
		t.Fatalf("status = %q, want ready", fresh.Status)
	}
	if fresh.AdoptionStatus != enum.Rewrite {
		t.Errorf("adoption_status = %q, want rewrite", fresh.AdoptionStatus)
	}
	if fresh.Explanation == "" {
		t.Error("explanation is empty")
	}
	for _, want := range []string{"该陈述基本正确", "成立于 2001 年", "故成立时间需改写", "综上所述"} {
		if !strings.Contains(fresh.Explanation, want) {
			t.Errorf("explanation %q does not contain %q", fresh.Explanation, want)
		}
	}

	balance, _ := env.DB.Balance(context.Background(), fresh.UserID)
	if want := 100 - pricing.Default().Full; balance != want {
		t.Errorf("balance = %d, want %d", balance, want)
	}
	var records int
	if err := env.DB.QueryRowContext(context.Background(),
		`SELECT COUNT(1) FROM consume_records WHERE item_id = ?`, it.ID).Scan(&records); err != nil {
		t.Fatalf("count consume records: %v", err)
	}
	if records != 1 {
		t.Errorf("consume_records = %d, want 1", records)
	}

	evidence, err := env.DB.ListEvidence(context.Background(), it.ID)
	if err != nil {
		t.Fatalf("list evidence: %v", err)
	}
	if len(evidence) != 1 {
		t.Fatalf("evidence rows = %d, want 1", len(evidence))
	}
	if evidence[0].Argument == "" {
		t.Error("evidence argument was not persisted; it is required to rebuild the explanation")
	}
	if evidence[0].ContentID != "ct_1_01" {
		t.Errorf("content_id = %q, want ct_1_01", evidence[0].ContentID)
	}
	if evidence[0].AuthorityBasis != enum.BasisModel {
		t.Errorf("authority_basis = %q, want model", evidence[0].AuthorityBasis)
	}

	// B5 boundary: the client projection must not carry argument.
	var ill item.Illusion
	if err := json.Unmarshal([]byte(fresh.IllusionJSON), &ill); err != nil {
		t.Fatalf("unmarshal illusion: %v", err)
	}
	view := item.ProjectIllusion(&ill)
	if view == nil || len(view.Content) == 0 || len(view.Content[0].VerificationNote.Content) == 0 {
		t.Fatal("projected illusion lost its evidence")
	}
	projected, err := json.Marshal(view)
	if err != nil {
		t.Fatalf("marshal projection: %v", err)
	}
	if strings.Contains(string(projected), `"argument"`) {
		t.Errorf("client projection leaks argument: %s", projected)
	}
}

// TestVerificationBlockedOnInsufficientCredits: no model call, item blocked,
// task paused (09 §4 / 04 §8).
func TestVerificationBlockedOnInsufficientCredits(t *testing.T) {
	env := Start(t)
	it := seedOneItem(t, env, pricing.Default().Full-1)
	orch := newOrch(env, countingClient{t: t}, budget.DefaultLimits())

	if err := orch.ProcessItem(context.Background(), it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}
	fresh, _ := env.DB.ItemByID(context.Background(), it.ID)
	if fresh.Status != enum.ItemBlocked {
		t.Fatalf("status = %q, want blocked", fresh.Status)
	}
	if fresh.LastErrorCode != "E_QUOTA_EXCEEDED" {
		t.Errorf("last_error_code = %q, want E_QUOTA_EXCEEDED", fresh.LastErrorCode)
	}
	task, _ := env.DB.TaskByID(context.Background(), fresh.TaskID)
	if task.Status != enum.TaskPaused {
		t.Errorf("task status = %q, want paused", task.Status)
	}
	var records int
	_ = env.DB.QueryRowContext(context.Background(), `SELECT COUNT(1) FROM consume_records`).Scan(&records)
	if records != 0 {
		t.Errorf("consume_records = %d, want 0", records)
	}
}

// TestRetryDoesNotChargeTwice: reprocessing a ready item's same attempt must not
// bill twice (09 §3.3).
func TestRetryDoesNotChargeTwice(t *testing.T) {
	env := Start(t)
	it := seedOneItem(t, env, 100)
	ctx := context.Background()
	orch := newOrch(env, model.NewStubClient(""), budget.DefaultLimits())

	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("first ProcessItem: %v", err)
	}
	// Simulate the manual retry path re-queuing the same row.
	if _, err := env.DB.ExecContext(ctx, `UPDATE items SET status = 'queued' WHERE id = ?`, it.ID); err != nil {
		t.Fatalf("requeue: %v", err)
	}
	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("second ProcessItem: %v", err)
	}

	balance, _ := env.DB.Balance(ctx, it.UserID)
	if want := 100 - pricing.Default().Full; balance != want {
		t.Errorf("balance after retry = %d, want %d", balance, want)
	}
	var records int
	_ = env.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM consume_records WHERE item_id = ?`, it.ID).Scan(&records)
	if records != 1 {
		t.Errorf("consume_records = %d, want 1", records)
	}
}

// TestBudgetExhaustedIsNotCharged: token cap with no usable result → failed,
// budget_exhausted = 1, no charge (04 §4.2).
func TestBudgetExhaustedIsNotCharged(t *testing.T) {
	env := Start(t)
	it := seedOneItem(t, env, 100)
	ctx := context.Background()
	limits := budget.DefaultLimits()
	limits.MaxTokens = 100
	orch := newOrch(env, emptyClient{tokens: 500}, limits)

	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}
	fresh, _ := env.DB.ItemByID(ctx, it.ID)
	if fresh.Status != enum.ItemFailed {
		t.Fatalf("status = %q, want failed", fresh.Status)
	}
	if !fresh.BudgetExhausted {
		t.Error("budget_exhausted = false, want true")
	}
	if fresh.LastErrorCode != "E_BUDGET_EXHAUSTED" {
		t.Errorf("last_error_code = %q, want E_BUDGET_EXHAUSTED", fresh.LastErrorCode)
	}
	balance, _ := env.DB.Balance(ctx, it.UserID)
	if balance != 100 {
		t.Errorf("balance = %d, want 100 (not charged)", balance)
	}
	var records int
	_ = env.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM consume_records`).Scan(&records)
	if records != 0 {
		t.Errorf("consume_records = %d, want 0", records)
	}
}

// TestParseQualityDefectIsAccepted: a missing raw_key_text is a quality defect,
// not a failure — the item is still ready and charged (04 §4.4).
func TestParseQualityDefectIsAccepted(t *testing.T) {
	env := Start(t)
	it := seedOneItem(t, env, 100)
	ctx := context.Background()
	orch := newOrch(env, model.NewStubClient("missing_anchor"), budget.DefaultLimits())

	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}
	fresh, _ := env.DB.ItemByID(ctx, it.ID)
	if fresh.Status != enum.ItemReady {
		t.Fatalf("status = %q, want ready (quality defect must not fail the item)", fresh.Status)
	}
}

// countingClient fails the test if the orchestrator reaches the model, which is
// how "insufficient credits makes no model call" is proven.
type countingClient struct{ t *testing.T }

func (c countingClient) Complete(ctx context.Context, req *model.Request) (*model.Response, error) {
	c.t.Error("model was called although the balance could not cover the item")
	return nil, errors.New("unexpected model call")
}
func (c countingClient) Name() string     { return "counting" }
func (c countingClient) Model() string    { return "counting" }
func (c countingClient) Protocol() string { return "stub" }

// transientClient always fails with a transient transport error, driving the
// automatic retry loop to its cap.
type transientClient struct{ calls int }

func (c *transientClient) Complete(ctx context.Context, req *model.Request) (*model.Response, error) {
	c.calls++
	return nil, &model.TransportError{Code: "E_TIMEOUT", Err: errors.New("upstream timeout")}
}
func (c *transientClient) Name() string     { return "stub" }
func (c *transientClient) Model() string    { return "stub-model" }
func (c *transientClient) Protocol() string { return "stub" }

// TestAutoRetryLoopReachesFailed proves that retry_wait items are actually
// re-queued and that transient failures stop after the configured cap (04 §5.4,
// 09 §3.1). Before the delayed queue existed, retry_wait items were never
// picked up again.
func TestAutoRetryLoopReachesFailed(t *testing.T) {
	env := Start(t)
	it := seedOneItem(t, env, 100)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	client := &transientClient{}
	orch := newOrch(env, client, budget.DefaultLimits())
	w := &worker.Worker{
		DB:            env.DB,
		Queue:         queue.New(env.Redis),
		Orchestrator:  orch,
		Pool:          worker.NewPool(1),
		Logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		PollTimeout:   time.Second,
		SweepInterval: 10 * time.Millisecond,
		Jitter:        func(d time.Duration) time.Duration { return 0 },
	}
	if err := w.Queue.Push(ctx, it.ID); err != nil {
		t.Fatalf("push: %v", err)
	}
	go w.Run(ctx, 1)

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		fresh, err := env.DB.ItemByID(context.Background(), it.ID)
		if err != nil {
			t.Fatalf("load item: %v", err)
		}
		if fresh.Status == enum.ItemFailed {
			cancel()
			if client.calls != 1+3 {
				t.Errorf("model calls = %d, want 4 (initial + 3 transient retries)", client.calls)
			}
			if fresh.RetryCount != 3 {
				t.Errorf("retry_count = %d, want 3", fresh.RetryCount)
			}
			if fresh.LastErrorCode != "E_TIMEOUT" {
				t.Errorf("last_error_code = %q, want E_TIMEOUT", fresh.LastErrorCode)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	fresh, _ := env.DB.ItemByID(context.Background(), it.ID)
	t.Fatalf("item did not reach failed; status = %q, retry_count = %d, calls = %d",
		fresh.Status, fresh.RetryCount, client.calls)
}
