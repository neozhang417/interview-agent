package agent

import (
	"strings"
	"text/template"

	"interview-agent/internal/entity"
	"interview-agent/internal/prompts"
)

var interviewerSystemPrompt = template.Must(template.New("interviewer.md").Parse(prompts.InterviewerSystem))

func renderInterviewerPrompt(state *entity.InterviewState, position string) (string, error) {
	var buf strings.Builder
	err := interviewerSystemPrompt.Execute(&buf, struct {
		Position string
		*entity.InterviewState
	}{position, state})
	if err != nil {
		return "", err
	}
	return buf.String(), nil
}
