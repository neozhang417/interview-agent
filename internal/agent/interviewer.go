package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"interview-agent/common"
	"interview-agent/internal/entity"
	"interview-agent/internal/prompts"
)

// Interviewer 面试官 Agent，负责主持面试对话
type Interviewer struct {
	chatModel model.BaseChatModel
}

// NewInterviewer 创建面试官 Agent
func NewInterviewer(chatModel model.BaseChatModel) *Interviewer {
	return &Interviewer{chatModel: chatModel}
}

// AskQuestion 提出面试题目（支持流式输出）
func (iv *Interviewer) AskQuestion(ctx context.Context, state *entity.InterviewState, question *entity.PlannedQuestion, position string) (string, error) {
	systemMsg, err := renderInterviewerPrompt(state, position)
	if err != nil {
		return "", err
	}

	// 构建对话历史
	messages := []*schema.Message{
		schema.SystemMessage(systemMsg),
	}

	// 添加之前的问答历史（最近 3 轮）
	historyStart := 0
	if len(state.QAHistory) > 3 {
		historyStart = len(state.QAHistory) - 3
	}
	for _, qa := range state.QAHistory[historyStart:] {
		messages = append(messages,
			schema.AssistantMessage(qa.Question.Content, nil),
			schema.UserMessage(qa.UserAnswer),
		)
	}

	// 添加当前要提出的问题指令
	messages = append(messages,
		schema.UserMessage(fmt.Sprintf(prompts.AskQuestion, question.Content)),
	)

	resp, err := iv.chatModel.Generate(ctx, messages)
	if err != nil {
		return "", err
	}

	return resp.Content, nil
}

// AskQuestionStream 提出面试题目（流式输出）
func (iv *Interviewer) AskQuestionStream(ctx context.Context, state *entity.InterviewState, question *entity.PlannedQuestion, position string) (*schema.StreamReader[*schema.Message], error) {
	systemMsg, err := renderInterviewerPrompt(state, position)
	if err != nil {
		return nil, err
	}

	messages := []*schema.Message{
		schema.SystemMessage(systemMsg),
	}

	historyStart := 0
	if len(state.QAHistory) > 3 {
		historyStart = len(state.QAHistory) - 3
	}
	for _, qa := range state.QAHistory[historyStart:] {
		messages = append(messages,
			schema.AssistantMessage(qa.Question.Content, nil),
			schema.UserMessage(qa.UserAnswer),
		)
	}

	messages = append(messages,
		schema.UserMessage(fmt.Sprintf(prompts.AskQuestion, question.Content)),
	)

	return iv.chatModel.Stream(ctx, messages)
}

// ScoreAnswer 评估候选人的回答
func (iv *Interviewer) ScoreAnswer(ctx context.Context, question *entity.PlannedQuestion, answer string) (*entity.AnswerScore, error) {
	prompt := fmt.Sprintf(prompts.Score, question.Topic, question.Content, answer, question.Reference)

	messages := []*schema.Message{
		schema.UserMessage(prompt),
	}

	resp, err := iv.chatModel.Generate(ctx, messages)
	if err != nil {
		return nil, err
	}

	result := &entity.AnswerScore{}
	content := common.ExtractJSON(resp.Content)
	if err := json.Unmarshal([]byte(content), result); err != nil {
		return nil, err
	}

	return result, nil
}

// UpdateCandidateProfile 根据本轮评分结果更新候选人动态画像
func (iv *Interviewer) UpdateCandidateProfile(ctx context.Context, currentProfile string, questionNum int, question *entity.PlannedQuestion, score *entity.AnswerScore) (string, error) {
	prevProfile := "（首次作答，暂无历史画像）"
	if currentProfile != "" {
		prevProfile = "当前画像：\n" + currentProfile
	}

	messages := []*schema.Message{
		schema.UserMessage(fmt.Sprintf(prompts.UpdateProfile,
			prevProfile,
			questionNum,
			question.Topic,
			strings.Join(question.Skills, "、"),
			score.Score,
			strings.Join(score.KeyPointsHit, "、"),
			strings.Join(score.KeyPointsMissed, "、"),
		)),
	}

	resp, err := iv.chatModel.Generate(ctx, messages)
	if err != nil {
		return currentProfile, err
	}

	return resp.Content, nil
}

// FollowUp 基于候选人的实际回答动态生成追问
// question: 当前题目，answer: 候选人的实际回答，feedback: 评分反馈，missedPoints: 遗漏的知识点
func (iv *Interviewer) FollowUp(ctx context.Context, state *entity.InterviewState, question *entity.PlannedQuestion, answer string, feedback string, missedPoints []string, position string) (string, error) {
	systemMsg, err := renderInterviewerPrompt(state, position)
	if err != nil {
		return "", err
	}

	messages := []*schema.Message{
		schema.SystemMessage(systemMsg),
		// 当前这轮的问答（不是历史里的，是正在进行的）
		schema.AssistantMessage(question.Content, nil),
		schema.UserMessage(answer),
	}

	prompt := fmt.Sprintf(prompts.FollowUp, feedback, strings.Join(missedPoints, "、"))

	messages = append(messages, schema.UserMessage(prompt))

	resp, err := iv.chatModel.Generate(ctx, messages)
	if err != nil {
		return "", err
	}

	return resp.Content, nil
}

// CollectStreamContent 收集流式输出的完整内容
func CollectStreamContent(stream *schema.StreamReader[*schema.Message]) (string, error) {
	var content string
	for {
		msg, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return content, err
		}
		content += msg.Content
	}
	return content, nil
}
