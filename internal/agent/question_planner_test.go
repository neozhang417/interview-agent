package agent

import (
	"context"
	"slices"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"interview-agent/internal/entity"
)

func TestNormalizeTopics(t *testing.T) {
	dirs := []entity.QuestionDirection{
		{Topic: " redis缓存一致性 "},
		{Topic: "  Redis   缓存穿透 "},
		{Topic: "REDIS缓存穿透"},
		{Topic: " ", SearchQuery: " MVCC "},
	}
	if err := normalizeTopics(dirs, []string{"Redis 缓存一致性"}); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"Redis 缓存一致性", "Redis 缓存穿透", "Redis 缓存穿透", "MVCC"} {
		if dirs[i].Topic != want {
			t.Errorf("direction %d: got %q, want %q", i, dirs[i].Topic, want)
		}
	}
	if err := normalizeTopics([]entity.QuestionDirection{{Skills: []string{"Redis"}}}, nil); err == nil {
		t.Fatal("a broad skill alone cannot identify a topic")
	}
}

type assemblyModel struct {
	model.BaseChatModel
	output string
}

func (m assemblyModel) Generate(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
	return schema.AssistantMessage(m.output, nil), nil
}

func TestAssembleQuestionsUsesDirectionID(t *testing.T) {
	plan := &entity.QuestionDirectionPlan{Directions: []entity.QuestionDirection{
		{Topic: "MVCC", Skills: []string{"MySQL"}},
		{Topic: "缓存穿透", Skills: []string{"Redis"}},
	}}
	assemble := func(questions string) (*entity.QuestionPlan, error) {
		p := NewQuestionPlanner(assemblyModel{output: `{"questions":[` + questions + `]}`})
		return p.AssembleQuestions(t.Context(), nil, nil, plan, nil)
	}
	result, err := assemble(`{"id":"q2","topic":"错误考点","skills":["错误标签"]},{"id":"q1"}`)
	if err != nil {
		t.Fatal(err)
	}
	for i, q := range result.Questions {
		want := plan.Directions[1-i]
		if q.Topic != want.Topic || !slices.Equal(q.Skills, want.Skills) {
			t.Errorf("question %s: got %+v, want %+v", q.ID, q, want)
		}
	}
	for _, invalid := range []string{`{"id":"q1"}`, `{"id":"q1"},{"id":"q1"}`, `{"id":"q3"},{"id":"q1"}`} {
		if _, err := assemble(invalid); err == nil {
			t.Errorf("accepted ambiguous mapping: %s", invalid)
		}
	}
}
