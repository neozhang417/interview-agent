// Package app 负责命令分发、依赖装配和资源释放。
package app

import (
	"context"
	"log/slog"
	"os"

	goredis "github.com/redis/go-redis/v9"

	"interview-agent/internal/cli"
	"interview-agent/internal/config"
	"interview-agent/internal/console"
	"interview-agent/internal/const"
	"interview-agent/internal/eval"
	"interview-agent/internal/graph"
	"interview-agent/internal/loader"
	"interview-agent/internal/mcp"
	"interview-agent/internal/rag"
	"interview-agent/internal/storage"
	"interview-agent/internal/storage/mysql"
	"interview-agent/internal/storage/redis"
)

// Run 默认进入聊天模式。帮助、题库导入和评估均无需启动完整服务。
func Run(ctx context.Context, args []string) error {
	command := "chat"
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	if command != "web" {
		console.Stdout.Info("=== InterviewAgent - AI 模拟面试系统 ===\n\n")
	}
	switch command {
	case "chat", "interview", "web":
		return runInteractive(ctx, command)
	case "load-data":
		return loadData(ctx, args)
	case "eval":
		return eval.Run(ctx, args)
	default:
		printUsage()
		return nil
	}
}

func runInteractive(ctx context.Context, command string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	slog.Info("选用对话模型", "component", "app", "model", cfg.LLM.Model)
	chatModel, err := config.NewChatModel(ctx, cfg)
	if err != nil {
		return err
	}

	rdb := goredis.NewClient(&goredis.Options{
		Addr:     cfg.Redis.Addr,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		return err
	}

	mysqlStore, err := mysql.NewMySQLStore(cfg.MySQL.DSN)
	if err != nil {
		return err
	}
	defer mysqlStore.Close()

	milvusStore, err := config.NewMilvusStore(ctx, cfg, consts.OnlineTopK)
	if err != nil {
		return err
	}
	defer milvusStore.Close()

	if err := loader.InitWebScraper(); err != nil {
		slog.Warn("Playwright 启动失败，URL 抓取不可用", "component", "mcp", "error", err)
	} else {
		defer loader.CloseWebScraper()
	}

	redisStore := redis.NewRedisStore(rdb)
	deps := graph.OrchestratorConfig{
		ChatModel:    chatModel,
		Store:        storage.NewCombinedStore(redisStore, mysqlStore),
		MilvusStore:  milvusStore,
		BM25Manager:  rag.NewBM25Manager(consts.OnlineTopK),
		MySQLStore:   mysqlStore,
		RerankerType: cfg.LLM.RerankerType,
		RerankModel:  cfg.LLM.RerankModel,
		APIKey:       cfg.LLM.APIKey,
	}
	if cfg.GitHub.Token != "" {
		searcher, err := mcp.NewGitHubSearcher(cfg.GitHub.Token)
		if err != nil {
			slog.Warn("GitHub 搜索启动失败", "component", "mcp", "error", err)
		} else {
			defer searcher.Close()
			deps.GitHubSearcher = searcher
		}
	}

	if command == "web" {
		return runWeb(ctx, deps, redisStore, cfg)
	}
	terminal := cli.New(os.Stdin, os.Stdout, deps)
	if command == "interview" {
		return terminal.Interview(ctx)
	}
	return terminal.Chat(ctx)
}

func printUsage() {
	console.Stdout.Info(`用法: interview-agent <command>

可用命令:
  chat              进入聊天模式（默认，支持聊天和面试）
  interview         直接启动模拟面试
  load-data         （可选）手动加载 JSON 题库到 Milvus，通常通过前端上传即可
  load-data <file>  加载指定文件的题库（支持 PDF/TXT/MD，自动 LLM 解析）
  web               启动 Web 服务器（HTTP + WebSocket API）
  eval [flags]      跑 RAG 离线评估（详见 go run . eval -h）

JD 输入方式（interview 命令中）：
  - URL:   粘贴招聘页面链接，自动抓取并提取 JD
  - 文件:  支持 .txt / .pdf / .docx / .md 格式
  - 手动:  直接粘贴文本，输入 END 结束

简历输入方式：
  - 文件:  支持 .pdf / .docx / .txt 格式
  - 手动:  直接粘贴文本，输入 END 结束

首次运行步骤:
  1. cp .env.example .env && 填入 DASHSCOPE_API_KEY
  2. make infra-up                    # 启动 Milvus/Redis/MySQL
  3. go run .               # 进入聊天模式（可通过对话启动面试）
  4. go run . interview     # 直接开始面试

示例:
  go run . interview
  > 请输入: https://www.zhipin.com/job_detail/xxx.html
  > 请输入: ./my_resume.pdf
`)
}
