package entity

import "time"

// EvaluationReport 面试评估报告
type EvaluationReport struct {
	SessionID      string             `json:"session_id"`
	CandidateName  string             `json:"candidate_name"`
	Position       string             `json:"position"`
	Topics         []string           `json:"topics,omitempty"` // 从实际问答提取，供历史记录复用
	OverallScore   float64            `json:"overall_score"`    // 综合得分
	OverallLevel   string             `json:"overall_level"`    // 综合评级（A/B/C/D）
	DimensionScore map[string]float64 `json:"dimension_score"`  // 各维度得分
	Strengths      []string           `json:"strengths"`        // 表现优秀的方面
	Weaknesses     []string           `json:"weaknesses"`       // 需要提升的方面
	DetailedReview []QuestionReview   `json:"detailed_review"`  // 逐题点评
	Summary        string             `json:"summary"`          // 综合评语
	CreatedAt      time.Time          `json:"created_at"`
}

// QuestionReview 单题点评
type QuestionReview struct {
	QuestionContent string   `json:"question_content"`
	UserAnswer      string   `json:"user_answer"`
	Score           float64  `json:"score"`
	Comment         string   `json:"comment"`
	KeyPointsHit    []string `json:"key_points_hit"`    // 命中的知识点
	KeyPointsMissed []string `json:"key_points_missed"` // 遗漏的知识点
}
