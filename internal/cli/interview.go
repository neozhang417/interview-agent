package cli

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"interview-agent/internal/agent"
	"interview-agent/internal/graph"
)

func (t *Terminal) Interview(ctx context.Context) error {
	fmt.Fprintln(t.out, "\n所有基础设施就绪，可以开始面试！")
	if err := t.runInterview(ctx, ""); err != nil {
		return err
	}
	fmt.Fprintln(t.out, "\n感谢使用 InterviewAgent，祝面试顺利！")
	return nil
}

// runInterview 同时服务于独立面试、聊天口令和招聘链接入口。
func (t *Terminal) runInterview(ctx context.Context, url string) error {
	var jd string
	var err error
	if url == "" {
		jd, err = t.readDocument(ctx, "岗位 JD", true)
	} else {
		jd, err = t.fetchJD(ctx, url)
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(jd) == "" {
		fmt.Fprintln(t.out, "JD 内容为空，取消面试。")
		return nil
	}
	fmt.Fprintf(t.out, "[JD] 已加载，长度: %d 字符\n", utf8.RuneCountInString(jd))

	resume, err := t.readDocument(ctx, "简历", false)
	if err != nil {
		return err
	}
	if strings.TrimSpace(resume) == "" {
		fmt.Fprintln(t.out, "简历内容为空，取消面试。")
		return nil
	}
	fmt.Fprintf(t.out, "[简历] 已加载，长度: %d 字符\n", utf8.RuneCountInString(resume))
	fmt.Fprintln(t.out, "\n面试准备中，请稍候...")

	orchestrator := graph.NewOrchestrator(&t.deps)
	if _, err := orchestrator.RunInterview(ctx, jd, resume, UserID, t.callbacks()); err != nil {
		return fmt.Errorf("面试流程出错: %w", err)
	}
	return nil
}

func (t *Terminal) callbacks() *graph.InterviewCallbacks {
	printSection := func(content string) {
		fmt.Fprintln(t.out, "\n"+strings.Repeat("=", 60))
		fmt.Fprintln(t.out, content)
	}
	return &graph.InterviewCallbacks{
		OnStageChange: func(stage, msg string) {
			fmt.Fprintf(t.out, "\n[%s] %s\n", stage, msg)
		},
		OnQuestion: func(n int, content string) {
			fmt.Fprintf(t.out, "\n%s\n面试官（第 %d 题）：\n\n%s\n\n", strings.Repeat("-", 40), n, content)
		},
		OnScore: func(score *agent.AnswerScore) {
			fmt.Fprintf(t.out, "\n[评分: %.0f/100] %s\n", score.Score, score.Feedback)
		},
		OnReport:      printSection,
		OnReviewPlan:  printSection,
		GetUserAnswer: t.readAnswer,
	}
}
