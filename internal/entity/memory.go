package entity

import "time"

// UserProfile 用户画像（长期记忆）
type UserProfile struct {
	UserID        string            `json:"user_id"`
	Name          string            `json:"name"`
	SkillLevel    map[string]string `json:"skill_level"`    // 技能 -> 水平（beginner/intermediate/advanced）
	WeakPoints    []WeakPoint       `json:"weak_points"`    // 薄弱点列表
	InterviewHist []InterviewRecord `json:"interview_hist"` // 面试历史
	UpdatedAt     time.Time         `json:"updated_at"`
}

// WeakPoint 薄弱知识点
type WeakPoint struct {
	Topic      string    `json:"topic"`
	Skills     []string  `json:"skills,omitempty"` // 用于岗位匹配，不单独计分
	Score      float64   `json:"score"`            // 主考点的指数加权移动平均分（EWMA）
	HitCount   int       `json:"hit_count"`        // 被考察次数
	WrongCount int       `json:"wrong_count"`      // 答错次数
	LastSeen   time.Time `json:"last_seen"`
}

// InterviewRecord 面试记录摘要
type InterviewRecord struct {
	SessionID    string    `json:"session_id"`
	Position     string    `json:"position"`
	OverallScore float64   `json:"overall_score"`
	Date         time.Time `json:"date"`
	Topics       []string  `json:"topics,omitempty"` // 已作答的主考点名称
}
