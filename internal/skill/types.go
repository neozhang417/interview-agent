package skill

import "time"

// SkillState Skill 的交互状态，跨轮次保持
type SkillState struct {
	SkillName string         `json:"skill_name"` // 当前激活的 Skill 名称
	UserID    string         `json:"user_id"`    // 当前用户 ID（用于 RAG 按用户隔离检索）
	Round     int            `json:"round"`      // 当前交互轮次（从 1 开始）
	Data      map[string]any `json:"data"`       // Skill 自定义的状态数据
	StartedAt time.Time      `json:"started_at"` // Skill 激活时间
}

// SkillResponse Skill 单轮交互的响应
type SkillResponse struct {
	Content    string      `json:"content"`     // 回复内容（展示给用户）
	Done       bool        `json:"done"`        // 该 Skill 交互是否结束
	NextPrompt string      `json:"next_prompt"` // 引导用户下一步输入的提示语
	State      *SkillState `json:"state"`       // 更新后的状态（传给下一轮 Handle）
}

// NewSkillState 创建一个新的 SkillState
func NewSkillState(skillName string) *SkillState {
	return &SkillState{
		SkillName: skillName,
		Round:     1,
		Data:      make(map[string]any),
		StartedAt: time.Now(),
	}
}

// NextRound 推进到下一轮
func (s *SkillState) NextRound() {
	s.Round++
}

// IsExpired 检查 Skill 会话是否已过期（30 分钟）
func (s *SkillState) IsExpired() bool {
	return time.Since(s.StartedAt) > 30*time.Minute
}
