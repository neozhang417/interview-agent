// Package cli 实现终端聊天和模拟面试。
package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/cloudwego/eino/schema"

	"interview-agent/internal/agent"
	"interview-agent/internal/graph"
)

// UserID 是 CLI 面试和题库导入共用的本地用户。
const UserID = "default_user"

// Terminal 在整个交互期间共用一个 Scanner，避免预读的输入被丢弃。
type Terminal struct {
	in   *bufio.Scanner
	out  io.Writer
	deps graph.OrchestratorConfig
}

func New(in io.Reader, out io.Writer, deps graph.OrchestratorConfig) *Terminal {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(nil, 1<<20)
	return &Terminal{in: scanner, out: out, deps: deps}
}

func (t *Terminal) Chat(ctx context.Context) error {
	chat := agent.NewChatAgent(t.deps.ChatModel)
	router := agent.NewIntentRouter()
	var history []*schema.Message

	fmt.Fprintln(t.out, "\n系统就绪！可以直接聊天，输入「开始面试」或粘贴招聘链接。输入 quit 退出。")
	for {
		fmt.Fprint(t.out, "\n你: ")
		if !t.in.Scan() {
			return t.in.Err()
		}
		input := strings.TrimSpace(t.in.Text())
		if input == "" {
			continue
		}
		if isQuit(input) {
			fmt.Fprintln(t.out, "\n再见！祝面试顺利！")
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
				fmt.Fprintln(t.out, err)
			}
			fmt.Fprintln(t.out, "可继续聊天，或输入「开始面试」再来一轮。")
		case agent.IntentUploadResume:
			fmt.Fprintln(t.out, "请先输入「开始面试」并提供 JD，再按提示输入简历路径。")
		case agent.IntentViewHistory:
			fmt.Fprintln(t.out, "\n[功能开发中] 查看面试历史记录功能即将上线。")
		default:
			resp, err := chat.Chat(ctx, history, input)
			if err != nil {
				fmt.Fprintf(t.out, "\n助手: 抱歉，处理出错了: %v\n", err)
				continue
			}
			history = append(history, schema.UserMessage(input), schema.AssistantMessage(resp, nil))
			fmt.Fprintf(t.out, "\n助手: %s\n", resp)
		}
	}
}
