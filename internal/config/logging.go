package config

import (
	"io"
	"log/slog"
	"strings"
)

// NewLogger 为所有命令创建统一的日志记录器。
func NewLogger(out io.Writer) *slog.Logger {
	var level slog.Level
	levelErr := level.UnmarshalText([]byte(getEnvDefault("LOG_LEVEL", "info")))
	invalidLevel := levelErr != nil || level > slog.LevelError
	if invalidLevel {
		level = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: level}
	format := strings.ToLower(getEnvDefault("LOG_FORMAT", "text"))
	var handler slog.Handler
	if format == "json" {
		handler = slog.NewJSONHandler(out, opts)
	} else {
		handler = slog.NewTextHandler(out, opts)
	}
	logger := slog.New(handler)
	if invalidLevel {
		logger.Warn("LOG_LEVEL 无效，使用 info", "component", "config")
	}
	if format != "text" && format != "json" {
		logger.Warn("LOG_FORMAT 无效，使用 text", "component", "config")
	}
	return logger
}
