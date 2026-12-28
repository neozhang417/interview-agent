package memory

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"interview-agent/common"
	"interview-agent/internal/const"
	"interview-agent/internal/entity"
)

// LongTermMemory 长期记忆：管理用户画像和面试历史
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

// UpdateWeakPoints 每道主问题只记录一次，技能标签仅用于下次匹配 JD。
func (m *LongTermMemory) UpdateWeakPoints(ctx context.Context, userID string, topic string, score float64, skills ...string) error {
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return nil
	}
	profile, err := m.GetProfile(ctx, userID)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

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

	// 持久化
	if m.store != nil {
		return m.store.SaveProfile(ctx, profile)
	}

	return nil
}

// AddInterviewRecord 添加面试记录
func (m *LongTermMemory) AddInterviewRecord(ctx context.Context, userID string, record entity.InterviewRecord) error {
	profile, err := m.GetProfile(ctx, userID)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	// 与 MySQL 读取顺序一致，最近一场优先。
	profile.InterviewHist = append([]entity.InterviewRecord{record}, profile.InterviewHist...)
	profile.UpdatedAt = time.Now()

	if m.store != nil {
		return m.store.SaveProfile(ctx, profile)
	}

	return nil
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
