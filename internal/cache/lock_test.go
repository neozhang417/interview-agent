package cache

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

func TestPageOwnership(t *testing.T) {
	db := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: db.Addr()})
	defer client.Close()
	store := NewRedisStore(client)
	ctx := t.Context()
	claim := func(user, page string, want bool) {
		t.Helper()
		if active, err := store.TryActivatePage(ctx, user, page, time.Minute); err != nil || active != want {
			t.Fatalf("claim %s/%s: %t %v, want %t", user, page, active, err, want)
		}
	}
	renew := func(page string, want bool) {
		t.Helper()
		if active, err := store.RenewPage(ctx, "a", page, time.Minute); err != nil || active != want {
			t.Fatalf("renew %s: %t %v, want %t", page, active, err, want)
		}
	}
	claim("a", "first", true)
	claim("b", "other", true)
	claim("a", "second", false)
	db.FastForward(40 * time.Second)
	renew("first", true)
	db.FastForward(40 * time.Second)
	claim("a", "second", false)
	renew("second", false)
	db.FastForward(21 * time.Second)
	claim("a", "second", true)
	renew("first", false)
	if err := store.ReleasePage(ctx, "a", "first"); err != nil {
		t.Fatal(err)
	}
	renew("second", true)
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
