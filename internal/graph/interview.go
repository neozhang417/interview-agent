package graph

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/cloudwego/eino/compose"

	"interview-agent/internal/const"
	"interview-agent/internal/entity"
	"interview-agent/internal/memory"
)

// nodeInterview 阶段 4：模拟面试（含追问、动态难度调节、薄弱点更新，人在环阻塞交互）
func (o *Orchestrator) nodeInterview(ctx context.Context, ic *interviewCtx) error {
	jdAnalysis := ic.jdAnalysis
	plan := ic.plan
	userID := ic.userID

	ic.cb.OnStageChange("interview", "面试正式开始！")

	// 面试分三个阶段顺序进行：basic → experience → design。
	// 阶段化取题与阶段内难度调节由 stageScheduler 负责（见 stage_scheduler.go）：
	// 每阶段从候选池按当前难度自适应抽取固定道数；进入新阶段时难度重置为 medium，不继承上一阶段。
	sched := newStageScheduler(defaultStages, plan.Questions,
		func(cur consts.DifficultyLevel, consecRight, consecWrong int) consts.DifficultyLevel {
			return o.questionPlanner.AdjustDifficulty(&entity.InterviewState{
				CurrentDifficulty: cur,
				ConsecutiveRight:  consecRight,
				ConsecutiveWrong:  consecWrong,
			})
		})

	state := &entity.InterviewState{
		SessionID:         ic.session.ID,
		TotalQuestions:    sched.totalToAsk(),
		CurrentDifficulty: consts.DifficultyMedium,
	}
	ic.state = state
	ic.session.InterviewState = state
	ic.session.Status = consts.StatusInterviewing

	userTerminated := false
	asked := 0
	for {
		q, difficulty, done := sched.next()
		if done {
			break
		}
		asked++
		state.CurrentQuestion = asked
		state.CurrentDifficulty = difficulty
		slog.Debug("抽取面试题", "component", "interview", "question_num", asked, "type", q.Type, "difficulty", difficulty,
			"consecutive_right", sched.consecRight, "consecutive_wrong", sched.consecWrong, "source", q.Source)

		// 面试官提问（优先流式输出，失败时回退到一次性生成）
		questionText, err := o.askQuestion(ctx, state, &q, jdAnalysis.Position, asked, ic.cb)
		if err != nil {
			return err
		}
		// 标注题目来源
		if q.Source != "" && q.Source != "llm" {
			questionText += fmt.Sprintf("\n\n`[来源: 题库 %s]`", q.Source)
		} else {
			questionText += "\n\n`[来源: LLM 出题]`"
		}

		// 发送题目到前端
		ic.cb.OnQuestion(asked, questionText)

		// 等待用户回答
		answer, err := ic.cb.GetUserAnswer()
		if err != nil {
			if errors.Is(err, ErrUserQuit) {
				userTerminated = true
				ic.cb.OnStageChange("terminated", fmt.Sprintf("用户主动终止面试（已完成 %d/%d 题）", len(state.QAHistory), state.TotalQuestions))
				break
			}
			return err
		}

		// 评分
		score, err := o.interviewer.ScoreAnswer(ctx, &q, answer)
		if err != nil {
			return err
		}
		ic.cb.OnScore(score)

		// 追问仅补充已答出的要点和自述事实，沿用主回答的分数。
		result := *score

		// 记录问答
		qa := entity.QAPair{
			Question:   q,
			UserAnswer: answer,
			Score:      score.Score,
			Feedback:   score.Feedback,
		}

		// 追问逻辑：只在回答处于"中间地带"时追问（部分答对但不完整）
		shouldFollowUp := score.ShouldFollowUp &&
			score.Score >= 30 && score.Score < 80 &&
			len(score.KeyPointsMissed) > 0

		if shouldFollowUp {
			followUpText, fErr := o.interviewer.FollowUp(ctx, state, &q, answer, score.Feedback, score.KeyPointsMissed, jdAnalysis.Position)
			if fErr == nil {
				ic.cb.OnQuestion(asked, "[追问] "+followUpText)

				followUpAnswer, faErr := ic.cb.GetUserAnswer()
				if faErr == nil {
					qa.FollowUpUsed = true
					qa.UserAnswer += "\n[追问回答] " + followUpAnswer

					// 对追问回答评分并反馈
					followUpScore, fsErr := o.interviewer.ScoreAnswer(ctx, &q, followUpAnswer)
					if fsErr == nil {
						ic.cb.OnScore(followUpScore)
						result.KeyPointsHit = slices.Concat(score.KeyPointsHit, followUpScore.KeyPointsHit)
						result.NewFacts = slices.Concat(score.NewFacts, followUpScore.NewFacts)
					}
				} else if errors.Is(faErr, ErrUserQuit) {
					// 追问阶段退出，记录已有的主回答
					userTerminated = true
				}
			}
		}

		state.QAHistory = append(state.QAHistory, qa)
		memory.UpdateCandidateProfile(&state.CandidateProfile, &q, &result)
		if err := o.longTermMem.UpdateWeakPoints(ctx, userID, q.Topic, &result, q.Skills...); err != nil {
			slog.Warn("更新主考点薄弱记录失败", "question_num", asked, "error", err)
		}
		if userTerminated {
			ic.cb.OnStageChange("terminated", fmt.Sprintf("用户主动终止面试（已完成 %d/%d 题）", len(state.QAHistory), state.TotalQuestions))
			break
		}

		// 动态难度调节（阶段内，由 scheduler 维护；同步到 state 供报告/前端展示）
		sched.record(score.Score)
		state.ConsecutiveRight = sched.consecRight
		state.ConsecutiveWrong = sched.consecWrong
	}

	ic.userTerminated = userTerminated

	// 终止时设置 session 状态（与顺序版本一致）
	if userTerminated && len(state.QAHistory) == 0 {
		ic.session.Status = consts.StatusTerminated
		ic.session.UpdatedAt = time.Now()
		ic.cb.OnStageChange("completed", "面试未作答即终止，不生成评估报告。")
	} else if userTerminated {
		ic.session.Status = consts.StatusTerminated
	}
	return nil
}

