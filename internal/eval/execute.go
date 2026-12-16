package eval

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"interview-agent/internal/config"
	"interview-agent/internal/rag"
)

// 评估需要覆盖 Recall@20，线上面试仍使用 10。
const evalTopK = 20

func execute(ctx context.Context, datasetPath, outDir, note string, skipRerank bool, manifestPath string) error {
	// 加载评估数据集
	samples, err := LoadEvalDataset(datasetPath)
	if err != nil {
		return fmt.Errorf("加载数据集失败: %w", err)
	}
	fmt.Printf("[Eval] 数据集加载完成: %s (样本数: %d)\n", datasetPath, len(samples))

	// 加载配置和检索索引
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}

	bm25Manager := rag.NewBM25Manager(evalTopK)
	if err := loadBM25FromManifest(bm25Manager, manifestPath); err != nil {
		return err
	}
	milvusStore, err := config.NewMilvusStore(ctx, cfg, evalTopK)
	if err != nil {
		return err
	}
	defer milvusStore.Close()

	// 初始化 Reranker（可关闭以做 A/B）
	var reranker rag.RerankStrategy
	rerankerType := "none"
	if !skipRerank && cfg.LLM.RerankerType != "none" {
		switch cfg.LLM.RerankerType {
		case "cross-encoder":
			reranker = rag.NewCrossEncoderReranker(cfg.LLM.APIKey, cfg.LLM.RerankModel, evalTopK)
			rerankerType = "cross-encoder"
			fmt.Printf("[Eval] Reranker (cross-encoder) 就绪: %s\n", cfg.LLM.RerankModel)
		default:
			chatModel, err := config.NewChatModel(ctx, cfg)
			if err != nil {
				return fmt.Errorf("创建 ChatModel 失败: %w", err)
			}
			reranker = rag.NewReranker(chatModel, evalTopK)
			rerankerType = "llm"
			fmt.Printf("[Eval] Reranker (LLM) 就绪: %s\n", cfg.LLM.Model)
		}
	} else {
		fmt.Println("[Eval] 已跳过 Reranker")
	}

	// 构造 RAGConfig 快照
	ragCfg := RAGConfig{
		EmbeddingModel: cfg.LLM.EmbeddingModel,
		VectorDim:      rag.VectorDimension,
		VectorTopK:     evalTopK,
		BM25TopK:       evalTopK,
		BM25K1:         1.5,
		BM25B:          0.75,
		RerankerType:   rerankerType,
		RerankTopN:     evalTopK,
		Note:           note,
	}

	// 跑评估
	fmt.Println("[Eval] 开始评估...")
	report, err := RunEvaluation(ctx, &RunEvaluationConfig{
		Dataset:     samples,
		UserID:      evalUserID,
		MilvusStore: milvusStore,
		BM25Manager: bm25Manager,
		Reranker:    reranker,
		RAGConfig:   ragCfg,
	})
	if err != nil {
		return fmt.Errorf("评估失败: %w", err)
	}
	report.DatasetPath = datasetPath

	// 输出报告（JSON + Markdown）
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return fmt.Errorf("创建输出目录失败: %w", err)
	}
	timestamp := time.Now().Format("20060102_150405")
	jsonPath := filepath.Join(outDir, fmt.Sprintf("eval_report_%s.json", timestamp))
	mdPath := filepath.Join(outDir, fmt.Sprintf("eval_report_%s.md", timestamp))

	if err := SaveReportJSON(report, jsonPath); err != nil {
		return fmt.Errorf("保存 JSON 报告失败: %w", err)
	}
	if err := SaveReportMarkdown(report, mdPath); err != nil {
		return fmt.Errorf("保存 Markdown 报告失败: %w", err)
	}

	fmt.Println()
	fmt.Println("======== 评估完成 ========")
	fmt.Printf("样本数:     %d\n", report.SampleCount)
	fmt.Printf("耗时:       %s\n", report.Duration)
	fmt.Printf("Recall@10:  %.4f\n", report.Overall.RecallAt10)
	fmt.Printf("Recall@20:  %.4f\n", report.Overall.RecallAt20)
	fmt.Printf("MRR:        %.4f\n", report.Overall.MRR)
	fmt.Println()
	fmt.Printf("JSON 报告:     %s\n", jsonPath)
	fmt.Printf("Markdown 报告: %s\n", mdPath)
	return nil
}
