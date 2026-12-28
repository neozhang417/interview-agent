package handler

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"interview-agent/internal/entity"
	"interview-agent/internal/graph"
)

// interviewRun 只属于一轮面试。回调捕获本轮的通道，断开连接时由父 context 解阻。
type interviewRun struct {
	ctx     context.Context
	cancel  context.CancelFunc
	answers chan string
	quit    chan struct{}

	// 以下字段由 WSSession.mu 保护。
	waiting  bool
	answered bool
}

func newInterviewRun(parent context.Context) *interviewRun {
	ctx, cancel := context.WithCancel(parent)
	return &interviewRun{ctx: ctx, cancel: cancel, answers: make(chan string, 1), quit: make(chan struct{})}
}

func (r *interviewRun) nextAnswer() (string, error) {
	select {
	case <-r.ctx.Done():
		return "", r.ctx.Err()
	case answer := <-r.answers:
		return answer, nil
	case <-r.quit:
		// 连续收到回答和退出时，保留已提交的最后一个回答。
		select {
		case answer := <-r.answers:
			return answer, nil
		default:
			return "", graph.ErrUserQuit
		}
	}
}

func (ws *WSSession) handleStartInterview(ctx context.Context, jd, resume string) {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if ws.interview != nil {
		ws.writeLocked(ServerMsg{Type: "error", Message: "当前面试尚未结束"})
		return
	}
	run := newInterviewRun(ctx)
	ws.interview = run
	ws.workers.Go(func() { ws.runInterview(run, jd, resume) })
}

func (ws *WSSession) runInterview(run *interviewRun, jdRaw, resumeRaw string) {
	defer ws.finishInterview(run)
	ctx := run.ctx
	if ws.cfg.RedisStore == nil {
		ws.sendError("暂时无法确认面试状态，请稍后重试。")
		return
	}
	owner := uuid.NewString()
	ok, err := ws.cfg.RedisStore.TryStartInterview(ctx, ws.userID, owner, interviewTTL)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("获取面试锁失败", "error", err)
			ws.sendError("暂时无法确认面试状态，请稍后重试。")
		}
		return
	}
	if !ok {
		ws.sendError("此账号正在其他页面面试，请先结束那场面试。")
		return
	}
	// 直到报告和记忆写入结束才释放。先停止续期，再解锁，最后通知客户端。
	done := make(chan struct{})
	go func() {
		defer close(done)
		ws.renewInterview(run, owner, interviewTTL)
	}()
	defer func() {
		run.cancel()
		<-done
		cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := ws.cfg.RedisStore.ReleaseInterview(cleanup, ws.userID, owner); err != nil {
			slog.Warn("释放面试锁失败，将等待自动过期", "error", err)
		}
	}()

	jd, err := ws.resolveInput(ctx, jdRaw)
	if err != nil {
		if ctx.Err() == nil {
			ws.sendError("JD 解析失败，请尝试将 JD 内容复制后粘贴到输入框，或上传文件重试")
		}
		return
	}
	resume, err := ws.resolveInput(ctx, resumeRaw)
	if err != nil {
		if ctx.Err() == nil {
			ws.sendError("简历解析失败，请尝试将简历内容复制后粘贴到输入框，或上传文件重试")
		}
		return
	}
	if ctx.Err() != nil {
		return
	}

	orchestrator := graph.NewOrchestrator(&ws.cfg.OrchestratorConfig)
	_, err = orchestrator.RunInterview(ctx, jd, resume, ws.userID, ws.interviewCallbacks(run))
	if err != nil && ctx.Err() == nil && !errors.Is(err, graph.ErrUserQuit) {
		ws.sendError("面试流程出错: " + err.Error())
	}
}

const interviewTTL = time.Minute

func (ws *WSSession) renewInterview(run *interviewRun, owner string, ttl time.Duration) {
	ticker := time.NewTicker(ttl / 3)
	defer ticker.Stop()
	for {
		select {
		case <-run.ctx.Done():
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(run.ctx, ttl/3)
			ok, err := ws.cfg.RedisStore.RenewInterview(ctx, ws.userID, owner, ttl)
			cancel()
			if run.ctx.Err() != nil {
				return
			}
			if !ok || err != nil {
				run.cancel()
				slog.Warn("面试锁失效，已取消面试", "error", err)
				ws.sendError("无法继续保持面试会话，本次面试已停止，请稍后重试。")
				return
			}
		}
	}
}

func (ws *WSSession) finishInterview(run *interviewRun) {
	run.cancel()
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if ws.interview == run {
		ws.interview = nil
		ws.writeLocked(ServerMsg{Type: "interview_complete"})
	}
}

func (ws *WSSession) handleAnswer(content string) {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	run := ws.interview
	if run == nil || !run.waiting {
		return
	}
	// 每次提问仅开放一个回答名额，重复消息不能阻塞读循环或进入下一题。
	select {
	case <-run.quit:
		return
	default:
	}
	select {
	case run.answers <- content:
		run.waiting = false
		run.answered = true
	default:
	}
}

func (ws *WSSession) handleQuitInterview() {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	run := ws.interview
	if run == nil {
		return
	}
	select {
	case <-run.quit:
		return
	default:
		close(run.quit)
	}
	run.waiting = false
	// 未答题时可以直接取消准备工作。已有回答时让 Graph 走提前结束和报告分支。
	if !run.answered {
		run.cancel()
	}
}

func (ws *WSSession) interviewCallbacks(run *interviewRun) *graph.InterviewCallbacks {
	// 退出后仍允许部分评估和报告消息，停止向前端推送后续提问。
	sendQuestion := func(msg ServerMsg) {
		ws.mu.Lock()
		defer ws.mu.Unlock()
		select {
		case <-run.quit:
			return
		default:
		}
		if msg.Type == "question" {
			run.waiting = true
		}
		ws.writeLocked(msg)
	}
	return &graph.InterviewCallbacks{
		OnStageChange: func(stage string, msg string) {
			ws.sendMsg(ServerMsg{Type: "stage_change", Stage: stage, Message: msg})
		},
		OnQuestionStart: func(questionNum int) {
			sendQuestion(ServerMsg{Type: "question_start", QuestionNum: questionNum})
		},
		OnQuestionDelta: func(delta string) {
			sendQuestion(ServerMsg{Type: "question_delta", Content: delta})
		},
		OnQuestion: func(questionNum int, content string) {
			sendQuestion(ServerMsg{Type: "question", QuestionNum: questionNum, Content: content})
		},
		OnScore: func(score *entity.AnswerScore) {
			ws.sendMsg(ServerMsg{
				Type: "score", Score: score.Score, Feedback: score.Feedback,
				KeyPointsHit: score.KeyPointsHit, KeyPointsMissed: score.KeyPointsMissed,
			})
		},
		OnReport: func(report string) {
			ws.sendMsg(ServerMsg{Type: "report", Content: report})
		},
		OnReviewPlan: func(plan string) {
			ws.sendMsg(ServerMsg{Type: "review_plan", Content: plan})
		},
		GetUserAnswer: run.nextAnswer,
	}
}
