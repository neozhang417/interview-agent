package eval

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"interview-agent/internal/config"
	"interview-agent/internal/console"
	"interview-agent/internal/const"
	"interview-agent/internal/rag"
)

func execute(ctx context.Context, datasetPath, outDir, note string, skipRerank bool, manifestPath, evalUser string, vectorTopK, bm25TopK, rerankTopN int, fusionOrder string) error {
	// 加载评估数据集
	samples, err := LoadEvalDataset(datasetPath)
	if err != nil {
		return err
	}
	logger := slog.With("component", "eval")
	logger.Info("数据集加载完成", "file", datasetPath, "samples", len(samples))

	// 加载配置和检索索引
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	bm25Manager := rag.NewBM25Manager(bm25TopK)
	if err := loadBM25FromManifest(bm25Manager, manifestPath, evalUser); err != nil {
		return err
	}
	milvusStore, err := config.NewMilvusStore(ctx, cfg, vectorTopK)
	if err != nil {
		return err
	}
	defer milvusStore.Close()

	// 初始化 Reranker（可关闭以做 A/B）
	var reranker rag.RerankStrategy
	rerankerType := consts.RerankerNone
	if !skipRerank && cfg.LLM.RerankerType != consts.RerankerNone {
		switch cfg.LLM.RerankerType {
		case consts.RerankerCrossEncoder:
			reranker = rag.NewCrossEncoderReranker(cfg.LLM.APIKey, cfg.LLM.RerankModel, rerankTopN)
			rerankerType = consts.RerankerCrossEncoder
			logger.Info("重排器就绪", "type", rerankerType, "model", cfg.LLM.RerankModel)
		case consts.RerankerLLMFilter:
			chatModel, err := config.NewChatModel(ctx, cfg)
			if err != nil {
				return err
			}
			reranker = rag.NewFilterReranker(chatModel, rerankTopN)
			rerankerType = consts.RerankerLLMFilter
			logger.Info("重排器就绪", "type", rerankerType, "model", cfg.LLM.Model)
		default:
			chatModel, err := config.NewChatModel(ctx, cfg)
			if err != nil {
				return err
			}
			reranker = rag.NewReranker(chatModel, rerankTopN)
			rerankerType = consts.RerankerLLM
			logger.Info("重排器就绪", "type", rerankerType, "model", cfg.LLM.Model)
		}
	} else {
		logger.Info("已跳过重排")
	}

	// 构造 RAGConfig 快照
	ragCfg := RAGConfig{
		EmbeddingModel: cfg.LLM.EmbeddingModel,
		VectorDim:      consts.VectorDimension,
		VectorTopK:     vectorTopK,
		BM25TopK:       bm25TopK,
		BM25K1:         1.5,
		BM25B:          0.75,
		RerankerType:   rerankerType,
		RerankTopN:     rerankTopN,
		FusionOrder:    fusionOrder,
		Note:           note,
	}

	// 跑评估
	logger.Info("开始评估", "user", evalUser)
	report, err := RunEvaluation(ctx, &RunEvaluationConfig{
		Dataset:     samples,
		UserID:      evalUser,
		MilvusStore: milvusStore,
		BM25Manager: bm25Manager,
		Reranker:    reranker,
		RAGConfig:   ragCfg,
		FusionOrder: fusionOrder,
	})
	if err != nil {
		return err
	}
	report.DatasetPath = datasetPath
	report.EvalUserID = evalUser

	// 输出报告（JSON + Markdown）
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return err
	}
	timestamp := time.Now().Format("20060102_150405")
	jsonPath := filepath.Join(outDir, fmt.Sprintf("eval_report_%s.json", timestamp))
	mdPath := filepath.Join(outDir, fmt.Sprintf("eval_report_%s.md", timestamp))

	if err := SaveReportJSON(report, jsonPath); err != nil {
		return err
	}
	if err := SaveReportMarkdown(report, mdPath); err != nil {
		return err
	}

	console.Stdout.Info(fmt.Sprintf(`
======== 评估完成 ========
样本数:     %d
耗时:       %s
Recall@10:  %.4f
Recall@20:  %.4f
MRR:        %.4f

JSON 报告:     %s
Markdown 报告: %s
`, report.SampleCount, report.Duration, report.Overall.RecallAt10, report.Overall.RecallAt20, report.Overall.MRR, jsonPath, mdPath))
	return nil
}
