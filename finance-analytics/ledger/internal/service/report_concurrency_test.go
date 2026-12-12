package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"ledger/internal/domain"
)

type concurrentReportRepository struct {
	names []string
	sum   func(context.Context, string) (float64, error)
}

func (r *concurrentReportRepository) ListCategoriesBetween(
	ctx context.Context,
	_ time.Time,
	_ time.Time,
) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return r.names, nil
}

func (r *concurrentReportRepository) SumCategoryBetween(
	ctx context.Context,
	category string,
	_ time.Time,
	_ time.Time,
) (float64, error) {
	return r.sum(ctx, category)
}

type concurrentReportOutcome struct {
	report domain.ReportSummary
	err    error
}

func TestReportConcurrentCategories(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	names := []string{"food", "transport", "books"}

	started := make(chan string, len(names))
	release := make(chan struct{})

	repository := &concurrentReportRepository{
		names: names,
		sum: func(ctx context.Context, category string) (float64, error) {
			started <- category

			select {
			case <-ctx.Done():
				return 0, ctx.Err()

			case <-release:
			}

			switch category {
			case "food":
				return 30, nil
			case "transport":
				return 20, nil
			case "books":
				return 10, nil
			default:
				return 0, errors.New("unexpected category")
			}
		},
	}

	svc := NewReportService(repository, nil, nil)
	date := time.Date(2041, 1, 1, 0, 0, 0, 0, time.UTC)
	done := make(chan concurrentReportOutcome, 1)

	go func() {
		report, err := svc.GetReportSummary(ctx, date, date)
		done <- concurrentReportOutcome{report: report, err: err}
	}()

	seen := make(map[string]bool)

	for range names {
		select {
		case category := <-started:
			if seen[category] {
				t.Fatalf("category started twice: %s", category)
			}
			seen[category] = true

		case <-ctx.Done():
			t.Fatal("not all categories started concurrently")
		}
	}

	close(release)

	select {
	case result := <-done:
		if result.err != nil {
			t.Fatal(result.err)
		}

		if result.report.Total != 60 {
			t.Fatalf("total = %v, want 60", result.report.Total)
		}

		if len(result.report.Categories) != len(names) {
			t.Fatalf(
				"category count = %d, want %d",
				len(result.report.Categories),
				len(names),
			)
		}

		wantAmounts := []float64{30, 20, 10}

		for i, category := range result.report.Categories {
			if category.Category != names[i] ||
				category.Amount != wantAmounts[i] {
				t.Errorf(
					"category %d = %+v, want %s / %v",
					i,
					category,
					names[i],
					wantAmounts[i],
				)
			}
		}

	case <-ctx.Done():
		t.Fatal("report did not finish after workers were released")
	}
}

func TestReportCancellationWaitsForWorkers(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	watchdog := time.NewTimer(5 * time.Second)
	defer watchdog.Stop()

	names := []string{"food", "transport", "books"}

	started := make(chan string, len(names))
	finished := make(chan string, len(names))

	repository := &concurrentReportRepository{
		names: names,
		sum: func(ctx context.Context, category string) (float64, error) {
			defer func() {
				finished <- category
			}()

			started <- category
			<-ctx.Done()

			return 0, ctx.Err()
		},
	}

	svc := NewReportService(repository, nil, nil)
	date := time.Date(2041, 1, 1, 0, 0, 0, 0, time.UTC)
	done := make(chan concurrentReportOutcome, 1)

	go func() {
		report, err := svc.GetReportSummary(ctx, date, date)
		done <- concurrentReportOutcome{report: report, err: err}
	}()

	for range names {
		select {
		case <-started:
		case <-watchdog.C:
			t.Fatal("workers did not start")
		}
	}

	cancel()

	select {
	case result := <-done:
		if !errors.Is(result.err, context.Canceled) {
			t.Fatalf("error = %v, want context canceled", result.err)
		}

		if len(finished) != len(names) {
			t.Fatalf(
				"finished workers = %d, want %d before report returns",
				len(finished),
				len(names),
			)
		}

	case <-watchdog.C:
		t.Fatal("report did not finish after cancellation")
	}
}

func TestReportCanceledBeforeCacheAccess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	repository := &reportRepositoryStub{}
	cache := &reportCacheStub{
		found: true,
		report: domain.ReportSummary{
			Total: 99,
		},
	}

	svc := NewReportService(repository, cache, nil)
	date := time.Date(2041, 1, 1, 0, 0, 0, 0, time.UTC)

	_, err := svc.GetReportSummary(ctx, date, date)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context canceled", err)
	}

	if repository.calls != 0 || cache.getCalls != 0 || cache.setCalls != 0 {
		t.Fatal("already canceled request must not access storage")
	}
}
