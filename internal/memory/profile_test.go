package memory

import (
	"slices"
	"testing"

	"interview-agent/internal/entity"
)

func TestCandidateProfileMergesRepeatedTopic(t *testing.T) {
	var profile entity.CandidateProfile
	q := &entity.PlannedQuestion{Topic: "MySQL MVCC", Skills: []string{"MySQL"}}
	UpdateCandidateProfile(&profile, q, &entity.AnswerScore{
		Score: 40, KeyPointsHit: []string{"版本链", "Undo Log"}, KeyPointsMissed: []string{"Read View", "快照读"},
		NewFacts: []string{" 开发过订单系统 ", " "},
	})
	q.Topic = "mysqlmvcc"
	UpdateCandidateProfile(&profile, q, &entity.AnswerScore{
		Score: 75, KeyPointsHit: []string{"Read View", "readview", " "}, KeyPointsMissed: []string{"undo log"},
		NewFacts: []string{"开发过订单系统"},
	})
	topic := profile.Topics["mysqlmvcc"]
	if len(profile.Topics) != 1 || topic.Topic != "MySQL MVCC" || topic.Score != 75 || topic.HitCount != 2 || topic.WrongCount != 1 {
		t.Fatalf("topic: %+v", topic)
	}
	if !slices.Equal(topic.MasteredPoints, []string{"版本链", "Read View"}) || !slices.Equal(topic.MissingPoints, []string{"快照读", "undo log"}) {
		t.Errorf("points: %+v", topic)
	}
	if !slices.Equal(profile.Facts, []string{"开发过订单系统"}) {
		t.Errorf("facts: %v", profile.Facts)
	}
}
