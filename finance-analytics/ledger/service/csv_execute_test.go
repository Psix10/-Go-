package service

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type csvAdderFunc func(context.Context, Transaction) (Transaction, error)

func (f csvAdderFunc) AddTransaction(
	ctx context.Context,
	tx Transaction,
) (Transaction, error) {
	return f(ctx, tx)
}

func parseImportTestData(t *testing.T, input string) CSVImportData {
	t.Helper()

	data, err := ParseTransactionsCSV(
		context.Background(),
		strings.NewReader(input),
	)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func TestExecuteCSVImportMixed(t *testing.T) {
	data := parseImportTestData(t,
		"amount,category,description,date\n"+
			"300,food,accepted,2026-11-23\n"+
			"800,food,budget rejection,2026-11-23\n"+
			"-1,food,invalid amount,2026-11-23\n",
	)

	calls := 0
	adder := csvAdderFunc(func(
		_ context.Context,
		tx Transaction,
	) (Transaction, error) {
		calls++
		if tx.Amount == 800 {
			return Transaction{}, ErrBudgetExceeded
		}
		tx.ID = calls
		return tx, nil
	})

	result, err := ExecuteCSVImport(context.Background(), adder, data)
	if err != nil {
		t.Fatal(err)
	}

	if calls != 2 {
		t.Fatalf("AddTransaction calls = %d, want 2", calls)
	}

	if result.Total != 3 || result.Created != 1 ||
		result.Rejected != 2 || result.Unprocessed != 0 {
		t.Fatalf("unexpected result: %+v", result)
	}

	if len(result.Errors) != 2 ||
		result.Errors[0].Row != 3 || result.Errors[1].Row != 4 {
		t.Fatalf("unexpected row errors: %+v", result.Errors)
	}
}

func TestExecuteCSVImportStopsOnStorageError(t *testing.T) {
	data := parseImportTestData(t,
		"amount,category,description,date\n"+
			"100,food,first,2026-11-23\n"+
			"200,food,second,2026-11-23\n"+
			"300,food,third,2026-11-23\n",
	)

	storageErr := errors.New("database unavailable")
	calls := 0

	adder := csvAdderFunc(func(
		_ context.Context,
		tx Transaction,
	) (Transaction, error) {
		calls++
		if calls == 2 {
			return Transaction{}, storageErr
		}
		return tx, nil
	})

	result, err := ExecuteCSVImport(context.Background(), adder, data)

	if !errors.Is(err, storageErr) {
		t.Fatalf("expected storage error, got %v", err)
	}

	if calls != 2 || result.Total != 3 || result.Created != 1 ||
		result.Rejected != 0 || result.Unprocessed != 2 {
		t.Fatalf("unexpected partial result: %+v; calls=%d", result, calls)
	}
}

func TestExecuteCSVImportCanceled(t *testing.T) {
	data := parseImportTestData(t,
		"amount,category,description,date\n"+
			"100,food,first,2026-11-23\n"+
			"200,food,second,2026-11-23\n",
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	calls := 0
	adder := csvAdderFunc(func(
		_ context.Context,
		tx Transaction,
	) (Transaction, error) {
		calls++
		cancel()
		return tx, nil
	})

	result, err := ExecuteCSVImport(ctx, adder, data)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}

	if calls != 1 || result.Created != 1 ||
		result.Rejected != 0 || result.Unprocessed != 1 {
		t.Fatalf("unexpected partial result: %+v; calls=%d", result, calls)
	}
}

func TestExecuteCSVImportAllInvalid(t *testing.T) {
	data := parseImportTestData(t,
		"amount,category,description,date\n"+
			"0,food,invalid,2026-11-23\n",
	)

	adder := csvAdderFunc(func(
		context.Context,
		Transaction,
	) (Transaction, error) {
		t.Fatal("invalid record must not reach AddTransaction")
		return Transaction{}, nil
	})

	result, err := ExecuteCSVImport(context.Background(), adder, data)
	if err != nil {
		t.Fatal(err)
	}

	if result.Total != 1 || result.Created != 0 ||
		result.Rejected != 1 || result.Unprocessed != 0 {
		t.Fatalf("unexpected result: %+v", result)
	}
}
