package cache

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/bytedance/sonic"
	goredis "github.com/redis/go-redis/v9"

	"interview-agent/internal/entity"
)

func profileKey(userID string) string {
	return fmt.Sprintf("interview:profile:%s", userID)
}

// SaveProfile 保存用户画像到 Redis
func (s *RedisStore) SaveProfile(ctx context.Context, profile *entity.UserProfile) error {
	data, err := sonic.ConfigStd.Marshal(profile)
	if err != nil {
		return err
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
		return nil, err
	}

	profile := &entity.UserProfile{}
	if err := json.Unmarshal(data, profile); err != nil {
		return nil, err
	}
	return profile, nil
}
