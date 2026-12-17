// Package cache 提供进程内缓存实现。
//
// 当前业务使用 Redis 作为会话/画像缓存（见 redis 包）；本包预留本地 L1 缓存，
// MemoryStore 是一个可用的内存版 Store 实现，便于本地开发和测试。
package cache

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/bytedance/sonic"

	"interview-agent/internal/entity"
)

// MemoryStore 内存存储（用于开发和测试）
type MemoryStore struct {
	mu       sync.RWMutex
	profiles map[string][]byte
	sessions map[string][]byte
}

// NewMemoryStore 创建内存存储
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		profiles: make(map[string][]byte),
		sessions: make(map[string][]byte),
	}
}

// SaveProfile 保存用户画像到内存
func (s *MemoryStore) SaveProfile(_ context.Context, profile *entity.UserProfile) error {
	data, err := sonic.ConfigStd.Marshal(profile)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.profiles[profile.UserID] = data
	s.mu.Unlock()
	return nil
}

// LoadProfile 从内存加载用户画像
func (s *MemoryStore) LoadProfile(_ context.Context, userID string) (*entity.UserProfile, error) {
	s.mu.RLock()
	data, ok := s.profiles[userID]
	s.mu.RUnlock()
	if !ok {
		return nil, nil
	}
	profile := &entity.UserProfile{}
	return profile, json.Unmarshal(data, profile)
}

// SaveSession 保存会话到内存
func (s *MemoryStore) SaveSession(_ context.Context, sessionID string, data []byte, _ time.Duration) error {
	s.mu.Lock()
	s.sessions[sessionID] = data
	s.mu.Unlock()
	return nil
}

// LoadSession 从内存加载会话
func (s *MemoryStore) LoadSession(_ context.Context, sessionID string) ([]byte, error) {
	s.mu.RLock()
	data, ok := s.sessions[sessionID]
	s.mu.RUnlock()
	if !ok {
		return nil, nil
	}
	return data, nil
}
