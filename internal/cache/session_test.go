package cache

import (
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
)

func TestSessionCacheTTL(t *testing.T) {
	db := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: db.Addr()})
	defer client.Close()
	store := NewRedisStore(client)
	ctx := t.Context()
	if err := store.SaveSession(ctx, "s", []byte("hello"), time.Minute); err != nil {
		t.Fatal(err)
	}
	if data, err := store.LoadSession(ctx, "s"); err != nil || string(data) != "hello" {
		t.Fatalf("session=%q err=%v", data, err)
	}
	db.FastForward(time.Minute)
	if data, err := store.LoadSession(ctx, "s"); err != nil || data != nil {
		t.Fatalf("expired session=%q err=%v", data, err)
	}
}
