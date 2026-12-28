package entity

import "time"

// UserProfile 用户画像（长期记忆）
type UserProfile struct {
	UserID        string            `json:"user_id"`
	Name          string            `json:"name"`
	SkillLevel    map[string]string `json:"skill_level"`    // 技能 -> 水平（beginner/intermediate/advanced）
	WeakPoints    []TopicProfile    `json:"weak_points"`    // 薄弱点列表
	InterviewHist []InterviewRecord `json:"interview_hist"` // 面试历史
	UpdatedAt     time.Time         `json:"updated_at"`
}

// TopicProfile 长短期共用的知识点画像，长期只保留薄弱考点。
type TopicProfile struct {
	Topic          string    `json:"topic"`
	Skills         []string  `json:"skills,omitempty"` // 用于岗位匹配，不单独计分
	Score          float64   `json:"score"`            // 本场取最近一次主回答得分，长期取 EWMA
	MasteredPoints []string  `json:"mastered_points,omitempty"`
	MissingPoints  []string  `json:"missing_points,omitempty"`
	HitCount       int       `json:"hit_count"`   // 被考察次数
	WrongCount     int       `json:"wrong_count"` // 答错次数
	LastSeen       time.Time `json:"last_seen"`
}

// InterviewRecord 面试记录摘要
type InterviewRecord struct {
	SessionID    string    `json:"session_id"`
	Position     string    `json:"position"`
	OverallScore float64   `json:"overall_score"`
	Date         time.Time `json:"date"`
	Topics       []string  `json:"topics,omitempty"` // 已作答的主考点名称
}
