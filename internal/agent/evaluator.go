package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"interview-agent/common"
	"interview-agent/internal/entity"
	"interview-agent/internal/prompts"
)

// Evaluator 评估 Agent，负责生成面试评估报告
type Evaluator struct {
	chatModel model.BaseChatModel
}

// NewEvaluator 创建评估 Agent
func NewEvaluator(chatModel model.BaseChatModel) *Evaluator {
	return &Evaluator{chatModel: chatModel}
}

// Evaluate 生成面试评估报告。userTerminated 表示面试是否由用户主动终止。
func (e *Evaluator) Evaluate(ctx context.Context, state *entity.InterviewState, position string, candidateName string, userTerminated bool) (*entity.EvaluationReport, error) {
	// 构建面试过程摘要
	var qaText string
	for i, qa := range state.QAHistory {
		qaText += fmt.Sprintf("### 第 %d 题（%s / %s）\n", i+1, qa.Question.Type, qa.Question.Difficulty)
		qaText += fmt.Sprintf("**主考点**：%s\n", qa.Question.Topic)
		qaText += fmt.Sprintf("**题目**：%s\n", qa.Question.Content)
		qaText += fmt.Sprintf("**回答**：%s\n", qa.UserAnswer)
		qaText += fmt.Sprintf("**即时得分**：%.0f\n\n", qa.Score)
	}

	terminatedNote := ""
	if userTerminated {
		terminatedNote = fmt.Sprintf(prompts.TerminatedInterviewNote,
			state.TotalQuestions, len(state.QAHistory))
	}

	userMsg := fmt.Sprintf(prompts.EvaluateInterview,
		position, candidateName, state.TotalQuestions, len(state.QAHistory),
		func() string {
			if userTerminated {
				return "用户主动终止"
			}
			return "正常完成"
		}(), terminatedNote, qaText)

	messages := []*schema.Message{
		schema.SystemMessage(prompts.EvaluatorSystem),
		schema.UserMessage(userMsg),
	}

	resp, err := e.chatModel.Generate(ctx, messages)
	if err != nil {
		return nil, err
	}

	result := &entity.EvaluationReport{}
	content := common.ExtractJSON(resp.Content)
	if err := json.Unmarshal([]byte(content), result); err != nil {
		return nil, err
	}

	result.SessionID = state.SessionID
	result.CandidateName = candidateName
	result.Position = position
	// 名称只取自已答题目，不能由评估模型重新命名或补入未考察的方向。
	result.Topics = nil
	for _, qa := range state.QAHistory {
		if topic := qa.Question.Topic; topic != "" && !slices.Contains(result.Topics, topic) {
			result.Topics = append(result.Topics, topic)
		}
	}
	result.CreatedAt = time.Now()

	return result, nil
}

// FormatReport 将评估报告格式化为 Markdown
func FormatReport(report *entity.EvaluationReport) string {
	md := fmt.Sprintf("# 面试评估报告\n\n")
	md += fmt.Sprintf("- **候选人**：%s\n", report.CandidateName)
	md += fmt.Sprintf("- **目标岗位**：%s\n", report.Position)
	md += fmt.Sprintf("- **综合得分**：%.1f / 100（%s）\n", report.OverallScore, report.OverallLevel)
	md += fmt.Sprintf("- **评估时间**：%s\n\n", report.CreatedAt.Format("2006-01-02 15:04"))

	md += "## 各维度得分\n\n"
	md += "| 维度 | 得分 |\n|------|------|\n"
	for dim, score := range report.DimensionScore {
		md += fmt.Sprintf("| %s | %.1f |\n", dim, score)
	}

	md += "\n## 优势\n\n"
	for _, s := range report.Strengths {
		md += fmt.Sprintf("- %s\n", s)
	}

	md += "\n## 待提升\n\n"
	for _, w := range report.Weaknesses {
		md += fmt.Sprintf("- %s\n", w)
	}

	md += "\n## 逐题点评\n\n"
	for i, review := range report.DetailedReview {
		md += fmt.Sprintf("### 第 %d 题（%.0f分）\n", i+1, review.Score)
		md += fmt.Sprintf("**题目**：%s\n\n", review.QuestionContent)
		md += fmt.Sprintf("**点评**：%s\n\n", review.Comment)
	}

	md += fmt.Sprintf("\n## 综合评语\n\n%s\n", report.Summary)

	return md
}
