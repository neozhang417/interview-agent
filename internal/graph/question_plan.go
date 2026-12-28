package graph

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/cloudwego/eino/schema"

	"interview-agent/common"
	"interview-agent/internal/const"
	"interview-agent/internal/entity"
	"interview-agent/internal/memory"
)

// nodeQuestionPlan 阶段 2.5 + 3：读取历史薄弱点 + 出题规划（Phase1 方向 + Phase2 检索/组装）
func (o *Orchestrator) nodeQuestionPlan(ctx context.Context, ic *interviewCtx) error {
	jdAnalysis := ic.jdAnalysis
	matchResult := ic.matchResult
	userID := ic.userID

	// ===== 阶段 2.5：读取历史薄弱点（长期记忆），并按当前 JD 过滤 =====
	profile, err := o.longTermMem.GetProfile(ctx, userID)
	if err != nil {
		slog.Warn("读取历史考点失败，继续按当前岗位规划", "error", err)
		profile = &entity.UserProfile{}
	}
	weakPoints, topics := planningHistory(profile, collectJDSkills(jdAnalysis))
	if len(weakPoints) > 0 {
		ic.cb.OnStageChange("memory_loaded", fmt.Sprintf("已加载 %d 个与当前 JD 相关的历史薄弱点，将针对性出题", len(weakPoints)))
	}

	// ===== 阶段 3 Phase 1：规划出题方向 =====
	ic.cb.OnStageChange("question_plan", "正在规划出题方向...")

	dirPlan, err := o.questionPlanner.PlanDirections(ctx, jdAnalysis, matchResult, strings.Join(weakPoints, "\n"), topics)
	if err != nil {
		return err
	}
	slog.Info("出题方向规划完成", "component", "question_plan", "directions", len(dirPlan.Directions))

	// ===== 阶段 3 Phase 2：按方向检索题库 + 组装题目 =====
	hasRAG := o.milvusStore != nil || o.bm25Manager != nil
	var matchedQuestions []entity.PlannedQuestion // 题库匹配到的题目（代码直接构建）
	var unmatchedDirs []entity.QuestionDirection  // 未匹配的方向（交给 LLM）
	matchedCount := 0

	if hasRAG {
		ic.cb.OnStageChange("rag_retrieval", "正在按出题方向从知识库检索匹配题目...")

		for i, dir := range dirPlan.Directions {
			// experience 和 design 类不从题库检索，直接交给 LLM
			if dir.Type != consts.QuestionTypeBasic {
				unmatchedDirs = append(unmatchedDirs, dir)
				continue
			}
			query := dir.SearchQuery
			if query == "" {
				query = dir.Topic
			}
			logger := slog.With("component", "rag", "direction", i+1)
			logger.Debug("开始检索题库")

			var docs []*schema.Document
			seen := make(map[string]bool)

			if o.milvusStore != nil {
				milvusDocs, mErr := o.milvusStore.RetrieveByUser(ctx, userID, query)
				if mErr != nil {
					logger.Warn("Milvus 检索失败", "error", mErr)
				} else {
					for _, doc := range milvusDocs {
						if !seen[doc.ID] {
							seen[doc.ID] = true
							docs = append(docs, doc)
						}
					}
				}
			}
			if o.bm25Manager != nil {
				bm25Docs, bErr := o.bm25Manager.Retrieve(ctx, userID, query)
				if bErr != nil {
					logger.Warn("BM25 检索失败", "error", bErr)
				} else {
					for _, doc := range bm25Docs {
						if !seen[doc.ID] {
							seen[doc.ID] = true
							docs = append(docs, doc)
						}
					}
				}
			}

			if len(docs) > 0 {
				// Rerank 取 top 1
				reranked, rErr := o.reranker.Rerank(ctx, query, docs)
				if rErr != nil || len(reranked) == 0 {
					reranked = docs
				}
				topDoc := reranked[0]
				logger.Debug("匹配到题库原题", "document_id", topDoc.ID)

				// 直接用题库原题构建题目，不经过 LLM
				questionContent := topDoc.Content
				reference := ""
				if idx := strings.Index(questionContent, "\n参考答案："); idx >= 0 {
					reference = strings.TrimSpace(questionContent[idx+len("\n参考答案："):])
					questionContent = strings.TrimSpace(questionContent[:idx])
				} else if idx := strings.Index(questionContent, "\n参考答案:"); idx >= 0 {
					reference = strings.TrimSpace(questionContent[idx+len("\n参考答案:"):])
					questionContent = strings.TrimSpace(questionContent[:idx])
				}

				matchedQuestions = append(matchedQuestions, entity.PlannedQuestion{
					ID:         fmt.Sprintf("q%d", i+1),
					Topic:      dir.Topic,
					Content:    questionContent,
					Type:       dir.Type,
					Difficulty: dir.Difficulty,
					Skills:     dir.Skills,
					FollowUps:  []string{},
					Reference:  reference,
					Source:     topDoc.ID,
				})
				matchedCount++
			} else {
				logger.Debug("题库无匹配，交给 LLM 出题")
				unmatchedDirs = append(unmatchedDirs, dir)
			}
		}

		ic.cb.OnStageChange("rag_retrieval_done", fmt.Sprintf("题库检索完成，%d 道用原题，%d 道由 LLM 出题", matchedCount, len(unmatchedDirs)))
	} else {
		unmatchedDirs = dirPlan.Directions
	}

	// 未匹配的方向交给 LLM 出题
	var llmQuestions []entity.PlannedQuestion
	if len(unmatchedDirs) > 0 {
		ic.cb.OnStageChange("question_assemble", fmt.Sprintf("正在为 %d 个方向生成面试题目...", len(unmatchedDirs)))
		unmatchedPlan := &entity.QuestionDirectionPlan{Directions: unmatchedDirs}
		emptyDocs := make([]string, len(unmatchedDirs)) // 全部无匹配
		assembled, aErr := o.questionPlanner.AssembleQuestions(ctx, jdAnalysis, matchResult, unmatchedPlan, emptyDocs)
		if aErr != nil {
			return aErr
		}
		llmQuestions = assembled.Questions
	}

	// 合并题目：题库原题 + LLM 出题
	allQuestions := append(matchedQuestions, llmQuestions...)
	for i := range allQuestions {
		allQuestions[i].ID = fmt.Sprintf("q%d", i+1)
	}

	// 统计分布
	var basicCount, expCount, designCount int
	for _, q := range allQuestions {
		switch q.Type {
		case consts.QuestionTypeBasic:
			basicCount++
		case consts.QuestionTypeExperience:
			expCount++
		case consts.QuestionTypeDesign:
			designCount++
		}
	}

	plan := &entity.QuestionPlan{
		TotalQuestions: len(allQuestions),
		Distribution:   entity.QuestionDistrib{Basic: basicCount, Experience: expCount, Design: designCount},
		Questions:      allQuestions,
	}
	ic.plan = plan
	ic.session.QuestionPlan = plan
	ic.session.Status = consts.StatusPlanned

	ic.cb.OnStageChange("question_plan_done", fmt.Sprintf("出题计划完成，共 %d 道题（基础%d/经历%d/设计%d）",
		plan.TotalQuestions, basicCount, expCount, designCount))
	return nil
}

