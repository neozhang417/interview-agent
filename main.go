package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/go-sql-driver/mysql"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"

	"interview-agent/internal/app"
	"interview-agent/internal/config"
)

func main() {
	// 在解析命令前加载环境变量，离线命令也能使用相同的日志配置。
	_ = godotenv.Load()
	slog.SetDefault(config.NewLogger(os.Stderr))
	// 两个驱动默认直接写入 stderr，需单独接入应用日志。
	redis.SetLogger(redisLogger{})
	_ = mysql.SetLogger(slog.NewLogLogger(slog.With("component", "mysql").Handler(), slog.LevelError))

	if err := app.Run(context.Background(), os.Args[1:]); err != nil {
		slog.Error("命令执行失败", "component", "app", "error", err)
		os.Exit(1)
	}
}

type redisLogger struct{}

func (redisLogger) Printf(ctx context.Context, format string, args ...any) {
	slog.WarnContext(ctx, fmt.Sprintf(format, args...), "component", "redis")
}
