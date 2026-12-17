package storage

import (
	"context"
	"log/slog"
	"time"

	"interview-agent/internal/entity"
	"interview-agent/internal/memory"
)

// CombinedStore 先写持久层，再更新缓存。未命中时从持久层加载并回填。
type CombinedStore struct {
	cache   memory.Store
	primary memory.Store
}

func NewCombinedStore(cache, primary memory.Store) *CombinedStore {
	return &CombinedStore{cache: cache, primary: primary}
}

// SaveProfile 双写：Redis + MySQL
func (s *CombinedStore) SaveProfile(ctx context.Context, profile *entity.UserProfile) error {
	// 写 MySQL（持久化）
	if err := s.primary.SaveProfile(ctx, profile); err != nil {
		return err
	}
	// 写 Redis（缓存，失败不影响主流程）
	if err := s.cache.SaveProfile(ctx, profile); err != nil {
		slog.Warn("用户画像写入缓存失败", "component", "storage", "error", err)
	}
	return nil
}

// LoadProfile 先读 Redis，miss 则读 MySQL 并回填 Redis
func (s *CombinedStore) LoadProfile(ctx context.Context, userID string) (*entity.UserProfile, error) {
	// 先读 Redis
	profile, err := s.cache.LoadProfile(ctx, userID)
	if err == nil && profile != nil {
		return profile, nil
	}

	// Redis miss，读 MySQL
	profile, err = s.primary.LoadProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, nil
	}

	// 回填 Redis
	if err := s.cache.SaveProfile(ctx, profile); err != nil {
		slog.Warn("用户画像回填缓存失败", "component", "storage", "error", err)
	}

	return profile, nil
}

// SaveSession 双写
func (s *CombinedStore) SaveSession(ctx context.Context, sessionID string, data []byte, ttl time.Duration) error {
	if err := s.primary.SaveSession(ctx, sessionID, data, ttl); err != nil {
		return err
	}
	if err := s.cache.SaveSession(ctx, sessionID, data, ttl); err != nil {
		slog.Warn("会话写入缓存失败", "component", "storage", "error", err)
	}
	return nil
}

// LoadSession 先 Redis 后 MySQL
func (s *CombinedStore) LoadSession(ctx context.Context, sessionID string) ([]byte, error) {
	data, err := s.cache.LoadSession(ctx, sessionID)
	if err == nil && data != nil {
		return data, nil
	}

	data, err = s.primary.LoadSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if data != nil {
		_ = s.cache.SaveSession(ctx, sessionID, data, 2*time.Hour)
	}
	return data, nil
}
