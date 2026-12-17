package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"interview-agent/common"

	"github.com/bytedance/sonic"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	imodel "interview-agent/internal/entity"
)

// ResumeMatcher 简历匹配 Agent，负责分析简历与 JD 的匹配度
type ResumeMatcher struct {
	chatModel model.ChatModel
}

// NewResumeMatcher 创建简历匹配 Agent
func NewResumeMatcher(chatModel model.ChatModel) *ResumeMatcher {
	return &ResumeMatcher{chatModel: chatModel}
}

// Match 分析简历与 JD 的匹配度
func (m *ResumeMatcher) Match(ctx context.Context, jdAnalysis *imodel.JDAnalysis, resume *imodel.Resume) (*imodel.ResumeMatchResult, error) {
	// 构造 JD 分析摘要
	jdSummary := formatJDForMatching(jdAnalysis)
	resumeSummary := formatResumeForMatching(resume)

	messages := []*schema.Message{
		schema.SystemMessage(resumeMatcherPrompt),
		schema.UserMessage(fmt.Sprintf("## 岗位 JD 分析结果\n\n%s\n\n## 候选人简历\n\n%s", jdSummary, resumeSummary)),
	}

	resp, err := m.chatModel.Generate(ctx, messages)
	if err != nil {
		return nil, fmt.Errorf("resume_matcher: generate: %w", err)
	}

	result := &imodel.ResumeMatchResult{}
	content := common.ExtractJSON(resp.Content)
	if err := json.Unmarshal([]byte(content), result); err != nil {
		return nil, fmt.Errorf("resume_matcher: parse response: %w\nraw: %s", err, resp.Content)
	}

	return result, nil
}

// formatJDForMatching 将 JD 分析结果格式化为便于匹配的文本
func formatJDForMatching(jd *imodel.JDAnalysis) string {
	data, _ := sonic.ConfigStd.MarshalIndent(jd, "", "  ")
	return string(data)
}

// formatResumeForMatching 将简历格式化为便于匹配的文本
func formatResumeForMatching(resume *imodel.Resume) string {
	if resume.RawText != "" {
		return resume.RawText
	}
	data, _ := sonic.ConfigStd.MarshalIndent(resume, "", "  ")
	return string(data)
}
