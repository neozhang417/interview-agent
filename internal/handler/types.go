package handler

// ClientMsg 客户端消息
type ClientMsg struct {
	Type     string `json:"type"`
	Content  string `json:"content,omitempty"`
	JD       string `json:"jd,omitempty"`
	Resume   string `json:"resume,omitempty"`
	Filename string `json:"filename,omitempty"`
	Data     string `json:"data,omitempty"`
}

// ServerMsg 服务端消息
type ServerMsg struct {
	Type            string   `json:"type"`
	Content         string   `json:"content,omitempty"`
	Stage           string   `json:"stage,omitempty"`
	Message         string   `json:"message,omitempty"`
	QuestionNum     int      `json:"question_num,omitempty"`
	Score           float64  `json:"score,omitempty"`
	Feedback        string   `json:"feedback,omitempty"`
	KeyPointsHit    []string `json:"key_points_hit,omitempty"`
	KeyPointsMissed []string `json:"key_points_missed,omitempty"`
}
