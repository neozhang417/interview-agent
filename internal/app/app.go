// Package app 负责命令分发、依赖装配和资源释放。
package app

import (
	"context"
	"fmt"
	"log/slog"

	goredis "github.com/redis/go-redis/v9"

	"interview-agent/internal/auth"
	"interview-agent/internal/cache"
	"interview-agent/internal/config"
	"interview-agent/internal/const"
	"interview-agent/internal/dao"
	"interview-agent/internal/eval"
	"interview-agent/internal/graph"
	"interview-agent/internal/loader"
	"interview-agent/internal/mcp"
	"interview-agent/internal/rag"
)

// Run 默认启动 Web 服务。帮助、题库导入和评估无需启动完整服务。
func Run(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] == "web" {
		return startWeb(ctx)
	}

	fmt.Print("=== InterviewAgent - AI 模拟面试系统 ===\n\n")
	switch args[0] {
	case "load-data":
		return loadData(ctx, args[1:])
	case "eval":
		return eval.Run(ctx, args[1:])
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		printUsage()
		return fmt.Errorf("未知命令 %q", args[0])
	}
}

func startWeb(ctx context.Context) error {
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

	db, err := dao.OpenMySQL(ctx, cfg.MySQL.DSN)
	if err != nil {
		return err
	}
	defer db.Close()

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

	redisStore := cache.NewRedisStore(rdb)
	deps := graph.OrchestratorConfig{
		ChatModel:    chatModel,
		ProfileDAO:   dao.NewProfileDAO(db),
		ProfileCache: redisStore,
		InterviewDAO: dao.NewInterviewDAO(db),
		MilvusStore:  milvusStore,
		BM25Manager:  rag.NewBM25Manager(consts.OnlineTopK),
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

	authService := auth.NewService(dao.NewUserDAO(db), cfg.JWT.Secret)
	return runWeb(ctx, deps, redisStore, authService, cfg)
}

func printUsage() {
	fmt.Print(`用法: interview-agent [command]

可用命令:
  web               启动 Web 服务（默认，提供 HTTP 和 WebSocket API）
  load-data         将 data/questions/*.json 导入 Milvus
  load-data <file>  将指定题库文件导入 Milvus
  eval [flags]      运行 RAG 离线评估（详见 go run . eval -h）
  help              显示帮助

首次运行请在 .env 中配置 DASHSCOPE_API_KEY，再执行 make infra-up，首次部署执行 make db-init，最后执行 make run。
通过 Web 前端上传题库可同时更新当前用户的 Milvus 和 BM25 索引。
`)
}
