package handler

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/gorilla/websocket"
	goredis "github.com/redis/go-redis/v9"

	"interview-agent/internal/agent"
	"interview-agent/internal/graph"
	"interview-agent/internal/storage/redis"
)

func testServerConfig(t *testing.T, m *blockingModel, db *miniredis.Miniredis) *ServerConfig {
	t.Helper()
	client := goredis.NewClient(&goredis.Options{Addr: db.Addr(), MaxRetries: -1})
	t.Cleanup(func() { client.Close() })
	return &ServerConfig{
		OrchestratorConfig: graph.OrchestratorConfig{ChatModel: m, RerankerType: "none"},
		RedisStore:         redis.NewRedisStore(client),
	}
}

// 模拟正等待模型返回的 JD 分析，验证取消信号能到达 Graph 内部。
type blockingModel struct {
	model.ToolCallingChatModel
	started chan struct{}
	stopped chan struct{}
}

func (m *blockingModel) Generate(ctx context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	m.started <- struct{}{}
	<-ctx.Done()
	m.stopped <- struct{}{}
	return nil, ctx.Err()
}

func TestInterviewLifecycle(t *testing.T) {
	m := &blockingModel{started: make(chan struct{}, 2), stopped: make(chan struct{}, 2)}
	server := NewServer(testServerConfig(t, m, miniredis.RunT(t)))
	srv := httptest.NewServer(server.routes())
	defer srv.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}

	send := func(kind string) {
		t.Helper()
		if err := conn.WriteJSON(ClientMsg{Type: kind, JD: "Go 后端", Resume: "开发"}); err != nil {
			t.Fatal(err)
		}
	}
	want := func(kind string) {
		t.Helper()
		var msg ServerMsg
		if err := conn.ReadJSON(&msg); err != nil {
			t.Fatal(err)
		}
		if msg.Type != kind {
			t.Fatalf("want %s, got %+v", kind, msg)
		}
	}
	wait := func(ch <-chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(5 * time.Second):
			t.Fatal("model failed to start or stop")
		}
	}
	send("start_interview")
	want("stage_change")
	wait(m.started)
	send("start_interview")
	want("error")
	send("quit_interview")
	send("quit_interview")
	send("answer")
	wait(m.stopped)
	want("interview_complete")

	// 若上一轮重复发送完成通知，下面会读到错误的消息。
	send("start_interview")
	want("stage_change")
	wait(m.started)
	conn.Close()
	wait(m.stopped)
}

func TestConcurrentAnswersAndQuit(t *testing.T) {
	run := newInterviewRun(t.Context())
	defer run.cancel()
	run.waiting = true
	ws := &WSSession{interview: run}
	ws.handleAnswer("first")
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { ws.handleAnswer("duplicate") })
		wg.Go(ws.handleQuitInterview)
	}
	wg.Wait()
	if got, err := run.nextAnswer(); err != nil || got != "first" {
		t.Fatalf("submitted answer=%q err=%v", got, err)
	}
	if _, err := run.nextAnswer(); !errors.Is(err, graph.ErrUserQuit) {
		t.Fatalf("unexpected answer after quit: %v", err)
	}
	if run.ctx.Err() != nil {
		t.Fatal("quit cancelled partial report generation")
	}
}

func TestDisconnectUnblocksAnswer(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	run := newInterviewRun(ctx)
	defer run.cancel()
	done := make(chan error, 1)
	go func() { _, err := run.nextAnswer(); done <- err }()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("answer reader still blocked")
	}
}

func TestHealthRouteIsIndependent(t *testing.T) {
	for range 2 {
		rec := httptest.NewRecorder()
		NewServer(&ServerConfig{}).routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
			t.Fatalf("health: %d %s", rec.Code, rec.Body)
		}
	}
}

func TestShutdownCancelsActiveInterview(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	m := &blockingModel{started: make(chan struct{}, 1), stopped: make(chan struct{}, 1)}
	server := NewServer(testServerConfig(t, m, miniredis.RunT(t)))
	done := make(chan error, 1)
	go func() { done <- server.serve(ctx, ln) }()

	conn, _, err := websocket.DefaultDialer.Dial("ws://"+ln.Addr().String()+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.WriteJSON(ClientMsg{Type: "start_interview", JD: "Go", Resume: "开发"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-m.started:
	case <-time.After(5 * time.Second):
		t.Fatal("model did not start")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server shutdown blocked on interview")
	}
	select {
	case <-m.stopped:
	default:
		t.Fatal("server returned before model was stopped")
	}
}

type countingChatModel struct {
	model.BaseChatModel
	calls chan struct{}
}

func (m *countingChatModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.calls <- struct{}{}
	return schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage("ok", nil)}), nil
}

// 两个实例共享 Redis，第二个页面直接发送 WebSocket 消息也不能调用模型。
func TestSingleActiveInterview(t *testing.T) {
	db := miniredis.RunT(t)
	m := &blockingModel{started: make(chan struct{}, 3), stopped: make(chan struct{}, 3)}
	chat := &countingChatModel{calls: make(chan struct{}, 5)}
	dial := func() (*websocket.Conn, *Server) {
		t.Helper()
		cfg := testServerConfig(t, m, db)
		cfg.ChatAgent = agent.NewChatAgent(chat)
		server := NewServer(cfg)
		srv := httptest.NewServer(server.routes())
		t.Cleanup(func() {
			srv.Close()
			server.sessions.Wait()
		})
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		return conn, server
	}
	send := func(c *websocket.Conn, kind string) {
		t.Helper()
		if err := c.WriteJSON(ClientMsg{Type: kind, Content: "你好", JD: "Go", Resume: "开发"}); err != nil {
			t.Fatal(err)
		}
	}
	read := func(c *websocket.Conn, kind string) ServerMsg {
		t.Helper()
		var msg ServerMsg
		if err := c.ReadJSON(&msg); err != nil {
			t.Fatal(err)
		}
		if msg.Type != kind {
			t.Fatalf("want %s, got %+v", kind, msg)
		}
		return msg
	}

	first, firstServer := dial()
	ask := func(c *websocket.Conn) {
		t.Helper()
		send(c, "chat")
		read(c, "chat_start")
		read(c, "chat_delta")
		read(c, "chat_reply")
	}
	ask(first)
	second, _ := dial()
	if msg := read(second, "session_notice"); !strings.Contains(msg.Message, "只读") {
		t.Fatalf("missing notice: %+v", msg)
	}
	reject := func(kind string) {
		t.Helper()
		send(second, kind)
		if msg := read(second, "error"); !strings.Contains(msg.Message, "只读") {
			t.Fatalf("missing conflict: %+v", msg)
		}
	}
	reject("chat")
	reject("upload_questions")
	reject("start_interview")
	send(first, "start_interview")
	read(first, "stage_change")
	reject("chat")
	reject("answer")
	reject("quit_interview")
	send(first, "quit_interview")
	read(first, "interview_complete")
	reject("chat")
	if len(chat.calls) != 1 {
		t.Fatalf("unexpected chat calls before takeover: %d", len(chat.calls))
	}

	first.Close()
	firstServer.sessions.Wait()
	if msg := read(second, "session_notice"); msg.Message != "" {
		t.Fatalf("unexpected notice after takeover: %+v", msg)
	}
	ask(second)
	send(second, "start_interview")
	read(second, "stage_change")
}
