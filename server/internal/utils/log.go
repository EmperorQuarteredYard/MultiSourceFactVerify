// Package utils 提供横切基础能力：日志、时钟、标识生成、文本与 URL 归一化。
package utils

import (
	"log/slog"
	"os"
	"strings"
)

// SetupLog 按级别初始化 slog JSON 日志（08 §8.5：结构化、固定字段）。
func SetupLog(level string) *slog.Logger {
	var lv slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lv = slog.LevelDebug
	case "warn":
		lv = slog.LevelWarn
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}
	h := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lv})
	l := slog.New(h)
	slog.SetDefault(l)
	return l
}
