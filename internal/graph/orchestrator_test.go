package graph

import (
	"context"
	"errors"
	"slices"
	"testing"

	"interview-agent/internal/entity"
)

func TestInterviewGraph(t *testing.T) {
	all := []string{"jd_analysis", "resume_match", "question_plan", "interview", "weak_review", "evaluation", "review_plan"}
	for _, tc := range []struct {
		name    string
		quit    bool
		answers int
		failAt  string
		want    []string
	}{
		{"complete", false, 2, "", all},
		{"quit before answering", true, 0, "", all[:4]},
		{"quit after answering", true, 1, "", all},
		{"evaluation fails", false, 1, "evaluation", all[:6]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			ic := &interviewCtx{}
			steps := new(Orchestrator).steps()
			var visited []string
			failure := errors.New("node failed")
			// 保留实际节点顺序和分支，只替换依赖外部服务的业务逻辑。
			for i, step := range steps {
				steps[i].run = func(_ context.Context, current *interviewCtx) error {
					if current != ic {
						return errors.New("unexpected interview context")
					}
					visited = append(visited, step.name)
					if step.name == "interview" {
						current.userTerminated = tc.quit
						current.state = &entity.InterviewState{QAHistory: make([]entity.QAPair, tc.answers)}
					}
					if step.name == tc.failAt {
						return failure
					}
					return nil
				}
			}
			graph, err := compileInterviewGraph(ctx, ic, steps)
			if err != nil {
				t.Fatal(err)
			}
			_, err = graph.Invoke(ctx, "")
			if tc.failAt == "" && err != nil || tc.failAt != "" && !errors.Is(err, failure) {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Equal(visited, tc.want) {
				t.Fatalf("visited %v, want %v", visited, tc.want)
			}
		})
	}
}
