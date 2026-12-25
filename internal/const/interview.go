package consts

// DifficultyLevel 难度等级
type DifficultyLevel string

const (
	DifficultyEasy   DifficultyLevel = "easy"
	DifficultyMedium DifficultyLevel = "medium"
	DifficultyHard   DifficultyLevel = "hard"
)

// SessionStatus 会话状态
type SessionStatus string

const (
	StatusInit          SessionStatus = "init"           // 初始化
	StatusJDAnalyzed    SessionStatus = "jd_analyzed"    // JD已分析
	StatusResumeMatched SessionStatus = "resume_matched" // 简历已匹配
	StatusPlanned       SessionStatus = "planned"        // 已出题
	StatusInterviewing  SessionStatus = "interviewing"   // 面试中
	StatusTerminated    SessionStatus = "terminated"     // 用户主动终止
	StatusEvaluated     SessionStatus = "evaluated"      // 已评估
	StatusCompleted     SessionStatus = "completed"      // 已完成
)

// 题库使用 project 表示项目题，面试流程使用 experience 表示经历题。
const (
	QuestionTypeBasic      = "basic"
	QuestionTypeProject    = "project"
	QuestionTypeDesign     = "design"
	QuestionTypeAlgorithm  = "algorithm"
	QuestionTypeExperience = "experience"
)
