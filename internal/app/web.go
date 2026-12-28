package app

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"interview-agent/internal/agent"
	"interview-agent/internal/auth"
	"interview-agent/internal/cache"
	"interview-agent/internal/config"
	"interview-agent/internal/graph"
	"interview-agent/internal/handler"
	"interview-agent/internal/skill"
)

func runWeb(ctx context.Context, deps graph.OrchestratorConfig, redisStore *cache.RedisStore, authService *auth.Service, cfg *config.Config) error {
	registry := skill.NewSkillRegistry()
	registry.Register(skill.NewQuickQuizSkill(deps.ChatModel, deps.MilvusStore, deps.BM25Manager))
	registry.Register(skill.NewConceptTutorSkill(deps.ChatModel, deps.MilvusStore, deps.BM25Manager))
	registry.Register(skill.NewProjectHighlightSkill(deps.ChatModel))
	registry.Register(skill.NewTechCompareSkill(deps.ChatModel, deps.MilvusStore, deps.BM25Manager))

	server := handler.NewServer(&handler.ServerConfig{
		OrchestratorConfig: deps,
		RedisStore:         redisStore,
		ChatAgent:          agent.NewChatAgent(deps.ChatModel),
		SkillRegistry:      registry,
		AuthService:        authService,
	})

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	addr := ":" + cfg.WebPort
	slog.Info("启动 Web 服务", "component", "web", "addr", addr, "url", "http://localhost"+addr, "frontend", "http://localhost:5173")
	return server.Start(ctx, addr)
}
