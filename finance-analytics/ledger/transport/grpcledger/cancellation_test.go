package grpcledger

import (
	"context"
	"errors"
	"testing"
	"time"

	"ledger/service"
)

func TestClientCancellationStopsServerWork(t *testing.T) {
	t.Parallel()

	started := make(chan struct{})
	serverDone := make(chan error, 1)

	client := NewClient(newRPCClient(t, rpcTestService{
		addTransaction: func(
			ctx context.Context,
			_ service.Transaction,
		) (service.Transaction, error) {
			close(started)

			<-ctx.Done()

			err := ctx.Err()
			serverDone <- err

			return service.Transaction{}, err
		},
	}))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	clientDone := make(chan error, 1)

	go func() {
		_, err := client.AddTransaction(ctx, service.Transaction{
			Amount:   10,
			Category: "food",
			Date: time.Date(
				2026, 12, 6, 0, 0, 0, 0, time.UTC,
			),
		})

		clientDone <- err
	}()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("RPC did not reach the business service")
	}

	cancel()

	select {
	case err := <-clientDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("client: got %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("client call did not finish after cancellation")
	}

	select {
	case err := <-serverDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("server: got %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server work did not finish after cancellation")
	}
}
