package agent

import (
	"strings"

	"interview-agent/common"
	"interview-agent/internal/const"
)

// IntentRouter 意图路由器，基于规则判断用户意图
// 不使用 LLM 做意图识别，用简单规则 + 系统状态即可，既快又准
type IntentRouter struct{}

// NewIntentRouter 创建意图路由器
func NewIntentRouter() *IntentRouter {
	return &IntentRouter{}
}

// interviewTriggers 触发面试的关键词
var interviewTriggers = []string{
	"开始面试", "模拟面试", "开始模拟", "面试一下",
	"start interview", "mock interview",
	"我要面试", "开始吧", "来面试",
}

// historyTriggers 查看历史的关键词
var historyTriggers = []string{
	"历史", "记录", "上次面试", "面试记录", "history",
}

// Route 根据用户输入和系统状态判断意图
// isInterviewing: 当前是否在面试中（如果是，所有输入都当作面试回答）
func (r *IntentRouter) Route(input string, isInterviewing bool) consts.Intent {
	// 面试进行中：所有输入都走面试流程
	if isInterviewing {
		return consts.IntentStartInterview
	}

	trimmed := strings.TrimSpace(input)
	lower := strings.ToLower(trimmed)

	// 岗位链接可以带有文件扩展名，优先按 URL 处理。
	if common.IsURL(lower) {
		return consts.IntentUploadJD
	}
	if common.IsFilePath(trimmed) {
		return consts.IntentUploadResume
	}

	// 关键词匹配
	if common.ContainsAny(lower, interviewTriggers) {
		return consts.IntentStartInterview
	}
	if common.ContainsAny(lower, historyTriggers) {
		return consts.IntentViewHistory
	}

	// 默认走聊天
	return consts.IntentChat
}
