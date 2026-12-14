package contracttest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"msfv/internal/config"
	"msfv/internal/controller"
	"msfv/internal/repository/cache"
)

func TestRateLimiterSlidingWindow(t *testing.T) {
	e := requireEnv(t)
	ctx := context.Background()
	lim := cache.NewRateLimiter(e.repo.Redis)
	key := "rl:test:" + time.Now().UTC().Format("20060102150405.000000000")
	t.Cleanup(func() { _ = e.repo.Redis.Del(ctx, key).Err() })

	for i := 0; i < 3; i++ {
		allowed, _, err := lim.Allow(ctx, key, 3, time.Minute)
		if err != nil {
			t.Fatalf("Allow #%d: %v", i+1, err)
		}
		if !allowed {
			t.Fatalf("第 %d 次应放行", i+1)
		}
	}
	allowed, retry, err := lim.Allow(ctx, key, 3, time.Minute)
	if err != nil {
		t.Fatalf("Allow 超限: %v", err)
	}
	if allowed {
		t.Fatal("第 4 次应被限流")
	}
	if retry <= 0 || retry > time.Minute {
		t.Fatalf("Retry-After 异常：%v", retry)
	}
}

func TestAuthRateLimitHTTP(t *testing.T) {
	e := requireEnv(t)
	cfg := &config.Config{
		Env: "test", JWTSecret: "test", ServerVersion: "test",
		AccessTTL: time.Minute, RefreshTTL: time.Hour,
		AuthRateLimitWindow: time.Minute, AuthRateLimitAccount: 2, AuthRateLimitIP: 1000,
	}
	srv := httptest.NewServer(controller.NewEngine(cfg, e.repo))
	defer srv.Close()

	ctx := context.Background()
	t.Cleanup(func() {
		keys, _ := e.repo.Redis.Keys(ctx, "rl:auth:*").Result()
		if len(keys) > 0 {
			_ = e.repo.Redis.Del(ctx, keys...).Err()
		}
	})

	email := fmt.Sprintf("rl-%d@example.com", time.Now().UnixNano())
	post := func() *http.Response {
		body := strings.NewReader(`{"email":"` + email + `","password":"Passw0rd!"}`)
		req, err := http.NewRequest("POST", srv.URL+"/api/v1/auth/login", body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	for i := 0; i < 2; i++ {
		resp := post()
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("第 %d 次应返回 401，实际 %d", i+1, resp.StatusCode)
		}
	}
	resp := post()
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("第 3 次应返回 429，实际 %d", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("429 缺少 Retry-After")
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out["code"] != "E_RATE_LIMIT" {
		t.Fatalf("错误码 = %v", out["code"])
	}
}
