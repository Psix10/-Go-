package service

import (
	"context"
	"testing"
	"time"

	"ledger/internal/domain"
)

type memoryReportCache struct {
	generation int64
	items      map[string]domain.ReportSummary
	hits       int
}

func newMemoryReportCache() *memoryReportCache {
	return &memoryReportCache{
		items: make(map[string]domain.ReportSummary),
	}
}

func (c *memoryReportCache) Get(
	_ context.Context,
	key string,
) (domain.ReportSummary, bool, error) {
	report, found := c.items[key]
	if found {
		c.hits++
	}

	return report, found, nil
}

func (c *memoryReportCache) Set(
	_ context.Context,
	key string,
	report domain.ReportSummary,
	_ time.Duration,
) error {
	c.items[key] = report
	return nil
}

func (c *memoryReportCache) Generation(
	_ context.Context,
) (int64, error) {
	return c.generation, nil
}

func (c *memoryReportCache) Invalidate(
	_ context.Context,
) error {
	c.generation++
	return nil
}

type sharedLedger struct {
	total       float64
	reportCalls int
}

func (l *sharedLedger) Add(
	_ context.Context,
	tx domain.Transaction,
) (domain.Transaction, error) {
	l.total += tx.Amount
	tx.ID = 1
	return tx, nil
}

func (l *sharedLedger) List(
	_ context.Context,
) ([]domain.Transaction, error) {
	return nil, nil
}

func (l *sharedLedger) SumByCategory(
	_ context.Context,
	_ string,
	_ time.Time,
	_ time.Time,
) (float64, error) {
	return l.total, nil
}

func (l *sharedLedger) ListCategoriesBetween(
	_ context.Context,
	_ time.Time,
	_ time.Time,
) ([]string, error) {
	l.reportCalls++

	if l.total == 0 {
		return nil, nil
	}

	return []string{"food"}, nil
}

func (l *sharedLedger) SumCategoryBetween(
	_ context.Context,
	_ string,
	_ time.Time,
	_ time.Time,
) (float64, error) {
	return l.total, nil
}

func TestReportFreshAfterTransactions(t *testing.T) {
	ctx := context.Background()

	budgets := &budgetStub{
		budget: domain.Budget{Category: "food", Limit: 100},
	}
	ledger := &sharedLedger{total: 70}
	cache := newMemoryReportCache()

	app := NewApplication(budgets, ledger, ledger, cache)

	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

	report, err := app.GetReportSummary(ctx, from, to)
	if err != nil {
		t.Fatal(err)
	}

	if report.Total != 70 || ledger.reportCalls != 1 {
		t.Fatalf(
			"first report: total=%v calls=%d, want 70/1",
			report.Total,
			ledger.reportCalls,
		)
	}

	_, err = app.AddTransaction(ctx, domain.Transaction{
		Category: "food",
		Amount:   20,
	})
	if err != nil {
		t.Fatalf("accepted transaction: %v", err)
	}

	if cache.generation != 1 {
		t.Fatalf("generation = %d, want 1", cache.generation)
	}

	report, err = app.GetReportSummary(ctx, from, to)
	if err != nil {
		t.Fatal(err)
	}

	if report.Total != 90 || ledger.reportCalls != 2 {
		t.Fatalf(
			"report after write: total=%v calls=%d, want 90/2",
			report.Total,
			ledger.reportCalls,
		)
	}

	_, err = app.AddTransaction(ctx, domain.Transaction{
		Category: "food",
		Amount:   20,
	})
	if err == nil {
		t.Fatal("expected budget exceeded error")
	}

	if cache.generation != 1 {
		t.Fatalf("generation after rejection = %d, want 1", cache.generation)
	}

	hitsBefore := cache.hits

	report, err = app.GetReportSummary(ctx, from, to)
	if err != nil {
		t.Fatal(err)
	}

	if report.Total != 90 {
		t.Errorf("total after rejection = %v, want 90", report.Total)
	}

	if ledger.reportCalls != 2 {
		t.Errorf("report calculations = %d, want 2", ledger.reportCalls)
	}

	if cache.hits != hitsBefore+1 {
		t.Errorf("cache hits = %d, want %d", cache.hits, hitsBefore+1)
	}
}

func (l *sharedLedger) AddWithinLimit(
	ctx context.Context,
	tx domain.Transaction,
	limit float64,
	_ time.Time,
	_ time.Time,
) (domain.Transaction, error) {
	if l.total+tx.Amount > limit {
		return domain.Transaction{}, domain.ErrBudgetExceeded
	}

	return l.Add(ctx, tx)
}
