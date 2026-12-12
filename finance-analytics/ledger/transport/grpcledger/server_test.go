package grpcledger

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	pb "ledger/gen/ledger/v1"
	"ledger/service"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type rpcTestService struct {
	setBudget        func(context.Context, service.Budget) error
	listBudgets      func(context.Context) ([]service.Budget, error)
	addTransaction   func(context.Context, service.Transaction) (service.Transaction, error)
	listTransactions func(context.Context) ([]service.Transaction, error)
	getReport        func(context.Context, time.Time, time.Time) (service.ReportSummary, error)
}

func (s rpcTestService) SetBudget(
	ctx context.Context,
	b service.Budget,
) error {
	return s.setBudget(ctx, b)
}

func (s rpcTestService) ListBudgets(
	ctx context.Context,
) ([]service.Budget, error) {
	return s.listBudgets(ctx)
}

func (s rpcTestService) AddTransaction(
	ctx context.Context,
	tx service.Transaction,
) (service.Transaction, error) {
	return s.addTransaction(ctx, tx)
}

func (s rpcTestService) ListTransactions(
	ctx context.Context,
) ([]service.Transaction, error) {
	return s.listTransactions(ctx)
}

func (s rpcTestService) GetReportSummary(
	ctx context.Context,
	from, to time.Time,
) (service.ReportSummary, error) {
	return s.getReport(ctx, from, to)
}

func newRPCClient(
	t *testing.T,
	svc service.Service,
) pb.LedgerServiceClient {
	t.Helper()

	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()

	pb.RegisterLedgerServiceServer(server, NewServer(svc))

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.Serve(listener)
	}()

	t.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
		<-done
	})

	conn, err := grpc.NewClient(
		"passthrough:///ledger-test",
		grpc.WithContextDialer(
			func(ctx context.Context, _ string) (net.Conn, error) {
				return listener.DialContext(ctx)
			},
		),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("create gRPC client: %v", err)
	}

	t.Cleanup(func() {
		_ = conn.Close()
	})

	return pb.NewLedgerServiceClient(conn)
}

func rpcContext(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)

	return ctx
}

func TestRPCBudgets(t *testing.T) {
	t.Parallel()

	budget := service.Budget{
		Category: "food",
		Limit:    5000,
		Period:   "month",
	}
	received := make(chan service.Budget, 1)

	client := newRPCClient(t, rpcTestService{
		setBudget: func(ctx context.Context, b service.Budget) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			received <- b
			return nil
		},
		listBudgets: func(context.Context) ([]service.Budget, error) {
			return []service.Budget{budget}, nil
		},
	})

	ctx := rpcContext(t)

	_, err := client.SetBudget(ctx, &pb.SetBudgetRequest{
		Budget: &pb.Budget{
			Category: budget.Category,
			Limit:    budget.Limit,
			Period:   budget.Period,
		},
	})
	if err != nil {
		t.Fatalf("SetBudget: %v", err)
	}

	select {
	case got := <-received:
		if got != budget {
			t.Fatalf("budget: got %+v, want %+v", got, budget)
		}
	default:
		t.Fatal("SetBudget did not call the service")
	}

	result, err := client.ListBudgets(ctx, &pb.ListBudgetsRequest{})
	if err != nil {
		t.Fatalf("ListBudgets: %v", err)
	}

	if len(result.Budgets) != 1 {
		t.Fatalf("budgets count: got %d, want 1", len(result.Budgets))
	}

	got := result.Budgets[0]
	if got.Category != budget.Category ||
		got.Limit != budget.Limit ||
		got.Period != budget.Period {
		t.Fatalf("unexpected budget: %v", got)
	}
}

func TestRPCTransactions(t *testing.T) {
	t.Parallel()

	date := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	tx := service.Transaction{
		ID:          42,
		Amount:      125.5,
		Category:    "food",
		Description: "Lunch",
		Date:        date,
	}
	received := make(chan service.Transaction, 1)

	client := newRPCClient(t, rpcTestService{
		addTransaction: func(
			_ context.Context,
			input service.Transaction,
		) (service.Transaction, error) {
			received <- input
			return tx, nil
		},
		listTransactions: func(context.Context) ([]service.Transaction, error) {
			return []service.Transaction{tx}, nil
		},
	})

	ctx := rpcContext(t)

	created, err := client.AddTransaction(ctx, &pb.AddTransactionRequest{
		Transaction: &pb.Transaction{
			Id:          999,
			Amount:      tx.Amount,
			Category:    tx.Category,
			Description: tx.Description,
			Date:        "2026-12-06",
		},
	})
	if err != nil {
		t.Fatalf("AddTransaction: %v", err)
	}

	select {
	case got := <-received:
		if got.ID != 0 ||
			got.Amount != tx.Amount ||
			got.Category != tx.Category ||
			got.Description != tx.Description ||
			!got.Date.Equal(date) {
			t.Fatalf("unexpected service input: %+v", got)
		}
	default:
		t.Fatal("AddTransaction did not call the service")
	}

	assertTransaction := func(got *pb.Transaction) {
		t.Helper()

		if got == nil {
			t.Fatal("transaction is nil")
		}
		if got.Id != 42 ||
			got.Amount != tx.Amount ||
			got.Category != tx.Category ||
			got.Description != tx.Description ||
			got.Date != "2026-12-06" {
			t.Fatalf("unexpected transaction: %v", got)
		}
	}

	assertTransaction(created.Transaction)

	list, err := client.ListTransactions(ctx, &pb.ListTransactionsRequest{})
	if err != nil {
		t.Fatalf("ListTransactions: %v", err)
	}
	if len(list.Transactions) != 1 {
		t.Fatalf("transactions count: got %d, want 1", len(list.Transactions))
	}

	assertTransaction(list.Transactions[0])
}

