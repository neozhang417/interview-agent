// Package eval 管理离线评估命令、数据集、检索指标和报告。
package eval

import (
	"context"
	"errors"
	"flag"
	"fmt"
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
	datasetPath := fs.String("dataset", "", "评估数据集路径（由调用方传入，如 expr.sh）")
	outDir := fs.String("out", "", "报告输出目录（由调用方传入，如 expr.sh）")
	note := fs.String("note", "", "实验备注，写入报告 Config.Note，便于 A/B 对比")
	skipRerank := fs.Bool("skip-rerank", false, "跳过 LLM Rerank 阶段（用于 A/B 对比）")
	questionsDir := fs.String("questions", "data/questions", "题库 MD 文件目录（仅 --prepare 模式使用）")
	manifestPath := fs.String("manifest", "", "manifest 输出/读取路径（由调用方传入，如 expr.sh）")
	sampleCount := fs.Int("sample-count", 50, "自动生成数据集的样本数量（仅 --gen-dataset 使用）")
	evalUser := fs.String("user", consts.EvalUserID, "评估数据在 Milvus/BM25 中使用的 user_id 命名空间，不同实验版本可用不同值隔离")
	vectorTopK := fs.Int("vector-topk", consts.EvalTopK, "Milvus 向量检索返回条数")
	bm25TopK := fs.Int("bm25-topk", consts.EvalTopK, "BM25 关键词检索返回条数")
	rerankTopN := fs.Int("rerank-topn", consts.EvalTopK, "重排后截断条数")
	fusionOrder := fs.String("order", consts.FusionVectorFirst, "多路召回拼接顺序：vector-first（向量先）/ bm25-first（BM25 先）")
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
	if *fusionOrder != consts.FusionVectorFirst && *fusionOrder != consts.FusionBM25First {
		return fmt.Errorf("eval: -order 只能是 vector-first 或 bm25-first，当前 %q", *fusionOrder)
	}

	requirePath := func(name, value string) error {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("eval: 缺少参数 %s", name)
		}
		return nil
	}

	switch {
	case *prepare:
		if err := requirePath("-manifest", *manifestPath); err != nil {
			return err
		}
		return prepareIndex(ctx, *questionsDir, *manifestPath, *evalUser)
	case *genDataset:
		if err := requirePath("-manifest", *manifestPath); err != nil {
			return err
		}
		if err := requirePath("-dataset", *datasetPath); err != nil {
			return err
		}
		return generateDataset(*manifestPath, *datasetPath, *sampleCount)
	default:
		if err := requirePath("-manifest", *manifestPath); err != nil {
			return err
		}
		if err := requirePath("-dataset", *datasetPath); err != nil {
			return err
		}
		if err := requirePath("-out", *outDir); err != nil {
			return err
		}
		return execute(ctx, *datasetPath, *outDir, *note, *skipRerank, *manifestPath, *evalUser, *vectorTopK, *bm25TopK, *rerankTopN, *fusionOrder)
	}
}
