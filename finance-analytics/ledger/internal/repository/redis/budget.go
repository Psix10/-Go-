package redis

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"ledger/internal/domain"

	goredis "github.com/redis/go-redis/v9"
)

const (
	budgetsCacheKey = "budgets:all"
	budgetsCacheTTL = 20 * time.Second
)

type CachedBudgetRepository struct {
	source domain.BudgetRepository
	client *goredis.Client
}

var _ domain.BudgetRepository = (*CachedBudgetRepository)(nil)

func NewCachedBudgetRepository(
	source domain.BudgetRepository,
	client *goredis.Client,
) *CachedBudgetRepository {
	return &CachedBudgetRepository{
		source: source,
		client: client,
	}
}

func (r *CachedBudgetRepository) Upsert(
	ctx context.Context,
	budget domain.Budget,
) error {
	if err := r.source.Upsert(ctx, budget); err != nil {
		return err
	}

	// Запись уже успешна: отмена исходного запроса не должна
	// автоматически отменять попытку очистки кеша.
	cacheCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		time.Second,
	)
	defer cancel()

	if err := r.client.Del(cacheCtx, budgetsCacheKey).Err(); err != nil {
		log.Printf(
			"budgets cache invalidation failed after successful database write: %v",
			err,
		)
		return nil
	}

	log.Printf("budgets cache DEL: %s", budgetsCacheKey)
	return nil
}

func (r *CachedBudgetRepository) GetByCategory(
	ctx context.Context,
	category string,
) (domain.Budget, error) {
	// Проверка лимита использует актуальный бюджет из PostgreSQL.
	return r.source.GetByCategory(ctx, category)
}

func (r *CachedBudgetRepository) List(
	ctx context.Context,
) ([]domain.Budget, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	data, err := r.client.Get(ctx, budgetsCacheKey).Bytes()

	switch {
	case err == nil:
		var budgets []domain.Budget

		if decodeErr := json.Unmarshal(data, &budgets); decodeErr == nil {
			if budgets == nil {
				budgets = make([]domain.Budget, 0)
			}

			log.Printf("budgets cache HIT: %s", budgetsCacheKey)
			return budgets, nil
		} else {
			log.Printf("budgets cache decode failed: %v", decodeErr)
		}

	case !errors.Is(err, goredis.Nil):
		log.Printf("budgets cache GET failed: %v", err)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	log.Printf("budgets cache MISS: %s", budgetsCacheKey)

	budgets, err := r.source.List(ctx)
	if err != nil {
		return nil, err
	}

	if budgets == nil {
		budgets = make([]domain.Budget, 0)
	}

	data, err = json.Marshal(budgets)
	if err != nil {
		log.Printf("budgets cache encode failed: %v", err)
		return budgets, nil
	}

	if err := r.client.Set(
		ctx,
		budgetsCacheKey,
		data,
		budgetsCacheTTL,
	).Err(); err != nil {
		log.Printf("budgets cache SET failed: %v", err)
		return budgets, nil
	}

	log.Printf(
		"budgets cache SET: %s, TTL=%s",
		budgetsCacheKey,
		budgetsCacheTTL,
	)

	return budgets, nil
}
