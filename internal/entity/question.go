package entity

import "strings"

// TopicKey 只用于匹配，展示和持久化仍保留原名。
func TopicKey(topic string) string {
	return strings.ToLower(strings.Join(strings.Fields(topic), ""))
}

// BankQuestion 是题库解析、导入和检索共用的题目格式。
type BankQuestion struct {
	ID         string   `json:"id"`
	Content    string   `json:"content"`
	Reference  string   `json:"reference"`
	Difficulty string   `json:"difficulty"`
	Type       string   `json:"type"`
	Skills     []string `json:"skills"`
	FollowUps  []string `json:"follow_ups,omitempty"`
}

// QuestionDirection 出题方向（Phase 1 输出）
type QuestionDirection struct {
	Topic       string   `json:"topic"`             // 出题方向/考点（如"sync.Map并发安全"）
	Type        string   `json:"type"`              // 类型（basic/experience/design）
	Difficulty  string   `json:"difficulty"`        // 难度（easy/medium/hard）
	SearchQuery string   `json:"search_query"`      // 用于题库检索的关键词
	Skills      []string `json:"skills"`            // 考察技能点
	Context     string   `json:"context,omitempty"` // 简历中相关上下文（experience 类必填）
}

// QuestionDirectionPlan Phase 1 输出：出题方向规划
type QuestionDirectionPlan struct {
	Directions []QuestionDirection `json:"directions"`
}

// QuestionPlan 出题计划
type QuestionPlan struct {
	TotalQuestions int               `json:"total_questions"` // 计划出题总数
	Distribution   QuestionDistrib   `json:"distribution"`    // 题目分布
	Questions      []PlannedQuestion `json:"questions"`       // 规划的题目列表
}

// QuestionDistrib 题目类型分布（由 LLM 根据 JD 和简历动态决定）
type QuestionDistrib struct {
	Basic      int `json:"basic"`      // 基础知识题数
	Experience int `json:"experience"` // 工作/实习/项目经历题数
	Design     int `json:"design"`     // 系统设计题数
}

// PlannedQuestion 规划的面试题
type PlannedQuestion struct {
	ID         string   `json:"id"`
	Topic      string   `json:"topic"`      // 规划阶段确定的唯一主考点
	Content    string   `json:"content"`    // 题目内容
	Type       string   `json:"type"`       // 类型（basic/experience/design）
	Difficulty string   `json:"difficulty"` // 难度（easy/medium/hard）
	Skills     []string `json:"skills"`     // 考察技能点
	FollowUps  []string `json:"follow_ups"` // 预设追问
	Reference  string   `json:"reference"`  // 参考答案要点
	Source     string   `json:"source"`     // 来源：题库原题ID 或 "llm"
}
