// Package skill 定义 Skill 技能系统的核心接口和数据类型
// Skill 是介于 Tool（MCP 无状态工具）和 Agent（DAG 预编排流程）之间的能力层级：
// 有状态、多轮交互、用户意图动态触发、可插拔
package skill

import (
	"context"
	"strings"
)

// Skill 技能接口——每个 Skill 必须实现
type Skill interface {
	// Name 技能名称（唯一标识）
	Name() string

	// Description 技能描述（用于帮助信息展示）
	Description() string

	// Match 判断用户输入是否触发该 Skill
	Match(input string) bool

	// Handle 处理一轮交互
	// input: 用户本轮输入
	// state: 技能状态（首次调用传 nil，后续传上一轮返回的 state）
	Handle(ctx context.Context, input string, state *SkillState) (*SkillResponse, error)
}

// IsQuitCommand 判断用户输入是否是退出命令
func IsQuitCommand(input string) bool {
	lower := strings.TrimSpace(strings.ToLower(input))
	return lower == "/quit" || lower == "/exit" || lower == "退出" || lower == "结束"
}
