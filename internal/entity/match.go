package entity

// ResumeMatchResult 简历与 JD 匹配结果
type ResumeMatchResult struct {
	OverallScore float64      `json:"overall_score"` // 综合匹配分（0-100）
	SkillMatch   []SkillMatch `json:"skill_match"`   // 技能匹配详情
	Strengths    []string     `json:"strengths"`     // 匹配优势
	Weaknesses   []string     `json:"weaknesses"`    // 薄弱环节
	FocusAreas   []string     `json:"focus_areas"`   // 面试重点考察方向
	ResumeGaps   []string     `json:"resume_gaps"`   // 简历空白点（可深挖）
}

// SkillMatch 单项技能匹配
type SkillMatch struct {
	SkillName  string  `json:"skill_name"`
	Required   bool    `json:"required"`    // 是否必须技能
	Matched    bool    `json:"matched"`     // 是否匹配
	MatchScore float64 `json:"match_score"` // 匹配度（0-100）
	Evidence   string  `json:"evidence"`    // 匹配证据（来自简历的哪部分）
}
