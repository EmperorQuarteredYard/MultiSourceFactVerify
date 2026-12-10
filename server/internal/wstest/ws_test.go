// Package wstest 验证 WS 网关：hello 鉴权、ping、task.submit、task.review。
package wstest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"msfv/internal/config"
	"msfv/internal/controller"
	"msfv/internal/domain/enum"
	"msfv/internal/repository"
	"msfv/internal/service"
	"msfv/internal/teststack"
	"msfv/internal/utils"
)

func TestWebSocketHelloSubmitReview(t *testing.T) {
	ctx := context.Background()
	stack, err := teststack.Start(ctx, "ws")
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

	cfg := &config.Config{Env: "test", DatabaseURL: stack.DSN, RedisURL: stack.RedisURL,
		JWTSecret: "s", AccessTTL: time.Minute, RefreshTTL: time.Hour, VerifyConcurrency: 1,
		MaxManualRetry: 3, RetryQuotaRatio: 0.5, RetryQuotaBase: 10, RetryQuotaDays: 3}
	svc := service.New(cfg, repo)
	hub := service.NewEventHub(repo)
	srv := httptest.NewServer(controller.NewEngineWithHub(cfg, repo, svc, hub))
	defer srv.Close()

	user, rawKey := seedUserKey(t, repo)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("拨号: %v", err)
	}
	defer conn.CloseNow()
	readCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	send := func(v any) {
		raw, _ := json.Marshal(v)
		if err := conn.Write(readCtx, websocket.MessageText, raw); err != nil {
			t.Fatalf("写: %v", err)
		}
	}
	send(map[string]any{"v": 1, "type": "hello", "payload": map[string]any{
		"app_key": rawKey, "client_version": "test", "last_event_id": 0}})
	ack := readType(t, readCtx, conn, "hello_ack")
	if ack["payload"].(map[string]any)["user_id"] != user.PublicID {
		t.Fatalf("hello_ack 用户错误: %v", ack)
	}

	send(map[string]any{"v": 1, "type": "ping", "payload": map[string]any{"ts": 1}})
	readType(t, readCtx, conn, "pong")

	send(map[string]any{"v": 1, "type": "task.submit", "payload": map[string]any{
		"client_msg_id": "cm_1",
		"annotation_tasks": []map[string]any{{
			"batch_id": "wsb1", "batch_name": "WS 批次", "fact_id": "N0001",
			"task_text": "公司成立于 2001 年", "rigor": "full",
		}},
	}})
	created := readType(t, readCtx, conn, "task.created")
	task := created["payload"].(map[string]any)["task"].(map[string]any)
	taskID := task["task_id"].(string)
	if task["status"] != "verify_queued" {
		t.Fatalf("task.created 状态错误: %v", task)
	}

	send(map[string]any{"v": 1, "type": "task.review", "payload": map[string]any{
		"task_id": taskID, "action": "confirm", "external_action": "continue"}})
	updated := readType(t, readCtx, conn, "task.updated")
	if updated["payload"].(map[string]any)["status"] != "finish" {
		t.Fatalf("task.updated 状态错误: %v", updated)
	}

	row, err := repo.Tasks().ByPublicID(ctx, taskID)
	if err != nil || row.Status != "finish" {
		t.Fatalf("库内状态未落 finish: %+v %v", row, err)
	}
}

func seedUserKey(t *testing.T, repo *repository.Repository) (*repository.User, string) {
	t.Helper()
	ctx := context.Background()
	now := utils.RealClock{}.Now()
	user := &repository.User{
		PublicID: utils.PublicID("u", 6), Email: utils.RandomString(8) + "@example.com",
		PasswordHash: "x", Authority: enum.AuthorityCobuilder, Role: enum.RoleUser,
		Status: enum.StatusActive, CreditBalance: 10, RegisteredVia: enum.RegisteredViaPublic,
		DefaultRigor: enum.RigorFull, LowCreditAlertEnabled: true, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.Users().Create(ctx, user); err != nil {
		t.Fatalf("建用户: %v", err)
	}
	raw := "ak_live_" + utils.RandomString(32)
	sum := sha256.Sum256([]byte(raw))
	key := &repository.APIKey{
		UserID: user.ID, PublicID: utils.PublicID("k", 6), KeyPrefix: raw[:12],
		KeyHash: hex.EncodeToString(sum[:]), Status: "active", CreatedAt: now,
	}
	if err := repo.APIKeys().Create(ctx, key); err != nil {
		t.Fatalf("建 Key: %v", err)
	}
	return user, raw
}

func readType(t *testing.T, ctx context.Context, conn *websocket.Conn, want string) map[string]any {
	t.Helper()
	for i := 0; i < 10; i++ {
		_, raw, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("读（期望 %s）: %v", want, err)
		}
		var env map[string]any
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatalf("解析: %v", err)
		}
		if env["type"] == want {
			return env
		}
	}
	t.Fatalf("未收到 %s", want)
	return nil
}

var _ = fmt.Sprintf
