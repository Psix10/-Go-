package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	if err := check(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func check() error {
	port := os.Getenv("LEDGER_GRPC_PORT")
	if port == "" {
		port = "50051"
	}

	conn, err := grpc.NewClient(
		net.JoinHostPort("127.0.0.1", port),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return err
	}
	defer conn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	response, err := healthpb.NewHealthClient(conn).Check(
		ctx,
		&healthpb.HealthCheckRequest{
			Service: "ledger.v1.LedgerService",
		},
	)
	if err != nil {
		return err
	}

	if response.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return fmt.Errorf("Ledger is not serving: %s", response.GetStatus())
	}

	return nil
}
