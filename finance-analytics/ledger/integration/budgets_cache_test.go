//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"ledger/internal/domain"

	goredis "github.com/redis/go-redis/v9"
)

func TestBudgetsCache(t *testing.T) {
	svc := newTestService(t)

	client := goredis.NewClient(&goredis.Options{
		Addr:     os.Getenv("TEST_REDIS_ADDR"),
		Password: os.Getenv("TEST_REDIS_PASSWORD"),
		DB:       15,
		Protocol: 2,
	})

	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close cache inspector: %v", err)
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	const key = "budgets:all"
	const category = "redis-budget-cache"

	assertTTL := func() {
		t.Helper()

		ttl, err := client.PTTL(ctx, key).Result()
		if err != nil {
			t.Fatalf("read budgets cache TTL: %v", err)
		}
		if ttl <= 0 || ttl > 20*time.Second {
			t.Fatalf("expected TTL in (0, 20s], got %v", ttl)
		}
	}

	assertList := func(wantLimit float64) {
		t.Helper()

		budgets, err := svc.ListBudgets(ctx)
		if err != nil {
			t.Fatalf("list budgets: %v", err)
		}
		if len(budgets) != 1 ||
			budgets[0].Category != category ||
			budgets[0].Limit != wantLimit ||
			budgets[0].Period != "month" {
			t.Fatalf(
				"unexpected budgets, want category=%q limit=%v: %+v",
				category,
				wantLimit,
				budgets,
			)
		}
	}

	empty, err := svc.ListBudgets(ctx)
	if err != nil {
		t.Fatalf("list empty budgets: %v", err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("expected non-nil empty list, got %+v", empty)
	}

	raw, err := client.Get(ctx, key).Result()
	if err != nil {
		t.Fatalf("read cached empty list: %v", err)
	}
	if raw != "[]" {
		t.Fatalf("expected cached [], got %q", raw)
	}
	assertTTL()

	if err := svc.SetBudget(ctx, domain.Budget{
		Category: category,
		Limit:    1000,
		Period:   "month",
	}); err != nil {
		t.Fatalf("create budget: %v", err)
	}

	exists, err := client.Exists(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	if exists != 0 {
		t.Fatal("SetBudget did not delete the previous cache")
	}

	assertList(1000)
	assertTTL()

	// Подставляем отличающееся значение только в Redis,
	// чтобы доказать чтение из кеша, а не повторный запрос PostgreSQL.
	cachedData, err := json.Marshal([]domain.Budget{{
		Category: category,
		Limit:    9999,
		Period:   "month",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Set(ctx, key, cachedData, 20*time.Second).Err(); err != nil {
		t.Fatalf("prepare cache HIT: %v", err)
	}

	assertList(9999)

	// В PostgreSQL лимит всё ещё 1000.
	// Проверка транзакции не должна доверять кешированному списку.
	_, err = svc.AddTransaction(ctx, domain.Transaction{
		Amount:      1500,
		Category:    category,
		Description: "must use PostgreSQL budget",
		Date:        time.Date(2046, 1, 15, 0, 0, 0, 0, time.UTC),
	})
	if !errors.Is(err, domain.ErrBudgetExceeded) {
		t.Fatalf("expected budget exceeded, got %v", err)
	}

	if err := svc.SetBudget(ctx, domain.Budget{
		Category: category,
		Limit:    2000,
		Period:   "month",
	}); err != nil {
		t.Fatalf("update budget: %v", err)
	}

	exists, err = client.Exists(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	if exists != 0 {
		t.Fatal("budget update did not invalidate cache")
	}

	assertList(2000)
	assertTTL()

	if err := client.Set(ctx, key, "not-json", 20*time.Second).Err(); err != nil {
		t.Fatal(err)
	}

	assertList(2000)
	assertTTL()

	changed, err := client.PExpire(ctx, key, 50*time.Millisecond).Result()
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("could not shorten cache TTL")
	}

	deadline := time.Now().Add(3 * time.Second)

	for {
		exists, err := client.Exists(ctx, key).Result()
		if err != nil {
			t.Fatal(err)
		}
		if exists == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("cache key did not expire")
		}
		time.Sleep(10 * time.Millisecond)
	}

	assertList(2000)
	assertTTL()
}
