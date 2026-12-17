// Package console 通过 slog 原样输出终端交互内容，避免日志级别过滤掉输入提示。
package console

import (
	"context"
	"io"
	"log/slog"
	"os"
	"sync"
)

// Stdout 用于命令帮助和结果摘要。运行日志使用应用的默认 slog 记录器。
var Stdout = New(os.Stdout)

func New(out io.Writer) *slog.Logger {
	return slog.New(&messageHandler{out: out})
}

// messageHandler 只输出消息正文，换行由调用方决定，以支持行内提示符。
type messageHandler struct {
	mu  sync.Mutex
	out io.Writer
}

func (*messageHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *messageHandler) WithAttrs([]slog.Attr) slog.Handler     { return h }
func (h *messageHandler) WithGroup(string) slog.Handler          { return h }

func (h *messageHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := io.WriteString(h.out, r.Message)
	return err
}
