package memory

import "testing"

func TestWeakPointsIndependentWithinSkill(t *testing.T) {
	m := NewLongTermMemory(nil)
	update := func(topic string, score float64) {
		t.Helper()
		if err := m.UpdateWeakPoints(t.Context(), "u", topic, score, "Redis"); err != nil {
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
	if wp := p.WeakPoints[0]; wp.Topic != "Redis 缓存穿透" || wp.Score != 70 || wp.HitCount != 2 || wp.WrongCount != 1 {
		t.Fatalf("unexpected repeated topic: %+v", wp)
	}
	update("REDIS 缓存穿透", 80)
	if len(p.WeakPoints) != 1 || p.WeakPoints[0].Topic != "Redis 缓存击穿" || p.WeakPoints[0].Score != 50 {
		t.Fatalf("mastery affected another topic: %+v", p.WeakPoints)
	}
}
