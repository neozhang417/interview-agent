package handler

import (
	"context"

	"github.com/cloudwego/eino/schema"

	"interview-agent/internal/skill"
)

func (ws *WSSession) handleChat(ctx context.Context, content string) {
	// 预先解析输入（可能包含文件/URL），Skill 和 ChatAgent 都需要解析后的文本
	resolved, err := ws.resolveInput(ctx, content)
	if err != nil {
		resolved = content
	}

	// 1. 如果有激活中的 Skill，优先交给它处理
	if ws.activeSkill != nil {
		// 检查退出命令（用原始 content 检测，避免解析后的文本干扰）
		if skill.IsQuitCommand(content) {
			ws.activeSkill = nil
			ws.skillState = nil
			ws.sendMsg(ServerMsg{Type: "chat_reply", Content: "已退出当前技能模式，回到普通聊天。"})
			return
		}
		// 检查 Skill 会话是否过期
		if ws.skillState != nil && ws.skillState.IsExpired() {
			ws.activeSkill = nil
			ws.skillState = nil
			ws.sendMsg(ServerMsg{Type: "chat_reply", Content: "技能会话已超时，回到普通聊天。"})
			return
		}
		// 技能会话进行中，若用户又发出明确的新技能/新测验意图（例如测验做到一半再说
		// 「来几道 mysql 面试题」），则结束当前会话、切换到新技能，而不是把这句话当成
		// 当前题目的回答。普通答题内容不含触发词，不会被误切。
		if ws.cfg.SkillRegistry == nil || ws.cfg.SkillRegistry.Match(content) == nil {
			resp, err := ws.activeSkill.Handle(ctx, resolved, ws.skillState)
			if err != nil {
				ws.sendError("技能处理失败: " + err.Error())
				ws.activeSkill = nil
				ws.skillState = nil
				return
			}
			ws.skillState = resp.State
			if resp.Done {
				ws.activeSkill = nil
				ws.skillState = nil
			}
			reply := resp.Content
			if !resp.Done && resp.NextPrompt != "" {
				reply += "\n\n> " + resp.NextPrompt
			}
			ws.sendMsg(ServerMsg{Type: "chat_reply", Content: reply})
			return
		}
		// 命中新的技能意图：清空当前会话，落到下方「2. Skill 匹配」开启新技能
		ws.activeSkill = nil
		ws.skillState = nil
	}

	// 2. 尝试 Skill 匹配（用原始 content 做关键词匹配，用解析后的 resolved 传入 Handle）
	if ws.cfg.SkillRegistry != nil {
		if matched := ws.cfg.SkillRegistry.Match(content); matched != nil {
			// 首次调用：创建初始 state 并注入 userID（用于 RAG 按用户隔离检索）
			initState := skill.NewSkillState(matched.Name())
			initState.UserID = ws.userID
			resp, err := matched.Handle(ctx, resolved, initState)
			if err != nil {
				ws.sendError("技能启动失败: " + err.Error())
				return
			}
			if !resp.Done {
				ws.activeSkill = matched
				ws.skillState = resp.State
			}
			reply := resp.Content
			if !resp.Done && resp.NextPrompt != "" {
				reply += "\n\n> " + resp.NextPrompt
			}
			ws.sendMsg(ServerMsg{Type: "chat_reply", Content: reply})
			return
		}
	}

	// 3. 兜底：ChatAgent 通用聊天
	chatContent := resolved
	if resolved != content {
		chatContent = "以下是用户提供的内容：\n\n" + resolved
	}

	// 优先流式输出：chat_start → 多个 chat_delta → chat_reply（完整内容）
	started := false
	resp, err := ws.cfg.ChatAgent.ChatStream(ctx, ws.chatHistory, chatContent, func(delta string) {
		if !started {
			started = true
			ws.sendMsg(ServerMsg{Type: "chat_start"})
		}
		ws.sendMsg(ServerMsg{Type: "chat_delta", Content: delta})
	})
	if err != nil {
		if !started {
			// 首个增量前失败，回退到非流式生成
			resp, err = ws.cfg.ChatAgent.Chat(ctx, ws.chatHistory, chatContent)
		} else if resp != "" {
			// 已输出部分内容：先收尾，避免前端一直停留在流式态
			ws.sendMsg(ServerMsg{Type: "chat_reply", Content: resp})
		}
		if err != nil {
			ws.sendError("聊天处理失败: " + err.Error())
			return
		}
	}
	ws.chatHistory = append(ws.chatHistory, schema.UserMessage(chatContent), schema.AssistantMessage(resp, nil))
	ws.sendMsg(ServerMsg{Type: "chat_reply", Content: resp})
}
