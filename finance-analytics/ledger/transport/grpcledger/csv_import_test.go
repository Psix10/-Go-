package grpcledger

import (
	"context"
	"errors"
	"strings"
	"testing"

	"ledger/service"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestClientCSVImportPartialSuccess(t *testing.T) {
	t.Parallel()

	saved := make(chan service.Transaction, 2)

	client := NewClient(newRPCClient(t, rpcTestService{
		addTransaction: func(
			_ context.Context,
			tx service.Transaction,
		) (service.Transaction, error) {
			if tx.Category == "over-budget" {
				return service.Transaction{}, service.ErrBudgetExceeded
			}

			saved <- tx
			tx.ID = 42
			return tx, nil
		},
	}))

	content := []byte(
		"amount,category,description,date\n" +
			"10,food,Lunch,2026-12-06\n" +
			"not-a-number,food,Invalid,2026-12-06\n" +
			"20,over-budget,Rejected,2026-12-06\n",
	)

	result, err := client.ImportTransactionsCSV(rpcContext(t), content)
	if err != nil {
		t.Fatalf("ImportTransactionsCSV: %v", err)
	}

	if result.Total != 3 ||
		result.Created != 1 ||
		result.Rejected != 2 ||
		result.Unprocessed != 0 {
		t.Fatalf("unexpected result: %+v", result)
	}

	if len(result.Errors) != 2 ||
		result.Errors[0].Row != 3 ||
		result.Errors[1].Row != 4 {
		t.Fatalf("unexpected row errors: %+v", result.Errors)
	}

	if !strings.Contains(result.Errors[0].Error, "amount") ||
		result.Errors[1].Error != "budget exceeded" {
		t.Fatalf("unexpected error messages: %+v", result.Errors)
	}

	select {
	case tx := <-saved:
		if tx.Amount != 10 ||
			tx.Category != "food" ||
			tx.Description != "Lunch" ||
			tx.Date.Format(dateLayout) != "2026-12-06" {
			t.Fatalf("unexpected saved transaction: %+v", tx)
		}
	default:
		t.Fatal("valid transaction was not passed to the service")
	}

	select {
	case tx := <-saved:
		t.Fatalf("unexpected extra saved transaction: %+v", tx)
	default:
	}
}

func TestClientCSVImportRejectsMalformedFileBeforeWrites(t *testing.T) {
	t.Parallel()

	called := make(chan struct{}, 2)

	client := NewClient(newRPCClient(t, rpcTestService{
		addTransaction: func(
			_ context.Context,
			tx service.Transaction,
		) (service.Transaction, error) {
			called <- struct{}{}
			return tx, nil
		},
	}))

	content := []byte(
		"amount,category,description,date\n" +
			"10,food,Valid,2026-12-06\n" +
			"20,food\n",
	)

	_, err := client.ImportTransactionsCSV(rpcContext(t), content)

	var validationErr *service.ValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("expected ValidationError, got %T: %v", err, err)
	}

	select {
	case <-called:
		t.Fatal("malformed file caused a write")
	default:
	}
}

func TestClientCSVImportInternalFailurePreservesResult(t *testing.T) {
	t.Parallel()

	client := NewClient(newRPCClient(t, rpcTestService{
		addTransaction: func(
			_ context.Context,
			tx service.Transaction,
		) (service.Transaction, error) {
			if tx.Category == "broken" {
				return service.Transaction{}, errors.New(
					"private import database details",
				)
			}
			tx.ID = 42
			return tx, nil
		},
	}))

	content := []byte(
		"amount,category,description,date\n" +
			"10,food,Created,2026-12-06\n" +
			"20,broken,Failed,2026-12-06\n" +
			"30,food,Not processed,2026-12-06\n",
	)

	result, err := client.ImportTransactionsCSV(rpcContext(t), content)

	if status.Code(err) != codes.Internal {
		t.Fatalf("got %v, want Internal", err)
	}

	if got := status.Convert(err).Message(); got != "CSV import interrupted" {
		t.Fatalf("unexpected public message: %q", got)
	}

	if result.Total != 3 ||
		result.Created != 1 ||
		result.Rejected != 0 ||
		result.Unprocessed != 2 {
		t.Fatalf("partial result lost: %+v", result)
	}
}

func TestClientCSVImportLimits(t *testing.T) {
	t.Parallel()

	client := NewClient(newRPCClient(t, rpcTestService{}))

	t.Run("size limit", func(t *testing.T) {
		content := make([]byte, maxCSVImportBytes+1)

		_, err := client.ImportTransactionsCSV(rpcContext(t), content)
		if status.Code(err) != codes.ResourceExhausted {
			t.Fatalf("got %v, want ResourceExhausted", err)
		}
	})

	t.Run("invalid UTF-8", func(t *testing.T) {
		_, err := client.ImportTransactionsCSV(
			rpcContext(t),
			[]byte{0xff},
		)

		var validationErr *service.ValidationError
		if !errors.As(err, &validationErr) {
			t.Fatalf("expected ValidationError, got %T: %v", err, err)
		}
	})

	t.Run("row limit", func(t *testing.T) {
		content := "amount,category,description,date\n" +
			strings.Repeat(
				"10,food,Lunch,2026-12-06\n",
				service.MaxCSVImportRows+1,
			)

		_, err := client.ImportTransactionsCSV(
			rpcContext(t),
			[]byte(content),
		)

		var validationErr *service.ValidationError
		if !errors.As(err, &validationErr) {
			t.Fatalf("expected ValidationError, got %T: %v", err, err)
		}
	})
}
