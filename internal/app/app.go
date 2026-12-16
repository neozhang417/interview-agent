// Package app 负责命令分发、依赖装配和资源释放。
package app

import (
	"context"
	"fmt"
	"log"
	"os"

	goredis "github.com/redis/go-redis/v9"

	"interview-agent/internal/cli"
	"interview-agent/internal/config"
	"interview-agent/internal/eval"
	"interview-agent/internal/graph"
	"interview-agent/internal/loader"
	"interview-agent/internal/mcp"
	"interview-agent/internal/rag"
	"interview-agent/internal/storage"
	"interview-agent/internal/storage/mysql"
	"interview-agent/internal/storage/redis"
)

const onlineTopK = 10

// Run 默认进入聊天模式。帮助、题库导入和评估均无需启动完整服务。
func Run(ctx context.Context, args []string) error {
	fmt.Println("=== InterviewAgent - AI 模拟面试系统 ===")
	fmt.Println()

	command := "chat"
	if len(args) > 0 {
		command, args = args[0], args[1:]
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
		return fmt.Errorf("加载配置失败: %w", err)
	}
	fmt.Printf("模型: %s\n", cfg.LLM.Model)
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
		return fmt.Errorf("连接 Redis 失败 (%s): %w", cfg.Redis.Addr, err)
	}

	mysqlStore, err := mysql.NewMySQLStore(cfg.MySQL.DSN)
	if err != nil {
		return fmt.Errorf("连接 MySQL 失败: %w", err)
	}
	defer mysqlStore.Close()

	milvusStore, err := config.NewMilvusStore(ctx, cfg, onlineTopK)
	if err != nil {
		return err
	}
	defer milvusStore.Close()

	if err := loader.InitWebScraper(); err != nil {
		log.Printf("[MCP] Playwright 启动失败（URL 抓取不可用）: %v", err)
	} else {
		defer loader.CloseWebScraper()
	}

	redisStore := redis.NewRedisStore(rdb)
	deps := graph.OrchestratorConfig{
		ChatModel:    chatModel,
		Store:        storage.NewCombinedStore(redisStore, mysqlStore),
		MilvusStore:  milvusStore,
		BM25Manager:  rag.NewBM25Manager(onlineTopK),
		MySQLStore:   mysqlStore,
		RerankerType: cfg.LLM.RerankerType,
		RerankModel:  cfg.LLM.RerankModel,
		APIKey:       cfg.LLM.APIKey,
	}
	if cfg.GitHub.Token != "" {
		searcher, err := mcp.NewGitHubSearcher(cfg.GitHub.Token)
		if err != nil {
			log.Printf("[MCP] GitHub Searcher 启动失败: %v", err)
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
	fmt.Println("用法: interview-agent <command>")
	fmt.Println()
	fmt.Println("可用命令:")
	fmt.Println("  chat              进入聊天模式（默认，支持聊天和面试）")
	fmt.Println("  interview         直接启动模拟面试")
	fmt.Println("  load-data         （可选）手动加载 JSON 题库到 Milvus，通常通过前端上传即可")
	fmt.Println("  load-data <file>  加载指定文件的题库（支持 PDF/TXT/MD，自动 LLM 解析）")
	fmt.Println("  web               启动 Web 服务器（HTTP + WebSocket API）")
	fmt.Println("  eval [flags]      跑 RAG 离线评估（详见 go run . eval -h）")
	fmt.Println()
	fmt.Println("JD 输入方式（interview 命令中）：")
	fmt.Println("  - URL:   粘贴招聘页面链接，自动抓取并提取 JD")
	fmt.Println("  - 文件:  支持 .txt / .pdf / .docx / .md 格式")
	fmt.Println("  - 手动:  直接粘贴文本，输入 END 结束")
	fmt.Println()
	fmt.Println("简历输入方式：")
	fmt.Println("  - 文件:  支持 .pdf / .docx / .txt 格式")
	fmt.Println("  - 手动:  直接粘贴文本，输入 END 结束")
	fmt.Println()
	fmt.Println("首次运行步骤:")
	fmt.Println("  1. cp .env.example .env && 填入 DASHSCOPE_API_KEY")
	fmt.Println("  2. make infra-up                    # 启动 Milvus/Redis/MySQL")
	fmt.Println("  3. go run .               # 进入聊天模式（可通过对话启动面试）")
	fmt.Println("  4. go run . interview     # 直接开始面试")
	fmt.Println()
	fmt.Println("示例:")
	fmt.Println("  go run . interview")
	fmt.Println("  > 请输入: https://www.zhipin.com/job_detail/xxx.html")
	fmt.Println("  > 请输入: ./my_resume.pdf")
}
