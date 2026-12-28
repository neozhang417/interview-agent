package redis

import (
	"context"
	"strconv"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// TouchPage 登记或刷新一个页面。每个连接独立过期，其他页面的心跳不会保留失联记录。
func (s *RedisStore) TouchPage(ctx context.Context, userID, pageID string, ttl time.Duration) (bool, error) {
	key := "interview:pages:" + userID
	now := time.Now()
	p := s.client.TxPipeline()
	p.ZRemRangeByScore(ctx, key, "-inf", strconv.FormatInt(now.UnixMilli(), 10))
	p.ZAdd(ctx, key, goredis.Z{Score: float64(now.Add(ttl).UnixMilli()), Member: pageID})
	count := p.ZCard(ctx, key)
	p.Expire(ctx, key, ttl)
	_, err := p.Exec(ctx)
	return count.Val() > 1, err
}

func (s *RedisStore) RemovePage(ctx context.Context, userID, pageID string) error {
	return s.client.ZRem(ctx, "interview:pages:"+userID, pageID).Err()
}

// TryStartInterview 使用每轮独立的 owner，避免过期后的旧面试影响新面试。
func (s *RedisStore) TryStartInterview(ctx context.Context, userID, owner string, ttl time.Duration) (bool, error) {
	return s.client.SetNX(ctx, "interview:active:"+userID, owner, ttl).Result()
}

var renewInterview = goredis.NewScript(`
	if redis.call("GET", KEYS[1]) ~= ARGV[1] then return 0 end
	return redis.call("PEXPIRE", KEYS[1], ARGV[2])
`)

func (s *RedisStore) RenewInterview(ctx context.Context, userID, owner string, ttl time.Duration) (bool, error) {
	return renewInterview.Run(ctx, s.client, []string{"interview:active:" + userID}, owner, ttl.Milliseconds()).Bool()
}

var releaseInterview = goredis.NewScript(`
	if redis.call("GET", KEYS[1]) ~= ARGV[1] then return 0 end
	return redis.call("DEL", KEYS[1])
`)

func (s *RedisStore) ReleaseInterview(ctx context.Context, userID, owner string) error {
	return releaseInterview.Run(ctx, s.client, []string{"interview:active:" + userID}, owner).Err()
}
