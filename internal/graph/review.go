package graph

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/cloudwego/eino/schema"

	"interview-agent/internal/agent"
	imodel "interview-agent/internal/entity"
)

// nodeWeakReview 阶段 4.5：低分题目巩固
func (o *Orchestrator) nodeWeakReview(ctx context.Context, ic *interviewCtx) error {
	state := ic.state
	userID := ic.userID

	if len(state.QAHistory) == 0 {
		return nil
	}

	var weakQAs []imodel.QAPair
	for _, qa := range state.QAHistory {
		if qa.Score < 60 {
			weakQAs = append(weakQAs, qa)
		}
	}

	if len(weakQAs) == 0 {
		return nil
	}

	ic.cb.OnStageChange("review_weak", fmt.Sprintf("正在对 %d 道低分题目进行巩固...", len(weakQAs)))

	for idx, qa := range weakQAs {
		var reviewContent string

		if qa.Question.Source != "" && qa.Question.Source != "llm" {
			// 题库出题：优先用已有的参考答案，兜底用 RAG 检索
			refAnswer := qa.Question.Reference
			if refAnswer == "" && (o.milvusStore != nil || o.bm25Manager != nil) {
				query := qa.Question.Content
				var docs []*schema.Document
				seen := make(map[string]bool)
				if o.milvusStore != nil {
					milvusDocs, _ := o.milvusStore.RetrieveByUser(ctx, userID, query)
					for _, doc := range milvusDocs {
						if !seen[doc.ID] {
							seen[doc.ID] = true
							docs = append(docs, doc)
						}
					}
				}
				if o.bm25Manager != nil {
					bm25Docs, _ := o.bm25Manager.Retrieve(ctx, userID, query)
					for _, doc := range bm25Docs {
						if !seen[doc.ID] {
							seen[doc.ID] = true
							docs = append(docs, doc)
						}
					}
				}
				if len(docs) > 0 {
					content := docs[0].Content
					if aIdx := strings.Index(content, "\n参考答案："); aIdx >= 0 {
						refAnswer = strings.TrimSpace(content[aIdx+len("\n参考答案："):])
					}
				}
			}

			if refAnswer != "" {
				reviewContent = fmt.Sprintf("**低分题目巩固 %d/%d**\n\n**题目：** %s\n\n**你的得分：** %.0f\n\n**题库参考答案：**\n%s",
					idx+1, len(weakQAs), qa.Question.Content, qa.Score, refAnswer)
			}
		} else {
			// LLM 出题：直接用已有的参考答案
			if qa.Question.Reference != "" {
				reviewContent = fmt.Sprintf("**低分题目巩固 %d/%d**\n\n**题目：** %s\n\n**你的得分：** %.0f\n\n**参考答案：**\n%s",
					idx+1, len(weakQAs), qa.Question.Content, qa.Score, qa.Question.Reference)
			}
		}

		if reviewContent != "" {
			ic.cb.OnQuestion(0, reviewContent)
		}
	}

	ic.cb.OnStageChange("review_weak_done", "低分题目巩固完成")
	return nil
}

// nodeEvaluation 阶段 5：生成评估报告
func (o *Orchestrator) nodeEvaluation(ctx context.Context, ic *interviewCtx) error {
	state := ic.state

	if ic.userTerminated {
		ic.cb.OnStageChange("evaluation", fmt.Sprintf("面试提前终止，正在基于已完成的 %d 道题生成评估报告...", len(state.QAHistory)))
	} else {
		ic.cb.OnStageChange("evaluation", "正在生成评估报告...")
		ic.session.Status = imodel.StatusEvaluated
	}

	report, err := o.evaluator.Evaluate(ctx, state, ic.jdAnalysis.Position, ic.resume.Name, ic.userTerminated)
	if err != nil {
		return fmt.Errorf("orchestrator: evaluate: %w", err)
	}
	ic.report = report
	ic.session.Report = report

	reportMD := agent.FormatReport(report)
	ic.cb.OnReport(reportMD)
	return nil
}

// nodeReviewPlan 阶段 6：生成复习计划 + 持久化面试记录
func (o *Orchestrator) nodeReviewPlan(ctx context.Context, ic *interviewCtx) error {
	ic.cb.OnStageChange("review_plan", "正在生成复习计划...")

	reviewPlan, err := o.reviewPlanner.Plan(ctx, ic.report)
	if err != nil {
		return fmt.Errorf("orchestrator: review plan: %w", err)
	}
	ic.session.ReviewPlan = reviewPlan
	ic.session.Status = imodel.StatusCompleted
	ic.session.UpdatedAt = time.Now()

	planMD := agent.FormatReviewPlan(reviewPlan)
	ic.cb.OnReviewPlan(planMD)

	// ===== 持久化面试记录 =====
	_ = o.longTermMem.AddInterviewRecord(ctx, ic.userID, imodel.InterviewRecord{
		SessionID:    ic.session.ID,
		Position:     ic.jdAnalysis.Position,
		OverallScore: ic.report.OverallScore,
		Date:         time.Now(),
	})

	if o.mysqlStore != nil {
		reportJSON, _ := sonic.ConfigStd.MarshalToString(ic.report)
		planJSON, _ := sonic.ConfigStd.MarshalToString(reviewPlan)
		_ = o.mysqlStore.SaveInterviewRecord(ctx, ic.userID, imodel.InterviewRecord{
			SessionID:    ic.session.ID,
			Position:     ic.jdAnalysis.Position,
			OverallScore: ic.report.OverallScore,
			Date:         time.Now(),
		}, reportJSON, planJSON)
	}

	ic.cb.OnStageChange("completed", "面试流程全部完成！")
	return nil
}
