package storage

import (
	"context"
	"errors"
	"testing"
	"time"

	"interview-agent/internal/entity"
	"interview-agent/internal/storage/cache"
)

func TestCombinedStoreReadThrough(t *testing.T) {
	ctx := t.Context()
	local, db := cache.NewMemoryStore(), cache.NewMemoryStore()
	store := NewCombinedStore(local, db)
	if err := db.SaveProfile(ctx, &entity.UserProfile{UserID: "alice"}); err != nil {
		t.Fatal(err)
	}
	got, err := store.LoadProfile(ctx, "alice")
	if err != nil || got == nil || got.UserID != "alice" {
		t.Fatalf("profile=%+v err=%v", got, err)
	}
	if cached, err := local.LoadProfile(ctx, "alice"); err != nil || cached == nil || cached.UserID != "alice" {
		t.Fatal("missing cached profile")
	}
	if err := store.SaveSession(ctx, "s", []byte("hello"), time.Hour); err != nil {
		t.Fatal(err)
	}
	for _, s := range []*cache.MemoryStore{local, db} {
		if data, err := s.LoadSession(ctx, "s"); err != nil || string(data) != "hello" {
			t.Fatalf("session=%q err=%v", data, err)
		}
	}
}

type failingStore struct{ *cache.MemoryStore }

func (f failingStore) SaveProfile(context.Context, *entity.UserProfile) error {
	return errors.New("write failed")
}

func TestCombinedStoreWriteOrder(t *testing.T) {
	ctx := t.Context()
	healthy := cache.NewMemoryStore()
	broken := failingStore{cache.NewMemoryStore()}
	p := &entity.UserProfile{UserID: "alice"}
	if err := NewCombinedStore(healthy, broken).SaveProfile(ctx, p); err == nil {
		t.Fatal("missing persistent write error")
	}
	if v, _ := healthy.LoadProfile(ctx, p.UserID); v != nil {
		t.Fatal("cache was updated before durable write")
	}
	if err := NewCombinedStore(broken, healthy).SaveProfile(ctx, p); err != nil {
		t.Fatal(err)
	}
	if v, _ := healthy.LoadProfile(ctx, p.UserID); v == nil {
		t.Fatal("failed cache write lost durable record")
	}
}
