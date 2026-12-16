package config

import (
	"context"
	"fmt"

	"interview-agent/internal/rag"
)

// NewMilvusStore 用同一套配置创建向量存储，调用方负责关闭连接。
func NewMilvusStore(ctx context.Context, cfg *Config, topK int) (*rag.MilvusStore, error) {
	embedder, err := rag.NewEmbedder(ctx, cfg.LLM.APIKey, cfg.LLM.BaseURL, cfg.LLM.EmbeddingModel)
	if err != nil {
		return nil, fmt.Errorf("创建 Embedder 失败: %w", err)
	}
	store, err := rag.NewMilvusStore(ctx, cfg.Milvus.Addr, embedder, topK)
	if err != nil {
		return nil, fmt.Errorf("连接 Milvus 失败 (%s): %w", cfg.Milvus.Addr, err)
	}
	return store, nil
}
