package graph

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"interview-agent/internal/entity"
	"interview-agent/internal/prompts"
	"interview-agent/internal/rag"
	"interview-agent/internal/storage/cache"
)

type topicModel struct {
	model.ToolCallingChatModel
	planningPrompt string
	secondRun      bool
}

func (m *topicModel) Generate(_ context.Context, msgs []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	var output string
	switch prompt := msgs[0].Content; prompt {
	case prompts.JDAnalyzerSystem:
		output = `{"required_skills":[{"name":"MySQL"}]}`
	case prompts.ResumeMatcherSystem, prompts.ReviewPlannerSystem:
		output = `{}`
	case prompts.DirectionPlannerSystem:
		m.planningPrompt = msgs[1].Content
		output = `{"directions":[
			{"topic":"MVCC","type":"basic","difficulty":"medium","search_query":"mvcc","skills":["MySQL","数据库"]},
			{"topic":"Redis 缓存一致性","type":"experience","difficulty":"medium","skills":["Redis"]}
		]}`
		if m.secondRun {
			output = strings.NewReplacer("MVCC", "mvcc", "Redis 缓存一致性", "redis缓存一致性").Replace(output)
		}
	case prompts.QuestionAssemblerSystem:
		output = `{"questions":[{"id":"q1","type":"experience","difficulty":"medium","content":"如何保证缓存一致性？"}]}`
	case prompts.EvaluatorSystem:
		output = `{"topics":["模型杜撰的考点"]}`
	default:
		switch {
		case len(msgs) == 4 && strings.Contains(msgs[3].Content, "遗漏的知识点"):
			output = "能展开讲讲读视图吗？"
		case strings.HasPrefix(prompt, "请基于以下信息更新候选人画像"):
			output = "画像"
		case strings.Contains(prompt, "主考点：MVCC"):
			score := 45
			if m.secondRun {
				score = 75
			}
			output = fmt.Sprintf(`{"score":%d,"should_follow_up":true,"key_points_missed":["读视图"]}`, score)
		case strings.Contains(prompt, "主考点：Redis 缓存一致性"):
			output = `{"score":90}`
		default:
			return nil, fmt.Errorf("unexpected prompt: %.80s", prompt)
		}
	}
	return schema.AssistantMessage(output, nil), nil
}

func (*topicModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage("问题", nil)}), nil
}

func TestTopicsAcrossInterviews(t *testing.T) {
	store := cache.NewMemoryStore()
	bm := rag.NewBM25Manager(10)
	bm.ReplaceFile("u", "test.md", rag.QuestionDocuments("u", "test.md", []entity.BankQuestion{
		{ID: "b1", Content: "mvcc details", Reference: "参考答案"},
	}))
	cb := &InterviewCallbacks{
		OnStageChange: func(string, string) {},
		OnQuestion:    func(int, string) {},
		OnScore:       func(*entity.AnswerScore) {},
		OnReport:      func(string) {},
		OnReviewPlan:  func(string) {},
		GetUserAnswer: func() (string, error) { return "回答", nil },
	}
	want := []string{"MVCC", "Redis 缓存一致性"}
	for i := 1; i <= 2; i++ {
		m := &topicModel{secondRun: i == 2}
		o := NewOrchestrator(&OrchestratorConfig{ChatModel: m, Store: store, RerankerType: "none", BM25Manager: bm})
		session, err := o.RunInterview(t.Context(), "JD", "resume", "u", cb)
		if err != nil {
			t.Fatal(err)
		}
		qa := session.InterviewState.QAHistory
		if len(qa) != 2 || !qa[0].FollowUpUsed || qa[0].Question.Source == "" || qa[0].Question.Topic != want[0] || qa[1].Question.Topic != want[1] {
			t.Fatalf("unexpected bank and generated questions: %+v", qa)
		}
		p, err := store.LoadProfile(t.Context(), "u")
		if err != nil {
			t.Fatal(err)
		}
		if len(p.WeakPoints) != 1 || p.WeakPoints[0].Topic != "MVCC" || p.WeakPoints[0].HitCount != i {
			t.Fatalf("round %d: %+v", i, p.WeakPoints)
		}
		if len(p.InterviewHist) != i || !slices.Equal(p.InterviewHist[0].Topics, want) {
			t.Fatalf("unexpected interview history: %+v", p.InterviewHist)
		}
		if i == 2 {
			if !strings.Contains(m.planningPrompt, "MVCC：历史加权分 45.00") || !strings.Contains(m.planningPrompt, "Redis 缓存一致性") || strings.Contains(m.planningPrompt, "Redis 缓存一致性：历史加权分") {
				t.Errorf("unexpected planning history: %s", m.planningPrompt)
			}
			if qa[0].Score != 75 || p.WeakPoints[0].Score != 54 || p.WeakPoints[0].WrongCount != 1 {
				t.Errorf("raw score %v, weak point %+v", qa[0].Score, p.WeakPoints[0])
			}
		}
	}
}
