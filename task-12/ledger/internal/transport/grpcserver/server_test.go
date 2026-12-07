package grpcserver

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	pb "ledger/ledger/v1"
	"ledger/service"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type rpcServiceStub struct {
	service.Service

	addFn func(
		context.Context,
		service.Transaction,
	) (service.Transaction, error)
}

func (s *rpcServiceStub) AddTransaction(
	ctx context.Context,
	tx service.Transaction,
) (service.Transaction, error) {
	return s.addFn(ctx, tx)
}

func newTestClient(
	t *testing.T,
	svc service.Service,
) pb.LedgerServiceClient {
	t.Helper()

	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()

	pb.RegisterLedgerServiceServer(server, New(svc))

	go func() {
		_ = server.Serve(listener)
	}()

	t.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
	})

	conn, err := grpc.NewClient(
		"passthrough:///ledger-test",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
	)
	if err != nil {
		t.Fatalf("create gRPC client: %v", err)
	}

	t.Cleanup(func() {
		_ = conn.Close()
	})

	return pb.NewLedgerServiceClient(conn)
}

func TestAddTransactionRPC(t *testing.T) {
	tests := []struct {
		name       string
		date       string
		serviceErr error
		wantCode   codes.Code
		wantCall   bool
	}{
		{
			name:     "success",
			date:     "2026-12-07",
			wantCode: codes.OK,
			wantCall: true,
		},
		{
			name:     "invalid date",
			date:     "bad-date",
			wantCode: codes.InvalidArgument,
			wantCall: false,
		},
		{
			name: "domain validation",
			date: "2026-12-07",
			serviceErr: &service.ValidationError{
				Err: errors.New("invalid amount"),
			},
			wantCode: codes.InvalidArgument,
			wantCall: true,
		},
		{
			name:       "budget exceeded",
			date:       "2026-12-07",
			serviceErr: service.ErrBudgetExceeded,
			wantCode:   codes.FailedPrecondition,
			wantCall:   true,
		},
		{
			name:       "internal error",
			date:       "2026-12-07",
			serviceErr: errors.New("private database password"),
			wantCode:   codes.Internal,
			wantCall:   true,
		},
		{
			name:       "service deadline",
			date:       "2026-12-07",
			serviceErr: context.DeadlineExceeded,
			wantCode:   codes.DeadlineExceeded,
			wantCall:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A channel synchronizes observations made in the RPC goroutine.
			calls := make(chan service.Transaction, 1)

			stub := &rpcServiceStub{
				addFn: func(
					_ context.Context,
					tx service.Transaction,
				) (service.Transaction, error) {
					calls <- tx
					tx.ID = 42
					return tx, tt.serviceErr
				},
			}

			client := newTestClient(t, stub)

			ctx, cancel := context.WithTimeout(
				context.Background(),
				3*time.Second,
			)
			defer cancel()

			response, err := client.AddTransaction(
				ctx,
				&pb.CreateTransactionRequest{
					Amount:      25,
					Category:    "food",
					Description: "test",
					Date:        tt.date,
				},
			)

			if got := status.Code(err); got != tt.wantCode {
				t.Fatalf(
					"code = %s, want %s; err=%v",
					got,
					tt.wantCode,
					err,
				)
			}

			select {
			case tx := <-calls:
				if !tt.wantCall {
					t.Fatal("invalid request reached the service")
				}

				if tx.Amount != 25 ||
					tx.Category != "food" ||
					tx.Description != "test" ||
					tx.Date.Format(dateLayout) != tt.date {
					t.Fatalf("unexpected service input: %+v", tx)
				}

			default:
				if tt.wantCall {
					t.Fatal("service was not called")
				}
			}

			if tt.wantCode == codes.OK {
				if response.GetId() != 42 ||
					response.GetAmount() != 25 ||
					response.GetCategory() != "food" ||
					response.GetDescription() != "test" ||
					response.GetDate() != tt.date {
					t.Fatalf("unexpected response: %v", response)
				}
			}

			if tt.wantCode == codes.Internal {
				if status.Convert(err).Message() != "internal server error" {
					t.Fatalf("internal error leaked details: %v", err)
				}
			}
		})
	}
}

func TestRPCDeadlineReachesService(t *testing.T) {
	observed := make(chan bool, 1)
	finished := make(chan error, 1)

	stub := &rpcServiceStub{
		addFn: func(
			ctx context.Context,
			_ service.Transaction,
		) (service.Transaction, error) {
			_, hasDeadline := ctx.Deadline()
			observed <- hasDeadline

			<-ctx.Done()
			finished <- ctx.Err()

			return service.Transaction{}, ctx.Err()
		},
	}

	client := newTestClient(t, stub)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		time.Second,
	)
	defer cancel()

	_, err := client.AddTransaction(
		ctx,
		&pb.CreateTransactionRequest{
			Amount:   10,
			Category: "food",
			Date:     "2026-12-07",
		},
	)

	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}

	select {
	case hasDeadline := <-observed:
		if !hasDeadline {
			t.Fatal("service context has no deadline")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("service was not called")
	}

	select {
	case err := <-finished:
		if !errors.Is(err, context.DeadlineExceeded) &&
			!errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected service context error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("service did not stop after RPC deadline")
	}
}
