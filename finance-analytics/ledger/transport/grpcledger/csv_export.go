package grpcledger

import (
	"context"
	"fmt"

	pb "ledger/gen/ledger/v1"
	"ledger/service"
)

func (s *Server) ExportTransactionsCSV(
	ctx context.Context,
	_ *pb.ExportTransactionsCSVRequest,
) (*pb.ExportTransactionsCSVResponse, error) {
	content, err := service.ExportTransactionsCSV(ctx, s.service)
	if err != nil {
		return nil, serverError("ExportTransactionsCSV", err)
	}

	return &pb.ExportTransactionsCSVResponse{
		Content: content,
	}, nil
}

func (c *Client) ExportTransactionsCSV(
	ctx context.Context,
) ([]byte, error) {
	response, err := c.rpc.ExportTransactionsCSV(
		ctx,
		&pb.ExportTransactionsCSVRequest{},
	)
	if err != nil {
		return nil, FromStatus(err)
	}
	if response == nil {
		return nil, fmt.Errorf(
			"Ledger returned an empty CSV export response",
		)
	}

	return response.Content, nil
}
