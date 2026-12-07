package ledgerclient

import (
	"context"
	"fmt"
	"strings"

	pb "gateway/ledger/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
)

type Client struct {
	conn   *grpc.ClientConn
	ledger pb.LedgerServiceClient
	health healthpb.HealthClient
}

func New(address string) (*Client, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return nil, fmt.Errorf("Ledger address cannot be empty")
	}

	conn, err := grpc.NewClient(
		address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("create Ledger gRPC client: %w", err)
	}

	return &Client{
		conn:   conn,
		ledger: pb.NewLedgerServiceClient(conn),
		health: healthpb.NewHealthClient(conn),
	}, nil
}

// Ledger returns the generated client for business RPCs.
// Callers must pass a context with a deadline.
func (c *Client) Ledger() pb.LedgerServiceClient {
	return c.ledger
}

// Ready checks the serving status of LedgerService.
// The caller must provide a context with a deadline.
func (c *Client) Ready(ctx context.Context) error {
	response, err := c.health.Check(
		ctx,
		&healthpb.HealthCheckRequest{
			Service: pb.LedgerService_ServiceDesc.ServiceName,
		},
	)
	if err != nil {
		return fmt.Errorf("check Ledger readiness: %w", err)
	}

	if response.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return status.Errorf(
			codes.Unavailable,
			"Ledger is not ready: %s",
			response.GetStatus().String(),
		)
	}

	return nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}
