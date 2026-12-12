package grpcledger

import (
	"context"
	"errors"

	"ledger/service"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ToStatus converts service errors into public gRPC errors.
// Unexpected internal error messages must not cross the RPC boundary.
func ToStatus(err error) error {
	if err == nil {
		return nil
	}

	var validationErr *service.ValidationError

	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(
			codes.DeadlineExceeded,
			"request timed out",
		)

	case errors.Is(err, context.Canceled):
		return status.Error(
			codes.Canceled,
			"request canceled",
		)

	case errors.As(err, &validationErr):
		return status.Error(
			codes.InvalidArgument,
			validationErr.Error(),
		)

	case errors.Is(err, service.ErrBudgetExceeded):
		return status.Error(
			codes.FailedPrecondition,
			"budget exceeded",
		)

	default:
		return status.Error(
			codes.Internal,
			"internal server error",
		)
	}
}

// FromStatus restores errors recognized by the existing HTTP handlers.
func FromStatus(err error) error {
	if err == nil {
		return nil
	}

	// Preserve local context errors, including wrapped ones.
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	case errors.Is(err, context.Canceled):
		return context.Canceled
	}

	st, ok := status.FromError(err)
	if !ok {
		return err
	}

	switch st.Code() {
	case codes.InvalidArgument:
		return &service.ValidationError{
			Err: errors.New(st.Message()),
		}

	case codes.FailedPrecondition:
		return service.ErrBudgetExceeded

	case codes.DeadlineExceeded:
		return context.DeadlineExceeded

	case codes.Canceled:
		return context.Canceled

	default:
		return err
	}
}
