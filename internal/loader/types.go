package loader

import "interview-agent/internal/entity"

// ParsedQuestion 保留解析器已有的类型名称。
type ParsedQuestion = entity.BankQuestion

// ParseResult 题库解析结果反馈
type ParseResult struct {
	Total     int              `json:"total"`     // LLM 识别出的题目总数
	Success   int              `json:"success"`   // 校验通过并录入的题目数
	Failed    int              `json:"failed"`    // 校验失败的题目数
	Errors    []ParseError     `json:"errors"`    // 每道失败题的具体原因
	Questions []ParsedQuestion `json:"questions"` // 校验通过的题目
}

// ParseError 单道题的校验错误
type ParseError struct {
	Index  int    `json:"index"`  // 题目在原始解析结果中的序号（从 1 开始）
	Reason string `json:"reason"` // 校验失败原因
}
