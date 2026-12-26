package eval

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/bytedance/sonic"

	"interview-agent/internal/config"
	"interview-agent/internal/console"
	"interview-agent/internal/entity"
	"interview-agent/internal/loader"
)

func prepareIndex(ctx context.Context, questionsDir, manifestPath, evalUser string) error {
	// 扫描 MD 文件
	pattern := filepath.Join(questionsDir, "*", "*.md")
	mdFiles, err := filepath.Glob(pattern)
	if err != nil || len(mdFiles) == 0 {
		return errors.New(fmt.Sprintf("[Prepare] 未找到 MD 题库文件，请确认 %s 目录结构正确", questionsDir))
	}
	slog.Info("已找到 Markdown 题库文件", "component", "prepare", "files", len(mdFiles))

	// 初始化 LLM + Milvus
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	chatModel, err := config.NewChatModel(ctx, cfg)
	if err != nil {
		return err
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

		logger := slog.With("component", "prepare", "file", mdFile)
		logger.Info("开始解析题库")

		// 读取文件内容
		rawText, err := loader.LoadFile(mdFile)
		if err != nil {
			logger.Warn("读取失败，跳过文件", "error", err)
			continue
		}
		logger.Debug("文件读取完成", "bytes", len(rawText))

		// LLM 解析
		logger.Info("正在用 LLM 解析题库")
		result, err := loader.ParseQuestionBank(ctx, chatModel, rawText)
		if err != nil {
			logger.Warn("LLM 解析失败，跳过文件", "error", err)
			continue
		}
		logger.Info("题库解析完成", "total", result.Total, "success", result.Success, "failed", result.Failed)

		if result.Success == 0 {
			continue
		}
		if len(allEntries) == 0 {
			if err := milvusStore.DeleteByUserID(ctx, evalUser); err != nil {
				return err
			}
		}
		entries := assignIDs(result.Questions, topicPrefix, baseName, topicCounter[topicPrefix])
		if err := milvusStore.LoadParsedQuestions(ctx, evalUser, baseName, result.Questions); err != nil {
			return err
		}
		topicCounter[topicPrefix] += len(entries)
		allEntries = append(allEntries, entries...)
		logger.Info("题目已写入 Milvus", "questions", len(entries))
	}

	if len(allEntries) == 0 {
		return errors.New("[Prepare] 没有成功解析任何题目，请检查 MD 文件和 LLM 配置")
	}

	// 导出 manifest.json
	if err := os.MkdirAll(filepath.Dir(manifestPath), 0755); err != nil {
		return err
	}
	manifestData, err := sonic.ConfigStd.MarshalIndent(allEntries, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(manifestPath, manifestData, 0644); err != nil {
		return err
	}

	console.Stdout.Info("\n======== Prepare 完成 ========\n")
	console.Stdout.Info(fmt.Sprintf("题目总数:   %d\n", len(allEntries)))
	for topic, count := range topicCounter {
		console.Stdout.Info(fmt.Sprintf("  %s: %d 道\n", topic, count))
	}
	console.Stdout.Info(fmt.Sprintf("Manifest:   %s\n", manifestPath))
	console.Stdout.Info(fmt.Sprintf("评估用户:   %s\n", evalUser))
	console.Stdout.Info("\n下一步：运行 eval --gen-dataset 生成评估数据集，或基于 manifest 中的 ID 人工标注\n")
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
