package graph

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/cloudwego/eino/schema"

	imodel "interview-agent/internal/entity"
)

// nodeQuestionPlan 阶段 2.5 + 3：读取历史薄弱点 + 出题规划（Phase1 方向 + Phase2 检索/组装）
func (o *Orchestrator) nodeQuestionPlan(ctx context.Context, ic *interviewCtx) error {
	jdAnalysis := ic.jdAnalysis
	matchResult := ic.matchResult
	userID := ic.userID

	// ===== 阶段 2.5：读取历史薄弱点（长期记忆），并按当前 JD 过滤 =====
	var weakPointsContext string
	weakPoints := o.longTermMem.GetWeakPoints(ctx, userID)
	if len(weakPoints) > 0 {
		jdSkills := collectJDSkills(jdAnalysis)
		var wpLines []string
		for _, wp := range weakPoints {
			if isWeakPointRelevant(wp.Topic, jdSkills) {
				wpLines = append(wpLines, fmt.Sprintf("- %s：历史得分 %.0f，被考察 %d 次，答错 %d 次",
					wp.Topic, wp.Score, wp.HitCount, wp.WrongCount))
			}
		}
		if len(wpLines) > 0 {
			weakPointsContext = strings.Join(wpLines, "\n")
			ic.cb.OnStageChange("memory_loaded", fmt.Sprintf("已加载 %d 个与当前 JD 相关的历史薄弱点，将针对性出题", len(wpLines)))
		}
	}

	// ===== 阶段 3 Phase 1：规划出题方向 =====
	ic.cb.OnStageChange("question_plan", "正在规划出题方向...")

	dirPlan, err := o.questionPlanner.PlanDirections(ctx, jdAnalysis, matchResult, weakPointsContext)
	if err != nil {
		return fmt.Errorf("orchestrator: plan directions: %w", err)
	}
	log.Printf("[Plan] Phase 1 完成，规划了 %d 个出题方向", len(dirPlan.Directions))

	// ===== 阶段 3 Phase 2：按方向检索题库 + 组装题目 =====
	hasRAG := o.milvusStore != nil || o.bm25Manager != nil
	var matchedQuestions []imodel.PlannedQuestion // 题库匹配到的题目（代码直接构建）
	var unmatchedDirs []imodel.QuestionDirection  // 未匹配的方向（交给 LLM）
	matchedCount := 0

	if hasRAG {
		ic.cb.OnStageChange("rag_retrieval", "正在按出题方向从知识库检索匹配题目...")

		for i, dir := range dirPlan.Directions {
			// experience 和 design 类不从题库检索，直接交给 LLM
			if dir.Type != "basic" {
				unmatchedDirs = append(unmatchedDirs, dir)
				continue
			}
			query := dir.SearchQuery
			if query == "" {
				query = dir.Topic
			}
			log.Printf("[RAG] 方向 %d 检索: query=%s", i+1, query)

			var docs []*schema.Document
			seen := make(map[string]bool)

			if o.milvusStore != nil {
				milvusDocs, mErr := o.milvusStore.RetrieveByUser(ctx, userID, query)
				if mErr != nil {
					log.Printf("[RAG] Milvus 检索失败（方向%d）: %v", i+1, mErr)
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
					log.Printf("[RAG] BM25 检索失败（方向%d）: %v", i+1, bErr)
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
				log.Printf("[RAG] 方向 %d 匹配到题库原题 [%s]: %s", i+1, topDoc.ID, topDoc.Content)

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

				matchedQuestions = append(matchedQuestions, imodel.PlannedQuestion{
					ID:         fmt.Sprintf("q%d", i+1),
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
				log.Printf("[RAG] 方向 %d 无匹配题目，交给 LLM", i+1)
				unmatchedDirs = append(unmatchedDirs, dir)
			}
		}

		ic.cb.OnStageChange("rag_retrieval_done", fmt.Sprintf("题库检索完成，%d 道用原题，%d 道由 LLM 出题", matchedCount, len(unmatchedDirs)))
	} else {
		unmatchedDirs = dirPlan.Directions
	}

	// 未匹配的方向交给 LLM 出题
	var llmQuestions []imodel.PlannedQuestion
	if len(unmatchedDirs) > 0 {
		ic.cb.OnStageChange("question_assemble", fmt.Sprintf("正在为 %d 个方向生成面试题目...", len(unmatchedDirs)))
		unmatchedPlan := &imodel.QuestionDirectionPlan{Directions: unmatchedDirs}
		emptyDocs := make([]string, len(unmatchedDirs)) // 全部无匹配
		assembled, aErr := o.questionPlanner.AssembleQuestions(ctx, jdAnalysis, matchResult, unmatchedPlan, emptyDocs)
		if aErr != nil {
			return fmt.Errorf("orchestrator: assemble questions: %w", aErr)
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
		case "basic":
			basicCount++
		case "experience":
			expCount++
		case "design":
			designCount++
		}
	}

	plan := &imodel.QuestionPlan{
		TotalQuestions: len(allQuestions),
		Distribution:   imodel.QuestionDistrib{Basic: basicCount, Experience: expCount, Design: designCount},
		Questions:      allQuestions,
	}
	ic.plan = plan
	ic.session.QuestionPlan = plan
	ic.session.Status = imodel.StatusPlanned

	ic.cb.OnStageChange("question_plan_done", fmt.Sprintf("出题计划完成，共 %d 道题（基础%d/经历%d/设计%d）",
		plan.TotalQuestions, basicCount, expCount, designCount))
	return nil
}

// formatRAGDocs 格式化 RAG 召回的文档作为出题参考
func formatRAGDocs(docs []*schema.Document) string {
	var sb strings.Builder
	for i, doc := range docs {
		docID := doc.ID
		if docID == "" {
			docID = fmt.Sprintf("rag_%d", i+1)
		}
		sb.WriteString(fmt.Sprintf("### 题库原题 [%s]\n%s\n\n", docID, doc.Content))
	}
	return sb.String()
}

// collectJDSkills 收集 JD 中的所有技能关键词（小写）
func collectJDSkills(jd *imodel.JDAnalysis) []string {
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
	topicLower := strings.ToLower(topic)
	for _, skill := range jdSkills {
		if strings.Contains(topicLower, skill) || strings.Contains(skill, topicLower) {
			return true
		}
	}
	return false
}
