package prompts

import (
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPromptEncoding(t *testing.T) {
	paths, err := fs.Glob(files, "*/*.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		text := mustLoad(path)
		if !utf8.ValidString(text) || strings.ContainsRune(text, utf8.RuneError) {
			t.Errorf("%s contains invalid UTF-8 or replacement characters", path)
		}
	}
}

// Markdown 中的格式串不再是 Go 常量，go vet 无法检查参数类型或数量。
func TestPromptFormats(t *testing.T) {
	for _, tc := range []struct {
		format string
		args   []any
	}{
		{UpdateProfile, []any{"画像", 2, "Go 调度", "Go", 85.5, "命中", "遗漏"}},
		{Score, []any{"主考点", "问题", "回答", "参考"}},
		{FollowUp, []any{"反馈", "遗漏"}},
		{AskQuestion, []any{"问题"}},
		{AnalyzeJD, []any{"JD"}},
		{MatchResume, []any{"JD", "简历"}},
		{ReviewPlan, []any{"报告"}},
		{PlanDirections, []any{"JD", "匹配", "历史主考点"}},
		{WeakPoints, []any{"薄弱点"}},
		{AssembleQuestions, []any{"JD", "匹配", "方向"}},
		{TerminatedInterviewNote, []any{10, 3}},
		{EvaluateInterview, []any{"岗位", "姓名", 10, 3, "状态", "说明", "问答"}},
		{QuestionParser, []any{"题库"}},
		{Rerank, []any{"查询", "文档"}},
		{RerankFilter, []any{"查询", "文档"}},
		{RAGEval, []any{"问题", "文档", "答案"}},
		{QuestionBankEval, []any{"技能", 2, "文档"}},
		{TechCompare, []any{"主题", "参考"}},
		{TechCompareFollowUp, []any{"分析", "场景"}},
		{QuizQuestions, []any{3, "主题"}},
		{QuizScore, []any{"问题", "回答", "参考"}},
		{ProjectHighlight, []any{"项目"}},
		{ProjectFollowUp, []any{"项目", "上下文", 1}},
		{ProjectFeedback, []any{"项目", "问题", "回答"}},
		{ConceptOutline, []any{"主题", "参考"}},
		{ConceptExplanation, []any{"主题", "要点", "风格", "参考"}},
	} {
		if got := fmt.Sprintf(tc.format, tc.args...); strings.Contains(got, "%!") {
			t.Errorf("invalid prompt format: %s", got)
		}
	}
}

func TestFragmentBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, text, prefix, suffix string
	}{
		{"WeakPoints", WeakPoints, "\n\n", ""},
		{"TerminatedInterviewNote", TerminatedInterviewNote, "\n\n", "\n"},
		{"ExtractJDPrefix", ExtractJDPrefix, "", "\n"},
	} {
		if tc.text != tc.prefix+strings.TrimSpace(tc.text)+tc.suffix {
			t.Errorf("%s: expected prefix %q and suffix %q", tc.name, tc.prefix, tc.suffix)
		}
	}
}
