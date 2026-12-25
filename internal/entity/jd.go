package entity

// JDAnalysis JD 分析结果
type JDAnalysis struct {
	RawJD            string            `json:"raw_jd"`           // 原始 JD 文本
	Position         string            `json:"position"`         // 岗位名称
	Company          string            `json:"company"`          // 公司名称
	RequiredSkills   []Skill           `json:"required_skills"`  // 必须技能
	PreferredSkills  []Skill           `json:"preferred_skills"` // 加分技能
	ExperienceLevel  string            `json:"experience_level"` // 经验要求（junior/mid/senior）
	Responsibilities []string          `json:"responsibilities"` // 岗位职责
	KeyTopics        []string          `json:"key_topics"`       // 面试重点方向
	Extra            map[string]string `json:"extra,omitempty"`  // 扩展字段
}

// Skill 技能项
type Skill struct {
	Name       string `json:"name"`       // 技能名称
	Category   string `json:"category"`   // 分类（language/framework/database/cloud/other）
	Importance string `json:"importance"` // 重要性（must/preferred）
}
