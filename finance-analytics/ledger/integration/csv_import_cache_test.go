//go:build integration

package integration

import (
	"context"
	"strings"
	"testing"
	"time"

	"ledger/service"
)

func TestCSVImportRefreshesCachedReport(t *testing.T) {
	svc := newTestService(t)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	const category = "csv-cache-refresh"

	requireBudget(t, svc, Budget{
		Category: category,
		Limit:    1000,
	})

	from := time.Date(2043, time.March, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2043, time.March, 31, 0, 0, 0, 0, time.UTC)

	before, err := svc.GetReportSummary(ctx, from, to)
	if err != nil {
		t.Fatalf("prime report cache: %v", err)
	}
	if before.Total != 0 || len(before.Categories) != 0 {
		t.Fatalf("expected empty initial report, got %+v", before)
	}

	// Repeat the same query before importing to exercise the cached path.
	cached, err := svc.GetReportSummary(ctx, from, to)
	if err != nil {
		t.Fatalf("read initial cached report: %v", err)
	}
	if cached.Total != 0 || len(cached.Categories) != 0 {
		t.Fatalf("expected empty cached report, got %+v", cached)
	}

	input := "amount,category,description,date\n" +
		"300,csv-cache-refresh,first,2043-03-15\n" +
		"300,csv-cache-refresh,second,2043-03-15\n" +
		"300,csv-cache-refresh,third,2043-03-15\n" +
		"300,csv-cache-refresh,rejected,2043-03-15\n"

	data, err := service.ParseTransactionsCSV(ctx, strings.NewReader(input))
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}

	result, err := service.ExecuteCSVImport(ctx, svc, data)
	if err != nil {
		t.Fatalf("execute CSV import: %v; result=%+v", err, result)
	}

	if result.Total != 4 || result.Created != 3 ||
		result.Rejected != 1 || result.Unprocessed != 0 {
		t.Fatalf("unexpected import result: %+v", result)
	}

	// No manual cache deletion or waiting for TTL expiration.
	after, err := svc.GetReportSummary(ctx, from, to)
	if err != nil {
		t.Fatalf("read report after import: %v", err)
	}

	if after.Total != 900 {
		t.Fatalf("report after import total=%v, want 900", after.Total)
	}

	if len(after.Categories) != 1 ||
		after.Categories[0].Category != category ||
		after.Categories[0].Amount != 900 {
		t.Fatalf("unexpected report categories: %+v", after.Categories)
	}

	repeated, err := svc.GetReportSummary(ctx, from, to)
	if err != nil {
		t.Fatalf("repeat report after import: %v", err)
	}

	if repeated.Total != 900 ||
		len(repeated.Categories) != 1 ||
		repeated.Categories[0].Category != category ||
		repeated.Categories[0].Amount != 900 {
		t.Fatalf("unexpected repeated report: %+v", repeated)
	}
}
