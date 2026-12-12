package grpcledger

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"ledger/service"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestErrorRoundTrip(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		input      error
		code       codes.Code
		message    string
		wantIs     error
		validation bool
	}{
		{
			name: "validation",
			input: fmt.Errorf(
				"set budget: %w",
				&service.ValidationError{
					Err: errors.New("budget category cannot be empty"),
				},
			),
			code:       codes.InvalidArgument,
			message:    "budget category cannot be empty",
			validation: true,
		},
		{
			name:    "budget exceeded",
			input:   fmt.Errorf("add transaction: %w", service.ErrBudgetExceeded),
			code:    codes.FailedPrecondition,
			message: "budget exceeded",
			wantIs:  service.ErrBudgetExceeded,
		},
		{
			name:    "deadline",
			input:   fmt.Errorf("query: %w", context.DeadlineExceeded),
			code:    codes.DeadlineExceeded,
			message: "request timed out",
			wantIs:  context.DeadlineExceeded,
		},
		{
			name:    "canceled",
			input:   fmt.Errorf("query: %w", context.Canceled),
			code:    codes.Canceled,
			message: "request canceled",
			wantIs:  context.Canceled,
		},
		{
			name:    "internal details hidden",
			input:   errors.New("database password=secret; SQL failed"),
			code:    codes.Internal,
			message: "internal server error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rpcErr := ToStatus(tt.input)

			if got := status.Code(rpcErr); got != tt.code {
				t.Fatalf("code: got %v, want %v", got, tt.code)
			}

			if got := status.Convert(rpcErr).Message(); got != tt.message {
				t.Fatalf("message: got %q, want %q", got, tt.message)
			}

			restored := FromStatus(rpcErr)
			if restored == nil {
				t.Fatal("expected a restored error")
			}

			if tt.wantIs != nil && !errors.Is(restored, tt.wantIs) {
				t.Fatalf("restored: got %v, want %v", restored, tt.wantIs)
			}

			if tt.validation {
				var validationErr *service.ValidationError

				if !errors.As(restored, &validationErr) {
					t.Fatalf("expected ValidationError, got %T", restored)
				}

				if validationErr.Error() != tt.message {
					t.Fatalf(
						"validation message: got %q, want %q",
						validationErr.Error(),
						tt.message,
					)
				}
			}
		})
	}
}

func TestErrorMappingNil(t *testing.T) {
	t.Parallel()

	if err := ToStatus(nil); err != nil {
		t.Fatalf("ToStatus(nil): %v", err)
	}

	if err := FromStatus(nil); err != nil {
		t.Fatalf("FromStatus(nil): %v", err)
	}
}

func TestFromStatusPreservesOtherErrors(t *testing.T) {
	t.Parallel()

	plain := errors.New("local transport error")
	if got := FromStatus(plain); got != plain {
		t.Fatalf("plain error was replaced: %v", got)
	}

	unavailable := status.Error(codes.Unavailable, "ledger unavailable")
	got := FromStatus(unavailable)

	if status.Code(got) != codes.Unavailable {
		t.Fatalf("Unavailable was changed: %v", got)
	}
}

func TestFromStatusLocalContext(t *testing.T) {
	t.Parallel()

	for _, target := range []error{
		context.Canceled,
		context.DeadlineExceeded,
	} {
		wrapped := fmt.Errorf("local call: %w", target)

		if got := FromStatus(wrapped); !errors.Is(got, target) {
			t.Fatalf("got %v, want %v", got, target)
		}
	}
}
