// Package enginetest 验证核验协程池的端到端链路（假模型通道 + 临时 PG/Redis）。
package enginetest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"msfv/internal/config"
	"msfv/internal/domain/enum"
	"msfv/internal/repository"
	"msfv/internal/service"
	"msfv/internal/teststack"
	"msfv/internal/utils"
)

const fakeModelJSON = `{"adoption_status":"采纳","rewritten_claim":"","illusion":{"head":"陈述正确。","content":[{"fact_point":"测试点","verification_note":{"head":"关于测试点","content":[{"link":"https://example.gov.cn/a","argument":"官网确认陈述正确","raw_key_text":["2001"],"authority":true}],"tail":""}}],"tail":""}}`

func TestEngineEndToEnd(t *testing.T) {
	ctx := context.Background()
	stack, err := teststack.Start(ctx, "engine")
	if err != nil {
		t.Skipf("测试栈不可用: %v", err)
	}
	defer stack.Close()
	if err := repository.Migrate(ctx, stack.DSN, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatalf("迁移: %v", err)
	}
	repo, err := repository.Open(ctx, stack.DSN, stack.RedisURL)
	if err != nil {
		t.Fatalf("连接: %v", err)
	}
	defer repo.Close()

	var calls int32
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", fakeModelJSON)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":100,\"completion_tokens\":50}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer llm.Close()

	cfg := &config.Config{
		Env: "test", DatabaseURL: stack.DSN, RedisURL: stack.RedisURL, JWTSecret: "s",
		OpenCodeBaseURL: llm.URL, OpenCodeAPIKey: "k", OpenCodeModel: "test-model",
		AccessTTL: time.Minute, RefreshTTL: time.Hour, MaxManualRetry: 3,
		RetryQuotaRatio: 0.5, RetryQuotaBase: 10, RetryQuotaDays: 3, VerifyConcurrency: 1,
		ToolSearchPrice: 0.005, ToolFetchPrice: 0.005,
	}
	svc := service.New(cfg, repo)
	proc := service.NewEngine(svc)
	svc.SetEnqueuer(proc)

	user, batch, task := seedTask(t, repo, 10)
	proc.Start(ctx)
	defer proc.Stop()
	if err := proc.EnqueueVerify(ctx, task.ID); err != nil {
		t.Fatalf("入队: %v", err)
	}

	waitStatus(t, repo, task.ID, "confirm_queued", 15*time.Second)

	// 结果与证据
	res, err := repo.Results().Current(ctx, task.ID)
	if err != nil {
		t.Fatalf("读取结果: %v", err)
	}
	if res.AdoptionStatus == nil || *res.AdoptionStatus != enum.Adopt {
		t.Fatalf("adoption = %v", res.AdoptionStatus)
	}
	if !strings.Contains(res.Explanation, "官网确认陈述正确") {
		t.Fatalf("explanation 未拼装 argument: %q", res.Explanation)
	}
	ev, _ := repo.Evidence().ByResult(ctx, res.ID)
	if len(ev) != 1 || ev[0].ContentID != "ct_1_01" || !ev[0].Authority {
		t.Fatalf("证据错误: %+v", ev)
	}

	// 扣费
	u, _ := repo.Users().ByID(ctx, user.ID)
	if u.CreditBalance != 5 {
		t.Fatalf("余额 = %d，期望 5", u.CreditBalance)
	}
	var consume, ledger, modelLogs, costLogs int64
	repo.DB.Model(&repository.ConsumeRecord{}).Where("annotation_task_id = ?", task.ID).Count(&consume)
	repo.DB.Model(&repository.CreditLedger{}).Where("user_id = ? AND type = 'consume'", user.ID).Count(&ledger)
	repo.DB.Model(&repository.ModelCallLog{}).Where("annotation_task_id = ?", task.ID).Count(&modelLogs)
	repo.DB.Model(&repository.TaskCostLog{}).Where("annotation_task_id = ?", task.ID).Count(&costLogs)
	if consume != 1 || ledger != 1 || modelLogs < 1 || costLogs != 1 {
		t.Fatalf("流水/日志错误: consume=%d ledger=%d model=%d cost=%d", consume, ledger, modelLogs, costLogs)
	}
	var mlog repository.ModelCallLog
	repo.DB.Where("annotation_task_id = ?", task.ID).First(&mlog)
	if mlog.TTFTMs == nil {
		t.Fatal("首轮应记录 ttft_ms")
	}
	if atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("模型调用次数 = %d", calls)
	}

	_ = batch
}

