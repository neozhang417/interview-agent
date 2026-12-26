// Package prompts 统一加载编译进程序的 Markdown 提示词。
package prompts

import (
	"embed"
	"strings"
)

//go:embed */*.md
var files embed.FS

func mustLoad(name string) string {
	data, err := files.ReadFile(name)
	if err != nil {
		panic(err)
	}
	text := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
	if text == "" {
		panic("prompts: empty prompt: " + name)
	}
	return text
}

// 系统消息和用户消息分开管理。片段拼接所需的首尾换行在这里显式保留。
var (
	ChatAgentSystem         = mustLoad("agent/chat_agent.md")
	JDAnalyzerSystem        = mustLoad("agent/jd_analyzer.md")
	ResumeMatcherSystem     = mustLoad("agent/resume_matcher.md")
	DirectionPlannerSystem  = mustLoad("agent/direction_planner.md")
	QuestionAssemblerSystem = mustLoad("agent/question_assembler.md")
	EvaluatorSystem         = mustLoad("agent/evaluator.md")
	ReviewPlannerSystem     = mustLoad("agent/review_planner.md")
	InterviewerSystem       = mustLoad("agent/interviewer.md")

	UpdateProfile           = mustLoad("agent/update_profile.md")
	Score                   = mustLoad("agent/score.md")
	FollowUp                = mustLoad("agent/follow_up.md")
	AskQuestion             = mustLoad("agent/ask_question.md")
	AnalyzeJD               = mustLoad("agent/analyze_jd.md")
	MatchResume             = mustLoad("agent/match_resume.md")
	ReviewPlan              = mustLoad("agent/review_plan.md")
	PlanDirections          = mustLoad("agent/plan_directions.md")
	WeakPoints              = "\n\n" + mustLoad("agent/weak_points.md")
	AssembleQuestions       = mustLoad("agent/assemble_questions.md")
	TerminatedInterviewNote = "\n\n" + mustLoad("agent/terminated_interview_note.md") + "\n"
	EvaluateInterview       = mustLoad("agent/evaluate_interview.md")

	QuestionParser  = mustLoad("loader/question_parser.md")
	ExtractJDPrefix = mustLoad("loader/extract_jd_prefix.md") + "\n"

	Rerank           = mustLoad("rag/rerank.md")
	RerankFilter     = mustLoad("rag/rerank_filter.md")
	RAGEval          = mustLoad("rag/rag_eval.md")
	QuestionBankEval = mustLoad("rag/question_bank_eval.md")

	TechCompare         = mustLoad("skill/tech_compare.md")
	TechCompareFollowUp = mustLoad("skill/tech_compare_follow_up.md")
	QuizQuestions       = mustLoad("skill/quiz_questions.md")
	QuizScore           = mustLoad("skill/quiz_score.md")
	ProjectHighlight    = mustLoad("skill/project_highlight.md")
	ProjectFollowUp     = mustLoad("skill/project_follow_up.md")
	ProjectFeedback     = mustLoad("skill/project_feedback.md")
	ConceptOutline      = mustLoad("skill/concept_outline.md")
	ConceptExplanation  = mustLoad("skill/concept_explanation.md")
)
