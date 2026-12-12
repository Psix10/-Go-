//go:build integration

package integration

import (
	"context"
	"os"
	"testing"

	goredis "github.com/redis/go-redis/v9"

	rediscache "ledger/internal/repository/redis"
)

func TestReportCacheGeneration(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6380"
	}

	client := goredis.NewClient(&goredis.Options{
		Addr:     addr,
		Password: os.Getenv("TEST_REDIS_PASSWORD"),
		DB:       15,
	})

	t.Cleanup(func() { _ = client.Close() })

	const key = "report:summary:generation"

	ctx := context.Background()

	if err := client.Del(ctx, key).Err(); err != nil {
		t.Fatalf("delete generation key: %v", err)
	}

	t.Cleanup(func() {
		_ = client.Del(context.Background(), key).Err()
	})

	cache := rediscache.NewReportCache(client)

	generation, err := cache.Generation(ctx)
	if err != nil {
		t.Fatalf("read missing generation: %v", err)
	}

	if generation != 0 {
		t.Fatalf("missing generation = %d, want 0", generation)
	}

	for i := 0; i < 2; i++ {
		if err := cache.Invalidate(ctx); err != nil {
			t.Fatalf("invalidate %d: %v", i+1, err)
		}
	}

	generation, err = cache.Generation(ctx)
	if err != nil {
		t.Fatalf("read generation: %v", err)
	}

	if generation != 2 {
		t.Fatalf("generation = %d, want 2", generation)
	}

	ttl, err := client.TTL(ctx, key).Result()
	if err != nil {
		t.Fatalf("read generation TTL: %v", err)
	}

	if ttl >= 0 {
		t.Errorf("generation counter must not expire, ttl = %v", ttl)
	}

	if err := client.Set(ctx, key, "not-a-number", 0).Err(); err != nil {
		t.Fatalf("set invalid generation: %v", err)
	}

	if _, err := cache.Generation(ctx); err == nil {
		t.Error("expected error for a non-numeric generation")
	}
}
