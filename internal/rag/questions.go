package rag

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/cloudwego/eino/schema"

	"interview-agent/internal/entity"
)

// QuestionDocuments 让两个索引使用相同的题目 ID、正文和来源标记。
func QuestionDocuments(userID, sourceFile string, questions []entity.BankQuestion) []*schema.Document {
	docs := make([]*schema.Document, len(questions))
	for i, q := range questions {
		docs[i] = &schema.Document{
			ID:      q.ID,
			Content: q.Content + "\n参考答案：" + q.Reference,
			MetaData: map[string]any{
				"type":        q.Type,
				"difficulty":  q.Difficulty,
				"skills":      q.Skills,
				"reference":   q.Reference,
				"user_id":     userID,
				"source_file": sourceFile,
			},
		}
		if q.FollowUps != nil {
			docs[i].MetaData["follow_ups"] = q.FollowUps
		}
	}
	return docs
}

// LoadParsedQuestions 将结构化题目写入 Milvus。
func (s *MilvusStore) LoadParsedQuestions(ctx context.Context, userID, sourceFile string, questions []entity.BankQuestion) error {
	_, err := s.Store(ctx, QuestionDocuments(userID, sourceFile, questions))
	return err
}

// LoadQuestionsFromFile 从 JSON 题库导入题目。
func (s *MilvusStore) LoadQuestionsFromFile(ctx context.Context, userID, filePath string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("milvus: read file %s: %w", filePath, err)
	}

	var questions []entity.BankQuestion
	if err := json.Unmarshal(data, &questions); err != nil {
		return fmt.Errorf("milvus: parse file %s: %w", filePath, err)
	}
	return s.LoadParsedQuestions(ctx, userID, filePath, questions)
}
