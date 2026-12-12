//go:build integration

package integration

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestReportSummaryCache(t *testing.T) {
	svc := newTestService(t)

	client := redis.NewClient(&redis.Options{
		Addr:     os.Getenv("REDIS_ADDR"),
		Password: os.Getenv("REDIS_PASSWORD"),
		DB:       15,
		Protocol: 2,
	})

	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close test Redis inspector: %v", err)
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		t.Fatalf("ping test Redis inspector: %v", err)
	}

	from := time.Date(2040, time.January, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2040, time.January, 31, 0, 0, 0, 0, time.UTC)

	var testKeys []string

	t.Cleanup(func() {
		if len(testKeys) == 0 {
			return
		}

		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cancel()

		if err := client.Del(cleanupCtx, testKeys...).Err(); err != nil {
			t.Errorf("delete test report keys: %v", err)
		}
	})

	currentKey := func() (int64, string) {
		t.Helper()

		generation, err := client.Get(
			ctx,
			"report:summary:generation",
		).Int64()
		if err != nil && err != redis.Nil {
			t.Fatalf("read report cache generation: %v", err)
		}
		if err == redis.Nil {
			generation = 0
		}

		key := fmt.Sprintf(
			"report:summary:v3:%d:%s:%s",
			generation,
			from.Format("2006-01-02"),
			to.Format("2006-01-02"),
		)

		testKeys = append(testKeys, key)
		return generation, key
	}

	assertTTL := func(key string) {
		t.Helper()

		ttl, err := client.TTL(ctx, key).Result()
		if err != nil {
			t.Fatalf("read report TTL: %v", err)
		}
		if ttl <= 0 || ttl > 30*time.Second {
			t.Fatalf(
				"expected TTL in (0, 30s] for %q, got %v",
				key,
				ttl,
			)
		}
	}

	addExpense := func(amount float64, category string, date time.Time) {
		t.Helper()

		_, err := svc.AddTransaction(ctx, Transaction{
			Amount:      amount,
			Category:    category,
			Description: "report test",
			Date:        date,
		})
		if err != nil {
			t.Fatalf("add report test expense: %v", err)
		}
	}

	// Обе граничные даты должны входить в отчёт.
	addExpense(100, "food", from)
	addExpense(200, "transport", to)

	// Расход вне периода не должен попасть в отчёт.
	addExpense(900, "outside", to.AddDate(0, 0, 1))

	firstGeneration, firstKey := currentKey()

	// Гарантируем MISS для первого запроса этого теста.
	if err := client.Del(ctx, firstKey).Err(); err != nil {
		t.Fatalf("delete previous test report: %v", err)
	}

	first, err := svc.GetReportSummary(ctx, from, to)
	if err != nil {
		t.Fatalf("calculate first report: %v", err)
	}

	if first.From != "2040-01-01" || first.To != "2040-01-31" {
		t.Fatalf("unexpected report interval: %+v", first)
	}
	if first.Total != 300 {
		t.Fatalf("expected total=300, got %v", first.Total)
	}
	if len(first.Categories) != 2 {
		t.Fatalf("expected two categories, got %+v", first.Categories)
	}
	if first.Categories[0].Category != "food" ||
		first.Categories[0].Amount != 100 ||
		first.Categories[1].Category != "transport" ||
		first.Categories[1].Amount != 200 {
		t.Fatalf("unexpected categories: %+v", first.Categories)
	}

	assertTTL(firstKey)

	// Между запросами данные не менялись.
	cached, err := svc.GetReportSummary(ctx, from, to)
	if err != nil {
		t.Fatalf("read cached report: %v", err)
	}
	if cached.Total != 300 {
		t.Fatalf("expected cached total=300, got %v", cached.Total)
	}

	// Запись должна инвалидировать кеш через смену поколения.
	addExpense(50, "food", from)

	nextGeneration, nextKey := currentKey()
	if nextGeneration <= firstGeneration {
		t.Fatalf(
			"generation did not increase: before=%d, after=%d",
			firstGeneration,
			nextGeneration,
		)
	}

	refreshed, err := svc.GetReportSummary(ctx, from, to)
	if err != nil {
		t.Fatalf("refresh invalidated report: %v", err)
	}
	if refreshed.Total != 350 {
		t.Fatalf("expected refreshed total=350, got %v", refreshed.Total)
	}
	if len(refreshed.Categories) != 2 ||
		refreshed.Categories[0].Category != "food" ||
		refreshed.Categories[0].Amount != 150 ||
		refreshed.Categories[1].Category != "transport" ||
		refreshed.Categories[1].Amount != 200 {
		t.Fatalf("unexpected refreshed categories: %+v", refreshed.Categories)
	}

	assertTTL(nextKey)

	// Удаление текущего ключа должно привести к повторному заполнению.
	if err := client.Del(ctx, nextKey).Err(); err != nil {
		t.Fatalf("delete current report cache: %v", err)
	}

	recalculated, err := svc.GetReportSummary(ctx, from, to)
	if err != nil {
		t.Fatalf("recalculate report after cache deletion: %v", err)
	}
	if recalculated.Total != 350 {
		t.Fatalf("expected recalculated total=350, got %v", recalculated.Total)
	}

	assertTTL(nextKey)
}
