// Package graph 用 Eino compose.Graph 把 6 阶段编排成有向图，串联各 Agent 完成面试全流程
package graph

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/compose"

	"interview-agent/internal/agent"
	imodel "interview-agent/internal/entity"
	"interview-agent/internal/mcp"
	"interview-agent/internal/memory"
	"interview-agent/internal/rag"
	"interview-agent/internal/storage/mysql"
)

// ErrUserQuit 用户主动终止面试
var ErrUserQuit = errors.New("用户主动终止面试")

// Orchestrator 面试流程编排器，管理各 Agent 的协作
type Orchestrator struct {
	jdAnalyzer      *agent.JDAnalyzer
	resumeMatcher   *agent.ResumeMatcher
	questionPlanner *agent.QuestionPlanner
	interviewer     *agent.Interviewer
	evaluator       *agent.Evaluator
	reviewPlanner   *agent.ReviewPlanner

	// 记忆系统
	shortTermMem *memory.ShortTermMemory
	longTermMem  *memory.LongTermMemory

	// RAG 多路召回
	milvusStore *rag.MilvusStore   // Milvus 向量存储（支持按用户过滤）
	bm25Manager *rag.BM25Manager   // BM25 按用户管理
	reranker    rag.RerankStrategy // 重排策略（LLM / cross-encoder / none，可切换）

	// 持久化
	mysqlStore *mysql.MySQLStore // MySQL（保存面试记录）
}

// OrchestratorConfig 编排器配置
type OrchestratorConfig struct {
	ChatModel      model.ChatModel
	Store          memory.Store        // Redis+MySQL 组合存储
	MilvusStore    *rag.MilvusStore    // Milvus 向量存储（支持按用户检索/删除）
	BM25Manager    *rag.BM25Manager    // BM25 按用户管理
	MySQLStore     *mysql.MySQLStore   // MySQL 直接引用（保存面试记录）
	GitHubSearcher *mcp.GitHubSearcher // GitHub MCP 搜索器（可选，用于复习计划推荐）
	RerankerType   string              // 重排策略：cross-encoder（默认）/ llm / none
	RerankModel    string              // cross-encoder 重排模型名（默认 gte-rerank-v2）
	APIKey         string              // DashScope API Key（cross-encoder rerank 调用用）
}

// newReranker 按配置选择重排策略，默认 cross-encoder（仅显式 llm / none 才切换）。
// 优先用 OrchestratorConfig 显式传入的值，未设置时回退环境变量（RERANKER_TYPE / RERANK_MODEL / DASHSCOPE_API_KEY）。
func newReranker(cfg *OrchestratorConfig) rag.RerankStrategy {
	rerankerType := cfg.RerankerType
	if rerankerType == "" {
		rerankerType = os.Getenv("RERANKER_TYPE")
	}
	switch rerankerType {
	case "llm":
		return rag.NewReranker(cfg.ChatModel, 10)
	case "none":
		return rag.NewNoneReranker(10)
	default: // cross-encoder（含空值/未知值，默认策略）
		apiKey := cfg.APIKey
		if apiKey == "" {
			apiKey = os.Getenv("DASHSCOPE_API_KEY")
		}
		model := cfg.RerankModel
		if model == "" {
			model = os.Getenv("RERANK_MODEL")
		}
		return rag.NewCrossEncoderReranker(apiKey, model, 10)
	}
}

// NewOrchestrator 创建编排器
func NewOrchestrator(cfg *OrchestratorConfig) *Orchestrator {
	o := &Orchestrator{
		jdAnalyzer:      agent.NewJDAnalyzer(cfg.ChatModel),
		resumeMatcher:   agent.NewResumeMatcher(cfg.ChatModel),
		questionPlanner: agent.NewQuestionPlanner(cfg.ChatModel),
		interviewer:     agent.NewInterviewer(cfg.ChatModel),
		evaluator:       agent.NewEvaluator(cfg.ChatModel),
		reviewPlanner:   agent.NewReviewPlanner(cfg.ChatModel),
		shortTermMem:    memory.NewShortTermMemory(20),
		longTermMem:     memory.NewLongTermMemory(cfg.Store),
		milvusStore:     cfg.MilvusStore,
		bm25Manager:     cfg.BM25Manager,
		reranker:        newReranker(cfg),
		mysqlStore:      cfg.MySQLStore,
	}

	// 设置 GitHub MCP 搜索器（可选）
	if cfg.GitHubSearcher != nil {
		o.reviewPlanner.SetGitHubSearcher(cfg.GitHubSearcher)
	}

	return o
}

