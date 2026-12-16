package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// ChatAgent 聊天 Agent，处理非面试场景的日常对话
type ChatAgent struct {
	chatModel model.ChatModel
}

// NewChatAgent 创建聊天 Agent
func NewChatAgent(chatModel model.ChatModel) *ChatAgent {
	return &ChatAgent{chatModel: chatModel}
}

// buildMessages 构造聊天上下文（系统提示 + 最近 10 轮历史 + 当前输入）
func (c *ChatAgent) buildMessages(history []*schema.Message, userInput string) []*schema.Message {
	messages := []*schema.Message{
		schema.SystemMessage(chatAgentPrompt),
	}

	// 添加历史对话（最近 10 轮）
	start := 0
	if len(history) > 20 { // 20 条消息 = 10 轮对话
		start = len(history) - 20
	}
	messages = append(messages, history[start:]...)

	// 添加当前用户输入
	messages = append(messages, schema.UserMessage(userInput))
	return messages
}

// Chat 处理一轮对话，维护对话历史
func (c *ChatAgent) Chat(ctx context.Context, history []*schema.Message, userInput string) (string, error) {
	resp, err := c.chatModel.Generate(ctx, c.buildMessages(history, userInput))
	if err != nil {
		return "", fmt.Errorf("chat_agent: generate: %w", err)
	}

	return resp.Content, nil
}

// ChatStream 流式处理一轮对话。每收到一个增量就回调 onDelta，返回完整回复。
func (c *ChatAgent) ChatStream(
	ctx context.Context,
	history []*schema.Message,
	userInput string,
	onDelta func(string),
) (string, error) {
	stream, err := c.chatModel.Stream(ctx, c.buildMessages(history, userInput))
	if err != nil {
		return "", fmt.Errorf("chat_agent: stream: %w", err)
	}
	defer stream.Close()

	var sb strings.Builder
	for {
		chunk, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return sb.String(), fmt.Errorf("chat_agent: stream recv: %w", err)
		}
		if chunk == nil || chunk.Content == "" {
			continue
		}
		sb.WriteString(chunk.Content)
		if onDelta != nil {
			onDelta(chunk.Content)
		}
	}

	if sb.Len() == 0 {
		return "", fmt.Errorf("chat_agent: stream returned empty content")
	}
	return sb.String(), nil
}
