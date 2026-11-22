package service

import (
	"context"
	"time"

	"ledger/internal/domain"
)

type ValidationError = domain.ValidationError

type Budget = domain.Budget
type Transaction = domain.Transaction
type CategorySummary = domain.CategorySummary
type ReportSummary = domain.ReportSummary

type BulkTransactionInput = domain.BulkTransactionInput
type BulkImportError = domain.BulkImportError
type BulkImportSummary = domain.BulkImportSummary

const (
	DefaultBulkWorkers = domain.DefaultBulkWorkers
	MaxBulkWorkers     = domain.MaxBulkWorkers
)

var ErrBudgetExceeded = domain.ErrBudgetExceeded

type Service interface {
	SetBudget(ctx context.Context, budget Budget) error
	ListBudgets(ctx context.Context) ([]Budget, error)

	AddTransaction(ctx context.Context, tx Transaction) (Transaction, error)
	ListTransactions(ctx context.Context) ([]Transaction, error)

	ImportTransactions(
		ctx context.Context,
		items []BulkTransactionInput,
		workers int,
	) (BulkImportSummary, error)

	GetReportSummary(
		ctx context.Context,
		from time.Time,
		to time.Time,
	) (ReportSummary, error)
}
