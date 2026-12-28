package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"interview-agent/common"
	"interview-agent/internal/loader"
	"interview-agent/internal/skill"
)

// WSSession 单个 WebSocket 会话
type WSSession struct {
	workers     sync.WaitGroup
	conn        *websocket.Conn
	cfg         *ServerConfig
	userID      string
	chatHistory []*schema.Message
	mu          sync.Mutex
	interview   *interviewRun     // 与写消息共用 mu，保证新一轮在上一轮结束通知后才开始
	activeSkill skill.Skill       // 当前激活的 Skill（nil 表示无）
	skillState  *skill.SkillState // 当前 Skill 的交互状态
}

// NewWSSession 创建会话
func NewWSSession(conn *websocket.Conn, cfg *ServerConfig, userID string) *WSSession {
	return &WSSession{
		conn:   conn,
		cfg:    cfg,
		userID: userID,
	}
}

// Run 主循环
func (ws *WSSession) Run(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	defer ws.workers.Wait()
	defer ws.conn.Close()
	defer cancel()
	// 服务器停机时主动唤醒阻塞在 ReadMessage 的连接。
	stop := context.AfterFunc(parent, func() { _ = ws.conn.Close() })
	defer stop()

	// 页面在线状态只用于提示，真正的互斥在开始面试时执行。
	if ws.cfg.RedisStore != nil {
		pageID := uuid.NewString()
		multiple, err := ws.cfg.RedisStore.TouchPage(ctx, ws.userID, pageID, pageTTL)
		if err != nil {
			slog.Warn("登记面试页面失败", "error", err)
		} else if multiple {
			ws.sendMsg(ServerMsg{Type: "session_notice", Message: "此账号已在其他页面打开，同一时间只能进行一场面试。"})
		}
		ws.workers.Go(func() { ws.keepPageAlive(ctx, pageID, multiple) })
		ws.conn.SetPongHandler(func(string) error {
			return ws.conn.SetReadDeadline(time.Now().Add(pageTTL))
		})
	}
	for {
		if ws.cfg.RedisStore != nil {
			_ = ws.conn.SetReadDeadline(time.Now().Add(pageTTL))
		}
		_, rawMsg, err := ws.conn.ReadMessage()
		if err != nil {
			if ctx.Err() == nil && !websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				slog.Warn("WebSocket 读取失败", "component", "websocket", "user_id", ws.userID, "error", err)
			}
			return
		}

		var msg ClientMsg
		if err := json.Unmarshal(rawMsg, &msg); err != nil {
			ws.sendError("消息格式错误")
			continue
		}

		switch msg.Type {
		case "chat":
			ws.handleChat(ctx, msg.Content)
		case "start_interview":
			ws.handleStartInterview(ctx, msg.JD, msg.Resume)
		case "answer":
			ws.handleAnswer(msg.Content)
		case "upload_questions":
			ws.handleUploadQuestions(ctx, msg.Filename, msg.Data)
		case "quit_interview":
			ws.handleQuitInterview()
		default:
			ws.sendError("未知消息类型: " + msg.Type)
		}
	}
}

const pageTTL = time.Minute

func (ws *WSSession) keepPageAlive(ctx context.Context, pageID string, notified bool) {
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := ws.cfg.RedisStore.RemovePage(cleanup, ws.userID, pageID); err != nil {
			slog.Warn("移除面试页面失败", "error", err)
		}
	}()
	ticker := time.NewTicker(pageTTL / 3)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := ws.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
				_ = ws.conn.Close()
				return
			}
			multiple, err := ws.cfg.RedisStore.TouchPage(ctx, ws.userID, pageID, pageTTL)
			if err != nil {
				slog.Warn("刷新面试页面失败", "error", err)
			} else if notified && !multiple {
				ws.sendMsg(ServerMsg{Type: "session_notice"})
				notified = false
			}
		}
	}
}

// resolveInput 解析输入（URL / base64 文件 / 纯文本）
func (ws *WSSession) resolveInput(ctx context.Context, raw string) (string, error) {
	if len(raw) > 6 && raw[:6] == "[FILE:" {
		end := 0
		for i := 6; i < len(raw); i++ {
			if raw[i] == ']' {
				end = i
				break
			}
		}
		if end == 0 {
			return raw, nil
		}
		filename := raw[6:end]
		rest := raw[end+1:]

		// 分离 base64 数据和用户附加文本（以换行分隔）
		base64Data := rest
		extraText := ""
		if idx := strings.Index(rest, "\n"); idx >= 0 {
			base64Data = rest[:idx]
			extraText = strings.TrimSpace(rest[idx+1:])
		}

		fileContent, err := loader.ParseBase64File(filename, base64Data)
		if err != nil {
			return "", err
		}
		if extraText != "" {
			return fileContent + "\n\n" + extraText, nil
		}
		return fileContent, nil
	}

	// 处理纯 URL 输入
	trimmed := strings.TrimSpace(raw)
	if common.IsURL(trimmed) {
		return loader.ExtractJDFromURL(ctx, trimmed, ws.cfg.ChatModel)
	}

	return raw, nil
}

func (ws *WSSession) sendMsg(msg ServerMsg) {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	ws.writeLocked(msg)
}

func (ws *WSSession) writeLocked(msg ServerMsg) {
	// 慢客户端不能无限占用会话锁。
	_ = ws.conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
	if err := ws.conn.WriteJSON(msg); err != nil {
		_ = ws.conn.Close()
	}
}

func (ws *WSSession) sendError(msg string) {
	ws.sendMsg(ServerMsg{Type: "error", Message: msg})
}
