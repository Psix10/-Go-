package grpcledger

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"reflect"
	"testing"
	"time"

	"ledger/service"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestClientCSVExport(t *testing.T) {
	t.Parallel()

	client := NewClient(newRPCClient(t, rpcTestService{
		listTransactions: func(context.Context) ([]service.Transaction, error) {
			return []service.Transaction{
				{
					ID:          42,
					Amount:      125.5,
					Category:    "food",
					Description: "Lunch, \"large\"\nSecond line",
					Date: time.Date(
						2026, 12, 6, 0, 0, 0, 0, time.UTC,
					),
				},
				{
					ID:          43,
					Amount:      10,
					Category:    "=1+1",
					Description: " @SUM(A1:A2)",
					Date: time.Date(
						2026, 12, 6, 0, 0, 0, 0, time.UTC,
					),
				},
			}, nil
		},
	}))

	content, err := client.ExportTransactionsCSV(rpcContext(t))
	if err != nil {
		t.Fatalf("ExportTransactionsCSV: %v", err)
	}

	records, err := csv.NewReader(bytes.NewReader(content)).ReadAll()
	if err != nil {
		t.Fatalf("read exported CSV: %v", err)
	}

	want := [][]string{
		{"id", "amount", "category", "description", "date"},
		{
			"42",
			"125.50",
			"food",
			"Lunch, \"large\"\nSecond line",
			"2026-12-06",
		},
		{
			"43",
			"10.00",
			"'=1+1",
			"' @SUM(A1:A2)",
			"2026-12-06",
		},
	}

	if !reflect.DeepEqual(records, want) {
		t.Fatalf("CSV records:\ngot:  %#v\nwant: %#v", records, want)
	}
}

func TestClientCSVExportEmpty(t *testing.T) {
	t.Parallel()

	client := NewClient(newRPCClient(t, rpcTestService{
		listTransactions: func(context.Context) ([]service.Transaction, error) {
			return nil, nil
		},
	}))

	content, err := client.ExportTransactionsCSV(rpcContext(t))
	if err != nil {
		t.Fatalf("ExportTransactionsCSV: %v", err)
	}

	const want = "id,amount,category,description,date\n"

	if string(content) != want {
		t.Fatalf("got %q, want %q", content, want)
	}
}

func TestClientCSVExportInternalError(t *testing.T) {
	t.Parallel()

	client := NewClient(newRPCClient(t, rpcTestService{
		listTransactions: func(context.Context) ([]service.Transaction, error) {
			return nil, errors.New("private export database details")
		},
	}))

	_, err := client.ExportTransactionsCSV(rpcContext(t))

	if status.Code(err) != codes.Internal {
		t.Fatalf("got %v, want Internal", err)
	}
	if got := status.Convert(err).Message(); got != "internal server error" {
		t.Fatalf("internal details leaked: %q", got)
	}
}
