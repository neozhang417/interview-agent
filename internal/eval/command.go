// Package eval 管理离线评估命令、数据集、检索指标和报告。
package eval

import (
	"context"
	"errors"
	"flag"
	"io"
	"strings"

	"interview-agent/internal/console"
	"interview-agent/internal/const"
)

// Run 先解析参数，生成数据集和查看帮助时无需连接模型或数据库。
func Run(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	// 帮助写入标准输出，解析错误统一由入口记录，避免混入 JSON 日志。
	fs.SetOutput(io.Discard)
	prepare := fs.Bool("prepare", false, "准备评估环境：解析 MD 题库写入 Milvus/BM25，导出 manifest.json")
	genDataset := fs.Bool("gen-dataset", false, "基于 manifest 自动生成评估数据集（需先运行 --prepare）")
	datasetPath := fs.String("dataset", "data/eval/v1/dataset_v1.json", "评估数据集路径")
	outDir := fs.String("out", "data/eval/v1/reports", "报告输出目录")
	note := fs.String("note", "", "实验备注，写入报告 Config.Note，便于 A/B 对比")
	skipRerank := fs.Bool("skip-rerank", false, "跳过 LLM Rerank 阶段（用于 A/B 对比）")
	questionsDir := fs.String("questions", "data/questions", "题库 MD 文件目录（仅 --prepare 模式使用）")
	manifestPath := fs.String("manifest", "data/eval/v1/manifest_v1.json", "manifest 输出/读取路径")
	sampleCount := fs.Int("sample-count", 50, "自动生成数据集的样本数量（仅 --gen-dataset 使用）")
	evalUser := fs.String("user", consts.EvalUserID, "评估数据在 Milvus/BM25 中使用的 user_id 命名空间，不同实验版本可用不同值隔离")
	if err := fs.Parse(args); err != nil {
		var usage strings.Builder
		fs.SetOutput(&usage)
		fs.Usage()
		console.Stdout.Info(usage.String())
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	if strings.TrimSpace(*evalUser) == "" {
		return errors.New("eval: -user 不能为空")
	}

	switch {
	case *prepare:
		return prepareIndex(ctx, *questionsDir, *manifestPath, *evalUser)
	case *genDataset:
		return generateDataset(*manifestPath, *datasetPath, *sampleCount)
	default:
		return execute(ctx, *datasetPath, *outDir, *note, *skipRerank, *manifestPath, *evalUser)
	}
}
