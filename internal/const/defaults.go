// Package consts 集中定义提示词、业务枚举和默认参数。
package consts

import "time"

const (
	DefaultUserID           = "default_user"
	EvalUserID              = "eval_user" // 隔离评估数据和业务数据
	QuestionSegmentMaxBytes = 25000       // 分段时为提示词和模型输出预留空间
)

const (
	WeakPointMaxAge = 30 * 24 * time.Hour // 薄弱点超过 30 天自动淘汰
	WeakPointTopN   = 10                  // 出题时只取最弱的 Top N
)
