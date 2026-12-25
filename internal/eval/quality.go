package eval

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"interview-agent/common"
	"interview-agent/internal/const"
)

// Evaluator RAG 质量评估器
type Evaluator struct {
	chatModel model.BaseChatModel
}

// NewEvaluator 创建 RAG 评估器
func NewEvaluator(chatModel model.BaseChatModel) *Evaluator {
	return &Evaluator{chatModel: chatModel}
}

// Evaluate 评估 RAG 输出质量
func (e *Evaluator) Evaluate(ctx context.Context, question string, docs []*schema.Document, answer string) (*EvalResult, error) {
	// 格式化检索文档
	var docsText string
	for i, doc := range docs {
		docsText += fmt.Sprintf("[文档%d] %s\n", i+1, doc.Content)
	}

	prompt := fmt.Sprintf(consts.RAGEvalPrompt, question, docsText, answer)
	messages := []*schema.Message{
		schema.UserMessage(prompt),
	}

	resp, err := e.chatModel.Generate(ctx, messages)
	if err != nil {
		return nil, err
	}

	var raw struct {
		Faithfulness float64 `json:"faithfulness"`
		Relevance    float64 `json:"relevance"`
		Completeness float64 `json:"completeness"`
		Reasoning    string  `json:"reasoning"`
	}
	content := common.ExtractJSON(resp.Content)
	if err := json.Unmarshal([]byte(content), &raw); err != nil {
		return nil, err
	}

	return &EvalResult{
		Faithfulness: raw.Faithfulness,
		Relevance:    raw.Relevance,
		Completeness: raw.Completeness,
		Overall:      (raw.Faithfulness + raw.Relevance + raw.Completeness) / 3,
	}, nil
}

// EvaluateQuestionBank 评估题库与 JD 的匹配质量（在线题库诊断）
func (e *Evaluator) EvaluateQuestionBank(ctx context.Context, jdSkills string, docs []*schema.Document) (*QuestionBankEvalResult, error) {
	var docsText string
	for i, doc := range docs {
		docsText += fmt.Sprintf("[题目%d] %s\n", i+1, doc.Content)
	}

	prompt := fmt.Sprintf(consts.QuestionBankEvalPrompt, jdSkills, len(docs), docsText)
	messages := []*schema.Message{
		schema.UserMessage(prompt),
	}

	resp, err := e.chatModel.Generate(ctx, messages)
	if err != nil {
		return nil, err
	}

	var result QuestionBankEvalResult
	content := common.ExtractJSON(resp.Content)
	if err := json.Unmarshal([]byte(content), &result); err != nil {
		return nil, err
	}

	result.Completeness = result.Recall // 保持兼容
	result.Overall = (result.Precision + result.Recall + result.Relevance) / 3
	return &result, nil
}
