package service

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"ledger/internal/domain"
)

func (s *Service) ImportTransactions(
	ctx context.Context,
	items []domain.BulkTransactionInput,
	workers int,
) (domain.BulkImportSummary, error) {
	summary := domain.BulkImportSummary{
		Errors: make([]domain.BulkImportError, 0),
	}

	if err := ctx.Err(); err != nil {
		return summary, err
	}

	if workers < 1 || workers > domain.MaxBulkWorkers {
		return summary, &domain.ValidationError{
			Err: fmt.Errorf(
				"workers must be between 1 and %d",
				domain.MaxBulkWorkers,
			),
		}
	}

	if len(items) == 0 {
		return summary, nil
	}

	if workers > len(items) {
		workers = len(items)
	}

	type job struct {
		index int
		input domain.BulkTransactionInput
	}

	type result struct {
		index int
		err   error
	}

	jobs := make(chan job)
	results := make(chan result, workers)

	var summaryMu sync.Mutex
	collectorDone := make(chan struct{})

	go func() {
		defer close(collectorDone)

		for item := range results {
			summaryMu.Lock()

			if item.err == nil {
				summary.Accepted++
			} else {
				summary.Rejected++
				summary.Errors = append(
					summary.Errors,
					domain.BulkImportError{
						Index: item.index,
						Error: item.err.Error(),
					},
				)
			}

			summaryMu.Unlock()
		}
	}()

	var wg sync.WaitGroup
	wg.Add(workers)

	for worker := 0; worker < workers; worker++ {
		go func() {
			defer wg.Done()

			for {
				if ctx.Err() != nil {
					return
				}

				var task job

				select {
				case <-ctx.Done():
					return

				case next, ok := <-jobs:
					if !ok {
						return
					}
					task = next
				}

				if ctx.Err() != nil {
					return
				}

				err := s.importTransaction(ctx, task.input)

				if err != nil && ctx.Err() != nil {
					return
				}

				results <- result{
					index: task.index,
					err:   err,
				}
			}
		}()
	}

dispatch:
	for index, input := range items {
		if ctx.Err() != nil {
			break
		}

		select {
		case <-ctx.Done():
			break dispatch

		case jobs <- job{index: index, input: input}:
		}
	}

	close(jobs)

	wg.Wait()
	close(results)

	<-collectorDone

	summaryMu.Lock()
	sort.Slice(summary.Errors, func(i, j int) bool {
		return summary.Errors[i].Index < summary.Errors[j].Index
	})
	finalSummary := summary
	summaryMu.Unlock()

	if err := ctx.Err(); err != nil {
		return finalSummary, err
	}

	return finalSummary, nil
}

func (s *Service) importTransaction(
	ctx context.Context,
	input domain.BulkTransactionInput,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	date, err := time.Parse("2006-01-02", input.Date)
	if err != nil {
		return &domain.ValidationError{
			Err: fmt.Errorf(
				"invalid date %q, expected format YYYY-MM-DD",
				input.Date,
			),
		}
	}

	_, err = s.AddTransaction(ctx, domain.Transaction{
		Amount:      input.Amount,
		Category:    input.Category,
		Description: input.Description,
		Date:        date,
	})

	return err
}
