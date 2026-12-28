// Package cache 提供 Redis 缓存、页面和面试锁，以及测试用内存存储。
package cache

import (
	"context"
	"fmt"

	goredis "github.com/redis/go-redis/v9"
)

// RedisStore 基于 Redis 的会话缓存 + 用户画像存储
type RedisStore struct {
	client *goredis.Client
}

// NewRedisStore 创建 Redis 存储
func NewRedisStore(client *goredis.Client) *RedisStore {
	return &RedisStore{client: client}
}

func fileHashKey(userID, filename string) string {
	return fmt.Sprintf("interview:file_hash:%s:%s", userID, filename)
}

// GetFileHash 获取用户某文件的 content hash（用于判断内容是否变化）
func (s *RedisStore) GetFileHash(ctx context.Context, userID, filename string) (string, error) {
	hash, err := s.client.Get(ctx, fileHashKey(userID, filename)).Result()
	if err == goredis.Nil {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return hash, nil
}

// SaveFileHash 保存用户某文件的 content hash
func (s *RedisStore) SaveFileHash(ctx context.Context, userID, filename, hash string) error {
	return s.client.Set(ctx, fileHashKey(userID, filename), hash, 0).Err()
}