// 薄弱点影响选题，历史名称只用于复用同一考点的叫法。
func planningHistory(profile *entity.UserProfile, jdSkills []string) (weak []string, topics []string) {
	const maxTopics = 30
	topics = make([]string, 0, maxTopics)
	seen := make(map[string]bool)
	addTopic := func(topic string) {
		key := common.TopicKey(topic)
		if key != "" && !seen[key] {
			seen[key] = true
			topics = append(topics, topic)
		}
	}
	for _, wp := range memory.ActiveWeakPoints(profile) {
		if !isWeakPointRelevant(wp.Topic, jdSkills) && !slices.ContainsFunc(wp.Skills, func(s string) bool {
			return isWeakPointRelevant(s, jdSkills)
		}) {
			continue
		}
		// 旧版记录以技能名为键，只作为复习方向，不作为标准考点名。
		if len(wp.Skills) > 0 {
			addTopic(wp.Topic)
		}
		line := fmt.Sprintf("- %s：历史加权分 %.2f，被考察 %d 次，答错 %d 次",
			wp.Topic, wp.Score, wp.HitCount, wp.WrongCount)
		if len(wp.MissingPoints) > 0 {
			line += "，优先考察：" + strings.Join(wp.MissingPoints, "、")
		}
		weak = append(weak, line)
		if len(weak) == consts.WeakPointTopN {
			break
		}
	}
	for _, record := range profile.InterviewHist {
		for _, topic := range record.Topics {
			addTopic(topic)
			if len(topics) >= maxTopics {
				return weak, topics
			}
		}
	}
	return weak, topics
}

// collectJDSkills 收集 JD 中的所有技能关键词（小写）
func collectJDSkills(jd *entity.JDAnalysis) []string {
	var skills []string
	for _, s := range jd.RequiredSkills {
		skills = append(skills, strings.ToLower(s.Name))
	}
	for _, s := range jd.PreferredSkills {
		skills = append(skills, strings.ToLower(s.Name))
	}
	for _, t := range jd.KeyTopics {
		skills = append(skills, strings.ToLower(t))
	}
	return skills
}

// isWeakPointRelevant 判断薄弱点是否和当前 JD 技能相关（包含关系匹配）
func isWeakPointRelevant(topic string, jdSkills []string) bool {
	topicLower := strings.ToLower(strings.TrimSpace(topic))
	if topicLower == "" {
		return false
	}
	for _, skill := range jdSkills {
		if skill != "" && (strings.Contains(topicLower, skill) || strings.Contains(skill, topicLower)) {
			return true
		}
	}
	return false
}
