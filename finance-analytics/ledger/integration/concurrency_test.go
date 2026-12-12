//go:build integration

package integration

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func TestConcurrentTransactionsRespectBudget(t *testing.T) {
	svc := newTestService(t)
	requireBudget(t, svc, Budget{Category: "race", Limit: 1000})

	const workers = 8

	start := make(chan struct{})
	results := make(chan error, workers)

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			_, err := svc.AddTransaction(
				context.Background(),
				testTransaction(300, "race"),
			)
			results <- err
		}()
	}

	close(start)
	wg.Wait()
	close(results)

	accepted := 0

	for err := range results {
		switch {
		case err == nil:
			accepted++
		case errors.Is(err, ErrBudgetExceeded):
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}

	if accepted != 3 {
		t.Errorf("accepted = %d, want 3", accepted)
	}

	var total float64

	for _, tx := range mustListTransactions(t, svc) {
		total += tx.Amount
	}

	if total != 900 {
		t.Errorf("stored total = %v, want 900", total)
	}
}
