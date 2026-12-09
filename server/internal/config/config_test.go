package config

import (
	"os"
	"testing"
)

func TestLoadReadsEnvFileWithSpaces(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MSFV_TEST_DIR", dir)
	// 切到临时目录，避免读到仓库里的 .env
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	if err := os.WriteFile(".env", []byte("DATABASE_URL = postgres://x\nREDIS_URL=redis://y\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DatabaseURL != "postgres://x" || cfg.RedisURL != "redis://y" {
		t.Fatalf("env 解析错误: %+v", cfg)
	}
	if cfg.Addr != ":18080" {
		t.Fatalf("默认 addr 错误: %s", cfg.Addr)
	}
}

func TestLoadRequiresRedis(t *testing.T) {
	dir := t.TempDir()
	old, _ := os.Getwd()
	_ = os.Chdir(dir)
	t.Cleanup(func() { _ = os.Chdir(old) })
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("REDIS_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("缺少 REDIS_URL 时应失败（Redis 必需）")
	}
}
