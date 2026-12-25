// Package agent 实现 InterviewAgent 系统的各个 Agent
package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"interview-agent/common"
	"interview-agent/internal/const"
	imodel "interview-agent/internal/entity"
)

// JDAnalyzer JD 分析 Agent，负责解析岗位描述并提取结构化信息
type JDAnalyzer struct {
	chatModel model.BaseChatModel
}

// NewJDAnalyzer 创建 JD 分析 Agent
func NewJDAnalyzer(chatModel model.BaseChatModel) *JDAnalyzer {
	return &JDAnalyzer{chatModel: chatModel}
}

// Analyze 分析 JD 文本，返回结构化的分析结果
func (a *JDAnalyzer) Analyze(ctx context.Context, jdText string) (*imodel.JDAnalysis, error) {
	messages := []*schema.Message{
		schema.SystemMessage(jdAnalyzerPrompt),
		schema.UserMessage(fmt.Sprintf(consts.AnalyzeJDPrompt, jdText)),
	}

	resp, err := a.chatModel.Generate(ctx, messages)
	if err != nil {
		return nil, err
	}

	// 解析 JSON 响应
	result := &imodel.JDAnalysis{}
	content := common.ExtractJSON(resp.Content)
	if err := json.Unmarshal([]byte(content), result); err != nil {
		return nil, err
	}

	result.RawJD = jdText
	return result, nil
}
