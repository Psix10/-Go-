package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"ledger/internal/domain"
)

type Service struct {
	budgets         domain.BudgetRepository
	transactions    domain.TransactionRepository
	cacheGeneration domain.ReportCacheGeneration
}

func New(
	budgets domain.BudgetRepository,
	transactions domain.TransactionRepository,
) *Service {
	return &Service{
		budgets:      budgets,
		transactions: transactions,
	}
}

func (s *Service) SetBudget(
	ctx context.Context,
	budget domain.Budget,
) error {
	if err := budget.Validate(); err != nil {
		return fmt.Errorf(
			"invalid budget: %w",
			&domain.ValidationError{Err: err},
		)
	}

	if err := s.budgets.Upsert(ctx, budget); err != nil {
		return err
	}

	s.invalidateReports(ctx)

	return nil
}

func (s *Service) ListBudgets(
	ctx context.Context,
) ([]domain.Budget, error) {
	budgets, err := s.budgets.List(ctx)
	if err != nil {
		return nil, err
	}

	if budgets == nil {
		budgets = make([]domain.Budget, 0)
	}

	for i := range budgets {
		budgets[i].Period = "month"
	}

	return budgets, nil
}

func (s *Service) AddTransaction(
	ctx context.Context,
	tx domain.Transaction,
) (domain.Transaction, error) {
	if tx.Date.IsZero() {
		tx.Date = time.Now()
	}

	if err := tx.Validate(); err != nil {
		return domain.Transaction{}, fmt.Errorf(
			"invalid transaction: %w",
			&domain.ValidationError{Err: err},
		)
	}

	budget, err := s.budgets.GetByCategory(ctx, tx.Category)

	var created domain.Transaction

	switch {
	case errors.Is(err, domain.ErrBudgetNotFound):
		// A category without a budget has no spending limit.
		created, err = s.transactions.Add(ctx, tx)

	case err != nil:
		return domain.Transaction{}, err

	default:
		monthStart := time.Date(
			tx.Date.Year(),
			tx.Date.Month(),
			1,
			0, 0, 0, 0,
			tx.Date.Location(),
		)
		monthEnd := monthStart.AddDate(0, 1, 0)

		created, err = s.transactions.AddWithinLimit(
			ctx,
			tx,
			budget.Limit,
			monthStart,
			monthEnd,
		)
	}

	if err != nil {
		return domain.Transaction{}, err
	}

	s.invalidateReports(ctx)

	return created, nil
}
func (s *Service) ListTransactions(
	ctx context.Context,
) ([]domain.Transaction, error) {
	transactions, err := s.transactions.List(ctx)
	if err != nil {
		return nil, err
	}

	if transactions == nil {
		transactions = make([]domain.Transaction, 0)
	}

	return transactions, nil
}

func (s *Service) invalidateReports(ctx context.Context) {
	if s.cacheGeneration == nil {
		return
	}

	cacheCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		time.Second,
	)
	defer cancel()

	if err := s.cacheGeneration.Invalidate(cacheCtx); err != nil {
		log.Printf(
			"report cache invalidation failed after successful database write: %v",
			err,
		)
		return
	}

	log.Println("report cache generation incremented")
}
