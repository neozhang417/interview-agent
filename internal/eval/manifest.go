package eval

import (
	"encoding/json"
	"fmt"
	"log"
	"os"

	"github.com/cloudwego/eino/schema"

	"interview-agent/internal/rag"
)

// manifestEntry manifest.json 中每条题目的结构
//
// content 存完整题目文本（BM25 索引需要），content_preview 存截断摘要（方便人看）。
type manifestEntry struct {
	ID             string   `json:"id"`
	ContentPreview string   `json:"content_preview"`     // 截断到 80 字符，方便人工标注时快速浏览
	Content        string   `json:"content"`             // 完整题目文本（BM25 索引使用）
	Reference      string   `json:"reference,omitempty"` // 参考答案
	Topic          string   `json:"topic"`
	Difficulty     string   `json:"difficulty"`
	Type           string   `json:"type"`
	Skills         []string `json:"skills"`
	SourceFile     string   `json:"source_file"`
}

func readManifest(path string) ([]manifestEntry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取 manifest 失败，请先运行 eval --prepare: %w", err)
	}
	var entries []manifestEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("解析 manifest 失败: %w", err)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("manifest 为空，请先运行 eval --prepare")
	}
	return entries, nil
}

func loadBM25FromManifest(bm25Manager *rag.BM25Manager, manifestPath string) error {
	entries, err := readManifest(manifestPath)
	if err != nil {
		return err
	}

	// 构造 schema.Document 并写入 BM25（用完整 content + reference，和 Milvus 写入格式一致）
	docs := make([]*schema.Document, len(entries))
	for i, e := range entries {
		content := e.Content
		if e.Reference != "" {
			content += "\n参考答案：" + e.Reference
		}
		docs[i] = &schema.Document{
			ID:      e.ID,
			Content: content,
		}
	}

	bm25Manager.ReplaceDocuments(evalUserID, docs)
	log.Printf("[BM25] 从 manifest 加载完成: %d 篇文档 (userID=%s)", len(docs), evalUserID)
	return nil
}
