package memory

import (
	"context"
	"time"

	"interview-agent/internal/entity"
)

// Store 持久化存储接口
type Store interface {
	SaveProfile(ctx context.Context, profile *entity.UserProfile) error
	LoadProfile(ctx context.Context, userID string) (*entity.UserProfile, error)
	SaveSession(ctx context.Context, sessionID string, data []byte, ttl time.Duration) error
	LoadSession(ctx context.Context, sessionID string) ([]byte, error)
}
