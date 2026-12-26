// Package graph 用 Eino compose.Graph 把 6 阶段编排成有向图，串联各 Agent 完成面试全流程
package graph

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/compose"

	"interview-agent/internal/agent"
	"interview-agent/internal/const"
	"interview-agent/internal/entity"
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
	ChatModel      model.ToolCallingChatModel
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
	case consts.RerankerLLM:
		return rag.NewReranker(cfg.ChatModel, 10)
	case consts.RerankerNone:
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

// InterviewCallbacks 定义面试过程中的事件通知和回答获取方式
type InterviewCallbacks struct {
	OnStageChange   func(stage string, msg string)
	OnQuestionStart func(questionNum int)                 // 流式提问开始
	OnQuestionDelta func(delta string)                    // 流式提问增量
	OnQuestion      func(questionNum int, content string) // 完整题目（流式结束后仍会发送）
	OnScore         func(score *entity.AnswerScore)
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

	session        *entity.Session
	jdAnalysis     *entity.JDAnalysis
	resume         *entity.Resume
	matchResult    *entity.ResumeMatchResult
	plan           *entity.QuestionPlan
	state          *entity.InterviewState
	report         *entity.EvaluationReport
	userTerminated bool
}

type interviewStep struct {
	name string
	run  func(context.Context, *interviewCtx) error
}

func (o *Orchestrator) steps() []interviewStep {
	return []interviewStep{
		{"jd_analysis", o.nodeJDAnalysis},
		{"resume_match", o.nodeResumeMatch},
		{"question_plan", o.nodeQuestionPlan},
		{"interview", o.nodeInterview},
		{"weak_review", o.nodeWeakReview},
		{"evaluation", o.nodeEvaluation},
		{"review_plan", o.nodeReviewPlan},
	}
}

// lambda 将业务节点绑定到本次面试，图中的字符串仅用于传递控制流。
func (step interviewStep) lambda(ic *interviewCtx) *compose.Lambda {
	return compose.InvokableLambda(func(ctx context.Context, _ string) (string, error) {
		return "", step.run(ctx, ic)
	})
}

func compileInterviewGraph(ctx context.Context, ic *interviewCtx, steps []interviewStep) (compose.Runnable[string, string], error) {
	g := compose.NewGraph[string, string]()
	prev := compose.START
	for _, step := range steps {
		if err := g.AddLambdaNode(step.name, step.lambda(ic)); err != nil {
			return nil, err
		}
		if prev == "interview" {
			if err := g.AddBranch(prev, ic.afterInterview(step.name)); err != nil {
				return nil, err
			}
		} else if err := g.AddEdge(prev, step.name); err != nil {
			return nil, err
		}
		prev = step.name
	}
	if err := g.AddEdge(prev, compose.END); err != nil {
		return nil, err
	}
	return g.Compile(ctx)
}

// RunInterview 执行完整面试流程。
func (o *Orchestrator) RunInterview(ctx context.Context, jdText string, resumeText string, userID string, cb *InterviewCallbacks) (*entity.Session, error) {
	ic := &interviewCtx{jdText: jdText, resumeText: resumeText, userID: userID, cb: cb}
	runnable, err := compileInterviewGraph(ctx, ic, o.steps())
	if err != nil {
		return nil, err
	}
	slog.Info("面试流程已编译，开始执行", "component", "orchestrator")

	if _, err := runnable.Invoke(ctx, ""); err != nil {
		return nil, err
	}

	return ic.session, nil
}
