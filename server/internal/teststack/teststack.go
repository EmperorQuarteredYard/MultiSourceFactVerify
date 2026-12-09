// Package teststack 为集成测试提供临时 PostgreSQL(pgvector) + Redis。
//
// 变量优先级（docs/design/08 §2.2）：
//   - 显式 MSFV_CONTRACT_DSN / MSFV_CONTRACT_REDIS_URL（live 用 MSFV_LIVE_*）→ 不起容器；
//   - MSFV_TEST_STACK=off → 强制跳过；
//   - Docker 未启动 → 跳过。
//
// contracttest 与 livetest 各自起一套栈：两者都会 TRUNCATE / FLUSHDB。
package teststack

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"msfv/internal/utils"
)

// ErrDisabled 表示测试栈不可用，调用方应 skip。
var ErrDisabled = errors.New("teststack: 已禁用或 Docker 不可用")

// Stack 是一套临时依赖的地址。
type Stack struct {
	DSN      string
	RedisURL string
	names    []string
}

// Start 启动（或复用显式配置的）测试依赖。
func Start(ctx context.Context, suite string) (*Stack, error) {
	if strings.EqualFold(os.Getenv("MSFV_TEST_STACK"), "off") {
		return nil, ErrDisabled
	}
	prefix := strings.ToUpper(suite)
	if dsn := os.Getenv("MSFV_" + prefix + "_DSN"); dsn != "" {
		return &Stack{
			DSN:      dsn,
			RedisURL: os.Getenv("MSFV_" + prefix + "_REDIS_URL"),
		}, nil
	}
	if err := exec.CommandContext(ctx, "docker", "info").Run(); err != nil {
		return nil, ErrDisabled
	}

	suffix := utils.RandomString(6)
	pgName := "msfv-test-" + suite + "-pg-" + strings.ToLower(suffix)
	redisName := "msfv-test-" + suite + "-redis-" + strings.ToLower(suffix)
	st := &Stack{names: []string{pgName, redisName}}

	pgPort, err := runContainer(ctx, pgName,
		"-e", "POSTGRES_USER=msfv", "-e", "POSTGRES_PASSWORD=msfv", "-e", "POSTGRES_DB=msfv",
		"-p", "127.0.0.1::5432", "pgvector/pgvector:pg17")
	if err != nil {
		st.Close()
		return nil, fmt.Errorf("teststack: 启动 postgres 失败: %w", err)
	}
	if err := waitFor(ctx, 90*time.Second, func() bool {
		return exec.CommandContext(ctx, "docker", "exec", pgName, "pg_isready", "-U", "msfv", "-d", "msfv").Run() == nil
	}); err != nil {
		st.Close()
		return nil, fmt.Errorf("teststack: postgres 未就绪: %w", err)
	}

	redisPort, err := runContainer(ctx, redisName, "-p", "127.0.0.1::6379", "redis:7")
	if err != nil {
		st.Close()
		return nil, fmt.Errorf("teststack: 启动 redis 失败: %w", err)
	}
	if err := waitFor(ctx, 60*time.Second, func() bool {
		out, err := exec.CommandContext(ctx, "docker", "exec", redisName, "redis-cli", "ping").Output()
		return err == nil && strings.Contains(string(out), "PONG")
	}); err != nil {
		st.Close()
		return nil, fmt.Errorf("teststack: redis 未就绪: %w", err)
	}

	st.DSN = fmt.Sprintf("postgres://msfv:msfv@127.0.0.1:%s/msfv?sslmode=disable", pgPort)
	st.RedisURL = fmt.Sprintf("redis://127.0.0.1:%s/0", redisPort)
	return st, nil
}

// Close 删除临时容器。
func (s *Stack) Close() {
	if s == nil {
		return
	}
	for _, n := range s.names {
		_ = exec.Command("docker", "rm", "-f", n).Run()
	}
}

// runContainer 启动容器并返回 127.0.0.1 上映射出的主机端口。
func runContainer(ctx context.Context, name string, args ...string) (string, error) {
	full := append([]string{"run", "-d", "--rm", "--name", name}, args...)
	out, err := exec.CommandContext(ctx, "docker", full...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	for i := 0; i < 30; i++ {
		out, err := exec.CommandContext(ctx, "docker", "port", name).Output()
		if err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				line = strings.TrimSpace(line)
				if i := strings.LastIndex(line, ":"); i > 0 {
					return line[i+1:], nil
				}
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return "", fmt.Errorf("未取得 %s 的主机端口", name)
}

func waitFor(ctx context.Context, timeout time.Duration, ok func() bool) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ok() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return fmt.Errorf("等待超时")
}
