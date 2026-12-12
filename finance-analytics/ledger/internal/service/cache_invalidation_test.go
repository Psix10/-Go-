package service

import (
	"context"
	"errors"
	"testing"

	"ledger/internal/domain"
)

type reportGenerationStub struct {
	calls int
	err   error
}

func (s *reportGenerationStub) Generation(
	_ context.Context,
) (int64, error) {
	return 0, nil
}

func (s *reportGenerationStub) Invalidate(
	ctx context.Context,
) error {
	s.calls++

	if err := ctx.Err(); err != nil {
		return err
	}

	return s.err
}

func TestWriteInvalidatesReports(t *testing.T) {
	tests := []struct {
		name      string
		operation string
		amount    float64
		cacheErr  error
		wantError bool
		wantCalls int
	}{
		{
			name:      "valid budget",
			operation: "budget",
			amount:    100,
			wantCalls: 1,
		},
		{
			name:      "invalid budget",
			operation: "budget",
			amount:    0,
			wantError: true,
		},
		{
			name:      "accepted transaction",
			operation: "transaction",
			amount:    20,
			wantCalls: 1,
		},
		{
			name:      "rejected transaction",
			operation: "transaction",
			amount:    31,
			wantError: true,
		},
		{
			name:      "redis failure does not undo successful write",
			operation: "transaction",
			amount:    20,
			cacheErr:  errors.New("redis unavailable"),
			wantCalls: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			budgets := &budgetStub{
				budget: domain.Budget{
					Category: "food",
					Limit:    100,
				},
			}

			transactions := &transactionStub{total: 70}
			generation := &reportGenerationStub{err: tt.cacheErr}

			svc := New(budgets, transactions)
			svc.cacheGeneration = generation

			var err error

			switch tt.operation {
			case "budget":
				err = svc.SetBudget(
					context.Background(),
					domain.Budget{
						Category: "food",
						Limit:    tt.amount,
					},
				)

			case "transaction":
				_, err = svc.AddTransaction(
					context.Background(),
					domain.Transaction{
						Category: "food",
						Amount:   tt.amount,
					},
				)
			}

			if (err != nil) != tt.wantError {
				t.Fatalf("error = %v, wantError = %v", err, tt.wantError)
			}

			if generation.calls != tt.wantCalls {
				t.Errorf(
					"invalidation calls = %d, want %d",
					generation.calls,
					tt.wantCalls,
				)
			}

			if tt.operation == "transaction" {
				wantAdds := 1
				if tt.wantError {
					wantAdds = 0
				}

				if transactions.addCalls != wantAdds {
					t.Errorf(
						"insert calls = %d, want %d",
						transactions.addCalls,
						wantAdds,
					)
				}
			}
		})
	}
}
