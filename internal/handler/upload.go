package handler

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"

	"interview-agent/internal/loader"
	"interview-agent/internal/rag"
)

// handleUploadQuestions 处理题库上传：按文件名判重/更新 → LLM 解析 → 写入
// - 同用户+同文件名+同内容 → 跳过（Redis hash 快速判断）
// - 同用户+同文件名+不同内容 → 删除旧题后写入新题（题库更新）
// - 同用户+不同文件名 → 追加写入（新增题库）
func (ws *WSSession) handleUploadQuestions(ctx context.Context, filename, base64Data string) {
	ws.sendMsg(ServerMsg{Type: "stage_change", Stage: "upload_questions", Message: "正在解析题库文件..."})

	// 1. 解码文件原始字节并计算 SHA256
	rawBytes, err := base64.StdEncoding.DecodeString(base64Data)
	if err != nil {
		ws.sendError("文件 base64 解码失败: " + err.Error())
		return
	}
	hash := sha256.Sum256(rawBytes)
	fileHash := hex.EncodeToString(hash[:])

	// 2. Redis 判重：同用户+同文件名，内容未变则跳过
	isUpdate := false
	if ws.cfg.RedisStore != nil {
		existingHash, err := ws.cfg.RedisStore.GetFileHash(ctx, ws.userID, filename)
		if err != nil {
			slog.Warn("查询文件哈希失败", "component", "upload", "error", err)
		} else if existingHash == fileHash {
			ws.sendMsg(ServerMsg{Type: "upload_result", Content: "该题库已导入，无需重复上传"})
			return
		} else if existingHash != "" {
			// 同文件名但内容不同，标记为更新
			isUpdate = true
		}
	}

	// 3. 解析文件内容为文本
	fileContent, err := loader.ParseFileBytes(filename, rawBytes)
	if err != nil {
		ws.sendError("题库文件解析失败: " + err.Error())
		return
	}

	if len(strings.TrimSpace(fileContent)) < 20 {
		ws.sendError("题库文件内容过短，请检查文件是否正确")
		return
	}

	ws.sendMsg(ServerMsg{Type: "stage_change", Stage: "upload_questions", Message: "正在用 LLM 提取结构化题目..."})

	// 4. LLM 解析为结构化题目
	result, err := loader.ParseQuestionBank(ctx, ws.cfg.ChatModel, fileContent)
	if err != nil {
		ws.sendError("题库 LLM 解析失败: " + err.Error())
		return
	}

	if result.Success == 0 {
		ws.sendError(fmt.Sprintf("题库解析完成但无有效题目（识别 %d 道，全部校验失败）", result.Total))
		return
	}

	ws.sendMsg(ServerMsg{Type: "stage_change", Stage: "upload_questions",
		Message: fmt.Sprintf("解析完成，识别 %d 道题目，%d 道通过校验，正在写入知识库...", result.Total, result.Success)})

	// 两路索引使用同一批文档，按用户和来源文件更新。
	docs := rag.QuestionDocuments(ws.userID, filename, result.Questions)
	if store := ws.cfg.MilvusStore; store != nil {
		if isUpdate {
			if err := store.DeleteBySourceFile(ctx, ws.userID, filename); err != nil {
				ws.sendError("替换旧版题库失败: " + err.Error())
				return
			}
		}
		if _, err := store.Store(ctx, docs); err != nil {
			ws.sendError("写入 Milvus 失败: " + err.Error())
			return
		}
	}
	if index := ws.cfg.BM25Manager; index != nil {
		index.ReplaceFile(ws.userID, filename, docs)
	}

	// 6. 更新 Redis 文件 hash
	if ws.cfg.RedisStore != nil {
		if err := ws.cfg.RedisStore.SaveFileHash(ctx, ws.userID, filename, fileHash); err != nil {
			slog.Warn("保存文件哈希失败", "component", "upload", "error", err)
		}
	}

	// 7. 构建反馈消息
	action := "导入"
	if isUpdate {
		action = "更新"
	}
	var feedback strings.Builder
	feedback.WriteString(fmt.Sprintf("题库%s完成：识别 %d 道，成功录入 %d 道", action, result.Total, result.Success))
	if result.Failed > 0 {
		feedback.WriteString(fmt.Sprintf("，校验失败 %d 道", result.Failed))
	}

	ws.sendMsg(ServerMsg{Type: "upload_result", Content: feedback.String(), Message: formatParseErrors(result.Errors)})
}

// formatParseErrors 格式化解析错误列表
func formatParseErrors(errs []loader.ParseError) string {
	if len(errs) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, e := range errs {
		sb.WriteString(fmt.Sprintf("#%d: %s\n", e.Index, e.Reason))
	}
	return sb.String()
}
