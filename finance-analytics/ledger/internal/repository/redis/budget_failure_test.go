package redis

import (
	"context"
	"errors"
	"testing"

	"ledger/internal/domain"

	goredis "github.com/redis/go-redis/v9"
)

type budgetCacheSourceStub struct {
	budgets     []domain.Budget
	listErr     error
	upsertErr   error
	listCalls   int
	upsertCalls int
}

func (s *budgetCacheSourceStub) List(
	context.Context,
) ([]domain.Budget, error) {
	s.listCalls++
	return s.budgets, s.listErr
}

func (s *budgetCacheSourceStub) Upsert(
	_ context.Context,
	budget domain.Budget,
) error {
	s.upsertCalls++

	if s.upsertErr != nil {
		return s.upsertErr
	}

	s.budgets = []domain.Budget{budget}
	return nil
}

func (s *budgetCacheSourceStub) GetByCategory(
	_ context.Context,
	category string,
) (domain.Budget, error) {
	for _, budget := range s.budgets {
		if budget.Category == category {
			return budget, nil
		}
	}

	return domain.Budget{}, domain.ErrBudgetNotFound
}

func newUnavailableBudgetCache(
	t *testing.T,
	source domain.BudgetRepository,
) *CachedBudgetRepository {
	t.Helper()

	client := goredis.NewClient(&goredis.Options{
		Addr: "127.0.0.1:1",
	})

	// Закрываем до первой команды: сетевых подключений не будет.
	if err := client.Close(); err != nil {
		t.Fatalf("close test Redis client: %v", err)
	}

	return NewCachedBudgetRepository(source, client)
}

func TestCachedBudgetRepositoryWithoutRedis(t *testing.T) {
	t.Run("read_falls_back_to_source", func(t *testing.T) {
		source := &budgetCacheSourceStub{
			budgets: []domain.Budget{{
				Category: "food",
				Limit:    1000,
				Period:   "month",
			}},
		}
		repo := newUnavailableBudgetCache(t, source)

		got, err := repo.List(context.Background())
		if err != nil {
			t.Fatalf("list with unavailable cache: %v", err)
		}
		if source.listCalls != 1 {
			t.Fatalf("source calls=%d, want 1", source.listCalls)
		}
		if len(got) != 1 ||
			got[0].Category != "food" ||
			got[0].Limit != 1000 {
			t.Fatalf("unexpected budgets: %+v", got)
		}
	})

	t.Run("empty_list_is_not_nil", func(t *testing.T) {
		source := &budgetCacheSourceStub{}
		repo := newUnavailableBudgetCache(t, source)

		got, err := repo.List(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if got == nil || len(got) != 0 {
			t.Fatalf("expected non-nil empty list, got %+v", got)
		}
	})

	t.Run("source_read_error_is_preserved", func(t *testing.T) {
		wantErr := errors.New("source read failed")
		source := &budgetCacheSourceStub{listErr: wantErr}
		repo := newUnavailableBudgetCache(t, source)

		_, err := repo.List(context.Background())
		if !errors.Is(err, wantErr) {
			t.Fatalf("got %v, want source error", err)
		}
	})

	t.Run("successful_write_survives_cache_error", func(t *testing.T) {
		source := &budgetCacheSourceStub{}
		repo := newUnavailableBudgetCache(t, source)

		budget := domain.Budget{
			Category: "food",
			Limit:    2000,
			Period:   "month",
		}

		if err := repo.Upsert(context.Background(), budget); err != nil {
			t.Fatalf("successful write returned cache error: %v", err)
		}
		if source.upsertCalls != 1 {
			t.Fatalf("upsert calls=%d, want 1", source.upsertCalls)
		}

		got, err := repo.GetByCategory(context.Background(), "food")
		if err != nil {
			t.Fatal(err)
		}
		if got != budget {
			t.Fatalf("stored budget=%+v, want %+v", got, budget)
		}
	})

	t.Run("source_write_error_is_preserved", func(t *testing.T) {
		wantErr := errors.New("source write failed")
		source := &budgetCacheSourceStub{upsertErr: wantErr}
		repo := newUnavailableBudgetCache(t, source)

		err := repo.Upsert(context.Background(), domain.Budget{
			Category: "food",
			Limit:    1000,
		})
		if !errors.Is(err, wantErr) {
			t.Fatalf("got %v, want source error", err)
		}
	})

	t.Run("canceled_read_does_not_call_source", func(t *testing.T) {
		source := &budgetCacheSourceStub{}
		repo := newUnavailableBudgetCache(t, source)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := repo.List(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v, want context.Canceled", err)
		}
		if source.listCalls != 0 {
			t.Fatalf("source called after cancellation: %d", source.listCalls)
		}
	})
}
