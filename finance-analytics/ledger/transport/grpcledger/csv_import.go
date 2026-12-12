package grpcledger

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	pb "ledger/gen/ledger/v1"
	"ledger/service"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const maxCSVImportBytes = 2 * 1024 * 1024

func (s *Server) ImportTransactionsCSV(
	ctx context.Context,
	req *pb.ImportTransactionsCSVRequest,
) (*pb.ImportTransactionsCSVResponse, error) {
	if req == nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"CSV import request is required",
		)
	}

	if len(req.Content) > maxCSVImportBytes {
		return nil, status.Error(
			codes.ResourceExhausted,
			"CSV body exceeds 2 MiB",
		)
	}

	if !utf8.Valid(req.Content) {
		return nil, status.Error(
			codes.InvalidArgument,
			"CSV must be valid UTF-8",
		)
	}

	data, err := service.ParseTransactionsCSV(
		ctx,
		bytes.NewReader(req.Content),
	)
	if err != nil {
		if errors.Is(err, context.Canceled) ||
			errors.Is(err, context.DeadlineExceeded) {
			return nil, ToStatus(err)
		}

		return nil, status.Error(
			codes.InvalidArgument,
			err.Error(),
		)
	}

	result, err := service.ExecuteCSVImport(ctx, s.service, data)

	response := &pb.ImportTransactionsCSVResponse{
		Result: csvResultToProto(result),
	}

	switch {
	case err == nil:
		return response, nil

	case errors.Is(err, context.DeadlineExceeded):
		response.Failure = pb.CSVImportFailure_CSV_IMPORT_FAILURE_DEADLINE_EXCEEDED

	case errors.Is(err, context.Canceled):
		response.Failure = pb.CSVImportFailure_CSV_IMPORT_FAILURE_CANCELED

	default:
		response.Failure = pb.CSVImportFailure_CSV_IMPORT_FAILURE_INTERNAL

		// Record private details locally, not in the response.
		_ = serverError("ImportTransactionsCSV", err)
	}

	// A normal RPC response carries the available partial result.
	// Delivery is not guaranteed if the RPC context itself has expired.
	return response, nil
}

func (c *Client) ImportTransactionsCSV(
	ctx context.Context,
	content []byte,
) (service.CSVImportResult, error) {
	response, err := c.rpc.ImportTransactionsCSV(
		ctx,
		&pb.ImportTransactionsCSVRequest{
			Content: content,
		},
	)
	if err != nil {
		return service.CSVImportResult{}, FromStatus(err)
	}

	if response == nil || response.Result == nil {
		return service.CSVImportResult{}, fmt.Errorf(
			"Ledger returned an empty CSV import response",
		)
	}

	result, err := csvResultFromProto(response.Result)
	if err != nil {
		return service.CSVImportResult{}, err
	}

	switch response.Failure {
	case pb.CSVImportFailure_CSV_IMPORT_FAILURE_UNSPECIFIED:
		return result, nil

	case pb.CSVImportFailure_CSV_IMPORT_FAILURE_DEADLINE_EXCEEDED:
		return result, context.DeadlineExceeded

	case pb.CSVImportFailure_CSV_IMPORT_FAILURE_CANCELED:
		return result, context.Canceled

	case pb.CSVImportFailure_CSV_IMPORT_FAILURE_INTERNAL:
		return result, status.Error(
			codes.Internal,
			"CSV import interrupted",
		)

	default:
		return result, fmt.Errorf(
			"Ledger returned an unknown CSV import failure",
		)
	}
}

func csvResultToProto(result service.CSVImportResult) *pb.CSVImportResult {
	response := &pb.CSVImportResult{
		Total:       int32(result.Total),
		Created:     int32(result.Created),
		Rejected:    int32(result.Rejected),
		Unprocessed: int32(result.Unprocessed),
		Errors:      make([]*pb.CSVRowError, 0, len(result.Errors)),
	}

	for _, rowErr := range result.Errors {
		response.Errors = append(response.Errors, &pb.CSVRowError{
			Row:   int32(rowErr.Row),
			Error: rowErr.Error,
		})
	}

	return response
}

func csvResultFromProto(
	response *pb.CSVImportResult,
) (service.CSVImportResult, error) {
	result := service.CSVImportResult{
		Total:       int(response.Total),
		Created:     int(response.Created),
		Rejected:    int(response.Rejected),
		Unprocessed: int(response.Unprocessed),
		Errors:      make([]service.CSVRowError, 0, len(response.Errors)),
	}

	for _, rowErr := range response.Errors {
		if rowErr == nil {
			return service.CSVImportResult{}, fmt.Errorf(
				"Ledger returned a nil CSV row error",
			)
		}

		result.Errors = append(result.Errors, service.CSVRowError{
			Row:   int(rowErr.Row),
			Error: rowErr.Error,
		})
	}

	return result, nil
}
