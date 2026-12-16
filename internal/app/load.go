package app

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"strings"

	"interview-agent/internal/cli"
	"interview-agent/internal/config"
	"interview-agent/internal/loader"
	"interview-agent/internal/rag"
)

func loadData(ctx context.Context, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	store, err := config.NewMilvusStore(ctx, cfg, onlineTopK)
	if err != nil {
		return err
	}
	defer store.Close()

	if len(args) > 0 {
		path := args[0]
		if !strings.EqualFold(filepath.Ext(path), ".json") {
			return loadUnstructuredQuestions(ctx, cfg, store, path)
		}
		fmt.Printf("正在加载 JSON 题库: %s ...\n", path)
		if err := store.LoadQuestionsFromFile(ctx, cli.UserID, path); err != nil {
			return fmt.Errorf("加载失败: %w", err)
		}
		fmt.Println("加载完成！")
		return nil
	}

	files, err := filepath.Glob("data/questions/*.json")
	if err != nil || len(files) == 0 {
		return fmt.Errorf("未找到题库文件，请确认 data/questions/ 目录下有 .json 文件")
	}
	loaded := 0
	for _, path := range files {
		if err := store.LoadQuestionsFromFile(ctx, cli.UserID, path); err != nil {
			log.Printf("加载 %s 失败: %v", path, err)
			continue
		}
		fmt.Printf("  ✓ %s 加载完成\n", path)
		loaded++
	}
	if loaded == 0 {
		return fmt.Errorf("所有题库文件均加载失败")
	}
	fmt.Printf("\n题库加载完成！成功加载 %d 个文件\n", loaded)
	return nil
}

// loadUnstructuredQuestions 加载非结构化题库文件（PDF/TXT/MD → LLM 解析 → Milvus）
func loadUnstructuredQuestions(ctx context.Context, cfg *config.Config, milvusStore *rag.MilvusStore, filePath string) error {
	// 1. 提取文件文本
	rawText, err := loader.LoadFile(filePath)
	if err != nil {
		return fmt.Errorf("文件读取失败: %w", err)
	}
	fmt.Printf("文件内容已提取，长度: %d 字符\n", len(rawText))

	// 2. 初始化 ChatModel 用于 LLM 解析
	chatModel, err := config.NewChatModel(ctx, cfg)
	if err != nil {
		return fmt.Errorf("创建 ChatModel 失败: %w", err)
	}

	// 3. LLM 解析
	fmt.Println("正在用 LLM 提取结构化题目...")
	result, err := loader.ParseQuestionBank(ctx, chatModel, rawText)
	if err != nil {
		return fmt.Errorf("LLM 解析失败: %w", err)
	}

	// 4. 输出解析结果
	fmt.Printf("\n题库解析完成：\n")
	fmt.Printf("  - 识别题目：%d 道\n", result.Total)
	fmt.Printf("  - 成功校验：%d 道\n", result.Success)
	fmt.Printf("  - 校验失败：%d 道\n", result.Failed)
	for _, e := range result.Errors {
		fmt.Printf("    #%d: %s\n", e.Index, e.Reason)
	}

	if result.Success == 0 {
		fmt.Println("\n无有效题目，退出。")
		return nil
	}

	// 5. 写入 Milvus
	fmt.Printf("\n正在写入 Milvus（%d 道题）...\n", result.Success)
	if err := milvusStore.LoadParsedQuestions(ctx, cli.UserID, "cli_import", result.Questions); err != nil {
		return fmt.Errorf("写入 Milvus 失败: %w", err)
	}
	fmt.Printf("题库导入完成！成功录入 %d 道题目\n", result.Success)
	return nil
}
