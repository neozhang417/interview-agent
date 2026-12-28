package memory

import (
	"testing"
	"time"

	"interview-agent/internal/cache"
	"interview-agent/internal/const"
	"interview-agent/internal/entity"
)

func TestWeakPointsIndependentWithinSkill(t *testing.T) {
	m := NewLongTermMemory(nil, nil, nil)
	update := func(topic string, score float64) {
		t.Helper()
		if err := m.UpdateWeakPoints(t.Context(), "u", topic, &entity.AnswerScore{Score: score}, "Redis"); err != nil {
			t.Fatal(err)
		}
	}
	update("Redis 缓存穿透", 40)
	update("Redis 缓存击穿", 50)
	update("redis缓存穿透", 70)
	p, err := m.GetProfile(t.Context(), "u")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.WeakPoints) != 2 {
		t.Fatalf("expected two topics: %+v", p.WeakPoints)
	}
	if wp := p.WeakPoints[0]; wp.Topic != "Redis 缓存穿透" || wp.Score != 49 || wp.HitCount != 2 || wp.WrongCount != 1 {
		t.Fatalf("unexpected repeated topic: %+v", wp)
	}
	update("REDIS 缓存穿透", 90)
	p, err = m.GetProfile(t.Context(), "u")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.WeakPoints) != 2 || p.WeakPoints[0].Score != 61.3 {
		t.Fatalf("one high score should not clear the topic: %+v", p.WeakPoints)
	}
	update("Redis 缓存穿透", 100)
	update("Redis 缓存穿透", 100)
	p, err = m.GetProfile(t.Context(), "u")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.WeakPoints) != 1 || p.WeakPoints[0].Topic != "Redis 缓存击穿" || p.WeakPoints[0].Score != 50 {
		t.Fatalf("mastery affected another topic: %+v", p.WeakPoints)
	}
}

func TestWeakPointEWMAAcrossInterviews(t *testing.T) {
	store := cache.NewMemoryStore()
	for _, step := range []struct {
		raw, want   float64
		hits, wrong int
	}{
		{60, 0, 0, 0}, // 达到 60 分不建档
		{50, 50, 1, 1},
		{100, 65, 2, 1},
		{55, 62, 3, 2}, // 加权分超过 60，本题仍计为答错
		{92, 71, 4, 2},
		{81, 74, 5, 2},
		{94, 0, 0, 0},  // 加权分恰好为 80，移除
		{45, 45, 1, 1}, // 再次薄弱时重新开始
	} {
		m := NewLongTermMemory(store, nil, nil)
		if err := m.UpdateWeakPoints(t.Context(), "u", "MVCC", &entity.AnswerScore{Score: step.raw}, "MySQL"); err != nil {
			t.Fatal(err)
		}
		p, err := store.LoadProfile(t.Context(), "u")
		if err != nil {
			t.Fatal(err)
		}
		if step.hits == 0 {
			if len(p.WeakPoints) != 0 {
				t.Fatalf("after %.0f expected no weak points, got %+v", step.raw, p.WeakPoints)
			}
			continue
		}
		if len(p.WeakPoints) != 1 {
			t.Fatalf("after %.0f expected one weak point, got %+v", step.raw, p.WeakPoints)
		}
		if wp := p.WeakPoints[0]; wp.Score != step.want || wp.HitCount != step.hits || wp.WrongCount != step.wrong {
			t.Fatalf("step %+v, got %+v", step, wp)
		}
	}
}

func TestExpiredTopicDoesNotAffectEWMA(t *testing.T) {
	store := cache.NewMemoryStore()
	m := NewLongTermMemory(store, nil, nil)
	if err := m.UpdateWeakPoints(t.Context(), "u", "MVCC", &entity.AnswerScore{Score: 30}); err != nil {
		t.Fatal(err)
	}
	p, err := m.GetProfile(t.Context(), "u")
	if err != nil {
		t.Fatal(err)
	}
	p.WeakPoints[0].LastSeen = time.Now().Add(-consts.WeakPointMaxAge - time.Hour)
	if err := store.SaveProfile(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	if err := m.UpdateWeakPoints(t.Context(), "u", "MVCC", &entity.AnswerScore{Score: 90}); err != nil {
		t.Fatal(err)
	}
	p, err = m.GetProfile(t.Context(), "u")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.WeakPoints) != 0 {
		t.Fatalf("expired score revived: %+v", p.WeakPoints)
	}
}
