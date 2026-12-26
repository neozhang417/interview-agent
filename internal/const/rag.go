package consts

import "time"

const (
	OnlineTopK  = 10
	EvalTopK    = 20 // 评估需要覆盖 Recall@20
	RRFConstant = 60 // RRF 融合算法中的 k
)

const (
	MilvusCollectionName = "interview_questions"
	VectorDimension      = 1024 // 通义千问 text-embedding-v3 的向量维度
	EmbeddingBatchSize   = 10   // 单次调用 Embedding 模型的文档数上限
	// Milvus 重启后节点 ID 可能变化，限制初始化时 LoadCollection 的等待时间。
	MilvusInitTimeout = 30 * time.Second
)

// RerankEndpoint DashScope 文本排序（cross-encoder）原生 API 地址。
const RerankEndpoint = "https://dashscope.aliyuncs.com/api/v1/services/rerank/text-rerank/text-rerank"

// Reranker 类型（对应 .env 的 RERANKER_TYPE，评估命令与线上流程共用）
const (
	RerankerNone         = "none"
	RerankerCrossEncoder = "cross-encoder"
	RerankerLLM          = "llm"
	RerankerLLMFilter    = "llm-filter" // 过滤式 LLM 重排，仅离线评估使用
)

// 多路召回拼接顺序（对应 eval -order）
const (
	FusionVectorFirst = "vector-first"
	FusionBM25First   = "bm25-first"
)
