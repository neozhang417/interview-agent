package entity

import "time"

// ReviewPlan 复习计划
type ReviewPlan struct {
	SessionID string      `json:"session_id"`
	WeakAreas []WeakArea  `json:"weak_areas"` // 薄弱领域
	StudyPlan []StudyItem `json:"study_plan"` // 学习计划
	Resources []Resource  `json:"resources"`  // 推荐资源
	CreatedAt time.Time   `json:"created_at"`
}

// WeakArea 薄弱领域
type WeakArea struct {
	Topic    string  `json:"topic"`
	Score    float64 `json:"score"`    // 该领域得分
	Priority string  `json:"priority"` // 优先级（high/medium/low）
}

// StudyItem 学习项
type StudyItem struct {
	Topic        string   `json:"topic"`
	Objective    string   `json:"objective"`     // 学习目标
	Actions      []string `json:"actions"`       // 具体行动
	TimeEstimate string   `json:"time_estimate"` // 预估时间
}

// Resource 推荐资源
type Resource struct {
	Title string `json:"title"`
	Type  string `json:"type"` // article/video/repo/book
	URL   string `json:"url"`
	Desc  string `json:"desc"`
}
