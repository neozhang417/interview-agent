package cli

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"interview-agent/internal/agent"
	"interview-agent/internal/const"
	"interview-agent/internal/graph"
)

func (t *Terminal) Interview(ctx context.Context) error {
	t.out.Info("\n所有基础设施就绪，可以开始面试！\n")
	if err := t.runInterview(ctx, ""); err != nil {
		return err
	}
	t.out.Info("\n感谢使用 InterviewAgent，祝面试顺利！\n")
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
		t.out.Info("JD 内容为空，取消面试。\n")
		return nil
	}
	slog.InfoContext(ctx, "JD 已加载", "component", "cli", "characters", utf8.RuneCountInString(jd))

	resume, err := t.readDocument(ctx, "简历", false)
	if err != nil {
		return err
	}
	if strings.TrimSpace(resume) == "" {
		t.out.Info("简历内容为空，取消面试。\n")
		return nil
	}
	slog.InfoContext(ctx, "简历已加载", "component", "cli", "characters", utf8.RuneCountInString(resume))
	t.out.Info("\n面试准备中，请稍候...\n")

	orchestrator := graph.NewOrchestrator(&t.deps)
	_, err = orchestrator.RunInterview(ctx, jd, resume, consts.DefaultUserID, t.callbacks())
	return err
}

func (t *Terminal) callbacks() *graph.InterviewCallbacks {
	printSection := func(content string) {
		t.out.Info("\n" + strings.Repeat("=", 60) + "\n" + content + "\n")
	}
	return &graph.InterviewCallbacks{
		OnStageChange: func(stage, msg string) {
			slog.Info(msg, "component", "cli", "stage", stage)
		},
		OnQuestion: func(n int, content string) {
			t.out.Info(fmt.Sprintf("\n%s\n面试官（第 %d 题）：\n\n%s\n\n", strings.Repeat("-", 40), n, content))
		},
		OnScore: func(score *agent.AnswerScore) {
			t.out.Info(fmt.Sprintf("\n[评分: %.0f/100] %s\n", score.Score, score.Feedback))
		},
		OnReport:      printSection,
		OnReviewPlan:  printSection,
		GetUserAnswer: t.readAnswer,
	}
}
