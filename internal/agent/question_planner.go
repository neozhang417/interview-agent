package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/bytedance/sonic"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"interview-agent/common"
	"interview-agent/internal/const"
	"interview-agent/internal/entity"
	"interview-agent/internal/prompts"
)

// QuestionPlanner 出题规划 Agent
type QuestionPlanner struct {
	chatModel model.BaseChatModel
}

// NewQuestionPlanner 创建出题规划 Agent
func NewQuestionPlanner(chatModel model.BaseChatModel) *QuestionPlanner {
	return &QuestionPlanner{chatModel: chatModel}
}

// PlanDirections Phase 1：根据 JD + 简历规划出题方向
func (p *QuestionPlanner) PlanDirections(ctx context.Context, jd *entity.JDAnalysis, match *entity.ResumeMatchResult, weakPoints string) (*entity.QuestionDirectionPlan, error) {
	jdJSON, _ := sonic.ConfigStd.MarshalIndent(jd, "", "  ")
	matchJSON, _ := sonic.ConfigStd.MarshalIndent(match, "", "  ")

	userMsg := fmt.Sprintf(prompts.PlanDirections, string(jdJSON), string(matchJSON))

	if weakPoints != "" {
		userMsg += fmt.Sprintf(prompts.WeakPoints, weakPoints)
	}

	messages := []*schema.Message{
		schema.SystemMessage(prompts.DirectionPlannerSystem),
		schema.UserMessage(userMsg),
	}

	resp, err := p.chatModel.Generate(ctx, messages)
	if err != nil {
		return nil, err
	}

	result := &entity.QuestionDirectionPlan{}
	content := common.ExtractJSON(resp.Content)
	if err := json.Unmarshal([]byte(content), result); err != nil {
		return nil, err
	}

	return result, nil
}

// AssembleQuestions Phase 2：根据方向 + 题库匹配结果生成最终题目
// directionDocs: 每个方向索引对应的题库匹配文档（可能为空）
func (p *QuestionPlanner) AssembleQuestions(ctx context.Context, jd *entity.JDAnalysis, match *entity.ResumeMatchResult, directions *entity.QuestionDirectionPlan, directionDocs []string) (*entity.QuestionPlan, error) {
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

	userMsg := fmt.Sprintf(prompts.AssembleQuestions,
		string(jdJSON), string(matchJSON), directionsText)

	messages := []*schema.Message{
		schema.SystemMessage(prompts.QuestionAssemblerSystem),
		schema.UserMessage(userMsg),
	}

	resp, err := p.chatModel.Generate(ctx, messages)
	if err != nil {
		return nil, err
	}

	result := &entity.QuestionPlan{}
	content := common.ExtractJSON(resp.Content)
	if err := json.Unmarshal([]byte(content), result); err != nil {
		return nil, err
	}

	return result, nil
}

// AdjustDifficulty 根据面试状态动态调整后续题目难度
func (p *QuestionPlanner) AdjustDifficulty(state *entity.InterviewState) consts.DifficultyLevel {
	// 连续答对 2 题以上 → 提高难度
	if state.ConsecutiveRight >= 2 {
		switch state.CurrentDifficulty {
		case consts.DifficultyEasy:
			return consts.DifficultyMedium
		case consts.DifficultyMedium:
			return consts.DifficultyHard
		default:
			return consts.DifficultyHard
		}
	}

	// 连续答错 2 题以上 → 降低难度
	if state.ConsecutiveWrong >= 2 {
		switch state.CurrentDifficulty {
		case consts.DifficultyHard:
			return consts.DifficultyMedium
		case consts.DifficultyMedium:
			return consts.DifficultyEasy
		default:
			return consts.DifficultyEasy
		}
	}

	// 保持当前难度
	return state.CurrentDifficulty
}
