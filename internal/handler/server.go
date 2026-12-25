package handler

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"interview-agent/internal/agent"
	"interview-agent/internal/auth"
	"interview-agent/internal/const"
	"interview-agent/internal/graph"
	"interview-agent/internal/skill"
	"interview-agent/internal/storage/redis"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// ServerConfig 与 CLI 共用面试依赖，另加 Web 专用的认证、文件去重和技能服务。
type ServerConfig struct {
	graph.OrchestratorConfig
	RedisStore    *redis.RedisStore
	ChatAgent     *agent.ChatAgent
	SkillRegistry *skill.SkillRegistry
	AuthService   *auth.Service
}

// Server Web 服务器
type Server struct {
	cfg         *ServerConfig
	authHandler *auth.Handler
	sessions    sync.WaitGroup
}

// NewServer 创建 Web 服务器
func NewServer(cfg *ServerConfig) *Server {
	s := &Server{cfg: cfg}
	if cfg.AuthService != nil {
		s.authHandler = auth.NewHandler(cfg.AuthService)
	}
	return s
}

// Start 在退出时停止接受请求，再等待已升级的 WebSocket 连接释放资源。
func (s *Server) Start(ctx context.Context, addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	return s.serve(ctx, ln)
}

func (s *Server) serve(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{
		Handler:     s.routes(),
		ErrorLog:    slog.NewLogLogger(slog.With("component", "http").Handler(), slog.LevelError),
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}

	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		return err
	}
	if err := <-done; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	// net/http 不负责等待已经升级到 WebSocket 的连接。
	drained := make(chan struct{})
	go func() {
		s.sessions.Wait()
		close(drained)
	}()
	select {
	case <-drained:
		return nil
	case <-shutdown.Done():
		return shutdown.Err()
	}
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	// 认证 API
	if s.authHandler != nil {
		mux.HandleFunc("/api/register", corsMiddleware(s.authHandler.HandleRegister))
		mux.HandleFunc("/api/login", corsMiddleware(s.authHandler.HandleLogin))
	}

	mux.HandleFunc("/ws", s.handleWebSocket)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	return mux
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	// JWT 鉴权：从 URL query 提取 token 并验证
	var userID string
	if s.cfg.AuthService != nil {
		token := r.URL.Query().Get("token")
		if token == "" {
			slog.Warn("WebSocket 鉴权失败", "component", "websocket", "reason", "missing_token")
			http.Error(w, "未授权：缺少 token", http.StatusUnauthorized)
			return
		}
		username, err := s.cfg.AuthService.ValidateToken(token)
		if err != nil {
			slog.Warn("WebSocket 鉴权失败", "component", "websocket", "reason", "invalid_token")
			http.Error(w, "未授权：token 无效", http.StatusUnauthorized)
			return
		}
		userID = username
	} else {
		userID = consts.DefaultUserID
	}

	s.sessions.Add(1)
	defer s.sessions.Done()
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("WebSocket 升级失败", "component", "websocket", "error", err)
		return
	}
	slog.Info("WebSocket 已连接", "component", "websocket", "user_id", userID)

	session := NewWSSession(conn, s.cfg, userID)
	session.Run(r.Context())
}

// corsMiddleware 处理跨域请求（前端开发模式需要）
func corsMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next(w, r)
	}
}