// afterInterview 在未作答即退出时结束流程，其余情况继续执行下一步。
func (ic *interviewCtx) afterInterview(next string) *compose.GraphBranch {
	return compose.NewGraphBranch(func(context.Context, string) (string, error) {
		if ic.userTerminated && len(ic.state.QAHistory) == 0 {
			return compose.END, nil
		}
		return next, nil
	}, map[string]bool{next: true, compose.END: true})
}

// askQuestion 优先流式生成面试题，并把增量推给前端。
// 流式不可用或首个增量前失败时，回退到普通生成，保证面试不中断。
func (o *Orchestrator) askQuestion(
	ctx context.Context,
	state *entity.InterviewState,
	q *entity.PlannedQuestion,
	position string,
	questionNum int,
	cb *InterviewCallbacks,
) (string, error) {
	stream, err := o.interviewer.AskQuestionStream(ctx, state, q, position)
	if err != nil {
		return o.interviewer.AskQuestion(ctx, state, q, position)
	}
	defer stream.Close()

	var sb strings.Builder
	started := false
	for {
		chunk, recvErr := stream.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			// 已经输出一部分时保留已有内容，避免整题丢失
			if sb.Len() > 0 {
				return sb.String(), nil
			}
			return o.interviewer.AskQuestion(ctx, state, q, position)
		}
		if chunk == nil || chunk.Content == "" {
			continue
		}
		if !started {
			started = true
			if cb.OnQuestionStart != nil {
				cb.OnQuestionStart(questionNum)
			}
		}
		sb.WriteString(chunk.Content)
		if cb.OnQuestionDelta != nil {
			cb.OnQuestionDelta(chunk.Content)
		}
	}

	if sb.Len() == 0 {
		return o.interviewer.AskQuestion(ctx, state, q, position)
	}
	return sb.String(), nil
}
