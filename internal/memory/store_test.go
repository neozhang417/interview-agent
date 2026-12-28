package memory

import (
	"context"
	"errors"
	"slices"
	"testing"

	"interview-agent/internal/cache"
	"interview-agent/internal/entity"
)

func TestProfileCacheReadThrough(t *testing.T) {
	ctx := t.Context()
	local, db := cache.NewMemoryStore(), cache.NewMemoryStore()
	store := NewLongTermMemory(db, local, nil)
	if err := db.SaveProfile(ctx, &entity.UserProfile{UserID: "alice"}); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetProfile(ctx, "alice")
	if err != nil || got == nil || got.UserID != "alice" {
		t.Fatalf("profile=%+v err=%v", got, err)
	}
	if cached, err := local.LoadProfile(ctx, "alice"); err != nil || cached == nil || cached.UserID != "alice" {
		t.Fatal("missing cached profile")
	}
	// 让两处内容不同，确认后续优先命中缓存。
	if err := db.SaveProfile(ctx, &entity.UserProfile{UserID: "alice", Name: "other"}); err != nil {
		t.Fatal(err)
	}
	got, err = store.GetProfile(ctx, "alice")
	if err != nil || got.Name != "" {
		t.Fatalf("expected cache hit, got %+v, err=%v", got, err)
	}
}

type failingStore struct{ *cache.MemoryStore }

func (f failingStore) SaveProfile(context.Context, *entity.UserProfile) error {
	return errors.New("write failed")
}

func TestProfileWriteOrder(t *testing.T) {
	ctx := t.Context()
	healthy := cache.NewMemoryStore()
	broken := failingStore{cache.NewMemoryStore()}
	p := &entity.UserProfile{UserID: "alice"}
	if err := NewLongTermMemory(broken, healthy, nil).saveProfile(ctx, p); err == nil {
		t.Fatal("missing persistent write error")
	}
	if v, _ := healthy.LoadProfile(ctx, p.UserID); v != nil {
		t.Fatal("cache was updated before durable write")
	}
	if err := NewLongTermMemory(healthy, broken, nil).saveProfile(ctx, p); err != nil {
		t.Fatal(err)
	}
	if v, _ := healthy.LoadProfile(ctx, p.UserID); v == nil {
		t.Fatal("failed cache write lost durable record")
	}
}

type unavailableCache struct{ *cache.MemoryStore }

func (unavailableCache) LoadProfile(context.Context, string) (*entity.UserProfile, error) {
	return nil, errors.New("cache unavailable")
}

func TestProfileCacheErrorFallsBackToDAO(t *testing.T) {
	ctx := t.Context()
	db := cache.NewMemoryStore()
	if err := db.SaveProfile(ctx, &entity.UserProfile{UserID: "alice", Name: "Alice"}); err != nil {
		t.Fatal(err)
	}
	m := NewLongTermMemory(db, unavailableCache{cache.NewMemoryStore()}, nil)
	p, err := m.GetProfile(ctx, "alice")
	if err != nil || p.Name != "Alice" {
		t.Fatalf("profile=%+v err=%v", p, err)
	}
}

type brokenInterviewDAO struct{}

func (brokenInterviewDAO) SaveInterviewRecord(context.Context, string, entity.InterviewRecord, *entity.EvaluationReport, *entity.ReviewPlan) error {
	return errors.New("write failed")
}

func TestFailedReportNotAddedToCache(t *testing.T) {
	ctx := t.Context()
	db, local := cache.NewMemoryStore(), cache.NewMemoryStore()
	m := NewLongTermMemory(db, local, brokenInterviewDAO{})
	if err := m.AddInterviewRecord(ctx, "alice", entity.InterviewRecord{SessionID: "s"}, &entity.EvaluationReport{}, &entity.ReviewPlan{}); err == nil {
		t.Fatal("missing record error")
	}
	if p, err := m.GetProfile(ctx, "alice"); err != nil || len(p.InterviewHist) != 0 {
		t.Fatalf("history=%+v err=%v", p, err)
	}
}

func TestFailedCacheUpdateDoesNotRollBackEWMA(t *testing.T) {
	ctx := t.Context()
	db, local := cache.NewMemoryStore(), cache.NewMemoryStore()
	m := NewLongTermMemory(db, failingStore{local}, nil)
	prev := &entity.UserProfile{UserID: "alice", Name: "cached"}
	if err := local.SaveProfile(ctx, prev); err != nil {
		t.Fatal(err)
	}
	for _, answer := range []*entity.AnswerScore{
		{Score: 40, KeyPointsHit: []string{"版本链"}, KeyPointsMissed: []string{"读视图"}},
		{Score: 90, KeyPointsHit: []string{"读视图"}},
	} {
		if err := m.UpdateWeakPoints(ctx, "alice", "MVCC", answer); err != nil {
			t.Fatal(err)
		}
	}
	p, err := db.LoadProfile(ctx, "alice")
	if err != nil || p == nil || len(p.WeakPoints) != 1 || p.WeakPoints[0].Score != 55 {
		t.Fatalf("profile=%+v err=%v", p, err)
	}
	wp := p.WeakPoints[0]
	if !slices.Equal(wp.MasteredPoints, []string{"版本链", "读视图"}) || len(wp.MissingPoints) != 0 {
		t.Fatalf("cache failure lost topic progress: %+v", wp)
	}
}
