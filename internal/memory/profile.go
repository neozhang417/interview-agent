package memory

import (
	"slices"
	"strings"
	"time"

	"interview-agent/common"
	"interview-agent/internal/entity"
)

// UpdateCandidateProfile 只合并本场信息，不从长期画像回填分数或个人经历。
func UpdateCandidateProfile(profile *entity.CandidateProfile, q *entity.PlannedQuestion, answer *entity.AnswerScore) {
	for _, fact := range answer.NewFacts {
		fact = strings.TrimSpace(fact)
		if fact != "" && !slices.Contains(profile.Facts, fact) {
			profile.Facts = append(profile.Facts, fact)
		}
	}
	key := common.TopicKey(q.Topic)
	if key == "" {
		return
	}
	if profile.Topics == nil {
		profile.Topics = make(map[string]entity.TopicProfile)
	}
	topic := profile.Topics[key]
	if topic.Topic == "" {
		topic.Topic = q.Topic
	}
	recordAnswer(&topic, answer, q.Skills, time.Now())
	profile.Topics[key] = topic
}

// recordAnswer 未涉及的要点沿用历史状态。追问补答的要点可能也出现在主回答遗漏中，此时以命中为准。
func recordAnswer(topic *entity.TopicProfile, answer *entity.AnswerScore, skills []string, now time.Time) {
	if len(skills) > 0 {
		topic.Skills = skills
	}
	topic.Score = answer.Score
	topic.HitCount++
	if answer.Score < 60 {
		topic.WrongCount++
	}
	topic.LastSeen = now
	topic.MissingPoints = mergePoints(topic.MissingPoints, answer.KeyPointsMissed, answer.KeyPointsHit)
	topic.MasteredPoints = mergePoints(topic.MasteredPoints, answer.KeyPointsHit, topic.MissingPoints)
}

// mergePoints 按首次出现的顺序去重，去掉已归入另一组的要点。
func mergePoints(previous, added, excluded []string) []string {
	seen := make(map[string]bool)
	for _, point := range excluded {
		seen[common.TopicKey(point)] = true
	}
	var result []string
	for _, points := range [][]string{previous, added} {
		for _, point := range points {
			key := common.TopicKey(point)
			if key != "" && !seen[key] {
				seen[key] = true
				result = append(result, strings.TrimSpace(point))
			}
		}
	}
	return result
}
