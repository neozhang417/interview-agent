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

// QuestionPlanner 出题规划 Agent
type QuestionPlanner struct {
	chatModel model.ChatModel
}

// NewQuestionPlanner 创建出题规划 Agent
func NewQuestionPlanner(chatModel model.ChatModel) *QuestionPlanner {
	return &QuestionPlanner{chatModel: chatModel}
}

// PlanDirections Phase 1：根据 JD + 简历规划出题方向
func (p *QuestionPlanner) PlanDirections(ctx context.Context, jd *imodel.JDAnalysis, match *imodel.ResumeMatchResult, weakPoints string) (*imodel.QuestionDirectionPlan, error) {
	jdJSON, _ := sonic.ConfigStd.MarshalIndent(jd, "", "  ")
	matchJSON, _ := sonic.ConfigStd.MarshalIndent(match, "", "  ")

	userMsg := fmt.Sprintf("## JD 分析结果\n\n%s\n\n## 简历匹配结果\n\n%s", string(jdJSON), string(matchJSON))

	if weakPoints != "" {
		userMsg += fmt.Sprintf("\n\n## 候选人历史薄弱点（请针对性加强考察）\n\n%s", weakPoints)
	}

	messages := []*schema.Message{
		schema.SystemMessage(directionPlannerPrompt),
		schema.UserMessage(userMsg),
	}

	resp, err := p.chatModel.Generate(ctx, messages)
	if err != nil {
		return nil, fmt.Errorf("question_planner: plan directions: %w", err)
	}

	result := &imodel.QuestionDirectionPlan{}
	content := common.ExtractJSON(resp.Content)
	if err := json.Unmarshal([]byte(content), result); err != nil {
		return nil, fmt.Errorf("question_planner: parse directions: %w\nraw: %s", err, resp.Content)
	}

	return result, nil
}

// AssembleQuestions Phase 2：根据方向 + 题库匹配结果生成最终题目
// directionDocs: 每个方向索引对应的题库匹配文档（可能为空）
func (p *QuestionPlanner) AssembleQuestions(ctx context.Context, jd *imodel.JDAnalysis, match *imodel.ResumeMatchResult, directions *imodel.QuestionDirectionPlan, directionDocs []string) (*imodel.QuestionPlan, error) {
	jdJSON, _ := sonic.ConfigStd.MarshalIndent(jd, "", "  ")
	matchJSON, _ := sonic.ConfigStd.MarshalIndent(match, "", "  ")

	// 构建每个方向 + 对应的题库匹配情况
	var directionsText string
	for i, d := range directions.Directions {
		directionsText += fmt.Sprintf("### 方向 %d: %s\n", i+1, d.Topic)
		directionsText += fmt.Sprintf("- 类型: %s, 难度: %s, 技能: %v\n", d.Type, d.Difficulty, d.Skills)
		if d.Context != "" {
			directionsText += fmt.Sprintf("- 简历上下文: %s\n", d.Context)
		}
		if i < len(directionDocs) && directionDocs[i] != "" {
			directionsText += fmt.Sprintf("- 题库匹配原题:\n%s\n", directionDocs[i])
		} else {
			directionsText += "- 题库匹配: 无匹配，请 LLM 自行出题\n"
		}
		directionsText += "\n"
	}

	userMsg := fmt.Sprintf("## JD 分析结果\n\n%s\n\n## 简历匹配结果\n\n%s\n\n## 出题方向与题库匹配\n\n%s",
		string(jdJSON), string(matchJSON), directionsText)

	messages := []*schema.Message{
		schema.SystemMessage(questionAssemblerPrompt),
		schema.UserMessage(userMsg),
	}

	resp, err := p.chatModel.Generate(ctx, messages)
	if err != nil {
		return nil, fmt.Errorf("question_planner: assemble questions: %w", err)
	}

	result := &imodel.QuestionPlan{}
	content := common.ExtractJSON(resp.Content)
	if err := json.Unmarshal([]byte(content), result); err != nil {
		return nil, fmt.Errorf("question_planner: parse questions: %w\nraw: %s", err, resp.Content)
	}

	return result, nil
}

// AdjustDifficulty 根据面试状态动态调整后续题目难度
func (p *QuestionPlanner) AdjustDifficulty(state *imodel.InterviewState) imodel.DifficultyLevel {
	// 连续答对 2 题以上 → 提高难度
	if state.ConsecutiveRight >= 2 {
		switch state.CurrentDifficulty {
		case imodel.DifficultyEasy:
			return imodel.DifficultyMedium
		case imodel.DifficultyMedium:
			return imodel.DifficultyHard
		default:
			return imodel.DifficultyHard
		}
	}

	// 连续答错 2 题以上 → 降低难度
	if state.ConsecutiveWrong >= 2 {
		switch state.CurrentDifficulty {
		case imodel.DifficultyHard:
			return imodel.DifficultyMedium
		case imodel.DifficultyMedium:
			return imodel.DifficultyEasy
		default:
			return imodel.DifficultyEasy
		}
	}

	// 保持当前难度
	return state.CurrentDifficulty
}