// InterviewCallbacks 面试过程回调，用于 CLI/Web 等不同界面
type InterviewCallbacks struct {
	OnStageChange   func(stage string, msg string)
	OnQuestionStart func(questionNum int)                 // 流式提问开始
	OnQuestionDelta func(delta string)                    // 流式提问增量
	OnQuestion      func(questionNum int, content string) // 完整题目（流式结束后仍会发送）
	OnScore         func(score *agent.AnswerScore)
	OnReport        func(report string)
	OnReviewPlan    func(plan string)
	GetUserAnswer   func() (string, error)
}

// interviewCtx 单次面试的上下文持有者。
// 注意：不放进 graph 的数据流，而是由各节点闭包捕获共享——graph 只负责编排节点的执行顺序与分支。
type interviewCtx struct {
	jdText     string
	resumeText string
	userID     string
	cb         *InterviewCallbacks

	session        *imodel.Session
	jdAnalysis     *imodel.JDAnalysis
	resume         *imodel.Resume
	matchResult    *imodel.ResumeMatchResult
	plan           *imodel.QuestionPlan
	state          *imodel.InterviewState
	report         *imodel.EvaluationReport
	userTerminated bool
}

// RunInterview 执行完整面试流程：构建并编译一张 compose.Graph（节点闭包捕获本次面试上下文），驱动它跑完。
func (o *Orchestrator) RunInterview(ctx context.Context, jdText string, resumeText string, userID string, cb *InterviewCallbacks) (*imodel.Session, error) {
	ic := &interviewCtx{jdText: jdText, resumeText: resumeText, userID: userID, cb: cb}

	g := compose.NewGraph[string, string]()

	_ = g.AddLambdaNode("jd_analysis", compose.InvokableLambda(func(ctx context.Context, _ string) (string, error) {
		return "", o.nodeJDAnalysis(ctx, ic)
	}))
	_ = g.AddLambdaNode("resume_match", compose.InvokableLambda(func(ctx context.Context, _ string) (string, error) {
		return "", o.nodeResumeMatch(ctx, ic)
	}))
	_ = g.AddLambdaNode("question_plan", compose.InvokableLambda(func(ctx context.Context, _ string) (string, error) {
		return "", o.nodeQuestionPlan(ctx, ic)
	}))
	_ = g.AddLambdaNode("interview", compose.InvokableLambda(func(ctx context.Context, _ string) (string, error) {
		return "", o.nodeInterview(ctx, ic)
	}))
	_ = g.AddLambdaNode("weak_review", compose.InvokableLambda(func(ctx context.Context, _ string) (string, error) {
		return "", o.nodeWeakReview(ctx, ic)
	}))
	_ = g.AddLambdaNode("evaluation", compose.InvokableLambda(func(ctx context.Context, _ string) (string, error) {
		return "", o.nodeEvaluation(ctx, ic)
	}))
	_ = g.AddLambdaNode("review_plan", compose.InvokableLambda(func(ctx context.Context, _ string) (string, error) {
		return "", o.nodeReviewPlan(ctx, ic)
	}))

	_ = g.AddEdge(compose.START, "jd_analysis")
	_ = g.AddEdge("jd_analysis", "resume_match")
	_ = g.AddEdge("resume_match", "question_plan")
	_ = g.AddEdge("question_plan", "interview")
	// interview 之后的条件分支：用户未作答即终止 → END；否则 → weak_review
	_ = g.AddBranch("interview", compose.NewGraphBranch(
		func(ctx context.Context, _ string) (string, error) { return o.afterInterview(ic), nil },
		map[string]bool{"weak_review": true, compose.END: true}))
	_ = g.AddEdge("weak_review", "evaluation")
	_ = g.AddEdge("evaluation", "review_plan")
	_ = g.AddEdge("review_plan", compose.END)

	runnable, err := g.Compile(ctx)
	if err != nil {
		return nil, fmt.Errorf("orchestrator: compile graph: %w", err)
	}
	log.Printf("[Orchestrator] 面试流程 compose.Graph 已编译，开始执行")

	if _, err := runnable.Invoke(ctx, ""); err != nil {
		return nil, err
	}

	return ic.session, nil
}
