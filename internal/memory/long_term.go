package memory

import (
	"context"
	"sort"
	"sync"
	"time"

	"interview-agent/internal/entity"
)

const (
	weakPointMaxAge = 30 * 24 * time.Hour // 薄弱点超过 30 天自动淘汰
	weakPointTopN   = 10                  // 出题时只取最弱的 Top N
)

// LongTermMemory 长期记忆：管理用户画像和面试历史
// 当前使用内存存储，后续可替换为 MySQL 持久化
type LongTermMemory struct {
	mu       sync.RWMutex
	profiles map[string]*entity.UserProfile // userID -> profile
	store    Store                          // 可选的持久化存储
}

// NewLongTermMemory 创建长期记忆
func NewLongTermMemory(store Store) *LongTermMemory {
	return &LongTermMemory{
		profiles: make(map[string]*entity.UserProfile),
		store:    store,
	}
}

// GetProfile 获取用户画像
func (m *LongTermMemory) GetProfile(ctx context.Context, userID string) (*entity.UserProfile, error) {
	m.mu.RLock()
	profile, ok := m.profiles[userID]
	m.mu.RUnlock()

	if ok {
		return profile, nil
	}

	// 尝试从持久化存储加载
	if m.store != nil {
		profile, err := m.store.LoadProfile(ctx, userID)
		if err != nil {
			return nil, err
		}
		if profile != nil {
			m.mu.Lock()
			m.profiles[userID] = profile
			m.mu.Unlock()
			return profile, nil
		}
	}

	// 创建新用户画像
	profile = &entity.UserProfile{
		UserID:     userID,
		SkillLevel: make(map[string]string),
		UpdatedAt:  time.Now(),
	}
	m.mu.Lock()
	m.profiles[userID] = profile
	m.mu.Unlock()

	return profile, nil
}

// UpdateWeakPoints 更新薄弱点
func (m *LongTermMemory) UpdateWeakPoints(ctx context.Context, userID string, topic string, score float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	profile, ok := m.profiles[userID]
	if !ok {
		profile = &entity.UserProfile{
			UserID:     userID,
			SkillLevel: make(map[string]string),
		}
		m.profiles[userID] = profile
	}

	// 查找已有薄弱点
	found := false
	for i := range profile.WeakPoints {
		if profile.WeakPoints[i].Topic == topic {
			profile.WeakPoints[i].Score = score
			profile.WeakPoints[i].HitCount++
			if score < 60 {
				profile.WeakPoints[i].WrongCount++
			}
			profile.WeakPoints[i].LastSeen = time.Now()
			found = true

			// 得分 >= 80 说明已掌握，移除薄弱点
			if score >= 80 {
				profile.WeakPoints = append(profile.WeakPoints[:i], profile.WeakPoints[i+1:]...)
			}
			break
		}
	}

	// 得分 < 60 才记录为薄弱点
	if !found && score < 60 {
		profile.WeakPoints = append(profile.WeakPoints, entity.WeakPoint{
			Topic:      topic,
			Score:      score,
			HitCount:   1,
			WrongCount: 1,
			LastSeen:   time.Now(),
		})
	}

	profile.UpdatedAt = time.Now()

	// 持久化
	if m.store != nil {
		return m.store.SaveProfile(ctx, profile)
	}

	return nil
}

// AddInterviewRecord 添加面试记录
func (m *LongTermMemory) AddInterviewRecord(ctx context.Context, userID string, record entity.InterviewRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	profile, ok := m.profiles[userID]
	if !ok {
		profile = &entity.UserProfile{
			UserID:     userID,
			SkillLevel: make(map[string]string),
		}
		m.profiles[userID] = profile
	}

	profile.InterviewHist = append(profile.InterviewHist, record)
	profile.UpdatedAt = time.Now()

	if m.store != nil {
		return m.store.SaveProfile(ctx, profile)
	}

	return nil
}

// GetWeakPoints 获取用户的薄弱点（淘汰过期 + 按分数排序 + Top N） // TODO 获取之前是不是应该先更新一下
func (m *LongTermMemory) GetWeakPoints(ctx context.Context, userID string) []entity.WeakPoint {
	profile, err := m.GetProfile(ctx, userID)
	if err != nil || profile == nil {
		return nil
	}

	now := time.Now()

	// 过滤掉超过 30 天的过期薄弱点
	var active []entity.WeakPoint
	for _, wp := range profile.WeakPoints {
		if now.Sub(wp.LastSeen) <= weakPointMaxAge {
			active = append(active, wp)
		}
	}

	// 按分数升序排序（分数越低越弱，优先返回）
	sort.Slice(active, func(i, j int) bool {
		return active[i].Score < active[j].Score
	})

	// 只返回 Top N
	if len(active) > weakPointTopN {
		active = active[:weakPointTopN]
	}

	return active
}
