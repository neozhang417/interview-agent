package cache

import (
	"context"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// TryActivatePage 只允许一个连接代表账号提交请求，其他页面等待接管。
func (s *RedisStore) TryActivatePage(ctx context.Context, userID, pageID string, ttl time.Duration) (bool, error) {
	return s.client.SetNX(ctx, "interview:page:"+userID, pageID, ttl).Result()
}

func (s *RedisStore) RenewPage(ctx context.Context, userID, pageID string, ttl time.Duration) (bool, error) {
	return renewLease.Run(ctx, s.client, []string{"interview:page:" + userID}, pageID, ttl.Milliseconds()).Bool()
}

func (s *RedisStore) ReleasePage(ctx context.Context, userID, pageID string) error {
	return releaseLease.Run(ctx, s.client, []string{"interview:page:" + userID}, pageID).Err()
}

// TryStartInterview 使用每轮独立的 owner，避免过期后的旧面试影响新面试。
func (s *RedisStore) TryStartInterview(ctx context.Context, userID, owner string, ttl time.Duration) (bool, error) {
	return s.client.SetNX(ctx, "interview:active:"+userID, owner, ttl).Result()
}

var renewLease = goredis.NewScript(`
	if redis.call("GET", KEYS[1]) ~= ARGV[1] then return 0 end
	return redis.call("PEXPIRE", KEYS[1], ARGV[2])
`)

func (s *RedisStore) RenewInterview(ctx context.Context, userID, owner string, ttl time.Duration) (bool, error) {
	return renewLease.Run(ctx, s.client, []string{"interview:active:" + userID}, owner, ttl.Milliseconds()).Bool()
}

var releaseLease = goredis.NewScript(`
	if redis.call("GET", KEYS[1]) ~= ARGV[1] then return 0 end
	return redis.call("DEL", KEYS[1])
`)

func (s *RedisStore) ReleaseInterview(ctx context.Context, userID, owner string) error {
	return releaseLease.Run(ctx, s.client, []string{"interview:active:" + userID}, owner).Err()
}
