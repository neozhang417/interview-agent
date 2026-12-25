package eval

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bytedance/sonic"

	"interview-agent/internal/console"
	"interview-agent/internal/const"
)

func generateDataset(manifestPath, datasetPath string, targetCount int) error {
	entries, err := readManifest(manifestPath)
	if err != nil {
		return err
	}

	// 按 topic 分组
	topicGroups := make(map[string][]manifestEntry)
	for _, e := range entries {
		topicGroups[e.Topic] = append(topicGroups[e.Topic], e)
	}

	// 按 topic 名排序保证确定性
	topics := make([]string, 0, len(topicGroups))
	for t := range topicGroups {
		topics = append(topics, t)
	}
	sort.Strings(topics)

	// 每个 topic 分配的采样数
	perTopic := targetCount / len(topics)
	if perTopic < 3 {
		perTopic = 3
	}

	var samples []EvalSample
	sampleIdx := 0

	for _, topic := range topics {
		group := topicGroups[topic]
		displayName := topicDisplayName(topic)

		// 均匀采样：步长 = 总数/目标数，至少为 1
		step := len(group) / perTopic
		if step < 1 {
			step = 1
		}

		count := 0
		for i := 0; i < len(group) && count < perTopic; i += step {
			entry := group[i]
			sampleIdx++

			query := generateQueryFromEntry(entry)
			relevantIDs := findRelatedEntries(entry, group)

			difficulty := entry.Difficulty
			if difficulty == "" {
				difficulty = string(consts.DifficultyMedium)
			}

			samples = append(samples, EvalSample{
				ID:             fmt.Sprintf("eval_%03d", sampleIdx),
				Query:          query,
				RelevantDocIDs: relevantIDs,
				Topic:          displayName,
				Difficulty:     difficulty,
				Note:           fmt.Sprintf("自动生成，种子题: %s", entry.ID),
			})
			count++
		}
	}

	// 写出
	out, err := sonic.ConfigStd.MarshalIndent(samples, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(datasetPath), 0755); err != nil {
		return err
	}
	if err := os.WriteFile(datasetPath, out, 0644); err != nil {
		return err
	}

	console.Stdout.Info("\n======== 评估数据集生成完成 ========\n")
	console.Stdout.Info(fmt.Sprintf("样本总数:   %d\n", len(samples)))
	for _, t := range topics {
		displayName := topicDisplayName(t)
		count := 0
		for _, s := range samples {
			if s.Topic == displayName {
				count++
			}
		}
		console.Stdout.Info(fmt.Sprintf("  %s: %d 条\n", displayName, count))
	}
	console.Stdout.Info(fmt.Sprintf("输出路径:   %s\n", datasetPath))
	console.Stdout.Info("\n下一步：运行 go run . eval -note baseline 执行评估\n")
	return nil
}

// generateQueryFromEntry 从 manifest 条目生成 SearchQuery 风格的查询
//
// 模拟 Phase 1 LLM 输出的 SearchQuery：关键词组合，不是完整问句。
// 策略：取题目文本，去掉问句前缀和标点，截断到合理长度。
func generateQueryFromEntry(entry manifestEntry) string {
	content := entry.Content

	// 去掉常见问句前缀
	prefixes := []string{
		"请详细描述", "请详细解释", "请详细说明",
		"请描述一下", "请解释一下", "请说明一下",
		"请描述", "请解释", "请说明", "请简述", "请列举",
		"详细描述", "详细解释", "详细说明",
		"简述", "描述", "解释", "说明",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(content, p) {
			content = strings.TrimPrefix(content, p)
			break
		}
	}

	// 标点替换为空格
	content = strings.Map(func(r rune) rune {
		switch r {
		case '？', '?', '。', '！', '!', '（', '）', '(', ')', '、', '，', ',', '；', ';', '：', ':', '\n', '\r':
			return ' '
		default:
			return r
		}
	}, content)

	// 合并多余空格
	fields := strings.Fields(content)
	content = strings.Join(fields, " ")

	// 截断到合理长度（SearchQuery 风格通常 10-30 个汉字 + 英文术语）
	runes := []rune(content)
	if len(runes) > 35 {
		content = string(runes[:35])
	}

	return strings.TrimSpace(content)
}

// findRelatedEntries 找出和种子题相关的文档 ID
//
// 策略：种子题本身一定相关 + 同 topic 中 skill 重叠 ≥2 的题目（最多取 2 个）。
func findRelatedEntries(seed manifestEntry, group []manifestEntry) []string {
	result := []string{seed.ID}

	if len(seed.Skills) < 2 {
		return result
	}

	// 种子的 skill 集合（小写归一化）
	seedSkills := make(map[string]bool)
	for _, s := range seed.Skills {
		seedSkills[strings.ToLower(strings.TrimSpace(s))] = true
	}

	type candidate struct {
		id      string
		overlap int
	}
	var candidates []candidate

	for _, e := range group {
		if e.ID == seed.ID {
			continue
		}
		overlap := 0
		for _, s := range e.Skills {
			if seedSkills[strings.ToLower(strings.TrimSpace(s))] {
				overlap++
			}
		}
		if overlap >= 2 {
			candidates = append(candidates, candidate{e.ID, overlap})
		}
	}

	// 按重叠度降序，取前 2 个
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].overlap > candidates[j].overlap
	})
	limit := 2
	if limit > len(candidates) {
		limit = len(candidates)
	}
	for i := 0; i < limit; i++ {
		result = append(result, candidates[i].id)
	}

	return result
}

// topicDisplayName 将 manifest 中的 topic 前缀转为可读名称
func topicDisplayName(topic string) string {
	switch topic {
	case "go":
		return "Go"
	case "mysql":
		return "MySQL"
	case "redis":
		return "Redis"
	case "distributed":
		return "分布式系统"
	case "mq":
		return "消息队列"
	default:
		return topic
	}
}
