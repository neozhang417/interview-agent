package entity

// Resume 简历结构化数据
type Resume struct {
	RawText    string      `json:"raw_text"`   // 原始简历文本
	Name       string      `json:"name"`       // 姓名
	Education  []Education `json:"education"`  // 教育经历
	Experience []WorkExp   `json:"experience"` // 工作/项目经历
	Skills     []string    `json:"skills"`     // 技能列表
	Projects   []Project   `json:"projects"`   // 项目经历
}

// Education 教育经历
type Education struct {
	School string `json:"school"`
	Degree string `json:"degree"` // bachelor/master/phd
	Major  string `json:"major"`
	Year   string `json:"year"`
}

// WorkExp 工作经历
type WorkExp struct {
	Company     string   `json:"company"`
	Title       string   `json:"title"`
	Duration    string   `json:"duration"`
	Description string   `json:"description"`
	TechStack   []string `json:"tech_stack"`
}

// Project 项目经历
type Project struct {
	Name        string   `json:"name"`
	Role        string   `json:"role"`
	Description string   `json:"description"`
	TechStack   []string `json:"tech_stack"`
	Highlights  []string `json:"highlights"`
}