func TestEngineInsufficientCreditsBlocks(t *testing.T) {
	ctx := context.Background()
	stack, err := teststack.Start(ctx, "engine")
	if err != nil {
		t.Skipf("测试栈不可用: %v", err)
	}
	defer stack.Close()
	if err := repository.Migrate(ctx, stack.DSN, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatalf("迁移: %v", err)
	}
	repo, err := repository.Open(ctx, stack.DSN, stack.RedisURL)
	if err != nil {
		t.Fatalf("连接: %v", err)
	}
	defer repo.Close()
	var calls int32
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer llm.Close()
	cfg := &config.Config{Env: "test", DatabaseURL: stack.DSN, RedisURL: stack.RedisURL, JWTSecret: "s",
		OpenCodeBaseURL: llm.URL, OpenCodeAPIKey: "k", OpenCodeModel: "m", VerifyConcurrency: 1,
		MaxManualRetry: 3, RetryQuotaRatio: 0.5, RetryQuotaBase: 10, RetryQuotaDays: 3}
	svc := service.New(cfg, repo)
	proc := service.NewEngine(svc)
	svc.SetEnqueuer(proc)
	_, batch, task := seedTask(t, repo, 0)
	proc.Start(ctx)
	defer proc.Stop()
	_ = proc.EnqueueVerify(ctx, task.ID)
	waitStatus(t, repo, task.ID, "verify_blocked", 10*time.Second)
	b, _ := repo.Batches().ByBatchID(ctx, batch.OwnerID, batch.BatchID)
	if b.Stage != enum.BatchPaused {
		t.Fatalf("批次阶段 = %s，期望 paused", b.Stage)
	}
	if atomic.LoadInt32(&calls) != 0 {
		t.Fatalf("余额不足时不应调用模型，实际 %d", calls)
	}
}

func seedTask(t *testing.T, repo *repository.Repository, credits int64) (*repository.User, *repository.AnnotationBatch, *repository.AnnotationTask) {
	t.Helper()
	ctx := context.Background()
	now := utils.RealClock{}.Now()
	user := &repository.User{
		PublicID: utils.PublicID("u", 6), Email: fmt.Sprintf("%s@example.com", utils.RandomString(8)),
		PasswordHash: "x", Authority: enum.AuthorityBasic, Role: enum.RoleUser, Status: enum.StatusActive,
		CreditBalance: credits, RegisteredVia: enum.RegisteredViaPublic, DefaultRigor: enum.RigorFull,
		LowCreditAlertEnabled: true, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.Users().Create(ctx, user); err != nil {
		t.Fatalf("建用户: %v", err)
	}
	batch := &repository.AnnotationBatch{
		OwnerID: user.ID, PublicID: utils.PublicID("b", 8), BatchID: "eb1", BatchName: "引擎批次",
		Stage: enum.BatchRunning, Rigor: enum.RigorFull, QueueLength: 20, PreloadSize: 3,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.Batches().Create(ctx, batch); err != nil {
		t.Fatalf("建批次: %v", err)
	}
	task := &repository.AnnotationTask{
		PublicID: utils.PublicID("at", 10), OwnerID: user.ID, BatchID: batch.BatchID,
		FactID: "N0001", TaskText: "公司成立于 2001 年", Stage: enum.StageVerify, Status: "verify_queued",
		Workflow: "pending", PromptVersion: "pv_default", CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.Tasks().Create(ctx, task); err != nil {
		t.Fatalf("建任务: %v", err)
	}
	return user, batch, task
}

func waitStatus(t *testing.T, repo *repository.Repository, taskID int64, want string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		task, err := repo.Tasks().ByID(context.Background(), taskID)
		if err == nil && task.Status == want {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	task, _ := repo.Tasks().ByID(context.Background(), taskID)
	status := ""
	if task != nil {
		status = task.Status
	}
	t.Fatalf("等待状态 %s 超时，当前 %s", want, status)
}

var _ = os.Getenv
var _ = json.Marshal
