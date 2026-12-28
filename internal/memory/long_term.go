package memory

import (
	"context"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"interview-agent/common"
	"interview-agent/internal/cache"
	"interview-agent/internal/const"
	"interview-agent/internal/entity"
)

// LongTermMemory 长期记忆：管理用户画像和面试历史
type LongTermMemory struct {
	mu         sync.Mutex
	profiles   ProfileStore
	cache      ProfileStore
	cacheStale bool // 本场写缓存失败后先回源，避免下一题读回旧分数
	interviews InterviewWriter
}

func NewLongTermMemory(profiles, profileCache ProfileStore, interviews InterviewWriter) *LongTermMemory {
	if profiles == nil {
		profiles = cache.NewMemoryStore()
	}
	return &LongTermMemory{profiles: profiles, cache: profileCache, interviews: interviews}
}

// GetProfile 优先读取缓存，未命中或缓存不可用时回源。调用方得到独立快照。
func (m *LongTermMemory) GetProfile(ctx context.Context, userID string) (*entity.UserProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.loadProfile(ctx, userID)
}

func (m *LongTermMemory) loadProfile(ctx context.Context, userID string) (*entity.UserProfile, error) {
	if m.cache != nil && !m.cacheStale {
		if p, err := m.cache.LoadProfile(ctx, userID); err == nil && p != nil {
			return p, nil
		}
	}
	p, err := m.profiles.LoadProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return &entity.UserProfile{UserID: userID, SkillLevel: make(map[string]string), UpdatedAt: time.Now()}, nil
	}
	m.cacheProfile(ctx, p)
	return p, nil
}

func (m *LongTermMemory) cacheProfile(ctx context.Context, profile *entity.UserProfile) {
	if m.cache == nil {
		return
	}
	err := m.cache.SaveProfile(ctx, profile)
	m.cacheStale = err != nil
	if err != nil {
		slog.Warn("更新画像缓存失败", "error", err)
	}
}

func (m *LongTermMemory) saveProfile(ctx context.Context, profile *entity.UserProfile) error {
	if err := m.profiles.SaveProfile(ctx, profile); err != nil {
		return err
	}
	m.cacheProfile(ctx, profile)
	return nil
}

// UpdateWeakPoints 每道主问题只记录一次，技能标签仅用于下次匹配 JD。
func (m *LongTermMemory) UpdateWeakPoints(ctx context.Context, userID string, topic string, score float64, skills ...string) error {
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	profile, err := m.loadProfile(ctx, userID)
	if err != nil {
		return err
	}

	now := time.Now()
	key := common.TopicKey(topic)
	found := false
	for i := range profile.WeakPoints {
		wp := &profile.WeakPoints[i]
		if common.TopicKey(wp.Topic) != key {
			continue
		}
		// 过期考点重新按首次作答处理，旧分数不参与本轮加权。
		if now.Sub(wp.LastSeen) > consts.WeakPointMaxAge {
			profile.WeakPoints = append(profile.WeakPoints[:i], profile.WeakPoints[i+1:]...)
			break
		}
		found = true
		if len(skills) > 0 {
			wp.Skills = skills
		}
		// 旧记录的分数可直接作为初值。只平滑掌握程度，答错次数仍按单题得分统计。
		wp.Score = (1-consts.WeakPointAlpha)*wp.Score + consts.WeakPointAlpha*score
		wp.HitCount++
		if score < 60 {
			wp.WrongCount++
		}
		wp.LastSeen = now
		if wp.Score >= 80 {
			profile.WeakPoints = append(profile.WeakPoints[:i], profile.WeakPoints[i+1:]...)
		}
		break
	}

	// 得分 < 60 才记录为薄弱点
	if !found && score < 60 {
		profile.WeakPoints = append(profile.WeakPoints, entity.WeakPoint{
			Topic:      topic,
			Skills:     skills,
			Score:      score,
			HitCount:   1,
			WrongCount: 1,
			LastSeen:   now,
		})
	}

	profile.UpdatedAt = now

	return m.saveProfile(ctx, profile)
}

// AddInterviewRecord 先保存报告，再更新画像摘要，避免写入未落库的面试记录。
func (m *LongTermMemory) AddInterviewRecord(ctx context.Context, userID string, record entity.InterviewRecord, report *entity.EvaluationReport, plan *entity.ReviewPlan) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	profile, err := m.loadProfile(ctx, userID)
	if m.interviews != nil {
		if saveErr := m.interviews.SaveInterviewRecord(ctx, userID, record, report, plan); saveErr != nil {
			return saveErr
		}
	}
	if err != nil {
		return err
	}
	profile.InterviewHist = append([]entity.InterviewRecord{record}, profile.InterviewHist...)
	profile.UpdatedAt = time.Now()
	return m.saveProfile(ctx, profile)
}

// ActiveWeakPoints 过滤过期记录并按分数排序，调用方根据岗位筛选后再截取 Top N。
func ActiveWeakPoints(profile *entity.UserProfile) []entity.WeakPoint {
	now := time.Now()

	// 过滤掉超过 30 天的过期薄弱点
	var active []entity.WeakPoint
	for _, wp := range profile.WeakPoints {
		if now.Sub(wp.LastSeen) <= consts.WeakPointMaxAge {
			active = append(active, wp)
		}
	}

	// 按分数升序排序（分数越低越弱，优先返回）
	sort.Slice(active, func(i, j int) bool {
		return active[i].Score < active[j].Score
	})

	return active
}
