// Package cli 实现终端聊天和模拟面试。
package cli

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"strings"

	"github.com/cloudwego/eino/schema"

	"interview-agent/internal/agent"
	"interview-agent/internal/console"
	"interview-agent/internal/graph"
)

// UserID 是 CLI 面试和题库导入共用的本地用户。
const UserID = "default_user"

// Terminal 在整个交互期间共用一个 Scanner，避免预读的输入被丢弃。
type Terminal struct {
	in   *bufio.Scanner
	out  *slog.Logger
	deps graph.OrchestratorConfig
}

func New(in io.Reader, out io.Writer, deps graph.OrchestratorConfig) *Terminal {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(nil, 1<<20)
	return &Terminal{in: scanner, out: console.New(out), deps: deps}
}

func (t *Terminal) Chat(ctx context.Context) error {
	chat := agent.NewChatAgent(t.deps.ChatModel)
	router := agent.NewIntentRouter()
	var history []*schema.Message

	t.out.Info("\n系统就绪！可以直接聊天，输入「开始面试」或粘贴招聘链接。输入 quit 退出。\n")
	for {
		t.out.Info("\n你: ")
		if !t.in.Scan() {
			return t.in.Err()
		}
		input := strings.TrimSpace(t.in.Text())
		if input == "" {
			continue
		}
		if isQuit(input) {
			t.out.Info("\n再见！祝面试顺利！\n")
			return nil
		}

		// 面试期间由面试回调同步接管输入，结束后再恢复聊天。
		intent := router.Route(input, false)
		switch intent {
		case agent.IntentStartInterview, agent.IntentUploadJD:
			var url string
			if intent == agent.IntentUploadJD {
				url = input
			}
			if err := t.runInterview(ctx, url); err != nil {
				if t.in.Err() != nil {
					return t.in.Err()
				}
				slog.ErrorContext(ctx, "面试流程失败", "component", "cli", "error", err)
			}
			t.out.Info("可继续聊天，或输入「开始面试」再来一轮。\n")
		case agent.IntentUploadResume:
			t.out.Info("请先输入「开始面试」并提供 JD，再按提示输入简历路径。\n")
		case agent.IntentViewHistory:
			t.out.Info("\n[功能开发中] 查看面试历史记录功能即将上线。\n")
		default:
			resp, err := chat.Chat(ctx, history, input)
			if err != nil {
				slog.ErrorContext(ctx, "聊天请求失败", "component", "cli", "error", err)
				t.out.Info("\n助手: 抱歉，处理出错了，请重试。\n")
				continue
			}
			history = append(history, schema.UserMessage(input), schema.AssistantMessage(resp, nil))
			t.out.Info("\n助手: " + resp + "\n")
		}
	}
}
