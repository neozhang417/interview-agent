package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/bytedance/sonic"
	goredis "github.com/redis/go-redis/v9"

	"interview-agent/internal/entity"
)

// RedisStore 基于 Redis 的会话缓存 + 用户画像存储
type RedisStore struct {
	client *goredis.Client
}

// NewRedisStore 创建 Redis 存储
func NewRedisStore(client *goredis.Client) *RedisStore {
	return &RedisStore{client: client}
}

func profileKey(userID string) string {
	return fmt.Sprintf("interview:profile:%s", userID)
}

func sessionKey(sessionID string) string {
	return fmt.Sprintf("interview:session:%s", sessionID)
}

func fileHashKey(userID, filename string) string {
	return fmt.Sprintf("interview:file_hash:%s:%s", userID, filename)
}

// SaveProfile 保存用户画像到 Redis
func (s *RedisStore) SaveProfile(ctx context.Context, profile *entity.UserProfile) error {
	data, err := sonic.ConfigStd.Marshal(profile)
	if err != nil {
		return fmt.Errorf("redis_store: marshal profile: %w", err)
	}
	return s.client.Set(ctx, profileKey(profile.UserID), data, 0).Err()
}

// LoadProfile 从 Redis 加载用户画像
func (s *RedisStore) LoadProfile(ctx context.Context, userID string) (*entity.UserProfile, error) {
	data, err := s.client.Get(ctx, profileKey(userID)).Bytes()
	if err == goredis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("redis_store: load profile: %w", err)
	}

	profile := &entity.UserProfile{}
	if err := json.Unmarshal(data, profile); err != nil {
		return nil, fmt.Errorf("redis_store: unmarshal profile: %w", err)
	}
	return profile, nil
}

// SaveSession 保存会话数据到 Redis
func (s *RedisStore) SaveSession(ctx context.Context, sessionID string, data []byte, ttl time.Duration) error {
	return s.client.Set(ctx, sessionKey(sessionID), data, ttl).Err()
}

// LoadSession 从 Redis 加载会话数据
func (s *RedisStore) LoadSession(ctx context.Context, sessionID string) ([]byte, error) {
	data, err := s.client.Get(ctx, sessionKey(sessionID)).Bytes()
	if err == goredis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("redis_store: load session: %w", err)
	}
	return data, nil
}

// GetFileHash 获取用户某文件的 content hash（用于判断内容是否变化）
func (s *RedisStore) GetFileHash(ctx context.Context, userID, filename string) (string, error) {
	hash, err := s.client.Get(ctx, fileHashKey(userID, filename)).Result()
	if err == goredis.Nil {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("redis_store: get file hash: %w", err)
	}
	return hash, nil
}

// SaveFileHash 保存用户某文件的 content hash
func (s *RedisStore) SaveFileHash(ctx context.Context, userID, filename, hash string) error {
	return s.client.Set(ctx, fileHashKey(userID, filename), hash, 0).Err()
}
