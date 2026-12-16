package entity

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
