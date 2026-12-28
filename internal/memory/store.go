package memory

import (
	"context"

	"interview-agent/internal/entity"
)

// ProfileStore 只描述画像读写，MySQL DAO 和缓存分别实现。
type ProfileStore interface {
	SaveProfile(ctx context.Context, profile *entity.UserProfile) error
	LoadProfile(ctx context.Context, userID string) (*entity.UserProfile, error)
}

// InterviewWriter 面试报告和复习计划只写持久层。
type InterviewWriter interface {
	SaveInterviewRecord(context.Context, string, entity.InterviewRecord, *entity.EvaluationReport, *entity.ReviewPlan) error
}
