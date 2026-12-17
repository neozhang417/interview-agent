package eval

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/bytedance/sonic"

	"interview-agent/internal/config"
	"interview-agent/internal/entity"
	"interview-agent/internal/loader"
)

func prepareIndex(ctx context.Context, questionsDir, manifestPath string) error {
	// 扫描 MD 文件
	pattern := filepath.Join(questionsDir, "*", "*.md")
	mdFiles, err := filepath.Glob(pattern)
	if err != nil || len(mdFiles) == 0 {
		return fmt.Errorf("[Prepare] 未找到 MD 题库文件，请确认 %s 目录结构正确", questionsDir)
	}
	fmt.Printf("[Prepare] 找到 %d 个 MD 题库文件\n", len(mdFiles))

	// 初始化 LLM + Milvus
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	chatModel, err := config.NewChatModel(ctx, cfg)
	if err != nil {
		return fmt.Errorf("创建 ChatModel 失败: %w", err)
	}

	milvusStore, err := config.NewMilvusStore(ctx, cfg, 10)
	if err != nil {
		return err
	}
	defer milvusStore.Close()

	// 解析出可用题目后再清理旧数据，避免解析全部失败时清空评估库。
	var allEntries []manifestEntry
	topicCounter := make(map[string]int)

	for _, mdFile := range mdFiles {
		baseName := filepath.Base(mdFile)
		// 从目录名提取 topic 前缀：go_interview → go, mysql_interview → mysql
		dirName := filepath.Base(filepath.Dir(mdFile))
		topicPrefix := strings.TrimSuffix(dirName, "_interview")

		fmt.Printf("\n[Prepare] 解析: %s\n", mdFile)

		// 读取文件内容
		rawText, err := loader.LoadFile(mdFile)
		if err != nil {
			log.Printf("[Prepare] 读取 %s 失败: %v，跳过", mdFile, err)
			continue
		}
		fmt.Printf("[Prepare] 文件长度: %d 字符\n", len(rawText))

		// LLM 解析
		fmt.Printf("[Prepare] LLM 解析中...\n")
		result, err := loader.ParseQuestionBank(ctx, chatModel, rawText)
		if err != nil {
			log.Printf("[Prepare] LLM 解析 %s 失败: %v，跳过", mdFile, err)
			continue
		}
		fmt.Printf("[Prepare] 解析完成: 识别 %d 道，通过 %d 道，失败 %d 道\n",
			result.Total, result.Success, result.Failed)

		if result.Success == 0 {
			continue
		}
		if len(allEntries) == 0 {
			if err := milvusStore.DeleteByUserID(ctx, evalUserID); err != nil {
				return fmt.Errorf("清除旧评估数据失败: %w", err)
			}
		}
		entries := assignIDs(result.Questions, topicPrefix, baseName, topicCounter[topicPrefix])
		if err := milvusStore.LoadParsedQuestions(ctx, evalUserID, baseName, result.Questions); err != nil {
			return fmt.Errorf("写入 Milvus 失败 (%s): %w", mdFile, err)
		}
		topicCounter[topicPrefix] += len(entries)
		allEntries = append(allEntries, entries...)
		fmt.Printf("[Prepare] ✓ %s: %d 道题写入 Milvus\n", baseName, len(entries))
	}

	if len(allEntries) == 0 {
		return fmt.Errorf("[Prepare] 没有成功解析任何题目，请检查 MD 文件和 LLM 配置")
	}

	// 导出 manifest.json
	if err := os.MkdirAll(filepath.Dir(manifestPath), 0755); err != nil {
		return fmt.Errorf("创建目录失败: %w", err)
	}
	manifestData, err := sonic.ConfigStd.MarshalIndent(allEntries, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 manifest 失败: %w", err)
	}
	if err := os.WriteFile(manifestPath, manifestData, 0644); err != nil {
		return fmt.Errorf("写入 manifest 失败: %w", err)
	}

	fmt.Printf("\n======== Prepare 完成 ========\n")
	fmt.Printf("题目总数:   %d\n", len(allEntries))
	for topic, count := range topicCounter {
		fmt.Printf("  %s: %d 道\n", topic, count)
	}
	fmt.Printf("Manifest:   %s\n", manifestPath)
	fmt.Printf("\n下一步：基于 manifest 中的 ID 标注评估数据集 data/eval/dataset_v1.json\n")
	return nil
}

// assignIDs 为同一主题的不同文件接续编号，确保清单和向量库使用同一 ID。
func assignIDs(questions []entity.BankQuestion, topic, file string, offset int) []manifestEntry {
	entries := make([]manifestEntry, len(questions))
	for i := range questions {
		q := &questions[i]
		q.ID = fmt.Sprintf("eval_%s_%03d", topic, offset+i+1)
		preview := q.Content
		if runes := []rune(preview); len(runes) > 80 {
			preview = string(runes[:80]) + "..."
		}
		entries[i] = manifestEntry{
			ID: q.ID, ContentPreview: preview, Content: q.Content, Reference: q.Reference,
			Topic: topic, Difficulty: q.Difficulty, Type: q.Type, Skills: q.Skills, SourceFile: file,
		}
	}
	return entries
}
