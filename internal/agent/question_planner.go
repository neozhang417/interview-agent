package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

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
func (p *QuestionPlanner) PlanDirections(ctx context.Context, jd *entity.JDAnalysis, match *entity.ResumeMatchResult, weakPoints string, knownTopics []string) (*entity.QuestionDirectionPlan, error) {
	jdJSON, _ := sonic.ConfigStd.MarshalIndent(jd, "", "  ")
	matchJSON, _ := sonic.ConfigStd.MarshalIndent(match, "", "  ")

	topicsJSON, err := json.Marshal(knownTopics)
	if err != nil {
		return nil, err
	}
	userMsg := fmt.Sprintf(prompts.PlanDirections, string(jdJSON), string(matchJSON), topicsJSON)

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
	if err := normalizeTopics(result.Directions, knownTopics); err != nil {
		return nil, err
	}

	return result, nil
}

// 同一考点优先沿用历史拼写，其次沿用本轮首次出现的名称。语义同义词由规划提示词引导复用。
func normalizeTopics(directions []entity.QuestionDirection, known []string) error {
	names := make(map[string]string)
	canonical := func(raw string) string {
		name := strings.Join(strings.Fields(raw), " ")
		key := entity.TopicKey(name)
		if prev, ok := names[key]; ok {
			return prev
		}
		names[key] = name
		return name
	}
	for _, topic := range known {
		canonical(topic)
	}
	for i := range directions {
		d := &directions[i]
		d.Topic = canonical(d.Topic)
		if d.Topic == "" {
			d.Topic = canonical(d.SearchQuery)
		}
		if d.Topic == "" {
			return fmt.Errorf("出题方向 %d 缺少主考点和检索词", i+1)
		}
	}
	return nil
}

// AssembleQuestions Phase 2：根据方向 + 题库匹配结果生成最终题目
// directionDocs: 每个方向索引对应的题库匹配文档（可能为空）
func (p *QuestionPlanner) AssembleQuestions(ctx context.Context, jd *entity.JDAnalysis, match *entity.ResumeMatchResult, directions *entity.QuestionDirectionPlan, directionDocs []string) (*entity.QuestionPlan, error) {
	jdJSON, _ := sonic.ConfigStd.MarshalIndent(jd, "", "  ")
	matchJSON, _ := sonic.ConfigStd.MarshalIndent(match, "", "  ")

	// 构建每个方向 + 对应的题库匹配情况
	var directionsText string
	byID := make(map[string]entity.QuestionDirection, len(directions.Directions))
	for i, d := range directions.Directions {
		id := fmt.Sprintf("q%d", i+1)
		byID[id] = d
		directionsText += fmt.Sprintf("### 方向 %s: %s\n", id, d.Topic)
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
	// 模型可能改变输出顺序。按方向 ID 回填主考点，不能按返回下标猜测。
	for i := range result.Questions {
		q := &result.Questions[i]
		d, ok := byID[q.ID]
		if !ok {
			return nil, fmt.Errorf("组装题目返回了未知或重复的方向 ID %q", q.ID)
		}
		q.Topic = d.Topic
		q.Skills = d.Skills
		delete(byID, q.ID)
	}
	if len(byID) > 0 {
		return nil, fmt.Errorf("组装题目缺少 %d 个出题方向", len(byID))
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
