package entity

import "interview-agent/internal/const"

// InterviewState 面试过程状态
type InterviewState struct {
	SessionID         string                 `json:"session_id"`
	CurrentQuestion   int                    `json:"current_question"`   // 当前第几题
	TotalQuestions    int                    `json:"total_questions"`    // 总题数
	CurrentDifficulty consts.DifficultyLevel `json:"current_difficulty"` // 当前难度
	ConsecutiveRight  int                    `json:"consecutive_right"`  // 连续答对
	ConsecutiveWrong  int                    `json:"consecutive_wrong"`  // 连续答错
	QAHistory         []QAPair               `json:"qa_history"`         // 问答历史
	CandidateProfile  CandidateProfile       `json:"candidate_profile"`  // 候选人动态画像（面试过程中实时更新）
}

// CandidateProfile 仅在本场面试中维护，Topics 按标准化后的考点名索引。
type CandidateProfile struct {
	Topics map[string]TopicProfile `json:"topics"`
	Facts  []string                `json:"facts,omitempty"` // 候选人主动补充的项目和实践经历
}

// QAPair 单次问答记录
type QAPair struct {
	Question     PlannedQuestion `json:"question"`
	UserAnswer   string          `json:"user_answer"`
	Score        float64         `json:"score"`          // 本题得分（0-100）
	Feedback     string          `json:"feedback"`       // 即时反馈
	FollowUpUsed bool            `json:"follow_up_used"` // 是否进行了追问
}

// AnswerScore 回答评分结果
type AnswerScore struct {
	Score           float64  `json:"score"`
	Feedback        string   `json:"feedback"`
	KeyPointsHit    []string `json:"key_points_hit"`
	KeyPointsMissed []string `json:"key_points_missed"`
	NewFacts        []string `json:"new_facts,omitempty"`
	ShouldFollowUp  bool     `json:"should_follow_up"`
}
