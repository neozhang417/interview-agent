package redis

import (
	"strconv"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
)

func TestInterviewOwnership(t *testing.T) {
	db := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: db.Addr()})
	defer client.Close()
	store := NewRedisStore(client)
	ctx := t.Context()
	const ttl = time.Minute
	start := func(user, owner string, want bool) {
		t.Helper()
		if ok, err := store.TryStartInterview(ctx, user, owner, ttl); err != nil || ok != want {
			t.Fatalf("start %s/%s: %t %v, want %t", user, owner, ok, err, want)
		}
	}
	start("a", "first", true)
	start("a", "second", false)
	start("b", "other", true)
	db.FastForward(ttl / 2)
	if ok, err := store.RenewInterview(ctx, "a", "first", ttl); err != nil || !ok {
		t.Fatalf("renew: %t %v", ok, err)
	}
	db.FastForward(ttl / 2)
	start("a", "second", false)
	db.FastForward(ttl / 2)
	start("a", "second", true)
	if ok, err := store.RenewInterview(ctx, "a", "first", ttl); err != nil || ok {
		t.Fatalf("stale renewal: %t %v", ok, err)
	}
	if err := store.ReleaseInterview(ctx, "a", "first"); err != nil {
		t.Fatal(err)
	}
	start("a", "third", false)
	if err := store.ReleaseInterview(ctx, "a", "second"); err != nil {
		t.Fatal(err)
	}
	start("a", "third", true)
}

func TestPagePresence(t *testing.T) {
	db := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: db.Addr()})
	defer client.Close()
	store := NewRedisStore(client)
	ctx := t.Context()
	touch := func(user, page string, want bool) {
		t.Helper()
		if multiple, err := store.TouchPage(ctx, user, page, time.Minute); err != nil || multiple != want {
			t.Fatalf("touch %s/%s: %t %v, want %t", user, page, multiple, err, want)
		}
	}
	touch("a", "first", false)
	touch("a", "first", false)
	touch("b", "other", false)
	touch("a", "second", true)
	if err := store.RemovePage(ctx, "a", "first"); err != nil {
		t.Fatal(err)
	}
	touch("a", "second", false)
	db.FastForward(time.Minute)
	touch("a", "third", false)
}

func TestConcurrentStartsHaveOneWinner(t *testing.T) {
	db := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: db.Addr()})
	defer client.Close()
	store := NewRedisStore(client)
	start := make(chan struct{})
	results := make(chan bool, 10)
	for i := range cap(results) {
		go func() {
			<-start
			ok, err := store.TryStartInterview(t.Context(), "user", strconv.Itoa(i), time.Minute)
			if err != nil {
				t.Errorf("start: %v", err)
			}
			results <- ok
		}()
	}
	close(start)
	winners := 0
	for range cap(results) {
		if <-results {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("got %d successful starts, want 1", winners)
	}
}
