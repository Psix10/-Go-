package domain

import (
	"context"
	"time"
)

type CategorySummary struct {
	Category          string   `json:"category"`
	Amount            float64  `json:"amount"`
	Budget            *float64 `json:"budget,omitempty"`
	Remaining         *float64 `json:"remaining,omitempty"`
	BudgetUsedPercent *float64 `json:"budgetUsedPercent,omitempty"`
}

func (s *CategorySummary) ApplyBudget(budget Budget) error {
	if err := budget.Validate(); err != nil {
		return err
	}

	limit := budget.Limit
	remaining := limit - s.Amount
	percent := s.Amount / limit * 100

	s.Budget = &limit
	s.Remaining = &remaining
	s.BudgetUsedPercent = &percent

	return nil
}

type ReportSummary struct {
	From       string            `json:"from"`
	To         string            `json:"to"`
	Total      float64           `json:"total"`
	Categories []CategorySummary `json:"categories"`
}

type ReportRepository interface {
	ListCategoriesBetween(
		ctx context.Context,
		from time.Time,
		to time.Time,
	) ([]string, error)

	SumCategoryBetween(
		ctx context.Context,
		category string,
		from time.Time,
		to time.Time,
	) (float64, error)
}

type ReportCache interface {
	Get(
		ctx context.Context,
		key string,
	) (ReportSummary, bool, error)

	Set(
		ctx context.Context,
		key string,
		report ReportSummary,
		ttl time.Duration,
	) error
}

type ReportCacheGeneration interface {
	Generation(ctx context.Context) (int64, error)
	Invalidate(ctx context.Context) error
}
