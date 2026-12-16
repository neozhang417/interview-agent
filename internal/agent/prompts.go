package agent

import (
	"embed"
	"fmt"
	"strings"
	"text/template"

	imodel "interview-agent/internal/entity"
)

//go:embed prompts/*.md
var promptFiles embed.FS

var (
	chatAgentPrompt          = mustPrompt("chat_agent.md")
	jdAnalyzerPrompt         = mustPrompt("jd_analyzer.md")
	resumeMatcherPrompt      = mustPrompt("resume_matcher.md")
	directionPlannerPrompt   = mustPrompt("direction_planner.md")
	questionAssemblerPrompt  = mustPrompt("question_assembler.md")
	evaluatorPrompt          = mustPrompt("evaluator.md")
	reviewPlannerInstruction = mustPrompt("review_planner.md")
	interviewerSystemPrompt  = template.Must(template.New("interviewer.md").Parse(mustPrompt("interviewer.md")))
)

func mustPrompt(name string) string {
	data, err := promptFiles.ReadFile("prompts/" + name)
	if err != nil {
		panic(err)
	}
	prompt := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
	if prompt == "" {
		panic("agent: empty system prompt: " + name)
	}
	return prompt
}

func renderInterviewerPrompt(state *imodel.InterviewState, position string) (string, error) {
	var buf strings.Builder
	err := interviewerSystemPrompt.Execute(&buf, struct {
		Position string
		*imodel.InterviewState
	}{position, state})
	if err != nil {
		return "", fmt.Errorf("interviewer: render system prompt: %w", err)
	}
	return buf.String(), nil
}
