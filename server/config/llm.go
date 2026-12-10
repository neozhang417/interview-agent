package config

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
)

// NewChatModel 创建通义千问 ChatModel（通过 OpenAI 兼容接口）
func NewChatModel(ctx context.Context, cfg *Config) (model.ChatModel, error) {
	temp := float32(0.7)
	chatModel, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
		BaseURL:     cfg.LLM.BaseURL,
		APIKey:      cfg.LLM.APIKey,
		Model:       cfg.LLM.Model,
		Temperature: &temp,
		// Qwen3.7 默认开启 thinking，会显著增加延迟和 token 消耗；关掉以保持对话响应速度
		ExtraFields: map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return nil, fmt.Errorf("config: create chat model: %w", err)
	}
	return chatModel, nil
}

// NewChatModelWithModel 创建指定模型的 ChatModel
func NewChatModelWithModel(ctx context.Context, cfg *Config, modelName string) (model.ChatModel, error) {
	temp := float32(0.7)
	chatModel, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
		BaseURL:     cfg.LLM.BaseURL,
		APIKey:      cfg.LLM.APIKey,
		Model:       modelName,
		Temperature: &temp,
		// Qwen3.7 默认开启 thinking，会显著增加延迟和 token 消耗；关掉以保持对话响应速度
		ExtraFields: map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return nil, fmt.Errorf("config: create chat model(%s): %w", modelName, err)
	}
	return chatModel, nil
}
