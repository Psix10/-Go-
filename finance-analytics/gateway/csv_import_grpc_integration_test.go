//go:build integration

package main

import (
	"context"
	"net"
	"testing"

	pb "ledger/gen/ledger/v1"
	"ledger/service"
	"ledger/transport/grpcledger"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

func newProtectedCSVGRPCClient(
	t *testing.T,
	svc service.Service,
) *grpcledger.Client {
	t.Helper()

	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()

	pb.RegisterLedgerServiceServer(
		server,
		grpcledger.NewServer(svc),
	)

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
		"passthrough:///protected-csv-integration",
		grpc.WithContextDialer(
			func(ctx context.Context, _ string) (net.Conn, error) {
				return listener.DialContext(ctx)
			},
		),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("create test Ledger gRPC client: %v", err)
	}

	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Errorf("close test Ledger gRPC client: %v", err)
		}
	})

	return grpcledger.NewClient(pb.NewLedgerServiceClient(conn))
}
