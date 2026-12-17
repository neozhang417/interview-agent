package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/gorilla/websocket"

	"interview-agent/common"
	"interview-agent/internal/loader"
	"interview-agent/internal/skill"
)

// ClientMsg 客户端消息
type ClientMsg struct {
	Type     string `json:"type"`
	Content  string `json:"content,omitempty"`
	JD       string `json:"jd,omitempty"`
	Resume   string `json:"resume,omitempty"`
	Filename string `json:"filename,omitempty"`
	Data     string `json:"data,omitempty"`
}

// ServerMsg 服务端消息
type ServerMsg struct {
	Type            string   `json:"type"`
	Content         string   `json:"content,omitempty"`
	Stage           string   `json:"stage,omitempty"`
	Message         string   `json:"message,omitempty"`
	QuestionNum     int      `json:"question_num,omitempty"`
	Score           float64  `json:"score,omitempty"`
	Feedback        string   `json:"feedback,omitempty"`
	KeyPointsHit    []string `json:"key_points_hit,omitempty"`
	KeyPointsMissed []string `json:"key_points_missed,omitempty"`
}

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

	for {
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
