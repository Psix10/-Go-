package service

import (
	"context"
	"testing"
	"time"

	"ledger/internal/domain"
)

type monthRangeStub struct {
	transactionStub
	from time.Time
	to   time.Time
}

func (r *monthRangeStub) AddWithinLimit(
	ctx context.Context,
	tx domain.Transaction,
	limit float64,
	from time.Time,
	to time.Time,
) (domain.Transaction, error) {
	r.from = from
	r.to = to

	return r.transactionStub.AddWithinLimit(ctx, tx, limit, from, to)
}
func TestAddTransactionChecksTransactionMonth(t *testing.T) {
	tests := []struct {
		name     string
		date     time.Time
		wantFrom time.Time
		wantTo   time.Time
	}{
		{
			name:     "middle of month",
			date:     time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC),
			wantFrom: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
			wantTo:   time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name:     "last day of year",
			date:     time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
			wantFrom: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
			wantTo:   time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name:     "february",
			date:     time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC),
			wantFrom: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
			wantTo:   time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			budgets := &budgetStub{
				budget: domain.Budget{Category: "food", Limit: 100},
			}
			transactions := &monthRangeStub{}

			svc := New(budgets, transactions)

			_, err := svc.AddTransaction(
				context.Background(),
				domain.Transaction{
					Amount:   10,
					Category: "food",
					Date:     tt.date,
				},
			)
			if err != nil {
				t.Fatal(err)
			}

			if !transactions.from.Equal(tt.wantFrom) {
				t.Errorf("from = %v, want %v", transactions.from, tt.wantFrom)
			}

			if !transactions.to.Equal(tt.wantTo) {
				t.Errorf("to = %v, want %v", transactions.to, tt.wantTo)
			}
		})
	}
}
