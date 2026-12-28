package graph

import (
	"context"
	"encoding/json"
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
	planningPrompt  string
	secondRun       bool
	generations     int
	questionPrompts []string
}

func (m *topicModel) Generate(_ context.Context, msgs []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	m.generations++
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
		case strings.Contains(prompt, "主考点：MVCC"):
			switch {
			case strings.Contains(prompt, "候选人回答：补充回答"):
				output = `{"score":95,"key_points_hit":["读视图"],"new_facts":["维护过订单服务"]}`
			case m.secondRun:
				output = `{"score":75,"should_follow_up":true,"key_points_hit":["可见性规则"],"key_points_missed":["读视图"]}`
			default:
				output = `{"score":45,"should_follow_up":true,"key_points_hit":["版本链"],"key_points_missed":["读视图","可见性规则"],"new_facts":["开发过定时任务系统"]}`
			}
		case strings.Contains(prompt, "主考点：Redis 缓存一致性"):
			output = `{"score":90}`
		default:
			return nil, fmt.Errorf("unexpected prompt: %.80s", prompt)
		}
	}
	return schema.AssistantMessage(output, nil), nil
}

func (m *topicModel) Stream(_ context.Context, msgs []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.questionPrompts = append(m.questionPrompts, msgs[0].Content)
	return schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage("问题", nil)}), nil
}

func TestTopicsAcrossInterviews(t *testing.T) {
	store := cache.NewMemoryStore()
	bm := rag.NewBM25Manager(10)
	bm.ReplaceFile("u", "test.md", rag.QuestionDocuments("u", "test.md", []entity.BankQuestion{
		{ID: "b1", Content: "mvcc details", Reference: "参考答案"},
	}))
	var followUp bool
	cb := &InterviewCallbacks{
		OnStageChange: func(string, string) {},
		OnQuestion:    func(_ int, question string) { followUp = strings.HasPrefix(question, "[追问]") },
		OnScore:       func(*entity.AnswerScore) {},
		OnReport:      func(string) {},
		OnReviewPlan:  func(string) {},
		GetUserAnswer: func() (string, error) {
			if followUp {
				return "补充回答", nil
			}
			return "回答", nil
		},
	}
	want := []string{"MVCC", "Redis 缓存一致性"}
	for i := 1; i <= 2; i++ {
		m := &topicModel{secondRun: i == 2}
		o := NewOrchestrator(&OrchestratorConfig{ChatModel: m, Store: store, RerankerType: "none", BM25Manager: bm})
		session, err := o.RunInterview(t.Context(), "JD", "resume", "u", cb)
		if err != nil {
			t.Fatal(err)
		}
		// 6 次准备和总结，2 次主回答评分，追问及追问评分各 1 次。提问走流式接口。
		if m.generations != 10 || len(m.questionPrompts) != 2 {
			t.Fatalf("unexpected model calls: generate=%d stream=%d", m.generations, len(m.questionPrompts))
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
		short := session.InterviewState.CandidateProfile
		long := p.WeakPoints[0]
		if len(short.Topics) != 2 || short.Topics["mvcc"].HitCount != 1 || short.Topics["mvcc"].Score != qa[0].Score {
			t.Fatalf("unexpected session profile: %+v", short)
		}
		stored, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(stored), "定时任务系统") || strings.Contains(string(stored), "订单服务") {
			t.Fatalf("session facts persisted: %s", stored)
		}
		if i == 1 {
			if !slices.Equal(short.Facts, []string{"开发过定时任务系统", "维护过订单服务"}) || !strings.Contains(m.questionPrompts[1], "定时任务系统") {
				t.Errorf("facts missing from next question: %+v", short)
			}
			if !slices.Equal(long.MasteredPoints, []string{"版本链", "读视图"}) || !slices.Equal(long.MissingPoints, []string{"可见性规则"}) {
				t.Errorf("unexpected points after follow-up: %+v", long)
			}
		}
		if i == 2 {
			if !strings.Contains(m.planningPrompt, "优先考察：可见性规则") || strings.Contains(m.planningPrompt, "读视图") || strings.Contains(m.questionPrompts[1], "定时任务系统") {
				t.Errorf("unexpected history in second interview: %s", m.planningPrompt)
			}
			if len(long.MissingPoints) != 0 || !slices.Equal(long.MasteredPoints, []string{"版本链", "读视图", "可见性规则"}) {
				t.Errorf("unexpected points after second interview: %+v", long)
			}
			if !strings.Contains(m.planningPrompt, "MVCC：历史加权分 45.00") || !strings.Contains(m.planningPrompt, "Redis 缓存一致性") || strings.Contains(m.planningPrompt, "Redis 缓存一致性：历史加权分") {
				t.Errorf("unexpected planning history: %s", m.planningPrompt)
			}
			if qa[0].Score != 75 || p.WeakPoints[0].Score != 54 || p.WeakPoints[0].WrongCount != 1 {
				t.Errorf("raw score %v, weak point %+v", qa[0].Score, p.WeakPoints[0])
			}
		}
	}
}