func TestRPCReport(t *testing.T) {
	t.Parallel()

	budget := 1000.0
	remaining := 0.0
	percent := 100.0

	type period struct {
		from string
		to   string
	}
	received := make(chan period, 1)

	client := newRPCClient(t, rpcTestService{
		getReport: func(
			_ context.Context,
			from, to time.Time,
		) (service.ReportSummary, error) {
			received <- period{
				from: from.Format(dateLayout),
				to:   to.Format(dateLayout),
			}

			return service.ReportSummary{
				From:  "2026-12-01",
				To:    "2026-12-31",
				Total: 1020,
				Categories: []service.CategorySummary{
					{
						Category:          "food",
						Amount:            1000,
						Budget:            &budget,
						Remaining:         &remaining,
						BudgetUsedPercent: &percent,
					},
					{
						Category: "other",
						Amount:   20,
					},
				},
			}, nil
		},
	})

	result, err := client.GetReportSummary(
		rpcContext(t),
		&pb.GetReportSummaryRequest{
			From: "2026-12-01",
			To:   "2026-12-31",
		},
	)
	if err != nil {
		t.Fatalf("GetReportSummary: %v", err)
	}

	select {
	case got := <-received:
		if got.from != "2026-12-01" || got.to != "2026-12-31" {
			t.Fatalf("unexpected service period: %+v", got)
		}
	default:
		t.Fatal("GetReportSummary did not call the service")
	}

	report := result.Report
	if report == nil {
		t.Fatal("report is nil")
	}
	if report.From != "2026-12-01" ||
		report.To != "2026-12-31" ||
		report.Total != 1020 ||
		len(report.Categories) != 2 {
		t.Fatalf("unexpected report: %v", report)
	}

	food := report.Categories[0]
	if food.Category != "food" ||
		food.Amount != 1000 ||
		food.Budget == nil || *food.Budget != budget ||
		food.Remaining == nil || *food.Remaining != 0 ||
		food.BudgetUsedPercent == nil || *food.BudgetUsedPercent != percent {
		t.Fatalf("budget fields were not preserved: %v", food)
	}

	other := report.Categories[1]
	if other.Category != "other" ||
		other.Amount != 20 ||
		other.Budget != nil ||
		other.Remaining != nil ||
		other.BudgetUsedPercent != nil {
		t.Fatalf("absent budget fields were not preserved: %v", other)
	}
}

func TestRPCRejectsMalformedRequests(t *testing.T) {
	t.Parallel()

	// No callbacks: malformed input must be rejected before calling the service.
	client := newRPCClient(t, rpcTestService{})

	tests := []struct {
		name string
		call func(context.Context) error
	}{
		{
			name: "missing budget",
			call: func(ctx context.Context) error {
				_, err := client.SetBudget(ctx, &pb.SetBudgetRequest{})
				return err
			},
		},
		{
			name: "missing transaction",
			call: func(ctx context.Context) error {
				_, err := client.AddTransaction(ctx, &pb.AddTransactionRequest{})
				return err
			},
		},
		{
			name: "invalid transaction date",
			call: func(ctx context.Context) error {
				_, err := client.AddTransaction(ctx, &pb.AddTransactionRequest{
					Transaction: &pb.Transaction{Date: "not-a-date"},
				})
				return err
			},
		},
		{
			name: "invalid report date",
			call: func(ctx context.Context) error {
				_, err := client.GetReportSummary(ctx, &pb.GetReportSummaryRequest{
					From: "bad",
					To:   "2026-12-31",
				})
				return err
			},
		},
		{
			name: "reversed report period",
			call: func(ctx context.Context) error {
				_, err := client.GetReportSummary(ctx, &pb.GetReportSummaryRequest{
					From: "2026-12-31",
					To:   "2026-12-01",
				})
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call(rpcContext(t))
			if status.Code(err) != codes.InvalidArgument {
				t.Fatalf("got %v, want InvalidArgument", err)
			}
		})
	}
}

func TestRPCServiceErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		err     error
		code    codes.Code
		message string
	}{
		{
			name: "validation",
			err: &service.ValidationError{
				Err: errors.New("transaction category cannot be empty"),
			},
			code:    codes.InvalidArgument,
			message: "transaction category cannot be empty",
		},
		{
			name:    "budget exceeded",
			err:     service.ErrBudgetExceeded,
			code:    codes.FailedPrecondition,
			message: "budget exceeded",
		},
		{
			name:    "deadline",
			err:     context.DeadlineExceeded,
			code:    codes.DeadlineExceeded,
			message: "request timed out",
		},
		{
			name:    "canceled",
			err:     context.Canceled,
			code:    codes.Canceled,
			message: "request canceled",
		},
		{
			name:    "internal",
			err:     errors.New("private database connection details"),
			code:    codes.Internal,
			message: "internal server error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newRPCClient(t, rpcTestService{
				addTransaction: func(
					context.Context,
					service.Transaction,
				) (service.Transaction, error) {
					return service.Transaction{}, tt.err
				},
			})

			_, err := client.AddTransaction(
				rpcContext(t),
				&pb.AddTransactionRequest{
					Transaction: &pb.Transaction{
						Amount:   10,
						Category: "food",
						Date:     "2026-12-06",
					},
				},
			)

			if status.Code(err) != tt.code {
				t.Fatalf("code: got %v, want %v", status.Code(err), tt.code)
			}
			if got := status.Convert(err).Message(); got != tt.message {
				t.Fatalf("message: got %q, want %q", got, tt.message)
			}
		})
	}
}
