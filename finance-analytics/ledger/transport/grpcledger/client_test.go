package grpcledger

import (
	"context"
	"errors"
	"testing"
	"time"

	"ledger/service"
)

func TestClientRoundTrip(t *testing.T) {
	t.Parallel()

	budget := service.Budget{
		Category: "food",
		Limit:    1000,
		Period:   "month",
	}
	date := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	tx := service.Transaction{
		ID:          42,
		Amount:      250,
		Category:    "food",
		Description: "Lunch",
		Date:        date,
	}
	remaining := 750.0
	percent := 25.0
	received := make(chan service.Budget, 1)

	svc := rpcTestService{
		setBudget: func(_ context.Context, b service.Budget) error {
			received <- b
			return nil
		},
		listBudgets: func(context.Context) ([]service.Budget, error) {
			return []service.Budget{budget}, nil
		},
		addTransaction: func(
			context.Context,
			service.Transaction,
		) (service.Transaction, error) {
			return tx, nil
		},
		listTransactions: func(context.Context) ([]service.Transaction, error) {
			return []service.Transaction{tx}, nil
		},
		getReport: func(
			context.Context,
			time.Time,
			time.Time,
		) (service.ReportSummary, error) {
			return service.ReportSummary{
				From:  "2026-12-06",
				To:    "2026-12-06",
				Total: 250,
				Categories: []service.CategorySummary{
					{
						Category:          "food",
						Amount:            250,
						Budget:            &budget.Limit,
						Remaining:         &remaining,
						BudgetUsedPercent: &percent,
					},
					{Category: "other"},
				},
			}, nil
		},
	}

	client := NewClient(newRPCClient(t, svc))
	ctx := rpcContext(t)

	if err := client.SetBudget(ctx, budget); err != nil {
		t.Fatalf("SetBudget: %v", err)
	}

	select {
	case got := <-received:
		if got != budget {
			t.Fatalf("SetBudget input: %+v", got)
		}
	default:
		t.Fatal("SetBudget did not call the service")
	}

	budgets, err := client.ListBudgets(ctx)
	if err != nil {
		t.Fatalf("ListBudgets: %v", err)
	}
	if len(budgets) != 1 || budgets[0] != budget {
		t.Fatalf("unexpected budgets: %+v", budgets)
	}

	assertTransaction := func(got service.Transaction) {
		t.Helper()

		if got.ID != tx.ID ||
			got.Amount != tx.Amount ||
			got.Category != tx.Category ||
			got.Description != tx.Description ||
			!got.Date.Equal(tx.Date) {
			t.Fatalf("unexpected transaction: %+v", got)
		}
	}

	created, err := client.AddTransaction(ctx, tx)
	if err != nil {
		t.Fatalf("AddTransaction: %v", err)
	}
	assertTransaction(created)

	transactions, err := client.ListTransactions(ctx)
	if err != nil {
		t.Fatalf("ListTransactions: %v", err)
	}
	if len(transactions) != 1 {
		t.Fatalf("transactions count: %d", len(transactions))
	}
	assertTransaction(transactions[0])

	report, err := client.GetReportSummary(ctx, date, date)
	if err != nil {
		t.Fatalf("GetReportSummary: %v", err)
	}
	if report.From != "2026-12-06" ||
		report.To != "2026-12-06" ||
		report.Total != 250 ||
		len(report.Categories) != 2 {
		t.Fatalf("unexpected report: %+v", report)
	}

	food := report.Categories[0]
	if food.Category != "food" ||
		food.Amount != 250 ||
		food.Budget == nil || *food.Budget != 1000 ||
		food.Remaining == nil || *food.Remaining != remaining ||
		food.BudgetUsedPercent == nil || *food.BudgetUsedPercent != percent {
		t.Fatalf("unexpected budget fields: %+v", food)
	}

	other := report.Categories[1]
	if other.Budget != nil ||
		other.Remaining != nil ||
		other.BudgetUsedPercent != nil {
		t.Fatalf("absent budget became present: %+v", other)
	}
}

func TestClientRestoresServiceErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		input      error
		wantIs     error
		validation bool
	}{
		{
			name: "validation",
			input: &service.ValidationError{
				Err: errors.New("invalid transaction"),
			},
			validation: true,
		},
		{
			name:   "budget exceeded",
			input:  service.ErrBudgetExceeded,
			wantIs: service.ErrBudgetExceeded,
		},
		{
			name:   "deadline",
			input:  context.DeadlineExceeded,
			wantIs: context.DeadlineExceeded,
		},
		{
			name:   "canceled",
			input:  context.Canceled,
			wantIs: context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := NewClient(newRPCClient(t, rpcTestService{
				addTransaction: func(
					context.Context,
					service.Transaction,
				) (service.Transaction, error) {
					return service.Transaction{}, tt.input
				},
			}))

			_, err := client.AddTransaction(
				rpcContext(t),
				service.Transaction{
					Amount:   10,
					Category: "food",
					Date: time.Date(
						2026, 12, 6, 0, 0, 0, 0, time.UTC,
					),
				},
			)
			if err == nil {
				t.Fatal("expected an error")
			}

			if tt.wantIs != nil && !errors.Is(err, tt.wantIs) {
				t.Fatalf("got %v, want %v", err, tt.wantIs)
			}

			if tt.validation {
				var validationErr *service.ValidationError

				if !errors.As(err, &validationErr) {
					t.Fatalf("expected ValidationError, got %T", err)
				}
				if validationErr.Error() != "invalid transaction" {
					t.Fatalf("unexpected message: %v", validationErr)
				}
			}
		})
	}
}
