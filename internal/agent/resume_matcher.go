package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/bytedance/sonic"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"interview-agent/common"
	"interview-agent/internal/entity"
	"interview-agent/internal/prompts"
)

// ResumeMatcher 简历匹配 Agent，负责分析简历与 JD 的匹配度
type ResumeMatcher struct {
	chatModel model.BaseChatModel
}

// NewResumeMatcher 创建简历匹配 Agent
func NewResumeMatcher(chatModel model.BaseChatModel) *ResumeMatcher {
	return &ResumeMatcher{chatModel: chatModel}
}

// Match 分析简历与 JD 的匹配度
func (m *ResumeMatcher) Match(ctx context.Context, jdAnalysis *entity.JDAnalysis, resume *entity.Resume) (*entity.ResumeMatchResult, error) {
	// 构造 JD 分析摘要
	jdSummary := formatJDForMatching(jdAnalysis)
	resumeSummary := formatResumeForMatching(resume)

	messages := []*schema.Message{
		schema.SystemMessage(prompts.ResumeMatcherSystem),
		schema.UserMessage(fmt.Sprintf(prompts.MatchResume, jdSummary, resumeSummary)),
	}

	resp, err := m.chatModel.Generate(ctx, messages)
	if err != nil {
		return nil, err
	}

	result := &entity.ResumeMatchResult{}
	content := common.ExtractJSON(resp.Content)
	if err := json.Unmarshal([]byte(content), result); err != nil {
		return nil, err
	}

	return result, nil
}

// formatJDForMatching 将 JD 分析结果格式化为便于匹配的文本
func formatJDForMatching(jd *entity.JDAnalysis) string {
	data, _ := sonic.ConfigStd.MarshalIndent(jd, "", "  ")
	return string(data)
}

// formatResumeForMatching 将简历格式化为便于匹配的文本
func formatResumeForMatching(resume *entity.Resume) string {
	if resume.RawText != "" {
		return resume.RawText
	}
	data, _ := sonic.ConfigStd.MarshalIndent(resume, "", "  ")
	return string(data)
}
