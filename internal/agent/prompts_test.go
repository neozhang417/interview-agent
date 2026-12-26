package agent

import (
	"strings"
	"testing"

	"interview-agent/internal/const"
	"interview-agent/internal/entity"
)

func TestRenderInterviewerPrompt(t *testing.T) {
	state := &entity.InterviewState{
		CurrentQuestion:   3,
		TotalQuestions:    12,
		CurrentDifficulty: consts.DifficultyMedium,
	}
	position := "Go 后端（100% 远程）"
	got, err := renderInterviewerPrompt(state, position)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{position, "3/12", "medium"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in prompt: %s", want, got)
		}
	}
	if strings.Contains(got, "候选人画像") {
		t.Errorf("empty profile section should be omitted: %s", got)
	}

	state.CandidateProfile = "熟悉 Go 模板 {{.Position}}\n需要加强 SQL"
	got, err = renderInterviewerPrompt(state, position)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "候选人画像") || !strings.Contains(got, state.CandidateProfile) {
		t.Errorf("profile should be included verbatim: %s", got)
	}
}
