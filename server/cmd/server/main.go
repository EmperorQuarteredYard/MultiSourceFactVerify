// Command msfv-server 是 MSFV-server 的唯一入口：
// 统一承载 REST / WS / MCP、静态站点托管与内置核验调度池（02 §1.1）。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"msfv/internal/config"
	"msfv/internal/controller"
	"msfv/internal/ops"
	"msfv/internal/repository"
	"msfv/internal/service"
	"msfv/internal/utils"
)

func main() {
	cmd := "server"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if cmd == "version" {
		fmt.Println(resolveVersion())
		return
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	logger := utils.SetupLog(cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch cmd {
	case "server":
		if err := runServer(ctx, cfg); err != nil {
			logger.Error("server 退出", "err", err)
			os.Exit(1)
		}
	case "migrate":
		if err := repository.Migrate(ctx, cfg.DatabaseURL, "migrations"); err != nil {
			logger.Error("迁移失败", "err", err)
			os.Exit(1)
		}
		logger.Info("迁移完成")
	case "create-admin":
		if err := runCreateAdmin(ctx, cfg, os.Args[2:]); err != nil {
			logger.Error("创建管理员失败", "err", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "未知子命令 %q（可用：server / migrate / create-admin / version）\n", cmd)
		os.Exit(2)
	}
}

// runCreateAdmin 创建或提升管理员账号（初始管理员由运维脚本创建，05 §2）。
func runCreateAdmin(ctx context.Context, cfg *config.Config, args []string) error {
	fs := flag.NewFlagSet("create-admin", flag.ExitOnError)
	email := fs.String("email", "", "管理员邮箱")
	password := fs.String("password", "", "管理员密码（8–128 位，含字母与数字）")
	authority := fs.String("authority", "cobuilder", "basic / cobuilder")
	_ = fs.Parse(args)

	repo, err := repository.Open(ctx, cfg.DatabaseURL, cfg.RedisURL)
	if err != nil {
		return err
	}
	defer repo.Close()

	user, created, err := ops.EnsureAdmin(ctx, repo, ops.CreateAdminInput{
		Email: *email, Password: *password, Authority: *authority,
	})
	if err != nil {
		return err
	}
	fmt.Println("create-admin:", user.Email, user.PublicID, user.Authority, "created:", created)
	return nil
}

func runServer(ctx context.Context, cfg *config.Config) error {
	repo, err := repository.Open(ctx, cfg.DatabaseURL, cfg.RedisURL)
	if err != nil {
		return err
	}
	defer repo.Close()

	svc := service.New(cfg, repo)
	proc := service.NewEngine(svc)
	hub := service.NewEventHub(repo)
	proc.SetPublisher(hub)
	svc.SetEnqueuer(proc)
	proc.Start(ctx)
	defer proc.Stop()

	engine := controller.NewEngineWithHub(cfg, repo, svc, hub)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           engine,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("MSFV-server 启动", "addr", cfg.Addr, "env", cfg.Env, "version", cfg.ServerVersion)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("收到停机信号，开始优雅停机")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

func resolveVersion() string {
	if v := os.Getenv("MSFV_SERVER_VERSION"); v != "" {
		return v
	}
	return "dev"
}
