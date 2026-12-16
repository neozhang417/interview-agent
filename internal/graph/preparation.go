package graph

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	imodel "interview-agent/internal/entity"
)

// nodeJDAnalysis 阶段 1：JD 分析
func (o *Orchestrator) nodeJDAnalysis(ctx context.Context, ic *interviewCtx) error {
	ic.session = &imodel.Session{
		ID:        uuid.New().String(),
		UserID:    ic.userID,
		Status:    imodel.StatusInit,
		CreatedAt: time.Now(),
	}

	ic.cb.OnStageChange("jd_analysis", "正在分析岗位 JD...")

	jdAnalysis, err := o.jdAnalyzer.Analyze(ctx, ic.jdText)
	if err != nil {
		return fmt.Errorf("orchestrator: jd analysis: %w", err)
	}
	ic.jdAnalysis = jdAnalysis
	ic.session.JDAnalysis = jdAnalysis
	ic.session.Status = imodel.StatusJDAnalyzed

	ic.cb.OnStageChange("jd_analysis_done", fmt.Sprintf("JD 分析完成：%s - %s", jdAnalysis.Position, jdAnalysis.ExperienceLevel))
	return nil
}

// nodeResumeMatch 阶段 2：简历匹配
func (o *Orchestrator) nodeResumeMatch(ctx context.Context, ic *interviewCtx) error {
	ic.cb.OnStageChange("resume_match", "正在分析简历匹配度...")

	ic.resume = &imodel.Resume{RawText: ic.resumeText}
	ic.session.Resume = ic.resume

	matchResult, err := o.resumeMatcher.Match(ctx, ic.jdAnalysis, ic.resume)
	if err != nil {
		return fmt.Errorf("orchestrator: resume match: %w", err)
	}
	ic.matchResult = matchResult
	ic.session.MatchResult = matchResult
	ic.session.Status = imodel.StatusResumeMatched

	ic.cb.OnStageChange("resume_match_done", fmt.Sprintf("简历匹配完成，综合匹配度：%.0f%%", matchResult.OverallScore))
	return nil
}
