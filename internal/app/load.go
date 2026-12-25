package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"interview-agent/internal/config"
	"interview-agent/internal/console"
	"interview-agent/internal/const"
	"interview-agent/internal/loader"
	"interview-agent/internal/rag"
)

func loadData(ctx context.Context, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	store, err := config.NewMilvusStore(ctx, cfg, consts.OnlineTopK)
	if err != nil {
		return err
	}
	defer store.Close()

	if len(args) > 0 {
		path := args[0]
		if !strings.EqualFold(filepath.Ext(path), ".json") {
			return loadUnstructuredQuestions(ctx, cfg, store, path)
		}
		slog.Info("正在加载 JSON 题库", "component", "load_data", "file", path)
		if err := store.LoadQuestionsFromFile(ctx, consts.DefaultUserID, path); err != nil {
			return err
		}
		console.Stdout.Info("加载完成！\n")
		return nil
	}

	files, err := filepath.Glob("data/questions/*.json")
	if err != nil || len(files) == 0 {
		return errors.New("未找到题库文件，请确认 data/questions/ 目录下有 .json 文件")
	}
	loaded := 0
	for _, path := range files {
		if err := store.LoadQuestionsFromFile(ctx, consts.DefaultUserID, path); err != nil {
			slog.Warn("题库加载失败，跳过文件", "component", "load_data", "file", path, "error", err)
			continue
		}
		slog.Info("已加载题库文件", "component", "load_data", "file", path)
		loaded++
	}
	if loaded == 0 {
		return errors.New("所有题库文件均加载失败")
	}
	console.Stdout.Info(fmt.Sprintf("\n题库加载完成！成功加载 %d 个文件\n", loaded))
	return nil
}

// loadUnstructuredQuestions 加载非结构化题库文件（PDF/TXT/MD → LLM 解析 → Milvus）
func loadUnstructuredQuestions(ctx context.Context, cfg *config.Config, milvusStore *rag.MilvusStore, filePath string) error {
	// 1. 提取文件文本
	rawText, err := loader.LoadFile(filePath)
	if err != nil {
		return err
	}
	slog.Debug("已提取文件内容", "component", "load_data", "file", filePath, "bytes", len(rawText))

	// 2. 初始化 ChatModel 用于 LLM 解析
	chatModel, err := config.NewChatModel(ctx, cfg)
	if err != nil {
		return err
	}

	// 3. LLM 解析
	slog.Info("正在用 LLM 提取结构化题目", "component", "load_data", "file", filePath)
	result, err := loader.ParseQuestionBank(ctx, chatModel, rawText)
	if err != nil {
		return err
	}

	// 4. 输出解析结果
	console.Stdout.Info(fmt.Sprintf("\n题库解析完成：\n  - 识别题目：%d 道\n  - 成功校验：%d 道\n  - 校验失败：%d 道\n",
		result.Total, result.Success, result.Failed))
	for _, e := range result.Errors {
		slog.Warn("题目校验失败", "component", "load_data", "index", e.Index, "reason", e.Reason)
	}

	if result.Success == 0 {
		console.Stdout.Info("\n无有效题目，退出。\n")
		return nil
	}

	// 5. 写入 Milvus
	slog.Info("正在写入 Milvus", "component", "load_data", "questions", result.Success)
	if err := milvusStore.LoadParsedQuestions(ctx, consts.DefaultUserID, "cli_import", result.Questions); err != nil {
		return err
	}
	console.Stdout.Info(fmt.Sprintf("题库导入完成！成功录入 %d 道题目\n", result.Success))
	return nil
}
