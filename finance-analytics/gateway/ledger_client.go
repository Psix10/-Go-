package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	pb "ledger/gen/ledger/v1"
	"ledger/service"
	"ledger/transport/grpcledger"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func openLedger(
	ctx context.Context,
) (service.Service, func() error, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	address := strings.TrimSpace(os.Getenv("LEDGER_GRPC_TARGET"))
	if address == "" {
		address = "127.0.0.1:50051"
	}

	conn, err := grpc.NewClient(
		address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("create Ledger gRPC client: %w", err)
	}

	client := grpcledger.NewClient(
		pb.NewLedgerServiceClient(conn),
	)

	return client, conn.Close, nil
}
