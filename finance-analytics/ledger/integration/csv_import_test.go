//go:build integration

package integration

import (
	"context"
	"strings"
	"testing"
	"time"

	"ledger/service"
)

func TestCSVImportRespectsBudget(t *testing.T) {
	svc := newTestService(t)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	const category = "csv-import-budget"

	requireBudget(t, svc, Budget{
		Category: category,
		Limit:    1000,
	})

	input := "amount,category,description,date\n" +
		"300,csv-import-budget,first,2024-01-15\n" +
		"300,csv-import-budget,second,2024-01-15\n" +
		"300,csv-import-budget,third,2024-01-15\n" +
		"300,csv-import-budget,fourth,2024-01-15\n"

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

	if len(result.Errors) != 1 || result.Errors[0].Row != 5 {
		t.Fatalf("expected rejection at CSV record 5, got %+v", result.Errors)
	}

	transactions := mustListTransactions(t, svc)
	if len(transactions) != 3 {
		t.Fatalf("stored transactions=%d, want 3", len(transactions))
	}

	expectedDescriptions := map[string]bool{
		"first":  true,
		"second": true,
		"third":  true,
	}

	var total float64

	for _, tx := range transactions {
		if tx.ID <= 0 || tx.Amount != 300 ||
			tx.Category != category ||
			tx.Date.Format("2006-01-02") != "2024-01-15" {
			t.Fatalf("unexpected stored transaction: %+v", tx)
		}

		if !expectedDescriptions[tx.Description] {
			t.Fatalf("unexpected or duplicate description: %q", tx.Description)
		}
		delete(expectedDescriptions, tx.Description)

		total += tx.Amount
	}

	if total != 900 || len(expectedDescriptions) != 0 {
		t.Fatalf("unexpected stored data: total=%v, missing=%v",
			total, expectedDescriptions)
	}

	from := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2024, time.January, 31, 0, 0, 0, 0, time.UTC)

	report, err := svc.GetReportSummary(ctx, from, to)
	if err != nil {
		t.Fatalf("get report after import: %v", err)
	}

	if report.Total != 900 {
		t.Fatalf("report total=%v, want 900", report.Total)
	}

	if len(report.Categories) != 1 ||
		report.Categories[0].Category != category ||
		report.Categories[0].Amount != 900 {
		t.Fatalf("unexpected report categories: %+v", report.Categories)
	}
}
