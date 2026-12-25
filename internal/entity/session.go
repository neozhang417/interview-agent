// Package entity 定义面试流程和各模块共享的业务模型。
package entity

import (
	"time"

	"interview-agent/internal/const"
)

// Session 面试会话
type Session struct {
	ID             string               `json:"id"`
	UserID         string               `json:"user_id"`
	JDAnalysis     *JDAnalysis          `json:"jd_analysis"`
	Resume         *Resume              `json:"resume"`
	MatchResult    *ResumeMatchResult   `json:"match_result"`
	QuestionPlan   *QuestionPlan        `json:"question_plan"`
	InterviewState *InterviewState      `json:"interview_state"`
	Report         *EvaluationReport    `json:"report"`
	ReviewPlan     *ReviewPlan          `json:"review_plan"`
	Status         consts.SessionStatus `json:"status"`
	CreatedAt      time.Time            `json:"created_at"`
	UpdatedAt      time.Time            `json:"updated_at"`
}
