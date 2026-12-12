package domain

import (
	"context"
	"time"
)

type BudgetRepository interface {
	Upsert(ctx context.Context, budget Budget) error
	GetByCategory(ctx context.Context, category string) (Budget, error)
	List(ctx context.Context) ([]Budget, error)
}

type TransactionRepository interface {
	Add(ctx context.Context, tx Transaction) (Transaction, error)
	List(ctx context.Context) ([]Transaction, error)
	SumByCategory(
		ctx context.Context,
		category string,
		from time.Time,
		to time.Time,
	) (float64, error)

	AddWithinLimit(
		ctx context.Context,
		tx Transaction,
		limit float64,
		from time.Time,
		to time.Time,
	) (Transaction, error)
}
