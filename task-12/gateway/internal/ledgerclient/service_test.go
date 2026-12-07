package ledgerclient

import (
	"context"
	"errors"
	"testing"
	"time"

	pb "gateway/ledger/v1"
	"ledger/service"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ledgerRPCStub struct {
	pb.LedgerServiceClient

	addFn func(
		context.Context,
		*pb.CreateTransactionRequest,
	) (*pb.Transaction, error)
}

func (s *ledgerRPCStub) AddTransaction(
	ctx context.Context,
	request *pb.CreateTransactionRequest,
	_ ...grpc.CallOption,
) (*pb.Transaction, error) {
	return s.addFn(ctx, request)
}

func TestAddTransactionMapping(t *testing.T) {
	date := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	called := false

	client := &Client{
		ledger: &ledgerRPCStub{
			addFn: func(
				gotCtx context.Context,
				request *pb.CreateTransactionRequest,
			) (*pb.Transaction, error) {
				called = true

				if gotCtx != ctx {
					t.Error("caller context was replaced")
				}

				if request.GetAmount() != 25 ||
					request.GetCategory() != "food" ||
					request.GetDescription() != "lunch" ||
					request.GetDate() != "2026-12-07" {
					t.Errorf("unexpected RPC request: %v", request)
				}

				return &pb.Transaction{
					Id:          42,
					Amount:      25,
					Category:    "food",
					Description: "lunch",
					Date:        "2026-12-07",
				}, nil
			},
		},
	}

	got, err := client.AddTransaction(ctx, service.Transaction{
		Amount:      25,
		Category:    "food",
		Description: "lunch",
		Date:        date,
	})
	if err != nil {
		t.Fatalf("AddTransaction: %v", err)
	}

	if !called {
		t.Fatal("RPC was not called")
	}

	if got.ID != 42 ||
		got.Amount != 25 ||
		got.Category != "food" ||
		got.Description != "lunch" ||
		!got.Date.Equal(date) {
		t.Fatalf("unexpected transaction: %+v", got)
	}
}

func TestAddTransactionPreservesRPCError(t *testing.T) {
	for _, code := range []codes.Code{
		codes.InvalidArgument,
		codes.FailedPrecondition,
		codes.Internal,
		codes.Unavailable,
		codes.DeadlineExceeded,
		codes.Canceled,
	} {
		t.Run(code.String(), func(t *testing.T) {
			wantErr := status.Error(code, "test RPC error")

			client := &Client{
				ledger: &ledgerRPCStub{
					addFn: func(
						context.Context,
						*pb.CreateTransactionRequest,
					) (*pb.Transaction, error) {
						return nil, wantErr
					},
				},
			}

			ctx, cancel := context.WithTimeout(
				context.Background(),
				time.Second,
			)
			defer cancel()

			_, err := client.AddTransaction(
				ctx,
				service.Transaction{
					Date: time.Date(
						2026, 12, 7, 0, 0, 0, 0, time.UTC,
					),
				},
			)

			if err != wantErr {
				t.Fatalf("RPC error changed: got %v, want %v", err, wantErr)
			}

			if status.Code(err) != code {
				t.Fatalf(
					"code = %s, want %s",
					status.Code(err),
					code,
				)
			}
		})
	}
}

func TestTransactionFromProtoRejectsInvalidResponse(t *testing.T) {
	tests := []struct {
		name string
		tx   *pb.Transaction
	}{
		{
			name: "nil transaction",
			tx:   nil,
		},
		{
			name: "empty date",
			tx:   &pb.Transaction{Id: 1},
		},
		{
			name: "invalid date",
			tx: &pb.Transaction{
				Id:   1,
				Date: "2026-02-30",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := transactionFromProto(tt.tx); err == nil {
				t.Fatal("expected invalid response error")
			}
		})
	}
}

func TestImportTransactionsRejectsInvalidWorkersBeforeRPC(t *testing.T) {
	// No RPC client is configured. Calling it would panic.
	client := &Client{}

	for _, workers := range []int{
		-1,
		0,
		service.MaxBulkWorkers + 1,
		int(^uint(0) >> 1),
	} {
		t.Run(
			workersTestName(workers),
			func(t *testing.T) {
				summary, err := client.ImportTransactions(
					context.Background(),
					nil,
					workers,
				)

				var validationErr *service.ValidationError
				if !errors.As(err, &validationErr) {
					t.Fatalf(
						"expected ValidationError, got %T: %v",
						err,
						err,
					)
				}

				if summary.Accepted != 0 ||
					summary.Rejected != 0 ||
					len(summary.Errors) != 0 {
					t.Fatalf("unexpected summary: %+v", summary)
				}

				if summary.Errors == nil {
					t.Fatal("Errors must be an initialized empty slice")
				}
			},
		)
	}
}

func workersTestName(workers int) string {
	switch {
	case workers < 0:
		return "negative"
	case workers == 0:
		return "zero"
	case workers == service.MaxBulkWorkers+1:
		return "above_limit"
	default:
		return "max_int"
	}
}
