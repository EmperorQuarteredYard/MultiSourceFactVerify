package contracttest

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msfv/internal/config"
	"msfv/internal/contracts"
	"msfv/internal/controller"
	"msfv/internal/repository"
	"msfv/internal/testcase"
	"msfv/internal/teststack"
)

type env struct {
	baseURL string
	client  *http.Client
	repo    *repository.Repository
}

type response struct {
	status int
	body   map[string]any
	raw    []byte
}

var testEnv *env

func TestMain(m *testing.M) {
	ctx := context.Background()
	stack, err := teststack.Start(ctx, "contract")
	if err != nil {
		fmt.Fprintf(os.Stderr, "contracttest: 跳过（%v）\n", err)
		os.Exit(m.Run())
	}
	if err := repository.Migrate(ctx, stack.DSN, filepath.Join("..", "..", "migrations")); err != nil {
		fmt.Fprintf(os.Stderr, "contracttest: 迁移失败: %v\n", err)
		stack.Close()
		os.Exit(1)
	}
	repo, err := repository.Open(ctx, stack.DSN, stack.RedisURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "contracttest: 连接失败: %v\n", err)
		stack.Close()
		os.Exit(1)
	}
	cfg := &config.Config{
		Env: "test", DatabaseURL: stack.DSN, RedisURL: stack.RedisURL,
		JWTSecret: "test-secret", ServerVersion: "test",
		AccessTTL: 15 * time.Minute, RefreshTTL: 30 * 24 * time.Hour,
		MaxManualRetry: 3, RetryQuotaRatio: 0.5, RetryQuotaBase: 10, RetryQuotaDays: 3,
	}
	srv := httptest.NewServer(controller.NewEngine(cfg, repo))
	testEnv = &env{baseURL: srv.URL, client: srv.Client(), repo: repo}
	code := m.Run()
	srv.Close()
	_ = repo.Close()
	stack.Close()
	os.Exit(code)
}

func requireEnv(t *testing.T) *env {
	t.Helper()
	if testEnv == nil {
		t.Skip("测试栈不可用：Docker 未启动或 MSFV_TEST_STACK=off")
	}
	return testEnv
}

// runContracts 执行一个目录下的全部契约样本。
func runContracts(t *testing.T, dir string) {
	e := requireEnv(t)
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("目录 %s 下没有契约样本", dir)
	}
	for _, f := range files {
		f := f
		t.Run(strings.TrimSuffix(filepath.Base(f), ".json"), func(t *testing.T) {
			var c Contract
			if err := testcase.Load(f, &c); err != nil {
				t.Fatalf("加载契约: %v", err)
			}
			if c.ID == "" || c.Doc == "" {
				t.Fatalf("契约 %s 缺少 id 或 doc", f)
			}
			if c.Seed != nil {
				if err := applySeed(e.repo, c.Seed); err != nil {
					t.Fatalf("种子数据失败: %v", err)
				}
			}
			vars := map[string]string{"BASE_URL": e.baseURL}
			for _, step := range c.Setup {
				resp, err := e.do(t, &step, vars)
				if err != nil {
					t.Fatalf("setup 失败: %v", err)
				}
				if resp.status < 200 || resp.status >= 300 {
					t.Fatalf("setup 状态 %d: %s", resp.status, resp.raw)
				}
				for k, p := range step.Store {
					v, err := lookup(resp.body, p)
					if err != nil {
						t.Fatalf("store %s: %v", k, err)
					}
					vars[k] = v
				}
			}
			if c.Seed != nil && (len(c.Seed.Results) > 0 || len(c.Seed.RetryUsage) > 0 || len(c.Seed.ConsumeRows) > 0 || len(c.Seed.APIKeys) > 0 || len(c.Seed.ToolCalls) > 0 || len(c.Seed.ModelCalls) > 0 || len(c.Seed.CostLogs) > 0) {
				if err := applySeedResults(e.repo, c.Seed); err != nil {
					t.Fatalf("结果种子失败: %v", err)
				}
			}
			for _, step := range c.AfterSeed {
				if _, err := e.do(t, &step, vars); err != nil {
					t.Fatalf("after_seed 失败: %v", err)
				}
			}
			resp, err := e.do(t, &c.Request, vars)
			if err != nil {
				t.Fatalf("请求失败: %v", err)
			}
			if resp.status != c.Expected.Status {
				t.Fatalf("状态码 %d，期望 %d；响应: %s", resp.status, c.Expected.Status, resp.raw)
			}
			if err := contracts.Match("$.body", c.Expected.Body, resp.body); err != nil {
				t.Fatalf("契约 %s 失败: %v\n实际响应: %s", c.ID, err, resp.raw)
			}
		})
	}
}
