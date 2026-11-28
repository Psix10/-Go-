package service

import (
	"context"
	"errors"
	"sync"
	"testing"

	"ledger/internal/domain"
)

type bulkBudgetRepository struct {
	limit float64
}

func (r *bulkBudgetRepository) Upsert(
	ctx context.Context,
	budget domain.Budget,
) error {
	return ctx.Err()
}

func (r *bulkBudgetRepository) GetByCategory(
	ctx context.Context,
	category string,
) (domain.Budget, error) {
	if err := ctx.Err(); err != nil {
		return domain.Budget{}, err
	}

	if r.limit == 0 {
		return domain.Budget{}, domain.ErrBudgetNotFound
	}

	return domain.Budget{
		Category: category,
		Limit:    r.limit,
		Period:   "month",
	}, nil
}

func (r *bulkBudgetRepository) List(
	ctx context.Context,
) ([]domain.Budget, error) {
	return nil, ctx.Err()
}

type bulkTransactionRepository struct {
	mu        sync.Mutex
	items     []domain.Transaction
	afterSave func()
}

func (r *bulkTransactionRepository) Add(
	ctx context.Context,
	tx domain.Transaction,
) (domain.Transaction, error) {
	if err := ctx.Err(); err != nil {
		return domain.Transaction{}, err
	}

	r.mu.Lock()
	tx.ID = len(r.items) + 1
	r.items = append(r.items, tx)
	r.mu.Unlock()

	if r.afterSave != nil {
		r.afterSave()
	}

	return tx, nil
}

func (r *bulkTransactionRepository) List(
	ctx context.Context,
) ([]domain.Transaction, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]domain.Transaction(nil), r.items...), nil
}

func (r *bulkTransactionRepository) SumByCategory(
	ctx context.Context,
	category string,
) (float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	var total float64

	for _, tx := range r.items {
		if tx.Category == category {
			total += tx.Amount
		}
	}

	return total, nil
}

func bulkValidInput(category string, amount float64) domain.BulkTransactionInput {
	return domain.BulkTransactionInput{
		Amount:      amount,
		Category:    category,
		Description: "bulk test",
		Date:        "2043-01-15",
	}
}

func TestBulkImportPartialSuccess(t *testing.T) {
	repository := &bulkTransactionRepository{}
	svc := New(&bulkBudgetRepository{}, repository)

	items := []domain.BulkTransactionInput{
		bulkValidInput("food", 10),
		bulkValidInput("food", 0),
		bulkValidInput("transport", 20),
		bulkValidInput("books", 30),
	}
	items[3].Date = "not-a-date"

	summary, err := svc.ImportTransactions(context.Background(), items, 4)
	if err != nil {
		t.Fatalf("import: %v", err)
	}

	if summary.Accepted != 2 || summary.Rejected != 2 {
		t.Fatalf("unexpected summary: %+v", summary)
	}

	if len(summary.Errors) != 2 {
		t.Fatalf("errors = %+v, want two errors", summary.Errors)
	}

	if summary.Errors[0].Index != 1 || summary.Errors[1].Index != 3 {
		t.Fatalf("unexpected error indexes: %+v", summary.Errors)
	}

	for _, item := range summary.Errors {
		if item.Error == "" {
			t.Fatal("error message must not be empty")
		}
	}

	saved, err := repository.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 2 {
		t.Fatalf("saved = %d, want 2", len(saved))
	}
}

func TestBulkImportSameCategoryBudget(t *testing.T) {
	repository := &bulkTransactionRepository{}
	svc := New(&bulkBudgetRepository{limit: 100}, repository)

	items := make([]domain.BulkTransactionInput, 20)
	for i := range items {
		items[i] = bulkValidInput("food", 60)
	}

	summary, err := svc.ImportTransactions(context.Background(), items, 8)
	if err != nil {
		t.Fatalf("import: %v", err)
	}

	if summary.Accepted != 1 || summary.Rejected != 19 {
		t.Fatalf("unexpected summary: %+v", summary)
	}

	total, err := repository.SumByCategory(context.Background(), "food")
	if err != nil {
		t.Fatal(err)
	}
	if total != 60 {
		t.Fatalf("saved total = %v, want 60", total)
	}
}

func TestBulkImportCancellationKeepsAcceptedResult(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	repository := &bulkTransactionRepository{
		afterSave: cancel,
	}
	svc := New(&bulkBudgetRepository{}, repository)

	items := []domain.BulkTransactionInput{
		bulkValidInput("food", 10),
		bulkValidInput("transport", 20),
		bulkValidInput("books", 30),
	}

	summary, err := svc.ImportTransactions(ctx, items, 1)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context canceled", err)
	}

	if summary.Accepted != 1 || summary.Rejected != 0 {
		t.Fatalf("unexpected partial summary: %+v", summary)
	}

	if len(summary.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", summary.Errors)
	}

	saved, err := repository.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 {
		t.Fatalf("saved = %d, want 1", len(saved))
	}
}

func TestBulkImportInvalidWorkers(t *testing.T) {
	svc := New(&bulkBudgetRepository{}, &bulkTransactionRepository{})

	for _, workers := range []int{0, -1, domain.MaxBulkWorkers + 1} {
		summary, err := svc.ImportTransactions(
			context.Background(),
			[]domain.BulkTransactionInput{bulkValidInput("food", 10)},
			workers,
		)

		var validationErr *domain.ValidationError
		if !errors.As(err, &validationErr) {
			t.Fatalf("workers=%d: error = %v, want validation error", workers, err)
		}

		if summary.Accepted != 0 || summary.Rejected != 0 {
			t.Fatalf("workers=%d: unexpected summary: %+v", workers, summary)
		}
	}
}
